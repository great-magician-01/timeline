package accesslog

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/great-magician-01/timeline/internal/platform/clock"
)

type cleanupCall struct {
	cutoff time.Time
	limit  int
}

type fakeBackend struct {
	mu           sync.Mutex
	batches      [][]Entry
	copyErr      error
	cleanupCalls []cleanupCall
	cleanupCount []int
	cleanupErr   error
	onCopy       func()
}

func (f *fakeBackend) copyEntries(_ context.Context, entries []Entry) error {
	f.mu.Lock()
	onCopy := f.onCopy
	err := f.copyErr
	f.mu.Unlock()
	if onCopy != nil {
		onCopy()
	}
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.batches = append(f.batches, append([]Entry(nil), entries...))
	f.mu.Unlock()
	return nil
}

func (f *fakeBackend) markDeletedBefore(_ context.Context, cutoff time.Time, limit int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleanupCalls = append(f.cleanupCalls, cleanupCall{cutoff: cutoff, limit: limit})
	if f.cleanupErr != nil {
		return 0, f.cleanupErr
	}
	if len(f.cleanupCount) == 0 {
		return 0, nil
	}
	n := f.cleanupCount[0]
	f.cleanupCount = f.cleanupCount[1:]
	return n, nil
}

func (f *fakeBackend) copiedEntries() []Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []Entry
	for _, batch := range f.batches {
		all = append(all, batch...)
	}
	return all
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("等待超时: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestStoreFlushesByBatchSizeAndInterval(t *testing.T) {
	clk := clock.NewFake(time.Date(2026, 12, 20, 10, 0, 0, 0, clock.AsiaShanghai))
	backend := &fakeBackend{}
	store := newStore(backend, clk, nil, WithBatchSize(2), WithFlushInterval(10*time.Millisecond))
	defer func() { _ = store.Close() }()

	// 不足一批：由定时器冲刷，零值 At 使用注入时钟。
	if err := store.Write(Entry{IP: "203.0.113.9", Method: "GET", Path: "/api/v1/timeline", Status: 200}); err != nil {
		t.Fatalf("Write 失败: %v", err)
	}
	waitFor(t, "定时冲刷单条日志", func() bool { return len(backend.copiedEntries()) == 1 })
	first := backend.copiedEntries()[0]
	if !first.At.Equal(clk.Now()) || first.IP != "203.0.113.9" || first.Path != "/api/v1/timeline" {
		t.Fatalf("写入字段不符: %+v", first)
	}

	// 达到批量阈值立即冲刷，无需等待定时器。
	userID := int64(1001)
	_ = store.Write(Entry{IP: "203.0.113.10", Method: "POST", Path: "/api/v1/posts", Status: 201, UserID: &userID})
	_ = store.Write(Entry{IP: "203.0.113.11", Method: "GET", Path: "/api/v1/me", Status: 401})
	waitFor(t, "批量冲刷两条日志", func() bool { return len(backend.copiedEntries()) == 3 })
	entries := backend.copiedEntries()
	if entries[1].UserID == nil || *entries[1].UserID != 1001 || entries[2].UserID != nil {
		t.Fatalf("user_id 透传不符: %+v / %+v", entries[1], entries[2])
	}
}

