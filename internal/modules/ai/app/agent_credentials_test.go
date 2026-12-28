package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

// TestSetAgentModeValidation 校验模式取值在触库前被拒绝。
func TestSetAgentModeValidation(t *testing.T) {
	svc := testService(Deps{})
	for _, mode := range []string{"", "local", "EXTERNAL", "server-ish"} {
		if _, err := svc.SetAgentMode(context.Background(), 1, 2, mode); !apperr.IsKind(err, apperr.KindValidation) {
			t.Fatalf("非法模式 %q 应返回 validation，实际 %v", mode, err)
		}
	}
}

// TestCreateAgentCredentialValidation 校验签发凭证的字段校验（均在进入事务前返回）。
func TestCreateAgentCredentialValidation(t *testing.T) {
	svc := testService(Deps{})
	past := testNow.Add(-time.Minute)
	cases := []struct {
		name   string
		in     CreateAgentCredentialInput
		expect string
	}{
		{"空名称", CreateAgentCredentialInput{Name: "   "}, "name"},
		{"超长名称", CreateAgentCredentialInput{Name: strings.Repeat("a", maxAgentCredentialNameRunes+1)}, "name"},
		{"未知 scope", CreateAgentCredentialInput{Name: "a", Scopes: []string{"admin:all"}}, "scopes"},
		{"过期时间已过", CreateAgentCredentialInput{Name: "a", ExpiresAt: &past}, "expires_at"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateAgentCredential(context.Background(), 1, 2, tc.in)
			if !apperr.IsKind(err, apperr.KindValidation) {
				t.Fatalf("应返回 validation，实际 %v", err)
			}
			details, _ := err.(*apperr.Error).Details.(map[string]string)
			if details[tc.expect] == "" {
				t.Fatalf("应带字段级明细 %q: %v", tc.expect, err)
			}
		})
	}
}

// TestNormalizeAgentScopes 校验 scope 归一化：空默认两项、去重、非法拒绝。
func TestNormalizeAgentScopes(t *testing.T) {
	scopes, problem := normalizeAgentScopes(nil)
	if problem != "" || len(scopes) != 2 || scopes[0] != contracts.AgentScopePostWrite || scopes[1] != contracts.AgentScopeCommentWrite {
		t.Fatalf("空 scope 应默认授予全部首版 scope: %v %q", scopes, problem)
	}
	scopes, problem = normalizeAgentScopes([]string{"post:write", "post:write", " comment:write "})
	if problem != "" || len(scopes) != 2 || scopes[0] != contracts.AgentScopePostWrite || scopes[1] != contracts.AgentScopeCommentWrite {
		t.Fatalf("scope 应去重并保留输入顺序: %v %q", scopes, problem)
	}
	if _, problem := normalizeAgentScopes([]string{"post:write", "admin:all"}); problem == "" {
		t.Fatal("未知 scope 应被拒绝")
	}
}

// TestHashAgentToken 校验令牌摘要稳定、长度固定且不同令牌摘要不同。
func TestHashAgentToken(t *testing.T) {
	first := HashAgentToken("tlk_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if len(first) != 64 {
		t.Fatalf("令牌摘要应为 64 位十六进制: %q", first)
	}
	for _, ch := range first {
		if !strings.ContainsRune("0123456789abcdef", ch) {
			t.Fatalf("令牌摘要含非十六进制字符: %q", first)
		}
	}
	if first != HashAgentToken("tlk_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") {
		t.Fatal("同一令牌的摘要应稳定")
	}
	if first == HashAgentToken("tlk_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb") {
		t.Fatal("不同令牌的摘要不应相同")
	}
}

// TestAuthenticateAgentTokenEmptyHash 校验空摘要直接未认证（不触库）。
func TestAuthenticateAgentTokenEmptyHash(t *testing.T) {
	svc := testService(Deps{})
	if _, err := svc.AuthenticateAgentToken(context.Background(), "", time.Now()); !apperr.IsKind(err, apperr.KindUnauthenticated) {
		t.Fatalf("空令牌摘要应返回 unauthenticated，实际 %v", err)
	}
}
