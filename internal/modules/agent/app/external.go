package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/great-magician-01/timeline/internal/modules/agent/domain"
	"github.com/great-magician-01/timeline/internal/modules/agent/repo"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
	"github.com/great-magician-01/timeline/internal/shared/model"
)

// externalRejection 是外部动作门槛校验的拒绝结果（Code 取 contracts.ExternalCode*）。
type externalRejection struct {
	Code    string
	Message string
}

// externalTarget 是校验通过后的外部动作目标：所属帖子与（回复时）父评论。
type externalTarget struct {
	PostID          int64
	ParentCommentID *int64
}

// externalOutcome 是一次成功外部动作的结果引用。
type externalOutcome struct {
	Summary       string
	TargetType    string
	TargetID      *int64
	ResultRefType string
	ResultRefID   *int64
	PostID        *int64
	CommentID     *int64
}

// ExecuteExternalAction 执行一次外部 Agent 写回动作（原创帖 / 评论 / 回复）。
//
// 语义：
//   - 同一事务内：加锁读取 AI 状态（与模式切换、停用互斥）→ 幂等占位 → 门槛校验 →
//     写内容 → 累加计数 → 写回结果；
//   - 成功或业务拒绝都以终态提交（succeeded / rejected），基础设施错误整体回滚（不留占位行）；
//   - 同一幂等键重放返回首次结果（replayed=true）；同键不同请求返回 idempotency_conflict；
//   - 业务拒绝以 *contracts.ExternalActionError 返回；已落库为 rejected 的结果 Retryable 恒为 false，
//     只有未落库终态行的情形（占位行以外的内部错误、端点限频）才可原键重试。
//
// 用例不调用模型、不投递作业、不形成服务端记忆、不写模型调用记录。
func (s *Service) ExecuteExternalAction(
	ctx context.Context,
	in contracts.ExternalActionInput,
) (contracts.ExternalActionResult, error) {
	if s.deps.CandidateScope == nil || s.deps.AI == nil || s.deps.Tasks == nil || s.deps.Tx == nil {
		return contracts.ExternalActionResult{}, apperr.Internal("外部 Agent 动作依赖未装配")
	}
	if msg := validateExternalInput(in); msg != "" {
		return contracts.ExternalActionResult{}, &contracts.ExternalActionError{
			Code: contracts.ExternalCodeValidationFailed, Message: msg,
		}
	}
	at := in.At
	if at.IsZero() {
		at = s.now()
	}
	requestHash := externalRequestHash(in)
	idempotencyKey := externalIdempotencyKey(in.AIID, in.IdempotencyKey)
	targetType, targetID := externalTaskTarget(in)
	var (
		result contracts.ExternalActionResult
		bizErr *contracts.ExternalActionError
	)
	err := s.deps.Tx.WithTx(ctx, func(txCtx context.Context) error {
		state, err := s.deps.AI.LockAgentState(txCtx, in.AIID)
		if err != nil {
			return err
		}
		taskID, err := s.newID()
		if err != nil {
			return err
		}
		inserted, err := s.deps.Tasks.InsertExternalTask(txCtx, repo.ExternalTaskInsert{
			ID:             taskID,
			AIID:           in.AIID,
			TriggerRefType: domain.RefCredential,
			TriggerRefID:   &in.CredentialID,
			ActionType:     in.Action,
			TargetType:     targetType,
			TargetID:       targetID,
			IdempotencyKey: idempotencyKey,
			RequestHash:    requestHash,
			CredentialID:   in.CredentialID,
			StartedAt:      at,
			CreatedAt:      at,
		})
		if err != nil {
			return err
		}
		if !inserted {
			// 幂等键已被占用：加锁重读已存在行（并发首请求提交后即可读到），比对请求指纹。
			existing, err := s.deps.Tasks.GetTaskByIdempotencyKeyForUpdate(txCtx, idempotencyKey)
			if err != nil {
				return err
			}
			if existing.AIID != in.AIID || existing.ExternalRequestHash != requestHash {
				bizErr = &contracts.ExternalActionError{
					Code: contracts.ExternalCodeIdempotencyConflict, Message: "幂等键已被不同的请求使用", ActionID: existing.ID,
				}
				return nil
			}
			replayExternalTask(existing, &result, &bizErr)
			return nil
		}
		// reject 把本次占位行落为 rejected 并记录业务错误；提交后对外返回该错误。
		reject := func(code, message string) error {
			bizErr = &contracts.ExternalActionError{Code: code, Message: message, ActionID: taskID}
			if err := s.deps.Tasks.UpdateTaskResult(txCtx, repo.TaskResultUpdate{
				TaskID: taskID, Status: domain.TaskStatusRejected, ActionType: in.Action,
				TargetType: targetType, TargetID: targetID,
				Error: code + ": " + message, FinishedAt: at,
			}); err != nil {
				return apperr.Wrap(err, apperr.KindInternal, "写回外部动作结果失败")
			}
			return nil
		}
		values, err := s.deps.Settings.Settings(txCtx)
		if err != nil {
			return err
		}
		if !values.AIGlobalEnabled {
			return reject(contracts.ExternalCodeGlobalAIDisabled, "全局 AI 开关已关闭")
		}
		if state.Mode != contracts.AgentModeExternal {
			return reject(contracts.ExternalCodeModeNotExternal, "该 AI 当前为服务端 Agent 模式")
		}
		if !state.Enabled {
			return reject(contracts.ExternalCodeAIDisabled, "该 AI 已停用")
		}
		actor, err := s.deps.Users.GetUser(txCtx, in.AIID)
		if err != nil {
			if isNotFound(err) {
				return reject(contracts.ExternalCodeAIDisabled, "AI 账号不存在")
			}
			return err
		}
		if !actor.IsAI {
			return reject(contracts.ExternalCodeAIDisabled, "AI 账号不存在")
		}
		if !actor.IsActive() {
			return reject(contracts.ExternalCodeAccountSuspended, "账号已停用，不能执行此操作")
		}
		rt, err := s.deps.AI.RuntimeByAI(txCtx, in.AIID)
		if err != nil {
			return err
		}
		if !domain.ExternalActionAllowed(rt.Behavior, in.Action) {
			return reject(contracts.ExternalCodeActionDisabled, externalActionDisabledMessage(in.Action))
		}
		limit, err := s.checkActionLimits(txCtx, in.AIID, rt.Behavior, domain.TriggerExternalMCP, in.Action, at)
		if err != nil {
			return err
		}
		if limit.Code != "" {
			return reject(limit.Code, limit.Message)
		}
		target, rejection, err := s.resolveExternalTarget(txCtx, rt, in)
		if err != nil {
			return err
		}
		if rejection != nil {
			return reject(rejection.Code, rejection.Message)
		}
		outcome, writeRejection, err := s.writeExternalAction(txCtx, in, at, target)
		if err != nil {
			return err
		}
		if writeRejection != nil {
			return reject(writeRejection.Code, writeRejection.Message)
		}
		if err := s.bumpCounter(txCtx, in.AIID, in.Action, at); err != nil {
			return err
		}
		if err := s.deps.Tasks.UpdateTaskResult(txCtx, repo.TaskResultUpdate{
			TaskID: taskID, Status: domain.TaskStatusSucceeded, ActionType: in.Action,
			DecisionSummary: outcome.Summary, TargetType: outcome.TargetType, TargetID: outcome.TargetID,
			ResultRefType: outcome.ResultRefType, ResultRefID: outcome.ResultRefID, FinishedAt: at,
		}); err != nil {
			return err
		}
		result = contracts.ExternalActionResult{
			ActionID: taskID, Action: in.Action, PostID: outcome.PostID, CommentID: outcome.CommentID, CreatedAt: at,
		}
		return nil
	})
	if err != nil {
		return contracts.ExternalActionResult{}, err
	}
	if bizErr != nil {
		return contracts.ExternalActionResult{}, bizErr
	}
	return result, nil
}

