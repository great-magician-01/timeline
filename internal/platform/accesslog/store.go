// Package accesslog 负责独立 IP 访问日志的缓冲写入与保留期逻辑清理（见 docs/DATA_MODEL.md）。
//
// 表 timeline.access_logs 由本包独占写入与清理；admin 只读 read-model 负责管理端列表查询
// （admin 显式只读跨表例外）。写入采用有界队列 + 定时/定量批量 CopyFrom：队列满或数据库
// 不可用时丢弃缓冲条目并限频告警，绝不阻塞 HTTP 请求；保留期清理只把 is_deleted 置为 TRUE，
// 不做物理删除。所有时间由调用方显式传入（Entry.At / CleanupExpired 的 now）。
package accesslog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/great-magician-01/timeline/internal/platform/clock"
)

const (
	// RetentionDays 是访问日志保留天数：早于「当前时间往前 30 天」的未清理行由周期任务逻辑删除。
	RetentionDays = 30
	// DefaultBatchSize 是单次批量写入的最大条数。
	DefaultBatchSize = 100
	// DefaultFlushInterval 是缓冲队列的最长滞留时间（有数据时每秒至少落库一次）。
	DefaultFlushInterval = time.Second
	// DefaultQueueSize 是内存缓冲队列容量；写满后新条目直接丢弃，保证请求路径不阻塞。
	DefaultQueueSize = 4096

	cleanupBatchSize = 500
	flushTimeout     = 10 * time.Second
	errorLogInterval = time.Minute
)

// errPoolUnavailable 表示数据库连接池尚未就绪（启动引导阶段）；此时静默丢弃缓冲，不刷告警。
var errPoolUnavailable = errors.New("数据库连接池未就绪")

// PoolProvider 返回当前连接池；启动引导阶段可能返回 nil（*db.Readiness 满足）。
type PoolProvider interface {
	Pool() *pgxpool.Pool
}

// IDGenerator 生成雪花 ID（由 *platform/id.Generator 满足）。
type IDGenerator interface {
	Next() (int64, error)
}

// Entry 是一条待写入的 HTTP 访问日志。At 为零值时使用 Store 的时钟。
type Entry struct {
	At        time.Time
	IP        string
	Method    string
	Path      string
	Status    int
	LatencyMS int64
	UserID    *int64
	RequestID string
}

// Option 调整 Store 的缓冲与批量参数（测试用于缩短等待）。
type Option func(*options)

type options struct {
	batchSize     int
	queueSize     int
	flushInterval time.Duration
}

// WithBatchSize 设置单批写入条数上限。
func WithBatchSize(n int) Option {
	return func(o *options) {
		if n > 0 {
			o.batchSize = n
		}
	}
}

// WithQueueSize 设置缓冲队列容量。
func WithQueueSize(n int) Option {
	return func(o *options) {
		if n > 0 {
			o.queueSize = n
		}
	}
}

// WithFlushInterval 设置缓冲最长滞留时间。
func WithFlushInterval(d time.Duration) Option {
	return func(o *options) {
		if d > 0 {
			o.flushInterval = d
		}
	}
}

// backend 隔离 SQL 执行，便于单元测试注入假实现。
type backend interface {
	copyEntries(ctx context.Context, entries []Entry) error
	markDeletedBefore(ctx context.Context, cutoff time.Time, limit int) (int, error)
}

// Store 是 IP 访问日志的写入与清理入口；必须在进程退出前调用 Close 以冲刷缓冲。
type Store struct {
	backend       backend
	clk           clock.Clock
	log           *slog.Logger
	batchSize     int
	flushInterval time.Duration

	queue chan Entry
	stop  chan struct{}
	done  chan struct{}

	closeOnce sync.Once
	closed    atomic.Bool
	dropped   atomic.Int64
}

// NewStore 构造访问日志写入器并立即启动后台批量写入协程。
// pools 允许在调用时尚未就绪（返回 nil），后台协程在连接池可用前丢弃缓冲；
// logger 为 nil 时回退 slog.Default；clk 为 nil 时回退 clock.System。
func NewStore(pools PoolProvider, ids IDGenerator, logger *slog.Logger, clk clock.Clock, opts ...Option) *Store {
	if logger == nil {
		logger = slog.Default()
	}
	if clk == nil {
		clk = clock.System()
	}
	return newStore(&poolBackend{pools: pools, ids: ids}, clk, logger, opts...)
}

func newStore(b backend, clk clock.Clock, logger *slog.Logger, opts ...Option) *Store {
	if logger == nil {
		logger = slog.Default()
	}
	if clk == nil {
		clk = clock.System()
	}
	o := options{batchSize: DefaultBatchSize, queueSize: DefaultQueueSize, flushInterval: DefaultFlushInterval}
	for _, opt := range opts {
		opt(&o)
	}
	s := &Store{
		backend:       b,
		clk:           clk,
		log:           logger,
		batchSize:     o.batchSize,
		flushInterval: o.flushInterval,
		queue:         make(chan Entry, o.queueSize),
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
	}
	go s.loop()
	return s
}

