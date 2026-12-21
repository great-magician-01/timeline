package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

const (
	testTokenBoth    = "tlk_both-secret-token-value"
	testTokenPost    = "tlk_post-secret-token-value"
	testTokenComment = "tlk_comment-secret-token-value"
	testTokenNone    = "tlk_none-secret-token-value"
)

// fakeAuthenticator 按令牌哈希返回预置身份。
type fakeAuthenticator struct {
	byHash map[string]contracts.AgentIdentity
	err    error
}

func (f *fakeAuthenticator) AuthenticateAgentToken(
	_ context.Context, tokenHash string, _ time.Time,
) (contracts.AgentIdentity, error) {
	if f.err != nil {
		return contracts.AgentIdentity{}, f.err
	}
	identity, ok := f.byHash[tokenHash]
	if !ok {
		return contracts.AgentIdentity{}, apperr.Unauthenticated("凭证无效")
	}
	return identity, nil
}

// fakeActions 记录外部动作调用并返回预置结果或错误。
type fakeActions struct {
	calls  []contracts.ExternalActionInput
	result contracts.ExternalActionResult
	err    error
}

func (f *fakeActions) ExecuteExternalAction(
	_ context.Context, in contracts.ExternalActionInput,
) (contracts.ExternalActionResult, error) {
	f.calls = append(f.calls, in)
	if f.err != nil {
		return contracts.ExternalActionResult{}, f.err
	}
	return f.result, nil
}

// fakeDirectory 返回预置的自检摘要。
type fakeDirectory struct {
	summary contracts.AIAgentSummary
	err     error
	modes   []string
}

func (f *fakeDirectory) LockAgentState(_ context.Context, aiID int64) (contracts.AIAgentState, error) {
	return contracts.AIAgentState{AIID: aiID, Mode: contracts.AgentModeExternal, Enabled: true}, nil
}

func (f *fakeDirectory) AgentMode(_ context.Context, _ int64) (string, error) {
	return contracts.AgentModeExternal, nil
}

func (f *fakeDirectory) AgentSummary(_ context.Context, _ int64) (contracts.AIAgentSummary, error) {
	return f.summary, f.err
}

// syncBuffer 是可并发写入的日志缓冲。
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newTestServer(t *testing.T) (*Server, *fakeActions, *fakeDirectory, *syncBuffer, *httptest.Server) {
	t.Helper()
	actions := &fakeActions{result: contracts.ExternalActionResult{
		ActionID: 501, Action: contracts.ExternalActionOriginalPost, CreatedAt: time.Date(2026, 12, 21, 23, 30, 0, 0, time.UTC),
	}}
	postID := int64(7001)
	actions.result.PostID = &postID
	directory := &fakeDirectory{summary: contracts.AIAgentSummary{
		AIID: 21, Username: "ai_ext", Nickname: "外部 AI", Mode: contracts.AgentModeExternal, Enabled: true,
		AllowOriginalPost: true, AllowActiveComment: true, CandidateScopeType: "global_public",
		MaxReplyDepth: 2, CooldownSeconds: 900,
		DailyLimits: map[string]int{"original_post": 5, "comment": 10, "reply": 10, "total": 20},
	}}
	byHash := map[string]contracts.AgentIdentity{
		hashToken(testTokenBoth):    {AIID: 21, CredentialID: 11, Scopes: []string{contracts.AgentScopePostWrite, contracts.AgentScopeCommentWrite}},
		hashToken(testTokenPost):    {AIID: 21, CredentialID: 12, Scopes: []string{contracts.AgentScopePostWrite}},
		hashToken(testTokenComment): {AIID: 21, CredentialID: 13, Scopes: []string{contracts.AgentScopeCommentWrite}},
		hashToken(testTokenNone):    {AIID: 21, CredentialID: 14, Scopes: []string{}},
	}
	logs := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	srv := New(Deps{
		Actions:   actions,
		Auth:      &fakeAuthenticator{byHash: byHash},
		Directory: directory,
		Log:       logger,
		Now:       func() time.Time { return time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC) },
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, actions, directory, logs, ts
}

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (b bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	base := b.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func connectClient(t *testing.T, endpoint, token string) *mcpsdk.ClientSession {
	t.Helper()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "timeline-test-client", Version: "v1.0.0"}, nil)
	transport := &mcpsdk.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: &http.Client{Transport: bearerTransport{token: token}},
		MaxRetries: -1,
	}
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("连接 MCP 失败: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func toolNames(t *testing.T, session *mcpsdk.ClientSession) []string {
	t.Helper()
	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list 失败: %v", err)
	}
	names := make([]string, 0, len(result.Tools))
	for _, tool := range result.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func resultText(t *testing.T, result *mcpsdk.CallToolResult) string {
	t.Helper()
	var builder strings.Builder
	for _, item := range result.Content {
		if text, ok := item.(*mcpsdk.TextContent); ok {
			builder.WriteString(text.Text)
		}
	}
	return builder.String()
}