// resolveExternalTarget 校验外部评论 / 回复的目标：父评论、公开已发布、候选范围、
// AI 间互动与作者状态、回复深度。原创帖没有目标，直接通过。
// 返回的 rejection 表示业务拒绝（落库 rejected）；error 只表示基础设施读取失败。
func (s *Service) resolveExternalTarget(
	ctx context.Context,
	rt contracts.Runtime,
	in contracts.ExternalActionInput,
) (*externalTarget, *externalRejection, error) {
	switch in.Action {
	case domain.ActionOriginalPost:
		return &externalTarget{}, nil, nil
	case domain.ActionComment, domain.ActionReply:
	default:
		return nil, &externalRejection{Code: contracts.ExternalCodeValidationFailed, Message: "不支持的动作"}, nil
	}
	target := &externalTarget{}
	var parent *model.Comment
	if in.Action == domain.ActionComment {
		target.PostID = in.PostID
	} else {
		comment, err := s.deps.Social.GetComment(ctx, in.CommentID)
		if err != nil {
			if isNotFound(err) {
				return nil, &externalRejection{Code: contracts.ExternalCodeParentInvalid, Message: "父评论不存在"}, nil
			}
			return nil, nil, err
		}
		if comment.Deleted() {
			return nil, &externalRejection{Code: contracts.ExternalCodeParentInvalid, Message: "父评论已删除，不能回复"}, nil
		}
		parentID := comment.ID
		target.PostID = comment.PostID
		target.ParentCommentID = &parentID
		parent = &comment
	}
	if rt.Behavior.CandidateScopeType == "" || rt.Behavior.CandidateScopeType == domain.ScopeNone {
		return nil, &externalRejection{Code: contracts.ExternalCodeScopeNotConfigured, Message: "该 AI 未配置候选范围，不能评论或回复"}, nil
	}
	post, err := s.deps.Content.GetVisiblePost(ctx, model.GuestViewer(), target.PostID)
	if err != nil {
		if isNotFound(err) {
			return nil, &externalRejection{Code: contracts.ExternalCodeTargetNotFound, Message: "目标帖子不存在或不可见"}, nil
		}
		return nil, nil, err
	}
	if post.Status != model.PostStatusPublished {
		return nil, &externalRejection{Code: contracts.ExternalCodeTargetNotPublic, Message: "只能评论或回复已发布内容"}, nil
	}
	if post.Visibility != model.VisibilityPublic {
		return nil, &externalRejection{Code: contracts.ExternalCodeTargetNotPublic, Message: "只能评论或回复公开内容"}, nil
	}
	// 本人帖子属于自身数据：不受候选范围与 AI 间互动开关限制（与列表候选查询的唯一差异）。
	if post.AuthorID != in.AIID {
		if rej, err := s.validateExternalAuthor(ctx, rt, in.AIID, post.AuthorID); err != nil || rej != nil {
			return nil, rej, err
		}
		query := contracts.CandidateQuery{
			ExcludeAuthorID: in.AIID,
			AllowAIToAI:     rt.Behavior.AllowAIToAI,
			ScopeType:       rt.Behavior.CandidateScopeType,
			ScopeTags:       parseStringList(rt.Behavior.CandidateScopeParams, "tags"),
			ScopeUsernames:  parseStringList(rt.Behavior.CandidateScopeParams, "usernames"),
		}
		allowed, err := s.deps.CandidateScope.PostInCandidateScope(ctx, query, post.ID)
		if err != nil {
			return nil, nil, err
		}
		if !allowed {
			return nil, &externalRejection{Code: contracts.ExternalCodeTargetNotInScope, Message: "目标不在该 AI 的候选范围内"}, nil
		}
	}
	if parent != nil {
		if parent.AuthorID != in.AIID {
			if rej, err := s.validateExternalAuthor(ctx, rt, in.AIID, parent.AuthorID); err != nil || rej != nil {
				return nil, rej, err
			}
		}
		depth, err := s.deps.Social.CommentDepth(ctx, parent.ID)
		if err != nil {
			return nil, nil, err
		}
		if !domain.ReplyDepthAllowed(depth, rt.Behavior.MaxReplyDepth) {
			return nil, &externalRejection{Code: contracts.ExternalCodeReplyDepthExceeded, Message: "回复深度超限"}, nil
		}
	}
	return target, nil, nil
}

