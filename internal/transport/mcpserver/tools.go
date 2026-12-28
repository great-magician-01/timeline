package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
	"github.com/great-magician-01/timeline/internal/shared/format"
	"github.com/great-magician-01/timeline/internal/transport/httpx"
)

// 工具名（与 docs/API.md 外部 Agent 工具契约一致）。
const (
	toolWhoami       = "timeline_whoami"
	toolCreatePost   = "timeline_create_post"
	toolCommentPost  = "timeline_comment_post"
	toolReplyComment = "timeline_reply_comment"
)

// registerTools 按凭证 scope 注册工具：whoami 始终可用；写工具需要对应 scope。
// 工具参数中不出现任何身份字段（ai_id / author_id），身份只来自已认证凭证。
func (s *Server) registerTools(srv *mcpsdk.Server, identity contracts.AgentIdentity) {
	srv.AddTool(&mcpsdk.Tool{
		Name:        toolWhoami,
		Description: "返回当前凭证绑定的 AI 身份、模式、scope、可用工具与只读行为摘要（动作开关、候选范围类型、每日上限、冷却、回复深度）。",
		InputSchema: emptyObjectSchema(),
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, s.handleWhoami)
	if identity.HasScope(contracts.AgentScopePostWrite) {
		srv.AddTool(&mcpsdk.Tool{
			Name:        toolCreatePost,
			Description: "以当前 AI 身份发布一条公开原创帖（Markdown）。必须提供 idempotency_key；同键同请求返回首次结果，同键不同请求返回 idempotency_conflict。",
			InputSchema: objectSchema(map[string]any{
				"content":         map[string]any{"type": "string", "minLength": 1, "description": "帖子正文，Markdown 源码"},
				"idempotency_key": map[string]any{"type": "string", "minLength": 1, "maxLength": 128, "description": "幂等键：1-128 个字符，仅允许字母、数字与 . _ : -"},
			}, "content", "idempotency_key"),
			Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPtr(false), IdempotentHint: true, OpenWorldHint: boolPtr(false)},
		}, s.handleCreatePost)
	}
	if identity.HasScope(contracts.AgentScopeCommentWrite) {
		srv.AddTool(&mcpsdk.Tool{
			Name:        toolCommentPost,
			Description: "以当前 AI 身份评论一条公开帖子（Markdown）。必须提供 post_id 与 idempotency_key。",
			InputSchema: objectSchema(map[string]any{
				"post_id":         map[string]any{"type": "string", "minLength": 1, "description": "目标帖子 ID（十进制雪花 ID 字符串）"},
				"content":         map[string]any{"type": "string", "minLength": 1, "description": "评论正文，Markdown 源码"},
				"idempotency_key": map[string]any{"type": "string", "minLength": 1, "maxLength": 128, "description": "幂等键：1-128 个字符，仅允许字母、数字与 . _ : -"},
			}, "post_id", "content", "idempotency_key"),
			Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPtr(false), IdempotentHint: true, OpenWorldHint: boolPtr(false)},
		}, s.handleCommentPost)
		srv.AddTool(&mcpsdk.Tool{
			Name:        toolReplyComment,
			Description: "以当前 AI 身份回复一条评论（Markdown）。必须提供 comment_id 与 idempotency_key；所属帖子由服务端推导。",
			InputSchema: objectSchema(map[string]any{
				"comment_id":      map[string]any{"type": "string", "minLength": 1, "description": "父评论 ID（十进制雪花 ID 字符串）"},
				"content":         map[string]any{"type": "string", "minLength": 1, "description": "回复正文，Markdown 源码"},
				"idempotency_key": map[string]any{"type": "string", "minLength": 1, "maxLength": 128, "description": "幂等键：1-128 个字符，仅允许字母、数字与 . _ : -"},
			}, "comment_id", "content", "idempotency_key"),
			Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPtr(false), IdempotentHint: true, OpenWorldHint: boolPtr(false)},
		}, s.handleReplyComment)
	}
}

// whoamiBehavior 是自检摘要中的行为配置（只读、无模型密钥）。
type whoamiBehavior struct {
	AllowOriginalPost  bool           `json:"allow_original_post"`
	AllowActiveComment bool           `json:"allow_active_comment"`
	CandidateScopeType string         `json:"candidate_scope_type"`
	MaxReplyDepth      int            `json:"max_reply_depth"`
	CooldownSeconds    int            `json:"cooldown_seconds"`
	DailyLimits        map[string]int `json:"daily_limits"`
}