func rawPost(t *testing.T, url, token, body string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestHandlerRejectsMissingOrInvalidBearer(t *testing.T) {
	_, _, _, _, ts := newTestServer(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	if status, resp := rawPost(t, ts.URL, "", body, nil); status != http.StatusUnauthorized || !strings.Contains(resp, "unauthenticated") {
		t.Fatalf("缺少凭证应返回 401: status=%d body=%s", status, resp)
	}
	if status, _ := rawPost(t, ts.URL, "tlk_unknown-token", body, nil); status != http.StatusUnauthorized {
		t.Fatalf("未知凭证应返回 401: status=%d", status)
	}
	// 基础设施故障按 503 返回，不伪装成未认证。
	srv, _, _, _, ts2 := newTestServer(t)
	_ = srv
	if status, _ := rawPost(t, ts2.URL, "tlk_any", body, nil); status != http.StatusUnauthorized {
		t.Fatalf("未配置凭证应返回 401: status=%d", status)
	}
}

func TestHandlerAuthInfrastructureErrorReturns503(t *testing.T) {
	srv := New(Deps{
		Actions:   &fakeActions{},
		Auth:      &fakeAuthenticator{err: apperr.Internal("数据库不可用")},
		Directory: &fakeDirectory{},
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	status, _ := rawPost(t, ts.URL, "tlk_any", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, nil)
	if status != http.StatusServiceUnavailable {
		t.Fatalf("认证依赖故障应返回 503: status=%d", status)
	}
}

func TestHandlerRejectsCrossSiteBrowserRequests(t *testing.T) {
	_, _, _, _, ts := newTestServer(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	status, resp := rawPost(t, ts.URL, testTokenBoth, body, map[string]string{
		"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site",
	})
	if status != http.StatusForbidden || !strings.Contains(resp, "csrf_failed") {
		t.Fatalf("跨站请求应返回 403: status=%d body=%s", status, resp)
	}
	// 非浏览器客户端（无 Origin / Sec-Fetch-Site）不受跨站保护影响。
	if status, resp := rawPost(t, ts.URL, testTokenBoth, body, nil); status != http.StatusOK {
		t.Fatalf("非浏览器客户端应可通过: status=%d body=%s", status, resp)
	}
}

func TestHandlerOnlyAllowsPost(t *testing.T) {
	_, _, _, _, ts := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL, nil)
	req.Header.Set("Authorization", "Bearer "+testTokenBoth)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET /mcp 应返回 405 且 Allow: POST: status=%d allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}
}

func TestHandlerRejectsOversizedBody(t *testing.T) {
	_, _, _, _, ts := newTestServer(t)
	oversized := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"timeline_whoami","arguments":{"pad":"` +
		strings.Repeat("a", maxRequestBodyBytes+1024) + `"}}}`
	status, _ := rawPost(t, ts.URL, testTokenBoth, oversized, nil)
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("超大体应返回 413: status=%d", status)
	}
}

func TestToolsListFilteredByScope(t *testing.T) {
	_, _, _, _, ts := newTestServer(t)
	cases := []struct {
		token string
		want  []string
	}{
		{testTokenBoth, []string{toolWhoami, toolCreatePost, toolCommentPost, toolReplyComment}},
		{testTokenPost, []string{toolWhoami, toolCreatePost}},
		{testTokenComment, []string{toolWhoami, toolCommentPost, toolReplyComment}},
		{testTokenNone, []string{toolWhoami}},
	}
	for _, tc := range cases {
		session := connectClient(t, ts.URL, tc.token)
		got := toolNames(t, session)
		sort.Strings(got)
		want := append([]string{}, tc.want...)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("scope 过滤后工具集合不符: got=%v want=%v", got, want)
		}
	}
}

func TestToolsSchemaHasNoIdentityFields(t *testing.T) {
	_, _, _, _, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenBoth)
	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list 失败: %v", err)
	}
	for _, tool := range result.Tools {
		encoded, _ := json.Marshal(tool.InputSchema)
		schema := string(encoded)
		for _, forbidden := range []string{`"ai_id"`, `"author_id"`, `"credential_id"`, `"trigger_type"`} {
			if strings.Contains(schema, forbidden) {
				t.Errorf("工具 %s 的输入 Schema 不应包含身份或触发字段 %s: %s", tool.Name, forbidden, schema)
			}
		}
		if !strings.Contains(schema, `"additionalProperties":false`) {
			t.Errorf("工具 %s 的输入 Schema 应禁用未知字段: %s", tool.Name, schema)
		}
	}
}

