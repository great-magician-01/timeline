package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/great-magician-01/timeline/internal/platform/accesslog"
	"github.com/great-magician-01/timeline/internal/transport/httpx"
)

// AccessSink 是独立 IP 访问日志的写入端（*accesslog.Store 满足）；为 nil 时只写应用日志。
type AccessSink interface {
	Write(entry accesslog.Entry) error
}

// AccessLog 用 slog 记录访问日志（5xx→Error，4xx→Warn，其余 Info）。
// msg 固定为 "http"：text 格式把它压缩为「方法 路径 状态 耗时ms」摘要，json 格式保留完整结构化字段。
// 字段包含 method/path/status/latency_ms/ip/request_id；已登录请求额外带 user_id。
// sink 非 nil 时，同一份访问记录（含客户端 IP）还会投递到独立 IP 访问日志写入器（数据库批量存储）。
func AccessLog(logger *slog.Logger, sink AccessSink) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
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
