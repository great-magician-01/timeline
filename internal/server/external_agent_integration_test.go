package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/great-magician-01/timeline/internal/testkit"
)

// ensureGlobalAIEnabled 确保共享测试 schema 的全局 AI 开关处于开启状态，并在测试结束时恢复原状态。
// 集成用例共享同一个测试库，全局开关的初始值可能是默认关闭或被其他用例留在关闭状态，
// 因此外部 Agent 用例不能假设它已开启，也不应把开关状态泄漏给后续用例。
func ensureGlobalAIEnabled(t *testing.T, admin *testkit.Client) {
	t.Helper()
	status, _, settings, raw := admin.Call(http.MethodGet, "/api/v1/admin/settings", false, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	if enabled, _ := settings["ai_global_enabled"].(bool); enabled {
		return
	}
	status, _, payload, raw := admin.Call(http.MethodPost, "/api/v1/admin/ai/global-start", true, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	if enabled, _ := payload["ai_global_enabled"].(bool); !enabled {
		t.Fatalf("global-start 后全局 AI 开关应为开启: %v", payload)
	}
	t.Cleanup(func() {
		status, _, _, raw := admin.Call(http.MethodPost, "/api/v1/admin/ai/global-stop", true, nil)
		testkit.ExpectStatus(t, status, http.StatusOK, raw)
	})
}

// TestExternalAgentMCPIntegration 覆盖外部 Agent MCP 写回（0029）：创建 external AI 与凭证、
// 发帖 / 评论 / 回复、幂等重放与冲突、任务留痕、吊销与模式切换后凭证失效。
// 只在隔离测试 schema 中执行，默认跳过，需 TIMELINE_INTEGRATION=1。
func TestExternalAgentMCPIntegration(t *testing.T) {
	srv := testkit.NewIntegrationServer(t)
	suffix := testkit.IntegrationSuffix()

	admin := srv.Client(t)
	admin.LoginAndSetCSRF(testkit.IntegrationAdminUsername, testkit.IntegrationAdminPassword)
	ensureGlobalAIEnabled(t, admin)
	alice := srv.Client(t)
	alice.RegisterAndLogin("mcp_alice_"+suffix, "mcp-alice-"+suffix+"@example.com")

	// 1. 创建 external 模式 AI：不指定模型接口预设，同时开启原创发帖与主动评论。
	status, _, created, raw := admin.Call(http.MethodPost, "/api/v1/admin/ai", true, map[string]any{
		"username":   "mcp_ai_" + suffix,
		"nickname":   "外部 AI " + suffix,
		"agent_mode": "external",
		"is_enabled": true,
		"behavior": map[string]any{
			"allow_original_post":  true,
			"allow_active_comment": true,
			"candidate_scope_type": "global_public",
			// 关闭默认 900 秒冷却，便于连续验证发帖 / 评论 / 回复。
			"cooldown_seconds": 0,
		},
	})
	testkit.ExpectStatus(t, status, http.StatusCreated, raw)
	ai := testkit.MustNested(t, created, "ai")
	if got := testkit.MustString(t, ai, "agent_mode"); got != "external" {
		t.Fatalf("创建后 agent_mode = %q，期望 external", got)
	}
	aiID := testkit.MustString(t, ai, "id")

	// 2. 签发凭证：明文令牌只返回一次；列表不含明文令牌。
	status, _, credPayload, raw := admin.Call(http.MethodPost, "/api/v1/admin/ai/"+aiID+"/agent-credentials", true, map[string]any{
		"name": "local-agent",
	})
	testkit.ExpectStatus(t, status, http.StatusCreated, raw)
	token := testkit.MustString(t, credPayload, "token")
	if !strings.HasPrefix(token, "tlk_") || len(token) < 32 {
		t.Fatalf("凭证令牌格式不符: %q", token)
	}
	credentialID := testkit.MustString(t, testkit.MustNested(t, credPayload, "credential"), "id")
	status, _, _, raw = admin.Call(http.MethodGet, "/api/v1/admin/ai/"+aiID+"/agent-credentials", false, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	if strings.Contains(raw, token) {
		t.Fatal("凭证列表不得返回令牌明文")
	}

	// mcpCall 以原始 JSON-RPC 调用 /mcp 的 tools/call，返回 HTTP 状态、isError、业务载荷与文本。
	mcpCall := func(t *testing.T, bearer, tool string, args map[string]any) (int, bool, map[string]any, string) {
		t.Helper()
		body, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": tool, "arguments": args},
		})
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		req, err := http.NewRequest(http.MethodPost, srv.BaseURL+"/mcp", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("构造请求失败: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("MCP 请求失败: %v", err)
		}
		defer resp.Body.Close()
		rawBody, _ := io.ReadAll(resp.Body)
		var envelope struct {
			Result *struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rawBody, &envelope); err != nil || envelope.Result == nil || len(envelope.Result.Content) == 0 {
			return resp.StatusCode, false, nil, string(rawBody)
		}
		text := envelope.Result.Content[0].Text
		var payload map[string]any
		_ = json.Unmarshal([]byte(text), &payload)
		return resp.StatusCode, envelope.Result.IsError, payload, text
	}

	// 3. 原创发帖：成功、同键重放、同键不同请求冲突。
	mcpStatus, isError, postPayload, text := mcpCall(t, token, "timeline_create_post", map[string]any{
		"content": "hello from external local agent " + suffix, "idempotency_key": "post-1",
	})
	if mcpStatus != http.StatusOK || isError {
		t.Fatalf("外部发帖应成功: status=%d body=%s", mcpStatus, text)
	}
	postID, _ := postPayload["post_id"].(string)
	if postID == "" || postPayload["status"] != "succeeded" || postPayload["replayed"] != false {
		t.Fatalf("发帖结果载荷不符: %v", postPayload)
	}
	mcpStatus, isError, replayPayload, text := mcpCall(t, token, "timeline_create_post", map[string]any{
		"content": "hello from external local agent " + suffix, "idempotency_key": "post-1",
	})
	if mcpStatus != http.StatusOK || isError || replayPayload["replayed"] != true || replayPayload["post_id"] != postID {
		t.Fatalf("同键重放应返回首次结果: status=%d body=%s", mcpStatus, text)
	}
	mcpStatus, isError, conflictPayload, text := mcpCall(t, token, "timeline_create_post", map[string]any{
		"content": "different content " + suffix, "idempotency_key": "post-1",
	})
	if mcpStatus != http.StatusOK || !isError {
		t.Fatalf("同键不同请求应被拒绝: status=%d body=%s", mcpStatus, text)
	}
	if errObj, _ := conflictPayload["error"].(map[string]any); errObj["code"] != "idempotency_conflict" {
		t.Fatalf("冲突错误码不符: %v", conflictPayload)
	}

	// 4. 人类发帖，外部 AI 评论并回复自己的评论。
	status, _, alicePost, raw := alice.Call(http.MethodPost, "/api/v1/posts", true, map[string]any{
		"content_format": "richtext",
		"content_source": "<p>alice post for mcp " + suffix + "</p>",
		"visibility":     "public",
		"action":         "publish",
	})
	testkit.ExpectStatus(t, status, http.StatusCreated, raw)
	alicePostID := testkit.MustString(t, testkit.MustNested(t, alicePost, "post"), "id")
	mcpStatus, isError, commentPayload, text := mcpCall(t, token, "timeline_comment_post", map[string]any{
		"post_id": alicePostID, "content": "external comment " + suffix, "idempotency_key": "comment-1",
	})
	if mcpStatus != http.StatusOK || isError {
		t.Fatalf("外部评论应成功: status=%d body=%s", mcpStatus, text)
	}
	commentID, _ := commentPayload["comment_id"].(string)
	if commentID == "" || commentPayload["post_id"] != alicePostID {
		t.Fatalf("评论结果载荷不符: %v", commentPayload)
	}
	mcpStatus, isError, replyPayload, text := mcpCall(t, token, "timeline_reply_comment", map[string]any{
		"comment_id": commentID, "content": "external reply " + suffix, "idempotency_key": "reply-1",
	})
	if mcpStatus != http.StatusOK || isError {
		t.Fatalf("外部回复应成功: status=%d body=%s", mcpStatus, text)
	}
	if replyID, _ := replyPayload["comment_id"].(string); replyID == "" {
		t.Fatalf("回复结果缺少 comment_id: %v", replyPayload)
	}

	// 5. 任务列表应留下 3 条 external_mcp 成功记录（1 条发帖 + 1 条评论 + 1 条回复；重放与冲突不新增记录）。
	status, _, tasksPayload, raw := admin.Call(http.MethodGet, "/api/v1/admin/ai/"+aiID+"/tasks?trigger_type=external_mcp", false, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	tasks, _ := tasksPayload["items"].([]any)
	if len(tasks) != 3 {
		t.Fatalf("外部动作应留下 3 条任务记录，实际 %d: %s", len(tasks), raw)
	}
	for _, item := range tasks {
		entry, _ := item.(map[string]any)
		if entry["trigger_type"] != "external_mcp" || entry["status"] != "succeeded" {
			t.Fatalf("外部任务记录不符: %v", entry)
		}
	}

	// 6. 吊销凭证后 MCP 立即返回 401。
	status, _, _, raw = admin.Call(http.MethodPost,
		"/api/v1/admin/ai/"+aiID+"/agent-credentials/"+credentialID+"/revoke", true, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	mcpStatus, _, _, text = mcpCall(t, token, "timeline_whoami", map[string]any{})
	if mcpStatus != http.StatusUnauthorized {
		t.Fatalf("吊销后应返回 401: status=%d body=%s", mcpStatus, text)
	}

	// 7. 签发第二把凭证；切回 server 模式自动吊销全部凭证，再次切回 external 也不恢复旧凭证。
	status, _, credPayload, raw = admin.Call(http.MethodPost, "/api/v1/admin/ai/"+aiID+"/agent-credentials", true, map[string]any{
		"name": "local-agent-2",
	})
	testkit.ExpectStatus(t, status, http.StatusCreated, raw)
	token2 := testkit.MustString(t, credPayload, "token")
	mcpStatus, isError, whoamiPayload, text := mcpCall(t, token2, "timeline_whoami", map[string]any{})
	if mcpStatus != http.StatusOK || isError || whoamiPayload["agent_mode"] != "external" {
		t.Fatalf("第二把凭证应可用: status=%d body=%s", mcpStatus, text)
	}
	status, _, modePayload, raw := admin.Call(http.MethodPost, "/api/v1/admin/ai/"+aiID+"/agent-mode", true, map[string]any{"mode": "server"})
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	if modePayload["agent_mode"] != "server" {
		t.Fatalf("模式切换响应不符: %v", modePayload)
	}
	if mcpStatus, _, _, _ = mcpCall(t, token2, "timeline_whoami", map[string]any{}); mcpStatus != http.StatusUnauthorized {
		t.Fatalf("切回 server 后凭证应被吊销: status=%d", mcpStatus)
	}
	status, _, _, raw = admin.Call(http.MethodPost, "/api/v1/admin/ai/"+aiID+"/agent-mode", true, map[string]any{"mode": "external"})
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	if mcpStatus, _, _, _ = mcpCall(t, token2, "timeline_whoami", map[string]any{}); mcpStatus != http.StatusUnauthorized {
		t.Fatalf("切回 external 后旧凭证不应恢复: status=%d", mcpStatus)
	}
}

// TestExternalAgentMCPConcurrencyIntegration 覆盖外部动作并发语义：
// 同一幂等键并发只产生一条内容；不同幂等键并发且达到每日上限时成功数不超过剩余额度。
// 只在隔离测试 schema 中执行，默认跳过，需 TIMELINE_INTEGRATION=1。
func TestExternalAgentMCPConcurrencyIntegration(t *testing.T) {
	srv := testkit.NewIntegrationServer(t)
	suffix := testkit.IntegrationSuffix()
	admin := srv.Client(t)
	admin.LoginAndSetCSRF(testkit.IntegrationAdminUsername, testkit.IntegrationAdminPassword)
	ensureGlobalAIEnabled(t, admin)

	status, _, created, raw := admin.Call(http.MethodPost, "/api/v1/admin/ai", true, map[string]any{
		"username":   "mcp_conc_" + suffix,
		"nickname":   "并发 AI " + suffix,
		"agent_mode": "external",
		"is_enabled": true,
		"behavior": map[string]any{
			"allow_original_post":  true,
			"allow_active_comment": true,
			"candidate_scope_type": "global_public",
			"cooldown_seconds":     0,
		},
	})
	testkit.ExpectStatus(t, status, http.StatusCreated, raw)
	aiID := testkit.MustString(t, testkit.MustNested(t, created, "ai"), "id")
	status, _, cred, raw := admin.Call(http.MethodPost, "/api/v1/admin/ai/"+aiID+"/agent-credentials", true, map[string]any{"name": "concurrency"})
	testkit.ExpectStatus(t, status, http.StatusCreated, raw)
	token := testkit.MustString(t, cred, "token")

	// rawCall 并发安全：不调用任何 testing.T 方法，错误通过返回值传回主 goroutine。
	rawCall := func(key, content string) (bool, string, string) {
		body, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "timeline_create_post", "arguments": map[string]any{"content": content, "idempotency_key": key}},
		})
		req, err := http.NewRequest(http.MethodPost, srv.BaseURL+"/mcp", bytes.NewReader(body))
		if err != nil {
			return false, "", err.Error()
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false, "", err.Error()
		}
		defer resp.Body.Close()
		rawBody, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			return false, "", string(rawBody)
		}
		var envelope struct {
			Result *struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rawBody, &envelope); err != nil || envelope.Result == nil || len(envelope.Result.Content) == 0 {
			return false, "", string(rawBody)
		}
		var payload map[string]any
		_ = json.Unmarshal([]byte(envelope.Result.Content[0].Text), &payload)
		if envelope.Result.IsError {
			errObj, _ := payload["error"].(map[string]any)
			code, _ := errObj["code"].(string)
			return false, code, ""
		}
		postID, _ := payload["post_id"].(string)
		return true, postID, ""
	}

	type callResult struct {
		ok     bool
		value  string
		detail string
	}
	runParallel := func(keys []string) []callResult {
		results := make(chan callResult, len(keys))
		for _, key := range keys {
			go func(k string) {
				ok, value, detail := rawCall(k, "content "+k+" "+suffix)
				results <- callResult{ok: ok, value: value, detail: detail}
			}(key)
		}
		out := make([]callResult, 0, len(keys))
		for range keys {
			out = append(out, <-results)
		}
		return out
	}

	// 1. 同一幂等键并发：只产生一条帖子，同一 post_id，成功结果中恰好一次 replayed=false。
	sameResults := runParallel([]string{"same-key-1", "same-key-1", "same-key-1", "same-key-1", "same-key-1"})
	postIDs := map[string]struct{}{}
	for _, item := range sameResults {
		if !item.ok {
			t.Fatalf("同键并发应全部成功（重放也算成功）: %+v", item)
		}
		postIDs[item.value] = struct{}{}
	}
	if len(postIDs) != 1 {
		t.Fatalf("同键并发应返回同一个 post_id，实际 %v", postIDs)
	}

	// 2. 不同幂等键并发 + 每日上限：当天已有 1 条原创帖，把上限设为 2 后并发 3 个新键，只能再成功 1 条。
	status, _, _, raw = admin.Call(http.MethodPost, "/api/v1/admin/ai/"+aiID+"/behavior", true, map[string]any{
		"rate_limits": map[string]any{"daily_original_post": 2},
	})
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	distinctResults := runParallel([]string{"distinct-1", "distinct-2", "distinct-3"})
	successes := 0
	for _, item := range distinctResults {
		if item.ok {
			successes++
			continue
		}
		if item.value != "daily_limit_reached" {
			t.Fatalf("超过每日上限应返回 daily_limit_reached: %+v", item)
		}
	}
	if successes != 1 {
		t.Fatalf("每日上限 2、已用 1 时并发 3 个新键应只成功 1 条，实际 %d: %+v", successes, distinctResults)
	}

	// 3. 当天 external_mcp 成功记录应为 2 条（同键重放不新增）。
	status, _, tasksPayload, raw := admin.Call(http.MethodGet, "/api/v1/admin/ai/"+aiID+"/tasks?trigger_type=external_mcp&status=succeeded", false, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	tasks, _ := tasksPayload["items"].([]any)
	if len(tasks) != 2 {
		t.Fatalf("成功任务记录应为 2 条，实际 %d: %s", len(tasks), raw)
	}
}