func TestWhoamiReturnsSummaryWithoutSecrets(t *testing.T) {
	_, _, _, _, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenBoth)
	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: toolWhoami, Arguments: map[string]any{}})
	if err != nil || result.IsError {
		t.Fatalf("whoami 应成功: err=%v result=%+v", err, result)
	}
	text := resultText(t, result)
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("whoami 结果应为 JSON: %v (%s)", err, text)
	}
	if payload["ai_id"] != "21" || payload["agent_mode"] != "external" || payload["username"] != "ai_ext" {
		t.Fatalf("whoami 身份字段不符: %v", payload)
	}
	for _, field := range []string{"api_key", "apikey", "token", "secret", "provider"} {
		if strings.Contains(strings.ToLower(text), field) {
			t.Fatalf("whoami 结果不应出现密钥相关字段 %q: %s", field, text)
		}
	}
	behavior, ok := payload["behavior"].(map[string]any)
	if !ok || behavior["candidate_scope_type"] != "global_public" {
		t.Fatalf("whoami 行为摘要不符: %v", payload["behavior"])
	}
	tools, _ := payload["tools"].([]any)
	if len(tools) != 4 {
		t.Fatalf("whoami 可用工具应为 4 个: %v", payload["tools"])
	}
}

func TestCreatePostSuccessAndReplayPayload(t *testing.T) {
	_, actions, _, logs, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenBoth)
	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: toolCreatePost,
		Arguments: map[string]any{
			"content": "hello from local agent", "idempotency_key": "local-1",
		},
	})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if result.IsError {
		t.Fatalf("发帖应成功: %s", resultText(t, result))
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(resultText(t, result)), &payload); err != nil {
		t.Fatalf("结果应为 JSON: %v", err)
	}
	if payload["action_id"] != "501" || payload["status"] != "succeeded" || payload["post_id"] != "7001" ||
		payload["comment_id"] != nil || payload["replayed"] != false || payload["action"] != "original_post" {
		t.Fatalf("成功结果不符: %v", payload)
	}
	if len(actions.calls) != 1 {
		t.Fatalf("应调用动作端口一次: %d", len(actions.calls))
	}
	call := actions.calls[0]
	if call.AIID != 21 || call.CredentialID != 11 || call.Action != contracts.ExternalActionOriginalPost ||
		call.Content != "hello from local agent" || call.IdempotencyKey != "local-1" || call.At.IsZero() {
		t.Fatalf("动作端口入参不符（身份必须来自凭证）: %+v", call)
	}
	if strings.Contains(logs.String(), testTokenBoth) {
		t.Fatal("日志不应包含 Bearer 令牌")
	}
}