// validateExternalAuthor 复用服务端的目标作者校验（账号状态、AI 间互动），并映射为外部错误码。
func (s *Service) validateExternalAuthor(
	ctx context.Context, rt contracts.Runtime, aiID, authorID int64,
) (*externalRejection, error) {
	skip, err := s.checkTargetAuthor(ctx, aiID, authorID, rt.Behavior)
	if err != nil {
		return nil, err
	}
	switch skip {
	case "":
		return nil, nil
	case "AI 间互动未开启":
		return &externalRejection{Code: contracts.ExternalCodeAIToAIDisabled, Message: skip}, nil
	case "目标作者账号已停用":
		return &externalRejection{Code: contracts.ExternalCodeAuthorSuspended, Message: skip}, nil
	default:
		return &externalRejection{Code: contracts.ExternalCodeTargetNotFound, Message: skip}, nil
	}
}

// writeExternalAction 经 content / social 的 ForActor 端口写入内容（内层 WithTx 复用外层事务）。
// 业务校验类错误返回拒绝（落库 rejected）；基础设施错误返回 error（整体回滚）。
func (s *Service) writeExternalAction(
	ctx context.Context,
	in contracts.ExternalActionInput,
	at time.Time,
	target *externalTarget,
) (*externalOutcome, *externalRejection, error) {
	switch in.Action {
	case domain.ActionOriginalPost:
		post, err := s.deps.Content.CreatePostForActor(ctx, contracts.ActorPostInput{
			AuthorID: in.AIID, ContentFormat: "markdown", ContentSource: in.Content,
			Visibility: model.VisibilityPublic, AuthorIsAI: true, AsDraft: false, At: at,
		})
		if err != nil {
			rejection, infra := externalWriteFailure(err)
			return nil, rejection, infra
		}
		postID := post.ID
		return &externalOutcome{
			Summary: "外部 Agent 发布原创帖", ResultRefType: domain.RefPost, ResultRefID: &postID, PostID: &postID,
		}, nil, nil
	case domain.ActionComment, domain.ActionReply:
		input := contracts.ActorCommentInput{
			ActorID: in.AIID, IsAI: true, PostID: target.PostID,
			ContentFormat: "markdown", ContentSource: in.Content, At: at,
		}
		if target.ParentCommentID != nil {
			parentID := *target.ParentCommentID
			input.ParentID = &parentID
		}
		comment, err := s.deps.Social.CreateCommentForActor(ctx, input)
		if err != nil {
			rejection, infra := externalWriteFailure(err)
			return nil, rejection, infra
		}
		commentID := comment.ID
		outcome := &externalOutcome{
			ResultRefType: domain.RefComment, ResultRefID: &commentID, CommentID: &commentID,
		}
		if target.ParentCommentID != nil {
			parentID := *target.ParentCommentID
			outcome.Summary = "外部 Agent 回复评论 " + apiID(parentID)
			outcome.TargetType = domain.RefComment
			outcome.TargetID = &parentID
			return outcome, nil, nil
		}
		postID := target.PostID
		outcome.Summary = "外部 Agent 评论帖子 " + apiID(postID)
		outcome.TargetType = domain.RefPost
		outcome.TargetID = &postID
		outcome.PostID = &postID
		return outcome, nil, nil
	default:
		return nil, &externalRejection{Code: contracts.ExternalCodeValidationFailed, Message: "不支持的动作"}, nil
	}
}

