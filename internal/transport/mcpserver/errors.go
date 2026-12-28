package mcpserver

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// toolErrorBody 是工具业务错误载荷。
type toolErrorBody struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Retryable  bool   `json:"retryable"`
	RetryAfter *int   `json:"retry_after_seconds"`
}

type toolErrorPayload struct {
	Error toolErrorBody `json:"error"`
}

// toolError 构造 isError=true 的工具结果：载荷为 {"error":{code,message,retryable,retry_after_seconds}}，
// 文本内容与结构化载荷为同一 JSON，便于只解析 content 的客户端读取。
func toolError(code, message string, retryable bool, retryAfter time.Duration) *mcpsdk.CallToolResult {
	body := toolErrorBody{Code: code, Message: message, Retryable: retryable}
	if retryAfter > 0 {
		body.RetryAfter = retryAfterSeconds(retryAfter)
	}
	payload := toolErrorPayload{Error: body}
	encoded, _ := json.Marshal(payload)
	return &mcpsdk.CallToolResult{
		IsError:           true,
		Content:           []mcpsdk.Content{&mcpsdk.TextContent{Text: string(encoded)}},
		StructuredContent: payload,
	}
}

// toolSuccess 构造成功结果：结构化载荷与文本内容为同一 JSON。
func toolSuccess(payload any) *mcpsdk.CallToolResult {
	encoded, _ := json.Marshal(payload)
	return &mcpsdk.CallToolResult{
		Content:           []mcpsdk.Content{&mcpsdk.TextContent{Text: string(encoded)}},
		StructuredContent: payload,
	}
}

func retryAfterSeconds(d time.Duration) *int {
	seconds := int((d + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	return &seconds
}

// writeHTTPError 输出 HTTP 层错误（认证、限频、跨站、方法不允许等）。
func writeHTTPError(w http.ResponseWriter, status int, code, message string, retryable bool, retryAfter time.Duration) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(*retryAfterSeconds(retryAfter)))
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(toolErrorPayload{Error: toolErrorBody{Code: code, Message: message, Retryable: retryable}})
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer realm=\"timeline-mcp\"")
	writeHTTPError(w, http.StatusUnauthorized, "unauthenticated", "缺少或无效的外部 Agent 凭证", false, 0)
}

func writeRateLimited(w http.ResponseWriter, retryAfter time.Duration) {
	payload := toolErrorPayload{Error: toolErrorBody{
		Code: "rate_limited", Message: "请求过于频繁，请稍后重试", Retryable: true, RetryAfter: retryAfterSeconds(retryAfter),
	}}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if seconds := retryAfterSeconds(retryAfter); seconds != nil {
		w.Header().Set("Retry-After", strconv.Itoa(*seconds))
	}
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(payload)
}
