package app

import (
	"context"
	"strings"

	"github.com/great-magician-01/timeline/internal/modules/ai/domain"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

// SetAgentMode 切换 AI 的 Agent 运行模式（server / external）。
//
// 同一事务内先对 ai_profiles 行加 FOR UPDATE 锁，使外部动作、停用与模式切换串行化：
//   - server → external：取消待执行服务端任务并暂停该 AI 的待执行作业（调度、记忆沉淀）；
//     ai_task 作业的 ref_id 是任务 ID，无法按 AI 暂停，任务被取消后作业执行时领取不到任务即空跑；
//   - external → server：吊销该 AI 全部未吊销凭证，之后切回 external 需重新签发；
//   - 目标模式与当前一致时直接返回，不写审计、不产生副作用。
func (s *Service) SetAgentMode(ctx context.Context, adminID, aiID int64, mode string) (string, error) {
	mode = strings.TrimSpace(mode)
	if !domain.ValidAgentMode(mode) {
		return "", apperr.Validation("Agent 模式只能是 server 或 external").
			WithDetails(map[string]string{"mode": "Agent 模式只能是 server 或 external"})
	}
	at := s.now()
	var result string
	err := s.withTx(ctx, func(txCtx context.Context) error {
		if err := s.ensureAIUser(txCtx, aiID); err != nil {
			return err
		}
		current, err := s.repo.EnsureAndLockAgentProfile(txCtx, aiID, at)
		if err != nil {
			return internalError(err, "锁定 AI 配置失败")
		}
		current = domain.NormalizeAgentMode(current)
		result = mode
		if current == mode {
			return nil
		}
		if err := s.repo.SetAgentMode(txCtx, aiID, mode, at); err != nil {
			return internalError(err, "更新 Agent 模式失败")
		}
		revoked := 0
		if mode == domain.AgentModeExternal {
			if s.deps.Agent != nil {
				if _, err := s.deps.Agent.CancelPendingTasksForActor(txCtx, contracts.CancelTasksInput{
					ActorID: adminID, AIID: aiID, At: at,
				}); err != nil {
					return internalError(err, "取消 AI 待执行任务失败")
				}
			}
			if s.deps.Jobs != nil {
				if _, err := s.deps.Jobs.PausePending(txCtx, contracts.PausePendingJobsInput{
					RefType: "ai", RefIDs: []int64{aiID}, At: at,
				}); err != nil {
					return internalError(err, "暂停 AI 待执行作业失败")
				}
			}
		} else {
			count, err := s.repo.RevokeAllCredentialsForAI(txCtx, aiID, at)
			if err != nil {
				return internalError(err, "吊销外部 Agent 凭证失败")
			}
			revoked = count
		}
		return s.writeAudit(txCtx, adminID, contracts.AuditActionAgentModeChange, targetAI, &aiID,
			map[string]any{"from": current, "to": mode, "revoked_credentials": revoked}, at)
	})
	if err != nil {
		return "", err
	}
	return result, nil
}
