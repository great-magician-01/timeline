package middleware

import (
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/great-magician-01/timeline/internal/platform/accesslog"
	"github.com/great-magician-01/timeline/internal/transport/httpx"
)

// accessLogSkipKey 是 Gin 上下文键：置为 true 时本次请求不写访问日志（用于静态资源）。
const accessLogSkipKey = "timeline.middleware.accesslog.skip"

// SkipAccessLog 标记当前请求不记录访问日志（应用日志摘要与数据库 IP 访问日志均跳过）。
// 供静态资源处理方调用（如前端托管返回非 HTML 文件）；页面与 /api 接口不得调用。
func SkipAccessLog(c *gin.Context) {
	c.Set(accessLogSkipKey, true)
}

// AccessSink 是独立 IP 访问日志的写入端（*accesslog.Store 满足）；为 nil 时只写应用日志。
type AccessSink interface {
	Write(entry accesslog.Entry) error
}

// AccessLog 用 slog 记录访问日志（5xx→Error，4xx→Warn，其余 Info）。
// msg 固定为 "http"：text 格式把它压缩为「方法 路径 状态 耗时ms」摘要，json 格式保留完整结构化字段。
// 字段包含 method/path/status/latency_ms/ip/request_id；已登录请求额外带 user_id。
// sink 非 nil 时，同一份访问记录（含客户端 IP）还会投递到独立 IP 访问日志写入器（数据库批量存储）。
// 仅记录页面（HTML 文档）与 /api 接口；静态资源（JS/CSS/图片/字体等，路径命中静态规则或由处理方调用 SkipAccessLog）不记录。
func AccessLog(logger *slog.Logger, sink AccessSink) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if c.GetBool(accessLogSkipKey) || isStaticAssetPath(c.Request.URL.Path) {
			return
		}
		latency := time.Since(start)

		status := c.Writer.Status()
		ip := c.ClientIP()
		requestID := RequestIDFrom(c)
		userID := ""
		var numericUserID *int64
		if viewer, ok := httpx.Viewer(c); ok && viewer.Authenticated {
			userID = httpx.FormatID(viewer.ID)
			id := viewer.ID
			numericUserID = &id
		}
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"latency_ms", latency.Milliseconds(),
			"ip", ip,
			"request_id", requestID,
		}
		if userID != "" {
			attrs = append(attrs, "user_id", userID)
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "err", c.Errors.Last().Error())
		}

		switch {
		case status >= 500:
			logger.Error("http", attrs...)
		case status >= 400:
			logger.Warn("http", attrs...)
		default:
			logger.Info("http", attrs...)
		}

		if sink != nil {
			// Write 只做非阻塞入队，不阻断请求，也不回写应用日志（避免在访问日志路径上递归）。
			_ = sink.Write(accesslog.Entry{
				At:        start.Add(latency),
				IP:        ip,
				Method:    c.Request.Method,
				Path:      c.Request.URL.Path,
				Status:    status,
				LatencyMS: latency.Milliseconds(),
				UserID:    numericUserID,
				RequestID: requestID,
			})
		}
	}
}

// isStaticAssetPath 按路径判断静态资源请求（不写访问日志）：
//   - /api 及 /api/** 永远是接口，始终记录（即使路径含 .js 等后缀）；
//   - /assets/** 是前端构建产物目录（JS、CSS、图片、字体等），一律跳过；
//   - 根目录单段文件（如 /favicon.svg、/favicon.ico、/robots.txt）除 .html/.htm 页面文档外
//     视为静态文件；SPA 页面路由（如 /posts/1、/tags/node.js）与 /index.html 不属于静态资源。
//
// 该规则保证缺失或过期的静态资源（未命中 dist 时回退 index.html）同样不会进入访问日志。
func isStaticAssetPath(raw string) bool {
	cleaned := strings.TrimPrefix(path.Clean("/"+raw), "/")
	if cleaned == "api" || strings.HasPrefix(cleaned, "api/") {
		return false
	}
	if strings.HasPrefix(cleaned, "assets/") {
		return true
	}
	if !strings.Contains(cleaned, "/") {
		switch strings.ToLower(path.Ext(cleaned)) {
		case "", ".html", ".htm":
			return false
		default:
			return true
		}
	}
	return false
}
