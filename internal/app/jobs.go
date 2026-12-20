package app

import (
	"context"
	"log/slog"
	"time"

	agentapp "github.com/great-magician-01/timeline/internal/modules/agent/app"
	contentapp "github.com/great-magician-01/timeline/internal/modules/content/app"
	mediaapp "github.com/great-magician-01/timeline/internal/modules/media/app"
	platformaccesslog "github.com/great-magician-01/timeline/internal/platform/accesslog"
	"github.com/great-magician-01/timeline/internal/platform/clock"
	platformjobs "github.com/great-magician-01/timeline/internal/platform/jobs"
)

// registerJobs 把各模块作业处理器与周期任务接入运行器。
func registerJobs(runner *platformjobs.Runner, contentApp *contentapp.Service,
	mediaApp *mediaapp.Service, agentApp *agentapp.Service,
	accessLog *platformaccesslog.Store, clk clock.Clock, log *slog.Logger) {
	if runner == nil {
		return
	}
	// 作业处理器。
	runner.Register(platformjobs.TypePostPublish, contentApp.HandlePublishJob)
	runner.Register(platformjobs.TypeMediaDerivative, mediaApp.HandleDerivativeJob)
	runner.Register(platformjobs.TypeAITask, agentApp.HandleAITaskJob)
	runner.Register(platformjobs.TypeMemoryConsolidate, agentApp.HandleMemoryJob)

	// 周期任务：AI 调度、附件失效清理、调用记录保留期清理、IP 访问日志保留期清理。
	runner.RegisterPeriodic("ai_schedule", time.Minute, agentApp.RunScheduler)
	runner.RegisterPeriodic("attachment_cleanup", 6*time.Hour, mediaApp.RunCleanup)
	runner.RegisterPeriodic("ai_call_log_cleanup", 24*time.Hour, agentApp.RunCallLogCleanup)
	if accessLog != nil {
		if clk == nil {
			clk = clock.System()
		}
		runner.RegisterPeriodic("access_log_cleanup", time.Hour, func(ctx context.Context) {
			total, err := accessLog.CleanupExpired(ctx, clk.Now())
			if err != nil {
				if log != nil {
					log.Error("清理过期 IP 访问日志失败", "err", err)
				}
				return
			}
			if total > 0 && log != nil {
				log.Info("IP 访问日志清理完成", "count", total, "retention_days", platformaccesslog.RetentionDays)
			}
		})
	}
}
