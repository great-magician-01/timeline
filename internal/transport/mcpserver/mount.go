package mcpserver

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/great-magician-01/timeline/internal/transport/httpx"
)

// Mount 把 MCP 处理器挂载到根路径 /mcp（显式路由，避免落入前端 SPA 回退）。
// 客户端 IP 取 gin 引擎按受信代理配置解析的结果并写入上下文，供端点限频使用。
// gin.Context 只允许出现在 transport 层，因此挂载封装在本包而不是组合根。
func Mount(engine *gin.Engine, handler http.Handler) {
	if engine == nil || handler == nil {
		return
	}
	engine.Any("/mcp", func(c *gin.Context) {
		ctx := WithClientIP(c.Request.Context(), c.ClientIP())
		handler.ServeHTTP(c.Writer, c.Request.WithContext(ctx))
	})
}

// 保留 httpx 依赖占位（MCP 工具 ID 解析复用 transport/httpx.ParseID）。
var _ = httpx.ParseID
