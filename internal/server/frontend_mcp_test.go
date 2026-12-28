package server

import "testing"

// TestIsAPIRequestCoversMCP 校验 /mcp 前缀按接口处理（未知子路径返回 JSON 404，不落入 SPA 回退）。
func TestIsAPIRequestCoversMCP(t *testing.T) {
	for _, path := range []string{"/mcp", "mcp", "/mcp/", "/mcp/messages"} {
		if !isAPIRequest(path) {
			t.Errorf("%q 应按接口处理，不得落入 SPA 回退", path)
		}
	}
	for _, path := range []string{"/mcpfoo", "/mcp/../users", "/assets/app.js", "/"} {
		if isAPIRequest(path) {
			t.Errorf("%q 不应按接口处理", path)
		}
	}
}
