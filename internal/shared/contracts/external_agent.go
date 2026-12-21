package contracts

import (
	"context"
	"time"
)

// AI Agent 运行模式（ai_profiles.agent_mode）。
const (
	AgentModeServer   = "server"
	AgentModeExternal = "external"
)

// 外部 Agent 凭证 scope。
const (
	AgentScopePostWrite    = "post:write"
	AgentScopeCommentWrite = "comment:write"
)

// 外部动作类型（与 ai_tasks.action_type 取值一致）。
const (
	ExternalActionOriginalPost = "original_post"
	ExternalActionComment      = "comment"
	ExternalActionReply        = "reply"
)

// ValidAgentMode 判断模式取值是否合法。
func ValidAgentMode(mode string) bool {
	return mode == AgentModeServer || mode == AgentModeExternal
}

// ValidAgentScope 判断凭证 scope 是否合法。
func ValidAgentScope(scope string) bool {
	return scope == AgentScopePostWrite || scope == AgentScopeCommentWrite
}

// AgentIdentity 是一次已认证的外部 Agent 调用身份。
// 只来自服务端凭证校验，绝不来自工具参数或请求体。
type AgentIdentity struct {
	AIID         int64
	CredentialID int64
	Scopes       []string
}

// HasScope 判断凭证是否具备某 scope。
func (i AgentIdentity) HasScope(scope string) bool {
	for _, item := range i.Scopes {
		if item == scope {
			return true
		}
	}
	return false
}

// AgentCredential 是外部 Agent 凭证元数据（不含令牌明文与哈希）。
type AgentCredential struct {
	ID          int64
	AIID        int64
	Name        string
	TokenPrefix string
	Scopes      []string
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	LastUsedAt  *time.Time
	CreatedAt   time.Time
}

// AIAgentState 是加锁读取到的 AI 状态快照。
type AIAgentState struct {
	AIID    int64
	Mode    string
	Enabled bool
}

// AIAgentSummary 是外部 Agent 自检所需的只读配置摘要；不含任何模型密钥。
type AIAgentSummary struct {
	AIID               int64
	Username           string
	Nickname           string
	Mode               string
	Enabled            bool
	AllowOriginalPost  bool
	AllowActiveComment bool
	CandidateScopeType string
	MaxReplyDepth      int
	CooldownSeconds    int
	DailyLimits        map[string]int
}

// AIAgentDirectory 是 ai 模块发布给外部 Agent 接入的窄端口。
// 消费者：agent（LockAgentState / AgentMode）、transport/mcpserver（AgentSummary）。
// 实现方：modules/ai/app 的 Service（组合根注入）。
type AIAgentDirectory interface {
	// LockAgentState 在当前事务内对 ai_profiles 行加 FOR UPDATE 锁并返回模式与启用状态；
	// 资料行不存在时视为 server 模式、未启用（不报错）。
	LockAgentState(ctx context.Context, aiID int64) (AIAgentState, error)
	// AgentMode 轻量读取当前模式；资料行不存在视为 server。
	AgentMode(ctx context.Context, aiID int64) (string, error)
	// AgentSummary 读取外部 Agent 自检摘要（不含模型密钥）；非 AI 用户返回 NotFound。
	AgentSummary(ctx context.Context, aiID int64) (AIAgentSummary, error)
}

// AgentCredentialAuthenticator 按令牌哈希校验外部 Agent 凭证。
// 消费者：transport/mcpserver。实现方：modules/ai/app。
type AgentCredentialAuthenticator interface {
	// AuthenticateAgentToken 返回凭证绑定的身份；未知、已吊销、已过期或账号不可用返回错误。
	AuthenticateAgentToken(ctx context.Context, tokenHash string, at time.Time) (AgentIdentity, error)
}

// CandidateScopeChecker 判断单个帖子是否落在 AI 的候选范围内。
// 消费者：agent（外部评论 / 回复）。实现方：modules/content/app。
type CandidateScopeChecker interface {
	// PostInCandidateScope 使用与 ListCandidatePosts 相同的范围谓词（不含「排除本人」），
	// 判定帖子是否公开、已发布并满足关注 / 标签 / 作者范围；ScopeType 为 none 时返回 false。
	PostInCandidateScope(ctx context.Context, query CandidateQuery, postID int64) (bool, error)
}

// 外部动作业务错误码（MCP 工具结果中的 error.code）。
const (
	ExternalCodeGlobalAIDisabled    = "global_ai_disabled"
	ExternalCodeAIDisabled          = "ai_disabled"
	ExternalCodeAccountSuspended    = "account_suspended"
	ExternalCodeModeNotExternal     = "mode_not_external"
	ExternalCodeActionDisabled      = "action_disabled"
	ExternalCodeScopeNotConfigured  = "scope_not_configured"
	ExternalCodeTargetNotFound      = "target_not_found"
	ExternalCodeTargetNotPublic     = "target_not_public"
	ExternalCodeTargetNotInScope    = "target_not_in_scope"
	ExternalCodeAIToAIDisabled      = "ai_to_ai_disabled"
	ExternalCodeAuthorSuspended     = "author_suspended"
	ExternalCodeParentInvalid       = "parent_invalid"
	ExternalCodeReplyDepthExceeded  = "reply_depth_exceeded"
	ExternalCodeDailyLimitReached   = "daily_limit_reached"
	ExternalCodeCooldownActive      = "cooldown_active"
	ExternalCodeRateLimited         = "rate_limited"
	ExternalCodeIdempotencyConflict = "idempotency_conflict"
	ExternalCodeInsufficientScope   = "insufficient_scope"
	ExternalCodeValidationFailed    = "validation_failed"
	ExternalCodeInternalError       = "internal_error"
)

// ExternalActionInput 是一次外部 Agent 写回动作请求。
// AIID 与 CredentialID 只来自已认证凭证；RequestHash 由调用方对规范化请求计算。
type ExternalActionInput struct {
	AIID           int64
	CredentialID   int64
	Action         string // original_post / comment / reply
	Content        string
	PostID         int64
	CommentID      int64
	IdempotencyKey string
	RequestHash    string
	At             time.Time
}

// ExternalActionResult 是一次成功（或重放）的外部动作结果。
type ExternalActionResult struct {
	ActionID  int64
	Action    string
	PostID    *int64
	CommentID *int64
	Replayed  bool
	CreatedAt time.Time
}

// ExternalActionError 是带稳定错误码的外部动作业务失败。
// Retryable 只表示「用同一个 idempotency_key 再试一次可能得到不同结果」，
// 仅用于未落库终态行的情形（端点限频、事务回滚）；落库为 rejected 的结果为 false。
type ExternalActionError struct {
	Code       string
	Message    string
	Retryable  bool
	RetryAfter time.Duration
	ActionID   int64
	Replayed   bool
}

func (e *ExternalActionError) Error() string { return e.Message }

// ExternalActions 是外部 Agent 动作端口。
// 消费者：transport/mcpserver。实现方：modules/agent/app。
type ExternalActions interface {
	ExecuteExternalAction(ctx context.Context, in ExternalActionInput) (ExternalActionResult, error)
}
