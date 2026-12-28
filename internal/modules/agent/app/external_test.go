package app

import (
	"context"
	"errors"
	"testing"

	"github.com/great-magician-01/timeline/internal/modules/agent/domain"
	"github.com/great-magician-01/timeline/internal/modules/agent/repo"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
	"github.com/great-magician-01/timeline/internal/shared/model"
)

// fakeScopeChecker 是 contracts.CandidateScopeChecker 的测试实现。
type fakeScopeChecker struct {
	allowed map[int64]bool
	calls   []contracts.CandidateQuery
	err     error
}

func (f *fakeScopeChecker) PostInCandidateScope(
	_ context.Context, query contracts.CandidateQuery, postID int64,
) (bool, error) {
	f.calls = append(f.calls, query)
	if f.err != nil {
		return false, f.err
	}
	return f.allowed[postID], nil
}

const (
	externalAITestID         int64 = 1
	externalCredentialTestID int64 = 900
)

// newExternalFixture 构造外部 Agent 模式夹具：AI 1 为 external、启用且已开启发帖与主动评论。
func newExternalFixture() (*flowFixture, *fakeScopeChecker) {
	f := newFlowFixture()
	scope := &fakeScopeChecker{allowed: map[int64]bool{}}
	f.svc.deps.CandidateScope = scope
	f.ai.runtime = contracts.Runtime{
		AIID:      externalAITestID,
		AgentMode: contracts.AgentModeExternal,
		Profile:   contracts.Profile{UserID: externalAITestID, IsEnabled: true},
		Behavior: contracts.BehaviorSettings{
			AllowOriginalPost:  true,
			AllowActiveComment: true,
			CandidateScopeType: domain.ScopeGlobalPublic,
			MaxReplyDepth:      2,
		},
	}
	f.users.users[externalAITestID] = model.User{
		ID: externalAITestID, Username: "ai_external", Nickname: "外部 AI",
		Status: model.StatusActive, IsAI: true,
	}
	return f, scope
}

// setupExternalTargets 准备目标数据：公开帖 100（人类 7）、仅关注者帖 102、其他 AI 帖 103、停用作者帖 104。
func setupExternalTargets(f *flowFixture, scope *fakeScopeChecker) {
	f.content.posts[100] = publicPost(100, 7)
	f.content.posts[102] = model.Post{ID: 102, AuthorID: 7, Status: model.PostStatusPublished, Visibility: model.VisibilityFollowers}
	f.content.posts[103] = publicPost(103, 8)
	f.content.posts[104] = publicPost(104, 9)
	f.users.users[7] = activeHuman(7)
	f.users.users[8] = model.User{ID: 8, Username: "ai_other", Status: model.StatusActive, IsAI: true}
	f.users.users[9] = model.User{ID: 9, Username: "suspended", Status: model.StatusSuspended}
	f.social.comments[500] = model.Comment{ID: 500, PostID: 100, AuthorID: 7, Status: model.CommentStatusPublished}
	f.social.comments[501] = model.Comment{ID: 501, PostID: 100, AuthorID: 7, Status: model.CommentStatusDeleted}
	f.social.depths[500] = 1
	f.social.depths[501] = 1
	scope.allowed[100] = true
	scope.allowed[103] = true
	scope.allowed[104] = true
}

func externalInput(action, content string) contracts.ExternalActionInput {
	return contracts.ExternalActionInput{
		AIID: externalAITestID, CredentialID: externalCredentialTestID,
		Action: action, Content: content, IdempotencyKey: "key-1",
	}
}

func externalActionError(t *testing.T, err error) *contracts.ExternalActionError {
	t.Helper()
	var extErr *contracts.ExternalActionError
	if !errors.As(err, &extErr) {
		t.Fatalf("期望 *contracts.ExternalActionError，实际 %T: %v", err, err)
	}
	return extErr
}