// Write 非阻塞地投递一条访问日志，满足 transport/middleware.AccessSink。
// 队列已满或 Store 已关闭时丢弃该条并计数返回 nil：访问日志不得影响业务请求与关闭流程。
func (s *Store) Write(entry Entry) error {
	if s == nil || s.closed.Load() {
		return nil
	}
	if entry.At.IsZero() {
		entry.At = s.clk.Now()
	}
	select {
	case s.queue <- entry:
	default:
		s.dropped.Add(1)
	}
	return nil
}

// Dropped 返回因队列已满或写入失败而丢弃的日志条数（用于运维观测与测试）。
func (s *Store) Dropped() int64 {
	if s == nil {
		return 0
	}
	return s.dropped.Load()
}

// Close 停止接收新日志，冲刷队列中所有缓冲条目后返回；可重复调用。
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		close(s.stop)
		<-s.done
	})
	return nil
}

func (s *Store) loop() {
	defer close(s.done)
	ticker := time.NewTicker(s.flushInterval)
	defer ticker.Stop()

	batch := make([]Entry, 0, s.batchSize)
	var lastErrorLog time.Time
	var droppedSinceLog int64

	flush := func() {
		if len(batch) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
		err := s.backend.copyEntries(ctx, batch)
		cancel()
		if err != nil {
			n := len(batch)
			s.dropped.Add(int64(n))
			if !errors.Is(err, errPoolUnavailable) {
				droppedSinceLog += int64(n)
				now := s.clk.Now()
				if lastErrorLog.IsZero() || now.Sub(lastErrorLog) >= errorLogInterval {
					s.log.Warn("写入 IP 访问日志失败，已丢弃缓冲条目", "dropped", droppedSinceLog, "err", err)
					lastErrorLog = now
					droppedSinceLog = 0
				}
			}
		}
		batch = batch[:0]
	}

	for {
		select {
		case entry := <-s.queue:
			batch = append(batch, entry)
			if len(batch) >= s.batchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-s.stop:
			for {
				select {
				case entry := <-s.queue:
					batch = append(batch, entry)
					if len(batch) >= s.batchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

// CleanupExpired 逻辑删除早于「now 往前 30 天」的未清理访问日志，按批循环直到清空。
// 返回被标记为逻辑删除的行数；ctx 取消或数据库错误时提前返回。
func (s *Store) CleanupExpired(ctx context.Context, now time.Time) (int, error) {
	if s == nil {
		return 0, nil
	}
	if now.IsZero() {
		now = s.clk.Now()
	}
	cutoff := now.Add(-time.Duration(RetentionDays) * 24 * time.Hour)
	total := 0
	for {
		n, err := s.backend.markDeletedBefore(ctx, cutoff, cleanupBatchSize)
		if err != nil {
			return total, err
		}
		total += n
		if n < cleanupBatchSize {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

var accessLogColumns = []string{
	"id", "ip", "method", "path", "status", "latency_ms", "user_id", "request_id", "created_at",
}

// poolBackend 是生产 SQL 实现：批量 CopyFrom 写入与单条 UPDATE 分批逻辑清理。
type poolBackend struct {
	pools PoolProvider
	ids   IDGenerator
}

func (b *poolBackend) copyEntries(ctx context.Context, entries []Entry) error {
	pool := b.pools.Pool()
	if pool == nil {
		return errPoolUnavailable
	}
	rows := make([][]any, 0, len(entries))
	for _, entry := range entries {
		id, err := b.ids.Next()
		if err != nil {
			return fmt.Errorf("生成访问日志 ID 失败: %w", err)
		}
		var userID any
		if entry.UserID != nil {
			userID = *entry.UserID
		}
		rows = append(rows, []any{
			id, entry.IP, entry.Method, entry.Path, entry.Status, entry.LatencyMS,
			userID, entry.RequestID, entry.At,
		})
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"access_logs"}, accessLogColumns, pgx.CopyFromRows(rows)); err != nil {
		return fmt.Errorf("批量写入访问日志失败: %w", err)
	}
	return nil
}

// sqlMarkDeletedBefore 分批逻辑删除过期访问日志；只置 is_deleted，不做物理 DELETE。
const sqlMarkDeletedBefore = `
UPDATE access_logs SET is_deleted = TRUE
WHERE id IN (
	SELECT id FROM access_logs
	WHERE NOT is_deleted AND created_at < $1
	ORDER BY created_at, id
	LIMIT $2
)`

func (b *poolBackend) markDeletedBefore(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	pool := b.pools.Pool()
	if pool == nil {
		return 0, nil
	}
	tag, err := pool.Exec(ctx, sqlMarkDeletedBefore, cutoff, limit)
	if err != nil {
		return 0, fmt.Errorf("逻辑清理过期访问日志失败: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
