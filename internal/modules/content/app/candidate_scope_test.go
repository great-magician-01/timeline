package app

import (
	"context"
	"testing"

	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

// TestPostInCandidateScopeEarlyReturns 校验单帖候选范围判定在触库前返回的分支：
// 非法 ID、空范围、none、缺少社交/账号端口、无标签与未知范围都返回 (false, nil)。
func TestPostInCandidateScopeEarlyReturns(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		postID int64
		query  contracts.CandidateQuery
	}{
		{"非法帖子 ID", 0, contracts.CandidateQuery{ScopeType: "global_public"}},
		{"空范围", 100, contracts.CandidateQuery{}},
		{"范围 none", 100, contracts.CandidateQuery{ScopeType: "none"}},
		{"关注范围但无社交端口", 100, contracts.CandidateQuery{ScopeType: "followed"}},
		{"标签范围但无标签", 100, contracts.CandidateQuery{ScopeType: "tags"}},
		{"作者范围但无账号端口", 100, contracts.CandidateQuery{ScopeType: "authors"}},
		{"未知范围", 100, contracts.CandidateQuery{ScopeType: "unknown"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestService(t, Deps{})
			got, err := svc.PostInCandidateScope(ctx, tc.query, tc.postID)
			if err != nil || got {
				t.Fatalf("应在触库前返回 (false, nil)，实际 (%v, %v)", got, err)
			}
		})
	}
}