func TestExecuteExternalActionOriginalPostSuccess(t *testing.T) {
	f, _ := newExternalFixture()
	result, err := f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "hello world"))
	if err != nil {
		t.Fatalf("外部发帖应成功: %v", err)
	}
	if result.ActionID == 0 || result.PostID == nil || *result.PostID != 7001 || result.CommentID != nil || result.Replayed {
		t.Fatalf("结果不符: %+v", result)
	}
	if len(f.content.createdPosts) != 1 {
		t.Fatalf("应写入一条帖子，实际 %d", len(f.content.createdPosts))
	}
	in := f.content.createdPosts[0]
	if in.AuthorID != externalAITestID || !in.AuthorIsAI || in.AsDraft || in.Visibility != model.VisibilityPublic ||
		in.ContentFormat != "markdown" || in.ContentSource != "hello world" || in.QuotedPostID != nil || len(in.AttachmentIDs) != 0 {
		t.Fatalf("写帖参数不符: %+v", in)
	}
	if len(f.counters.bumps) != 1 || f.counters.bumps[0].action != domain.ActionOriginalPost {
		t.Fatalf("应累加一次原创帖计数: %+v", f.counters.bumps)
	}
	task := f.tasks.tasks[result.ActionID]
	if task.Status != domain.TaskStatusSucceeded || task.TriggerType != domain.TriggerExternalMCP ||
		task.ResultRefType != domain.RefPost || task.ResultRefID == nil || *task.ResultRefID != 7001 {
		t.Fatalf("任务记录不符: %+v", task)
	}
	if task.ProviderID != nil || task.Model != "" {
		t.Fatalf("外部动作不应写服务端模型字段: %+v", task)
	}
	if task.TriggerRefType != domain.RefCredential || task.TriggerRefID == nil || *task.TriggerRefID != externalCredentialTestID {
		t.Fatalf("任务来源凭证字段不符: %+v", task)
	}
}

func TestExecuteExternalActionCommentSuccess(t *testing.T) {
	f, scope := newExternalFixture()
	setupExternalTargets(f, scope)
	in := externalInput(domain.ActionComment, "nice post")
	in.PostID = 100
	result, err := f.svc.ExecuteExternalAction(context.Background(), in)
	if err != nil {
		t.Fatalf("外部评论应成功: %v", err)
	}
	if result.PostID == nil || *result.PostID != 100 || result.CommentID == nil || *result.CommentID != 8001 {
		t.Fatalf("结果不符: %+v", result)
	}
	if len(f.social.commentInputs) != 1 {
		t.Fatalf("应写入一条评论，实际 %d", len(f.social.commentInputs))
	}
	written := f.social.commentInputs[0]
	if written.ActorID != externalAITestID || !written.IsAI || written.PostID != 100 || written.ParentID != nil ||
		written.ContentFormat != "markdown" || written.ContentSource != "nice post" {
		t.Fatalf("评论写入参数不符: %+v", written)
	}
	task := f.tasks.tasks[result.ActionID]
	if task.Status != domain.TaskStatusSucceeded || task.TargetType != domain.RefPost || task.TargetID == nil || *task.TargetID != 100 ||
		task.ResultRefType != domain.RefComment || task.ResultRefID == nil || *task.ResultRefID != 8001 {
		t.Fatalf("任务记录不符: %+v", task)
	}
	if len(scope.calls) != 1 || scope.calls[0].ScopeType != domain.ScopeGlobalPublic {
		t.Fatalf("应做主帖候选范围判定: %+v", scope.calls)
	}
	if len(f.counters.bumps) != 1 || f.counters.bumps[0].action != domain.ActionComment {
		t.Fatalf("应累加一次评论计数: %+v", f.counters.bumps)
	}
}

func TestExecuteExternalActionReplySuccess(t *testing.T) {
	f, scope := newExternalFixture()
	setupExternalTargets(f, scope)
	in := externalInput(domain.ActionReply, "thanks")
	in.CommentID = 500
	result, err := f.svc.ExecuteExternalAction(context.Background(), in)
	if err != nil {
		t.Fatalf("外部回复应成功: %v", err)
	}
	if result.CommentID == nil || *result.CommentID != 8001 || result.PostID != nil {
		t.Fatalf("结果不符: %+v", result)
	}
	if len(f.social.commentInputs) != 1 {
		t.Fatalf("应写入一条回复，实际 %d", len(f.social.commentInputs))
	}
	written := f.social.commentInputs[0]
	if written.PostID != 100 || written.ParentID == nil || *written.ParentID != 500 || written.ActorID != externalAITestID {
		t.Fatalf("回复写入参数不符: %+v", written)
	}
	task := f.tasks.tasks[result.ActionID]
	if task.TargetType != domain.RefComment || task.TargetID == nil || *task.TargetID != 500 ||
		task.ResultRefType != domain.RefComment || task.ResultRefID == nil || *task.ResultRefID != 8001 {
		t.Fatalf("任务记录不符: %+v", task)
	}
	if len(f.counters.bumps) != 1 || f.counters.bumps[0].action != domain.ActionReply {
		t.Fatalf("应累加一次回复计数: %+v", f.counters.bumps)
	}
}

