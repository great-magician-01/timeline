package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"

	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

type identityKey struct{}
type clientIPKey struct{}

// WithClientIP 把 gin 解析出的客户端 IP 写入上下文（受信代理由 gin 引擎统一处理）。
// 组合根挂载 /mcp 时调用；缺省时回退 RemoteAddr。
func WithClientIP(ctx context.Context, ip string) context.Context {
	if ip == "" {
		return ctx
	}
	return context.WithValue(ctx, clientIPKey{}, ip)
}

func withIdentity(ctx context.Context, identity contracts.AgentIdentity) context.Context {
	return context.WithValue(ctx, identityKey{}, identity)
}

func identityFromContext(ctx context.Context) (contracts.AgentIdentity, bool) {
	identity, ok := ctx.Value(identityKey{}).(contracts.AgentIdentity)
	return identity, ok
}

func clientIP(r *http.Request) string {
	if ip, ok := r.Context().Value(clientIPKey{}).(string); ok && ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// bearerToken 解析 Authorization: Bearer <token>；缺失、scheme 不符或含空白返回 false。
func bearerToken(header string) (string, bool) {
	const prefix = "bearer "
	trimmed := strings.TrimSpace(header)
	if len(trimmed) <= len(prefix) || !strings.EqualFold(trimmed[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(trimmed[len(prefix):])
	if token == "" || strings.ContainsAny(token, " \t") {
		return "", false
	}
	return token, true
}

// hashToken 计算令牌的 SHA-256 十六进制摘要（与 ai 模块保存的摘要算法一致）。
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// scopeKey 把 scope 集合归一为工具集缓存键（首版只有两个写 scope）。
func scopeKey(scopes []string) string {
	hasPost, hasComment := false, false
	for _, scope := range scopes {
		switch scope {
		case contracts.AgentScopePostWrite:
			hasPost = true
		case contracts.AgentScopeCommentWrite:
			hasComment = true
		}
	}
	switch {
	case hasPost && hasComment:
		return "post+comment"
	case hasPost:
		return "post"
	case hasComment:
		return "comment"
	default:
		return "none"
	}
}