// externalWriteFailure 把写入端口错误归类：业务校验类返回拒绝，其余按基础设施错误回滚。
func externalWriteFailure(err error) (*externalRejection, error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		switch appErr.Kind {
		case apperr.KindValidation, apperr.KindInvalid, apperr.KindConflict:
			return &externalRejection{Code: contracts.ExternalCodeValidationFailed, Message: appErr.Message}, nil
		case apperr.KindForbidden, apperr.KindSuspended, apperr.KindUnauthenticated:
			if strings.Contains(appErr.Message, "停用") {
				return &externalRejection{Code: contracts.ExternalCodeAuthorSuspended, Message: appErr.Message}, nil
			}
			return &externalRejection{Code: contracts.ExternalCodeValidationFailed, Message: appErr.Message}, nil
		case apperr.KindNotFound:
			return &externalRejection{Code: contracts.ExternalCodeTargetNotFound, Message: appErr.Message}, nil
		case apperr.KindRateLimited:
			return &externalRejection{Code: contracts.ExternalCodeRateLimited, Message: appErr.Message}, nil
		}
	}
	return nil, err
}

// replayExternalTask 把已存在的终态任务转换为重放结果：成功返回原结果引用，拒绝返回原错误码。
func replayExternalTask(
	task repo.Task,
	result *contracts.ExternalActionResult,
	bizErr **contracts.ExternalActionError,
) {
	switch task.Status {
	case domain.TaskStatusSucceeded:
		createdAt := task.CreatedAt
		if task.FinishedAt != nil {
			createdAt = *task.FinishedAt
		}
		item := contracts.ExternalActionResult{
			ActionID: task.ID, Action: task.ActionType, Replayed: true, CreatedAt: createdAt,
		}
		if task.ResultRefType == domain.RefPost {
			item.PostID = task.ResultRefID
		}
		if task.ResultRefType == domain.RefComment {
			item.CommentID = task.ResultRefID
		}
		if task.TargetType == domain.RefPost {
			item.PostID = task.TargetID
		}
		*result = item
	case domain.TaskStatusRejected:
		code, message := splitExternalError(task.Error)
		*bizErr = &contracts.ExternalActionError{
			Code: code, Message: message, ActionID: task.ID, Replayed: true,
		}
	default:
		// 占位行与终态写回在同一事务内，正常情况下不可达；保守返回可用原键重试的内部错误。
		*bizErr = &contracts.ExternalActionError{
			Code: contracts.ExternalCodeInternalError, Message: "同键动作仍在处理，请稍后使用原键重试",
			Retryable: true, ActionID: task.ID,
		}
	}
}