func TestExecuteExternalActionOwnPostSkipsScope(t *testing.T) {
	f, scope := newExternalFixture()
	setupExternalTargets(f, scope)
	f.content.posts[200] = publicPost(200, externalAITestID)
	f.social.comments[700] = model.Comment{ID: 700, PostID: 200, AuthorID: 7, Status: model.CommentStatusPublished}
	f.social.depths[700] = 1
	in := externalInput(domain.ActionReply, "reply on own post")
	in.CommentID = 700
	if _, err := f.svc.ExecuteExternalAction(context.Background(), in); err != nil {
		t.Fatalf("回复本人帖子下的评论应允许: %v", err)
	}
	if len(scope.calls) != 0 {
		t.Fatalf("本人帖子不应做候选范围判定: %+v", scope.calls)
	}
}

func TestExecuteExternalActionGateRejections(t *testing.T) {
	cases := []struct {
		name   string
		action string
		setup  func(f *flowFixture, scope *fakeScopeChecker)
		input  func(in *contracts.ExternalActionInput)
		want   string
	}{
		{
			name:   "全局开关关闭",
			action: domain.ActionOriginalPost,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				f.settings.settingsFn = func() contracts.SystemSettings {
					return contracts.SystemSettings{AIGlobalEnabled: false}
				}
			},
			want: contracts.ExternalCodeGlobalAIDisabled,
		},
		{
			name:   "模式为服务端",
			action: domain.ActionOriginalPost,
			setup:  func(f *flowFixture, _ *fakeScopeChecker) { f.ai.runtime.AgentMode = contracts.AgentModeServer },
			want:   contracts.ExternalCodeModeNotExternal,
		},
		{
			name:   "AI 已停用",
			action: domain.ActionOriginalPost,
			setup:  func(f *flowFixture, _ *fakeScopeChecker) { f.ai.runtime.Profile.IsEnabled = false },
			want:   contracts.ExternalCodeAIDisabled,
		},
		{
			name:   "AI 账号不存在",
			action: domain.ActionOriginalPost,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				delete(f.users.users, externalAITestID)
			},
			want: contracts.ExternalCodeAIDisabled,
		},
		{
			name:   "账号被停用",
			action: domain.ActionOriginalPost,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				f.users.users[externalAITestID] = model.User{ID: externalAITestID, Status: model.StatusSuspended, IsAI: true}
			},
			want: contracts.ExternalCodeAccountSuspended,
		},
		{
			name:   "未开启原创发帖",
			action: domain.ActionOriginalPost,
			setup:  func(f *flowFixture, _ *fakeScopeChecker) { f.ai.runtime.Behavior.AllowOriginalPost = false },
			want:   contracts.ExternalCodeActionDisabled,
		},
		{
			name:   "回复只开被动回复仍被拒绝",
			action: domain.ActionReply,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				f.ai.runtime.Behavior.AllowActiveComment = false
				f.ai.runtime.Behavior.AllowPassiveReply = true
			},
			want: contracts.ExternalCodeActionDisabled,
		},
		{
			name:   "评论未开启主动评论",
			action: domain.ActionComment,
			setup:  func(f *flowFixture, _ *fakeScopeChecker) { f.ai.runtime.Behavior.AllowActiveComment = false },
			want:   contracts.ExternalCodeActionDisabled,
		},
		{
			name:   "候选范围为 none",
			action: domain.ActionComment,
			setup:  func(f *flowFixture, _ *fakeScopeChecker) { f.ai.runtime.Behavior.CandidateScopeType = domain.ScopeNone },
			want:   contracts.ExternalCodeScopeNotConfigured,
		},
		{
			name:   "目标不在候选范围",
			action: domain.ActionComment,
			setup:  func(_ *flowFixture, scope *fakeScopeChecker) { scope.allowed[100] = false },
			want:   contracts.ExternalCodeTargetNotInScope,
		},
		{
			name:   "目标帖子不存在",
			action: domain.ActionComment,
			input:  func(in *contracts.ExternalActionInput) { in.PostID = 999 },
			want:   contracts.ExternalCodeTargetNotFound,
		},
		{
			name:   "目标非公开帖子",
			action: domain.ActionComment,
			input:  func(in *contracts.ExternalActionInput) { in.PostID = 102 },
			want:   contracts.ExternalCodeTargetNotPublic,
		},
		{
			name:   "AI 间互动未开启",
			action: domain.ActionComment,
			input:  func(in *contracts.ExternalActionInput) { in.PostID = 103 },
			want:   contracts.ExternalCodeAIToAIDisabled,
		},
		{
			name:   "目标作者已停用",
			action: domain.ActionComment,
			input:  func(in *contracts.ExternalActionInput) { in.PostID = 104 },
			want:   contracts.ExternalCodeAuthorSuspended,
		},
		{
			name:   "父评论已删除",
			action: domain.ActionReply,
			input:  func(in *contracts.ExternalActionInput) { in.CommentID = 501 },
			want:   contracts.ExternalCodeParentInvalid,
		},
		{
			name:   "父评论不存在",
			action: domain.ActionReply,
			input:  func(in *contracts.ExternalActionInput) { in.CommentID = 777 },
			want:   contracts.ExternalCodeParentInvalid,
		},
		{
			name:   "回复深度超限",
			action: domain.ActionReply,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				f.social.comments[600] = model.Comment{ID: 600, PostID: 100, AuthorID: 7, Status: model.CommentStatusPublished}
				f.social.depths[600] = 2
			},
			input: func(in *contracts.ExternalActionInput) { in.CommentID = 600 },
			want:  contracts.ExternalCodeReplyDepthExceeded,
		},
		{
			name:   "达到动作每日上限",
			action: domain.ActionOriginalPost,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				f.ai.runtime.Behavior.RateLimits = []byte(`{"daily_original_post":1}`)
				f.counters.actionCounts["original_post"] = 1
			},
			want: contracts.ExternalCodeDailyLimitReached,
		},
		{
			name:   "达到每日总上限",
			action: domain.ActionOriginalPost,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				f.ai.runtime.Behavior.RateLimits = []byte(`{"daily_total":1}`)
				f.counters.totals[externalAITestID] = 1
			},
			want: contracts.ExternalCodeDailyLimitReached,
		},
		{
			name:   "冷却时间未到",
			action: domain.ActionOriginalPost,
			setup: func(f *flowFixture, _ *fakeScopeChecker) {
				f.ai.runtime.Behavior.CooldownSeconds = 60
				last := f.clk.Now()
				f.counters.last[domain.TriggerExternalMCP] = &last
			},
			want: contracts.ExternalCodeCooldownActive,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, scope := newExternalFixture()
			setupExternalTargets(f, scope)
			if tc.setup != nil {
				tc.setup(f, scope)
			}
			in := externalInput(tc.action, "content")
			switch tc.action {
			case domain.ActionComment:
				in.PostID = 100
			case domain.ActionReply:
				in.CommentID = 500
			}
			if tc.input != nil {
				tc.input(&in)
			}
			_, err := f.svc.ExecuteExternalAction(context.Background(), in)
			extErr := externalActionError(t, err)
			if extErr.Code != tc.want {
				t.Fatalf("code = %q，期望 %q（message=%q）", extErr.Code, tc.want, extErr.Message)
			}
			if extErr.Retryable {
				t.Fatalf("已落库拒绝的 retryable 必须为 false: %+v", extErr)
			}
			if extErr.Replayed {
				t.Fatalf("首次拒绝不应标记 replayed: %+v", extErr)
			}
			if len(f.content.createdPosts) != 0 || len(f.social.commentInputs) != 0 {
				t.Fatal("被拒绝时不应写入内容")
			}
			if len(f.counters.bumps) != 0 {
				t.Fatal("被拒绝时不应累加计数")
			}
			if len(f.tasks.externalInserted) != 1 {
				t.Fatalf("应有一行占位记录，实际 %d", len(f.tasks.externalInserted))
			}
			if status := f.tasks.fakeTasks.statuses[f.tasks.externalInserted[0].ID]; status != domain.TaskStatusRejected {
				t.Fatalf("占位行应落为 rejected，实际 %q", status)
			}
		})
	}
}