func TestWriteToolRejectsUnknownFieldsAndInvalidIDs(t *testing.T) {
	_, actions, _, _, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenBoth)
	cases := []struct {
		name string
		args map[string]any
	}{
		{"携带身份字段", map[string]any{"content": "x", "idempotency_key": "k", "ai_id": "99"}},
		{"携带作者字段", map[string]any{"content": "x", "idempotency_key": "k", "author_id": "99"}},
		{"缺少幂等键", map[string]any{"content": "x"}},
		{"空正文", map[string]any{"content": "   ", "idempotency_key": "k"}},
	}
	for _, tc := range cases {
		result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: toolCreatePost, Arguments: tc.args})
		if err != nil {
			t.Fatalf("%s: 应返回工具业务错误而不是协议错误: %v", tc.name, err)
		}
		if !result.IsError || !strings.Contains(resultText(t, result), "validation_failed") {
			t.Fatalf("%s: 应返回 validation_failed: %s", tc.name, resultText(t, result))
		}
	}
	badID, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: toolCommentPost, Arguments: map[string]any{"post_id": "abc", "content": "x", "idempotency_key": "k"},
	})
	if err != nil || !badID.IsError || !strings.Contains(resultText(t, badID), "validation_failed") {
		t.Fatalf("非法 post_id 应返回 validation_failed: err=%v body=%s", err, resultTextOrEmpty(badID))
	}
	if len(actions.calls) != 0 {
		t.Fatalf("参数不合法时不应调用动作端口: %+v", actions.calls)
	}
}

func resultTextOrEmpty(result *mcpsdk.CallToolResult) string {
	if result == nil {
		return ""
	}
	var builder strings.Builder
	for _, item := range result.Content {
		if text, ok := item.(*mcpsdk.TextContent); ok {
			builder.WriteString(text.Text)
		}
	}
	return builder.String()
}

func TestBusinessErrorMappedToIsError(t *testing.T) {
	_, actions, _, _, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenBoth)
	actions.err = &contracts.ExternalActionError{
		Code: contracts.ExternalCodeDailyLimitReached, Message: "已达到该动作的每日上限", Retryable: false, ActionID: 501,
	}
	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: toolCreatePost, Arguments: map[string]any{"content": "x", "idempotency_key": "k"},
	})
	if err != nil {
		t.Fatalf("业务错误不应是协议错误: %v", err)
	}
	if !result.IsError {
		t.Fatal("业务错误应设置 isError=true")
	}
	var payload struct {
		Error struct {
			Code       string `json:"code"`
			Message    string `json:"message"`
			Retryable  bool   `json:"retryable"`
			RetryAfter *int   `json:"retry_after_seconds"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &payload); err != nil {
		t.Fatalf("错误载荷应为 JSON: %v (%s)", err, resultText(t, result))
	}
	if payload.Error.Code != contracts.ExternalCodeDailyLimitReached || payload.Error.Retryable || payload.Error.RetryAfter != nil {
		t.Fatalf("错误载荷不符: %+v", payload.Error)
	}
}

func TestInfrastructureErrorMappedToRetryableInternalError(t *testing.T) {
	_, actions, _, _, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenBoth)
	actions.err = apperr.Internal("数据库暂时不可用")
	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: toolCreatePost, Arguments: map[string]any{"content": "x", "idempotency_key": "k"},
	})
	if err != nil || !result.IsError {
		t.Fatalf("基础设施错误应返回 isError 工具结果: err=%v result=%+v", err, result)
	}
	var payload struct {
		Error struct {
			Code      string `json:"code"`
			Retryable bool   `json:"retryable"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(resultText(t, result)), &payload)
	if payload.Error.Code != contracts.ExternalCodeInternalError || !payload.Error.Retryable {
		t.Fatalf("基础设施错误应为可重试 internal_error: %+v", payload.Error)
	}
}

func TestCommentToolWithoutScopeIsUnknown(t *testing.T) {
	_, actions, _, _, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenPost)
	_, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: toolCommentPost, Arguments: map[string]any{"post_id": "100", "content": "x", "idempotency_key": "k"},
	})
	if err == nil {
		t.Fatal("未授权 scope 的工具对凭证不可见，调用应返回协议错误")
	}
	if len(actions.calls) != 0 {
		t.Fatal("未授权调用不应触达动作端口")
	}
}