// splitExternalError 拆分落库的错误文本（"code: message"）。
func splitExternalError(raw string) (code, message string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return contracts.ExternalCodeInternalError, "外部动作被拒绝"
	}
	if code, message, ok := strings.Cut(raw, ": "); ok {
		return code, message
	}
	return contracts.ExternalCodeInternalError, raw
}

// validateExternalInput 校验与业务门槛无关的入参形状（不占用幂等键、不落库）。
func validateExternalInput(in contracts.ExternalActionInput) string {
	if in.AIID <= 0 || in.CredentialID <= 0 {
		return "缺少调用身份"
	}
	if !validExternalIdempotencyKey(in.IdempotencyKey) {
		return "idempotency_key 必须为 1-128 个字符，仅允许字母、数字与 . _ : -"
	}
	if strings.TrimSpace(in.Content) == "" {
		return "content 不能为空"
	}
	switch in.Action {
	case domain.ActionOriginalPost:
	case domain.ActionComment:
		if in.PostID <= 0 {
			return "post_id 无效"
		}
	case domain.ActionReply:
		if in.CommentID <= 0 {
			return "comment_id 无效"
		}
	default:
		return "不支持的动作"
	}
	return ""
}

// validExternalIdempotencyKey 校验客户端幂等键：1-128 个字符，仅允许字母、数字与 . _ : -。
func validExternalIdempotencyKey(key string) bool {
	if len(key) < 1 || len(key) > 128 {
		return false
	}
	for _, ch := range key {
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9':
		case ch == '.' || ch == '_' || ch == ':' || ch == '-':
		default:
			return false
		}
	}
	return true
}

// externalIdempotencyKey 生成按 AI 维度唯一的服务端幂等键（换凭证不产生重复发布）。
func externalIdempotencyKey(aiID int64, key string) string {
	return "external:" + apiID(aiID) + ":" + key
}

// externalTaskTarget 返回落库到目标字段的值：原创帖无目标；评论指向帖子；回复指向父评论。
func externalTaskTarget(in contracts.ExternalActionInput) (string, *int64) {
	switch in.Action {
	case domain.ActionComment:
		postID := in.PostID
		return domain.RefPost, &postID
	case domain.ActionReply:
		commentID := in.CommentID
		return domain.RefComment, &commentID
	default:
		return "", nil
	}
}

// externalRequestHash 计算请求指纹：动作、目标 ID 与正文原样参与摘要，用于幂等冲突判定。
func externalRequestHash(in contracts.ExternalActionInput) string {
	canonical := in.Action + "\n" + strconv.FormatInt(in.PostID, 10) + "\n" +
		strconv.FormatInt(in.CommentID, 10) + "\n" + in.Content
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

// externalActionDisabledMessage 返回动作开关未开启的提示文案；外部评论与回复统一看主动评论开关。
func externalActionDisabledMessage(action string) string {
	switch action {
	case domain.ActionOriginalPost:
		return "该 AI 未开启原创发帖"
	case domain.ActionComment, domain.ActionReply:
		return "该 AI 未开启主动评论"
	default:
		return "该动作未被允许"
	}
}
