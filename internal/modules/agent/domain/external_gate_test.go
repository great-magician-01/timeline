package domain

import (
	"testing"

	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

// TestExternalActionAllowed 校验外部 Agent 动作白名单：
// 原创帖看 allow_original_post；评论与回复都看 allow_active_comment（不看 allow_passive_reply）。
func TestExternalActionAllowed(t *testing.T) {
	onlyPost := contracts.BehaviorSettings{AllowOriginalPost: true}
	if !ExternalActionAllowed(onlyPost, ActionOriginalPost) {
		t.Fatal("开启原创发帖后应允许 original_post")
	}
	if ExternalActionAllowed(onlyPost, ActionComment) || ExternalActionAllowed(onlyPost, ActionReply) {
		t.Fatal("未开启主动评论时不应允许评论或回复")
	}

	onlyPassive := contracts.BehaviorSettings{AllowPassiveReply: true}
	if ExternalActionAllowed(onlyPassive, ActionComment) || ExternalActionAllowed(onlyPassive, ActionReply) {
		t.Fatal("外部评论与回复不得只看 allow_passive_reply")
	}

	onlyActive := contracts.BehaviorSettings{AllowActiveComment: true}
	if !ExternalActionAllowed(onlyActive, ActionComment) || !ExternalActionAllowed(onlyActive, ActionReply) {
		t.Fatal("开启主动评论后评论与回复都应允许")
	}
	for _, action := range []string{ActionLike, ActionFollow, ActionRepost, ActionQuote, ActionGroupMessage, ActionNoop, ""} {
		if ExternalActionAllowed(contracts.BehaviorSettings{
			AllowOriginalPost: true, AllowActiveComment: true, AllowLike: true, AllowFollow: true,
			AllowRepost: true, AllowQuote: true, AllowGroupMessage: true,
		}, action) {
			t.Errorf("动作 %q 不在外部 Agent 首版白名单内，应被拒绝", action)
		}
	}
}