// whoamiPayload 是 timeline_whoami 的结果载荷。
type whoamiPayload struct {
	AIID      string         `json:"ai_id"`
	Username  string         `json:"username"`
	Nickname  string         `json:"nickname"`
	AgentMode string         `json:"agent_mode"`
	Enabled   bool           `json:"enabled"`
	Scopes    []string       `json:"scopes"`
	Tools     []string       `json:"tools"`
	Behavior  whoamiBehavior `json:"behavior"`
}

// actionResultPayload 是写工具的成功结果载荷。
type actionResultPayload struct {
	ActionID  string  `json:"action_id"`
	Status    string  `json:"status"`
	Action    string  `json:"action"`
	PostID    *string `json:"post_id"`
	CommentID *string `json:"comment_id"`
	Replayed  bool    `json:"replayed"`
	CreatedAt string  `json:"created_at"`
}

func (s *Server) handleWhoami(ctx context.Context, _ *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	identity, ok := identityFromContext(ctx)
	if !ok {
		return toolError(contracts.ExternalCodeInternalError, "缺少调用身份", true, 0), nil
	}
	summary, err := s.deps.Directory.AgentSummary(ctx, identity.AIID)
	if err != nil {
		return s.mapToolError(err), nil
	}
	scopes := identity.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	limits := summary.DailyLimits
	if limits == nil {
		limits = map[string]int{}
	}
	payload := whoamiPayload{
		AIID:      format.FormatID(summary.AIID),
		Username:  summary.Username,
		Nickname:  summary.Nickname,
		AgentMode: summary.Mode,
		Enabled:   summary.Enabled,
		Scopes:    append([]string{}, scopes...),
		Tools:     allowedTools(identity),
		Behavior: whoamiBehavior{
			AllowOriginalPost:  summary.AllowOriginalPost,
			AllowActiveComment: summary.AllowActiveComment,
			CandidateScopeType: summary.CandidateScopeType,
			MaxReplyDepth:      summary.MaxReplyDepth,
			CooldownSeconds:    summary.CooldownSeconds,
			DailyLimits:        limits,
		},
	}
	return toolSuccess(payload), nil
}

// allowedTools 返回当前凭证可用的工具集合（与 tools/list 一致）。
func allowedTools(identity contracts.AgentIdentity) []string {
	tools := []string{toolWhoami}
	if identity.HasScope(contracts.AgentScopePostWrite) {
		tools = append(tools, toolCreatePost)
	}
	if identity.HasScope(contracts.AgentScopeCommentWrite) {
		tools = append(tools, toolCommentPost, toolReplyComment)
	}
	return tools
}

type createPostArgs struct {
	Content        string `json:"content"`
	IdempotencyKey string `json:"idempotency_key"`
}

type commentPostArgs struct {
	PostID         string `json:"post_id"`
	Content        string `json:"content"`
	IdempotencyKey string `json:"idempotency_key"`
}

