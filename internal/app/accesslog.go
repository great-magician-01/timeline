package app

import (
	"log/slog"

	platformaccesslog "github.com/great-magician-01/timeline/internal/platform/accesslog"
	"github.com/great-magician-01/timeline/internal/platform/clock"
	"github.com/great-magician-01/timeline/internal/platform/db"
	platformlogging "github.com/great-magician-01/timeline/internal/platform/logging"
)

// AccessLogRetentionDays 是 IP 访问日志保留天数（与 platform/accesslog 保持一致）。
const AccessLogRetentionDays = platformaccesslog.RetentionDays

// NewAccessLogStore 在组合根构造进程唯一的 IP 访问日志写入/清理器。
// main 通过该工厂获取实例（避免 cmd/server 直接依赖 platform/accesslog 与 clock），
// 再注入 bootstrap/full 两个 server 与 App 的周期清理任务。
func NewAccessLogStore(readiness *db.Readiness, ids IDGenerator, log *slog.Logger) *platformaccesslog.Store {
	if log == nil {
		log = slog.Default()
	}
	return platformaccesslog.NewStore(readiness, ids, platformlogging.WithModule(log, "access"), clock.System())
}
