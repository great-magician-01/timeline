// Package mcpserver 是外部 Agent 的 MCP 传输层（/mcp，Streamable HTTP）。
// 只负责跨站保护、Bearer 认证、限频、协议处理、参数解析与端口调用；
// 所有业务门槛（模式、开关、限额、冷却、候选范围、回复深度、公开性等）都在 agent 模块的
// 外部动作用例中执行，传输层不做任何授权判断的替代。
package mcpserver

import (
	"log/slog"
	"net/http"
	"sync"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/platform/ratelimit"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

const (
	serverName    = "timeline"
	serverVersion = "v1.0.0"

	// maxRequestBodyBytes 限制单次 MCP 请求体大小（工具调用为短 JSON）。
	maxRequestBodyBytes = 64 << 10

	// 端点限频（单实例内存固定窗口）：凭证维度防刷、IP 维度防未认证洪泛。
	credentialRateLimit  = 30
	credentialRateWindow = time.Minute
	ipRateLimit          = 60
	ipRateWindow         = time.Minute
)

// supportedProtocolVersions 是显式收窄到已测试版本的 MCP 协议版本集合。
var supportedProtocolVersions = []string{"2026-07-28", "2025-11-25", "2025-06-18"}

// Deps 是 MCP 传输层的依赖端口，由组合根装配。
type Deps struct {
	Actions   contracts.ExternalActions
	Auth      contracts.AgentCredentialAuthenticator
	Directory contracts.AIAgentDirectory
	Log       *slog.Logger
	// Now 取时函数；零值回退 time.Now（测试可注入固定时钟）。
	Now func() time.Time
}

// Server 持有 MCP 处理器、限频器与按 scope 缓存的 SDK 服务实例。
type Server struct {
	deps       Deps
	credential *ratelimit.Limiter
	ip         *ratelimit.Limiter

	mu         sync.Mutex
	sdkServers map[string]*mcpsdk.Server
	handler    http.Handler
}

// New 构造 MCP 服务。挂载路径为根路径 /mcp（不在 /api/v1 下）。
func New(deps Deps) *Server {
	if deps.Log == nil {
		deps.Log = slog.Default()
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	s := &Server{
		deps:       deps,
		credential: ratelimit.New(credentialRateLimit, credentialRateWindow),
		ip:         ratelimit.New(ipRateLimit, ipRateWindow),
		sdkServers: map[string]*mcpsdk.Server{},
	}
	sdkHandler := mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		identity, ok := identityFromContext(r.Context())
		if !ok {
			return nil
		}
		return s.sdkServerFor(identity)
	}, &mcpsdk.StreamableHTTPOptions{
		// 首版工具均为同步请求-响应、无服务端推送：无状态模式每次请求独立处理，
		// 不保存会话，避免进程内会话状态；JSONResponse 让工具结果直接以 JSON 返回。
		Stateless:           true,
		JSONResponse:        true,
		Logger:              deps.Log,
		MaxRequestBodyBytes: maxRequestBodyBytes,
	})
	inner := s.authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "MCP 端点仅支持 POST", false, 0)
			return
		}
		sdkHandler.ServeHTTP(w, r)
	}))
	s.handler = newCrossOriginProtection().Handler(inner)
	return s
}

// Handler 返回挂载到 /mcp 的 HTTP 处理器：跨站保护 → 认证与限频 → MCP 协议处理。
func (s *Server) Handler() http.Handler { return s.handler }

// newCrossOriginProtection 使用 Go 标准库跨站保护拒绝跨站浏览器请求（Origin / Sec-Fetch-Site 校验）；
// 非浏览器客户端（无 Origin）不受影响，端点仍强制 Bearer 认证与 application/json 请求体。
func newCrossOriginProtection() *http.CrossOriginProtection {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPError(w, http.StatusForbidden, "csrf_failed", "跨站请求被拒绝", false, 0)
	}))
	return protection
}

// authenticate 校验 Bearer 凭证、写入身份上下文并执行 IP / 凭证两级限频。
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if allowed, retryAfter := s.ip.ConsumeLimit(clientIP(r), ipRateLimit, ipRateWindow); !allowed {
			writeRateLimited(w, retryAfter)
			return
		}
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			writeUnauthorized(w)
			return
		}
		identity, err := s.deps.Auth.AuthenticateAgentToken(r.Context(), hashToken(token), s.deps.Now())
		if err != nil {
			if apperr.IsKind(err, apperr.KindUnauthenticated) {
				writeUnauthorized(w)
				return
			}
			s.deps.Log.Error("MCP 凭证校验失败", "err", err)
			writeHTTPError(w, http.StatusServiceUnavailable, "service_unavailable", "服务暂时不可用，请稍后重试", true, time.Second)
			return
		}
		key := "credential:" + formatID(identity.CredentialID)
		if allowed, retryAfter := s.credential.ConsumeLimit(key, credentialRateLimit, credentialRateWindow); !allowed {
			writeRateLimited(w, retryAfter)
			return
		}
		next.ServeHTTP(w, r.WithContext(withIdentity(r.Context(), identity)))
	})
}

// sdkServerFor 返回按凭证 scope 集合构建并缓存的 SDK 服务：不可用的工具不会出现在 tools/list 中。
func (s *Server) sdkServerFor(identity contracts.AgentIdentity) *mcpsdk.Server {
	key := scopeKey(identity.Scopes)
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.sdkServers[key]; ok {
		return existing
	}
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: serverName, Version: serverVersion}, &mcpsdk.ServerOptions{
		Logger:                    s.deps.Log,
		SupportedProtocolVersions: supportedProtocolVersions,
	})
	s.registerTools(srv, identity)
	s.sdkServers[key] = srv
	return srv
}