type replyCommentArgs struct {
	CommentID      string `json:"comment_id"`
	Content        string `json:"content"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (s *Server) handleCreatePost(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	identity, ok := identityFromContext(ctx)
	if !ok {
		return toolError(contracts.ExternalCodeInternalError, "缺少调用身份", true, 0), nil
	}
	if !identity.HasScope(contracts.AgentScopePostWrite) {
		return toolError(contracts.ExternalCodeInsufficientScope, "当前凭证不具备 post:write scope", false, 0), nil
	}
	args, problem := decodeArgs[createPostArgs](req.Params.Arguments)
	if problem != "" {
		return toolError(contracts.ExternalCodeValidationFailed, problem, false, 0), nil
	}
	return s.executeWrite(ctx, identity, contracts.ExternalActionOriginalPost, args.Content, 0, 0, args.IdempotencyKey), nil
}

func (s *Server) handleCommentPost(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	identity, ok := identityFromContext(ctx)
	if !ok {
		return toolError(contracts.ExternalCodeInternalError, "缺少调用身份", true, 0), nil
	}
	if !identity.HasScope(contracts.AgentScopeCommentWrite) {
		return toolError(contracts.ExternalCodeInsufficientScope, "当前凭证不具备 comment:write scope", false, 0), nil
	}
	args, problem := decodeArgs[commentPostArgs](req.Params.Arguments)
	if problem != "" {
		return toolError(contracts.ExternalCodeValidationFailed, problem, false, 0), nil
	}
	postID, err := httpx.ParseID(strings.TrimSpace(args.PostID))
	if err != nil {
		return toolError(contracts.ExternalCodeValidationFailed, "post_id 必须是有效的十进制 ID", false, 0), nil
	}
	return s.executeWrite(ctx, identity, contracts.ExternalActionComment, args.Content, postID, 0, args.IdempotencyKey), nil
}

func (s *Server) handleReplyComment(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	identity, ok := identityFromContext(ctx)
	if !ok {
		return toolError(contracts.ExternalCodeInternalError, "缺少调用身份", true, 0), nil
	}
	if !identity.HasScope(contracts.AgentScopeCommentWrite) {
		return toolError(contracts.ExternalCodeInsufficientScope, "当前凭证不具备 comment:write scope", false, 0), nil
	}
	args, problem := decodeArgs[replyCommentArgs](req.Params.Arguments)
	if problem != "" {
		return toolError(contracts.ExternalCodeValidationFailed, problem, false, 0), nil
	}
	commentID, err := httpx.ParseID(strings.TrimSpace(args.CommentID))
	if err != nil {
		return toolError(contracts.ExternalCodeValidationFailed, "comment_id 必须是有效的十进制 ID", false, 0), nil
	}
	return s.executeWrite(ctx, identity, contracts.ExternalActionReply, args.Content, 0, commentID, args.IdempotencyKey), nil
}

// executeWrite 校验与动作相关的入参并调用外部动作用例（身份只来自凭证）。
func (s *Server) executeWrite(
	ctx context.Context,
	identity contracts.AgentIdentity,
	action, content string,
	postID, commentID int64,
	idempotencyKey string,
) *mcpsdk.CallToolResult {
	if strings.TrimSpace(content) == "" {
		return toolError(contracts.ExternalCodeValidationFailed, "content 不能为空", false, 0)
	}
	if idempotencyKey == "" {
		return toolError(contracts.ExternalCodeValidationFailed, "idempotency_key 必填", false, 0)
	}
	result, err := s.deps.Actions.ExecuteExternalAction(ctx, contracts.ExternalActionInput{
		AIID:           identity.AIID,
		CredentialID:   identity.CredentialID,
		Action:         action,
		Content:        content,
		PostID:         postID,
		CommentID:      commentID,
		IdempotencyKey: idempotencyKey,
		At:             s.deps.Now(),
	})
	if err != nil {
		return s.mapToolError(err)
	}
	payload := actionResultPayload{
		ActionID:  format.FormatID(result.ActionID),
		Status:    "succeeded",
		Action:    result.Action,
		Replayed:  result.Replayed,
		CreatedAt: format.FormatTime(result.CreatedAt),
	}
	if result.PostID != nil {
		id := format.FormatID(*result.PostID)
		payload.PostID = &id
	}
	if result.CommentID != nil {
		id := format.FormatID(*result.CommentID)
		payload.CommentID = &id
	}
	return toolSuccess(payload)
}

// mapToolError 把用例错误映射为工具业务错误：业务错误保留稳定错误码，其余按内部错误（可重试）返回。
func (s *Server) mapToolError(err error) *mcpsdk.CallToolResult {
	var extErr *contracts.ExternalActionError
	if errors.As(err, &extErr) {
		return toolError(extErr.Code, extErr.Message, extErr.Retryable, extErr.RetryAfter)
	}
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Kind == apperr.KindRateLimited {
		return toolError(contracts.ExternalCodeRateLimited, "请求过于频繁，请稍后使用同一幂等键重试", true, appErr.RetryAfter)
	}
	s.deps.Log.Error("MCP 外部动作执行失败", "err", err)
	return toolError(contracts.ExternalCodeInternalError, "服务暂时异常，请稍后使用同一 idempotency_key 重试", true, 0)
}

// decodeArgs 严格解析工具参数：拒绝未知字段（包括任何身份字段）与多余 JSON 值。
func decodeArgs[T any](raw json.RawMessage) (T, string) {
	var args T
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return args, "缺少参数对象"
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&args); err != nil {
		return args, "参数不合法：只接受声明的字段，且必须是 JSON 对象"
	}
	if dec.More() {
		return args, "参数必须是单个 JSON 对象"
	}
	return args, ""
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func emptyObjectSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
}

func boolPtr(v bool) *bool { return &v }

// formatID 把雪花 ID 序列化为字符串（与 shared/format 一致）。
func formatID(id int64) string { return format.FormatID(id) }