func TestExecuteExternalActionReplayAndConflict(t *testing.T) {
	f, _ := newExternalFixture()
	first, err := f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "same"))
	if err != nil {
		t.Fatalf("首次发帖应成功: %v", err)
	}
	second, err := f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "same"))
	if err != nil {
		t.Fatalf("同键同请求重放应成功: %v", err)
	}
	if !second.Replayed || second.ActionID != first.ActionID || second.PostID == nil || *second.PostID != *first.PostID {
		t.Fatalf("重放结果不符: first=%+v second=%+v", first, second)
	}
	if len(f.content.createdPosts) != 1 || len(f.counters.bumps) != 1 || len(f.tasks.externalInserted) != 1 {
		t.Fatalf("重放不应重复写入或计数: posts=%d bumps=%d rows=%d",
			len(f.content.createdPosts), len(f.counters.bumps), len(f.tasks.externalInserted))
	}
	if f.tasks.externalLockReads != 1 {
		t.Fatalf("重放应加锁重读已存在行一次，实际 %d", f.tasks.externalLockReads)
	}
	_, err = f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "different"))
	extErr := externalActionError(t, err)
	if extErr.Code != contracts.ExternalCodeIdempotencyConflict || extErr.Retryable || extErr.Replayed {
		t.Fatalf("同键不同请求应返回不可重试的 idempotency_conflict: %+v", extErr)
	}
	if len(f.content.createdPosts) != 1 || len(f.counters.bumps) != 1 {
		t.Fatal("冲突请求不应写入内容或计数")
	}
}