func TestCommentAndReplyArgumentsReachActionPort(t *testing.T) {
	_, actions, _, _, ts := newTestServer(t)
	commentID := int64(8001)
	actions.result.Action = contracts.ExternalActionComment
	actions.result.PostID, actions.result.CommentID = nil, &commentID
	session := connectClient(t, ts.URL, testTokenComment)
	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: toolCommentPost, Arguments: map[string]any{"post_id": "100", "content": "hi", "idempotency_key": "c-1"},
	})
	if err != nil || result.IsError {
		t.Fatalf("评论应成功: err=%v body=%s", err, resultTextOrEmpty(result))
	}
	reply, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: toolReplyComment, Arguments: map[string]any{"comment_id": "500", "content": "re", "idempotency_key": "r-1"},
	})
	if err != nil || reply.IsError {
		t.Fatalf("回复应成功: err=%v body=%s", err, resultTextOrEmpty(reply))
	}
	if len(actions.calls) != 2 {
		t.Fatalf("应调用动作端口两次: %d", len(actions.calls))
	}
	if actions.calls[0].Action != contracts.ExternalActionComment || actions.calls[0].PostID != 100 || actions.calls[0].CommentID != 0 {
		t.Fatalf("评论入参不符: %+v", actions.calls[0])
	}
	if actions.calls[1].Action != contracts.ExternalActionReply || actions.calls[1].CommentID != 500 || actions.calls[1].PostID != 0 {
		t.Fatalf("回复入参不符: %+v", actions.calls[1])
	}
}

func TestCredentialRateLimited(t *testing.T) {
	_, _, _, logs, ts := newTestServer(t)
	session := connectClient(t, ts.URL, testTokenPost)
	var lastErr error
	for i := 0; i < credentialRateLimit+1; i++ {
		_, lastErr = session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: toolWhoami, Arguments: map[string]any{}})
		if lastErr != nil {
			break
		}
	}
	if lastErr == nil {
		t.Fatalf("超过凭证限频（%d 次/窗口）后应被拒绝", credentialRateLimit)
	}
	if !strings.Contains(lastErr.Error(), "429") && !strings.Contains(strings.ToLower(lastErr.Error()), "rate") && !strings.Contains(lastErr.Error(), "Too Many") {
		t.Logf("限频错误文本: %v", lastErr)
	}
	if strings.Contains(logs.String(), testTokenPost) {
		t.Fatal("日志不应包含 Bearer 令牌")
	}
}

func TestLegacyInitializeAndToolCall(t *testing.T) {
	_, actions, _, _, ts := newTestServer(t)
	headers := map[string]string{"MCP-Protocol-Version": "2025-06-18"}
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"legacy-client","version":"1.0"}}}`
	status, resp := rawPost(t, ts.URL, testTokenBoth, initBody, headers)
	if status != http.StatusOK || !strings.Contains(resp, `"protocolVersion":"2025-06-18"`) || !strings.Contains(resp, `"name":"timeline"`) {
		t.Fatalf("旧版 initialize 握手应支持: status=%d body=%s", status, resp)
	}
	listBody := `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
	status, resp = rawPost(t, ts.URL, testTokenBoth, listBody, headers)
	if status != http.StatusOK || !strings.Contains(resp, toolWhoami) || !strings.Contains(resp, toolCreatePost) {
		t.Fatalf("旧版 tools/list 应返回工具: status=%d body=%s", status, resp)
	}
	callBody := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"timeline_whoami","arguments":{}}}`
	status, resp = rawPost(t, ts.URL, testTokenBoth, callBody, headers)
	if status != http.StatusOK || !strings.Contains(resp, `"ai_id":"21"`) {
		t.Fatalf("旧版 tools/call 应成功: status=%d body=%s", status, resp)
	}
	actions.err = &contracts.ExternalActionError{Code: contracts.ExternalCodeCooldownActive, Message: "冷却时间未到"}
	postBody := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"timeline_create_post","arguments":{"content":"x","idempotency_key":"legacy-1"}}}`
	status, resp = rawPost(t, ts.URL, testTokenBoth, postBody, headers)
	if status != http.StatusOK || !strings.Contains(resp, `"isError":true`) || !strings.Contains(resp, "cooldown_active") {
		t.Fatalf("旧版 tools/call 业务错误应返回 isError: status=%d body=%s", status, resp)
	}
}