func TestStoreCloseDrainsPendingAndIsIdempotent(t *testing.T) {
	clk := clock.NewFake()
	backend := &fakeBackend{}
	store := newStore(backend, clk, nil, WithBatchSize(10), WithFlushInterval(time.Hour))
	for i := 0; i < 3; i++ {
		if err := store.Write(Entry{IP: "203.0.113.9", Method: "GET", Path: "/", Status: 200}); err != nil {
			t.Fatalf("Write 失败: %v", err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close 失败: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("重复 Close 应安全: %v", err)
	}
	if got := len(backend.copiedEntries()); got != 3 {
		t.Fatalf("Close 应冲刷 3 条缓冲日志，实际 %d", got)
	}
	// 关闭后写入直接忽略，不阻塞。
	if err := store.Write(Entry{IP: "203.0.113.99", Method: "GET", Path: "/late", Status: 200}); err != nil {
		t.Fatalf("关闭后 Write 应安全返回: %v", err)
	}
	if got := len(backend.copiedEntries()); got != 3 {
		t.Fatalf("关闭后不应再写入，实际 %d", got)
	}
	var nilStore *Store
	if err := nilStore.Write(Entry{}); err != nil {
		t.Fatalf("nil Store Write 应安全: %v", err)
	}
	if err := nilStore.Close(); err != nil || nilStore.Dropped() != 0 {
		t.Fatalf("nil Store 方法应安全")
	}
	if n, err := nilStore.CleanupExpired(context.Background(), time.Now()); err != nil || n != 0 {
		t.Fatalf("nil Store CleanupExpired 应安全: n=%d err=%v", n, err)
	}
}

func TestStoreQueueFullDropsWithoutBlocking(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	backend := &fakeBackend{}
	backend.onCopy = func() {
		once.Do(func() {
			close(started)
			<-release
		})
	}
	store := newStore(backend, clock.NewFake(), nil, WithBatchSize(1), WithFlushInterval(time.Hour), WithQueueSize(1))
	_ = store.Write(Entry{IP: "203.0.113.1", Method: "GET", Path: "/first", Status: 200})
	<-started // 首条进入后台写入并被阻塞
	_ = store.Write(Entry{IP: "203.0.113.2", Method: "GET", Path: "/second", Status: 200})
	_ = store.Write(Entry{IP: "203.0.113.3", Method: "GET", Path: "/third", Status: 200})
	_ = store.Write(Entry{IP: "203.0.113.4", Method: "GET", Path: "/fourth", Status: 200})
	if dropped := store.Dropped(); dropped < 2 {
		close(release)
		_ = store.Close()
		t.Fatalf("队列已满应丢弃后续条目，dropped=%d", dropped)
	}
	close(release)
	if err := store.Close(); err != nil {
		t.Fatalf("Close 失败: %v", err)
	}
}

func TestStoreWriteErrorLoggedAtMostOncePerInterval(t *testing.T) {
	clk := clock.NewFake(time.Date(2026, 12, 20, 10, 0, 0, 0, clock.AsiaShanghai))
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	backend := &fakeBackend{copyErr: errors.New("db down")}
	store := newStore(backend, clk, logger, WithBatchSize(1), WithFlushInterval(5*time.Millisecond))
	for i := 0; i < 4; i++ {
		_ = store.Write(Entry{IP: "203.0.113.9", Method: "GET", Path: "/x", Status: 500})
		waitFor(t, "丢弃计数递增", func() bool { return store.Dropped() >= int64(i+1) })
	}
	_ = store.Close()
	if got := strings.Count(buf.String(), "写入 IP 访问日志失败"); got != 1 {
		t.Fatalf("同一告警周期内应只记录 1 次失败告警，实际 %d 次: %s", got, buf.String())
	}
	if store.Dropped() < 4 {
		t.Fatalf("失败批次应计入丢弃数，dropped=%d", store.Dropped())
	}
}

func TestStorePoolUnavailableDropsQuietly(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	backend := &fakeBackend{copyErr: errPoolUnavailable}
	store := newStore(backend, clock.NewFake(), logger, WithBatchSize(1), WithFlushInterval(time.Hour))
	_ = store.Write(Entry{IP: "203.0.113.9", Method: "GET", Path: "/x", Status: 503})
	waitFor(t, "连接池未就绪丢弃", func() bool { return store.Dropped() == 1 })
	_ = store.Close()
	if strings.Contains(buf.String(), "写入 IP 访问日志失败") {
		t.Fatalf("引导期连接池未就绪不应刷告警: %s", buf.String())
	}
}

func TestCleanupExpiredBatchesWithThirtyDayCutoff(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, clock.AsiaShanghai)
	backend := &fakeBackend{cleanupCount: []int{cleanupBatchSize, cleanupBatchSize, 120}}
	store := newStore(backend, clock.NewFake(now), nil)
	defer func() { _ = store.Close() }()
	total, err := store.CleanupExpired(context.Background(), now)
	if err != nil || total != cleanupBatchSize*2+120 {
		t.Fatalf("CleanupExpired total=%d err=%v", total, err)
	}
	wantCutoff := now.Add(-30 * 24 * time.Hour)
	if len(backend.cleanupCalls) != 3 {
		t.Fatalf("应按批循环 3 次，实际 %d", len(backend.cleanupCalls))
	}
	for i, call := range backend.cleanupCalls {
		if !call.cutoff.Equal(wantCutoff) || call.limit != cleanupBatchSize {
			t.Fatalf("第 %d 批清理参数不符: %+v，期望 cutoff=%v limit=%d", i+1, call, wantCutoff, cleanupBatchSize)
		}
	}
}

func TestCleanupExpiredStopsOnErrorOrCanceledContext(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, clock.AsiaShanghai)
	// 每批返回整批：ctx 取消后应在第一批之后提前退出。
	full := &fakeBackend{cleanupCount: []int{cleanupBatchSize, cleanupBatchSize, cleanupBatchSize}}
	fullStore := newStore(full, clock.NewFake(now), nil)
	defer func() { _ = fullStore.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	total, err := fullStore.CleanupExpired(ctx, now)
	if !errors.Is(err, context.Canceled) || total != cleanupBatchSize {
		t.Fatalf("ctx 取消后应停止: total=%d err=%v", total, err)
	}

	// 写入错误：第二批失败时返回已处理数量与错误。
	firstErr := errors.New("boom")
	errBackend := &cleanupErrorBackend{first: cleanupBatchSize, err: firstErr}
	errStore := newStore(errBackend, clock.NewFake(now), nil)
	defer func() { _ = errStore.Close() }()
	total, err = errStore.CleanupExpired(context.Background(), now)
	if !errors.Is(err, firstErr) || total != cleanupBatchSize {
		t.Fatalf("清理错误应透传: total=%d err=%v", total, err)
	}
}

type cleanupErrorBackend struct {
	calls int
	first int
	err   error
}

func (b *cleanupErrorBackend) copyEntries(context.Context, []Entry) error { return nil }

func (b *cleanupErrorBackend) markDeletedBefore(context.Context, time.Time, int) (int, error) {
	b.calls++
	if b.calls == 1 {
		return b.first, nil
	}
	return 0, b.err
}

func TestPoolBackendWithoutPool(t *testing.T) {
	b := &poolBackend{pools: nilPoolProvider{}, ids: nilIDs{}}
	if err := b.copyEntries(context.Background(), []Entry{{}}); !errors.Is(err, errPoolUnavailable) {
		t.Fatalf("连接池未就绪应返回 errPoolUnavailable，实际 %v", err)
	}
	if n, err := b.markDeletedBefore(context.Background(), time.Now(), 10); err != nil || n != 0 {
		t.Fatalf("连接池未就绪清理应为空操作: n=%d err=%v", n, err)
	}
	if strings.Contains(strings.ToUpper(sqlMarkDeletedBefore), "DELETE FROM") || !strings.Contains(sqlMarkDeletedBefore, "is_deleted = TRUE") {
		t.Fatalf("清理 SQL 必须只做逻辑删除: %s", sqlMarkDeletedBefore)
	}
}

type nilPoolProvider struct{}

func (nilPoolProvider) Pool() *pgxpool.Pool { return nil }

type nilIDs struct{}

func (nilIDs) Next() (int64, error) { return 0, errors.New("unused") }