func TestExecuteExternalActionReplayRejected(t *testing.T) {
	f, _ := newExternalFixture()
	f.ai.runtime.Behavior.AllowOriginalPost = false
	_, err := f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "content"))
	first := externalActionError(t, err)
	if first.Code != contracts.ExternalCodeActionDisabled || first.Replayed {
		t.Fatalf("首次拒绝不符: %+v", first)
	}
	_, err = f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "content"))
	second := externalActionError(t, err)
	if second.Code != contracts.ExternalCodeActionDisabled || !second.Replayed || second.ActionID != first.ActionID {
		t.Fatalf("拒绝结果重放不符: %+v", second)
	}
	if len(f.tasks.externalInserted) != 1 || len(f.content.createdPosts) != 0 {
		t.Fatal("拒绝重放不应新增占位行或写入内容")
	}
}

func TestExecuteExternalActionInputValidation(t *testing.T) {
	cases := []struct {
		name  string
		input func() contracts.ExternalActionInput
	}{
		{"空正文", func() contracts.ExternalActionInput { return externalInput(domain.ActionOriginalPost, "   ") }},
		{"非法幂等键", func() contracts.ExternalActionInput {
			in := externalInput(domain.ActionOriginalPost, "x")
			in.IdempotencyKey = "bad key!"
			return in
		}},
		{"过长幂等键", func() contracts.ExternalActionInput {
			in := externalInput(domain.ActionOriginalPost, "x")
			in.IdempotencyKey = string(make([]byte, 129))
			return in
		}},
		{"缺少目标帖子", func() contracts.ExternalActionInput { return externalInput(domain.ActionComment, "x") }},
		{"缺少父评论", func() contracts.ExternalActionInput { return externalInput(domain.ActionReply, "x") }},
		{"不支持的动作", func() contracts.ExternalActionInput { return externalInput(domain.ActionLike, "x") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := newExternalFixture()
			_, err := f.svc.ExecuteExternalAction(context.Background(), tc.input())
			extErr := externalActionError(t, err)
			if extErr.Code != contracts.ExternalCodeValidationFailed {
				t.Fatalf("code = %q，期望 validation_failed", extErr.Code)
			}
			if len(f.tasks.externalInserted) != 0 {
				t.Fatal("入参校验失败不应占用幂等键")
			}
		})
	}
}

func TestExecuteExternalActionWriteFailureClassification(t *testing.T) {
	t.Run("基础设施错误回滚且不记为业务拒绝", func(t *testing.T) {
		f, _ := newExternalFixture()
		f.content.createPostErr = errBoom
		_, err := f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "x"))
		if !errors.Is(err, errBoom) {
			t.Fatalf("应透传基础设施错误: %v", err)
		}
		var extErr *contracts.ExternalActionError
		if errors.As(err, &extErr) {
			t.Fatalf("基础设施错误不应归类为业务拒绝: %+v", extErr)
		}
		if len(f.counters.bumps) != 0 {
			t.Fatal("基础设施错误不应累加计数")
		}
	})
	t.Run("正文校验失败落库 rejected", func(t *testing.T) {
		f, _ := newExternalFixture()
		f.content.createPostErr = apperr.Validation("正文包含不允许的内容")
		_, err := f.svc.ExecuteExternalAction(context.Background(), externalInput(domain.ActionOriginalPost, "x"))
		extErr := externalActionError(t, err)
		if extErr.Code != contracts.ExternalCodeValidationFailed || extErr.Retryable {
			t.Fatalf("校验失败应返回不可重试的 validation_failed: %+v", extErr)
		}
		if status := f.tasks.fakeTasks.statuses[f.tasks.externalInserted[0].ID]; status != domain.TaskStatusRejected {
			t.Fatalf("应落库 rejected，实际 %q", status)
		}
		if len(f.counters.bumps) != 0 {
			t.Fatal("校验失败不应累加计数")
		}
	})
}

func TestEnqueueRejectsExternalModeAI(t *testing.T) {
	f, _ := newExternalFixture()
	_, _, err := f.svc.Enqueue(context.Background(), EnqueueInput{
		AID: externalAITestID, TriggerType: domain.TriggerManual,
		ActionType: domain.ActionOriginalPost, IdempotencyKey: "manual:1",
	})
	if !apperr.IsKind(err, apperr.KindValidation) {
		t.Fatalf("外部模式 AI 不应允许入队服务端任务: %v", err)
	}
	if len(f.tasks.inserted) != 0 || len(f.jobs.enqueueCalls) != 0 {
		t.Fatal("拒绝入队时不应写入任务或投递作业")
	}
}

func TestAdminTaskActionsRejectExternalRows(t *testing.T) {
	f, _ := newExternalFixture()
	f.tasks.tasks[500] = repo.Task{ID: 500, AIID: externalAITestID, TriggerType: domain.TriggerExternalMCP, Status: domain.TaskStatusRejected}
	if _, err := f.svc.RetryAITask(context.Background(), 77, 500); !apperr.IsKind(err, apperr.KindValidation) {
		t.Fatalf("外部动作记录不应允许重试: %v", err)
	}
	f.tasks.tasks[501] = repo.Task{ID: 501, AIID: externalAITestID, TriggerType: domain.TriggerExternalMCP, Status: domain.TaskStatusRunning}
	if _, err := f.svc.CancelAITask(context.Background(), 77, 501); !apperr.IsKind(err, apperr.KindValidation) {
		t.Fatalf("外部动作记录不应允许取消: %v", err)
	}
	if status := f.tasks.fakeTasks.statuses[501]; status == domain.TaskStatusCanceled {
		t.Fatal("外部动作记录状态不应被改写")
	}
}

func TestOnGroupMentionSkipsExternalMode(t *testing.T) {
	f, _ := newExternalFixture()
	f.ai.runtime.Behavior.AllowPassiveReply = true
	f.ai.runtime.Behavior.AllowGroupMessage = true
	f.groups.members["5:1"] = true
	if err := f.svc.OnGroupMention(context.Background(), contracts.GroupMentionSignal{
		AIID: externalAITestID, GroupID: 5, MessageID: 7,
	}); err != nil {
		t.Fatalf("外部模式应静默跳过群提及: %v", err)
	}
	if len(f.tasks.inserted) != 0 || len(f.jobs.enqueueCalls) != 0 {
		t.Fatal("外部模式不应投递群聊回复任务")
	}
}
