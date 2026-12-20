package server_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/great-magician-01/timeline/internal/testkit"
)

// TestAccessLogIntegration 覆盖数据库 IP 访问日志与管理端只读查询（0028）：
// 请求经中间件缓冲批量写入 access_logs、游客/普通用户不可访问管理接口、
// admin 可按 IP/方法/状态类/路径/用户筛选并看到登录用户摘要，以及 30 天保留期逻辑清理。
func TestAccessLogIntegration(t *testing.T) {
	srv := testkit.NewIntegrationServer(t)
	suffix := testkit.IntegrationShortSuffix()

	admin := srv.Client(t)
	admin.LoginAndSetCSRF(testkit.IntegrationAdminUsername, testkit.IntegrationAdminPassword)

	user := srv.Client(t)
	username := "al_" + suffix
	userObj := user.RegisterAndLogin(username, "al-"+suffix+"@example.com")
	userID := testkit.MustString(t, userObj, "id")

	guest := srv.Client(t)

	// ── 权限：游客 401，普通用户 403 ──
	status, _, _, raw := guest.Call(http.MethodGet, "/api/v1/admin/access-logs", false, nil)
	testkit.ExpectStatus(t, status, http.StatusUnauthorized, raw)
	status, _, _, raw = user.Call(http.MethodGet, "/api/v1/admin/access-logs", false, nil)
	testkit.ExpectStatus(t, status, http.StatusForbidden, raw)

	// ── 游客请求与登录请求：等待后台批量写入后可被管理端检索 ──
	status, guestHeaders, _, raw := guest.Call(http.MethodGet, "/api/v1/auth/config", false, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	guestRequestID := guestHeaders.Get("X-Request-ID")
	if guestRequestID == "" {
		t.Fatalf("响应缺少 X-Request-ID: %v", guestHeaders)
	}
	status, userHeaders, _, raw := user.Call(http.MethodGet, "/api/v1/auth/me", false, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	userRequestID := userHeaders.Get("X-Request-ID")
	if userRequestID == "" {
		t.Fatalf("登录请求响应缺少 X-Request-ID: %v", userHeaders)
	}
	// 选择命中 Login 策略且业务返回 404 的路由（会话已解析，日志带登录用户）。
	missingUser := "acl_missing_" + suffix
	missingPath := "/api/v1/users/" + missingUser
	status, missingHeaders, _, raw := user.Call(http.MethodGet, missingPath, false, nil)
	testkit.ExpectStatus(t, status, http.StatusNotFound, raw)
	missingRequestID := missingHeaders.Get("X-Request-ID")

	// findLog 轮询管理端列表直到出现指定 request_id（后台写入为异步批量）。
	findLog := func(query, requestID string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			status, _, payload, raw := admin.Call(http.MethodGet, "/api/v1/admin/access-logs?limit=50&"+query, false, nil)
			testkit.ExpectStatus(t, status, http.StatusOK, raw)
			items, _ := payload["items"].([]any)
			for _, entry := range items {
				item, _ := entry.(map[string]any)
				if item != nil && item["request_id"] == requestID {
					return item
				}
			}
			if time.Now().After(deadline) {
				t.Fatalf("未在访问日志中找到 request_id=%s（query=%s）: %s", requestID, query, raw)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	// 游客请求：user 字段省略（不伪造登录用户），IP/方法/路径/状态/耗时齐全。
	guestLog := findLog("path=/api/v1/auth/config&method=GET&status_class=2xx", guestRequestID)
	if guestLog["ip"] != "127.0.0.1" || guestLog["path"] != "/api/v1/auth/config" ||
		guestLog["method"] != http.MethodGet || guestLog["status"] != float64(http.StatusOK) {
		t.Fatalf("游客访问日志字段不符: %#v", guestLog)
	}
	if _, exists := guestLog["user"]; exists {
		t.Fatalf("未登录请求不应返回 user 摘要: %#v", guestLog)
	}
	if _, ok := guestLog["latency_ms"].(float64); !ok {
		t.Fatalf("访问日志缺少 latency_ms: %#v", guestLog)
	}
	if created, _ := guestLog["created_at"].(string); created == "" {
		t.Fatalf("访问日志缺少 created_at: %#v", guestLog)
	}

	// 登录请求：可按用户名筛选并返回用户摘要。
	userLog := findLog("path=/api/v1/auth/me&user="+username, userRequestID)
	userSummary, _ := userLog["user"].(map[string]any)
	if userSummary == nil || userSummary["id"] != userID || userSummary["username"] != username {
		t.Fatalf("登录访问日志用户摘要不符: %#v", userLog)
	}

	// 4xx 状态类过滤。
	missingLog := findLog("path="+missingUser+"&status_class=4xx&user="+username, missingRequestID)
	if missingLog["status"] != float64(http.StatusNotFound) {
		t.Fatalf("4xx 过滤结果状态不符: %#v", missingLog)
	}

	// 非法过滤条件在触库前返回 400 invalid_request。
	for _, query := range []string{"status_class=6xx", "method=TRACE", "limit=0"} {
		status, _, payload, raw := admin.Call(http.MethodGet, "/api/v1/admin/access-logs?"+query, false, nil)
		testkit.ExpectStatus(t, status, http.StatusBadRequest, raw)
		if code := testkit.ErrorCode(payload); code != "invalid_request" {
			t.Fatalf("query=%s 错误码 = %q，期望 invalid_request: %s", query, code, raw)
		}
	}

	// ── 30 天保留期清理：只逻辑删除超期行，管理端不再返回，30 天内保留 ──
	now := srv.Clock.Now()
	oldID := mustNextID(t, srv)
	boundaryID := mustNextID(t, srv)
	recentID := mustNextID(t, srv)
	cleanupPath := "/acl-cleanup-" + suffix
	// 30 天前稍早（应清理）、30 天边界内 1 分钟（应保留）、1 天前（应保留）。
	if _, err := srv.Pool.Exec(context.Background(), `
		INSERT INTO access_logs (id, ip, method, path, status, latency_ms, user_id, request_id, is_deleted, created_at)
		VALUES ($1, '203.0.113.50', 'GET', $2, 200, 1, NULL, 'old-acl', FALSE, $3),
		       ($4, '203.0.113.52', 'GET', $2, 200, 1, NULL, 'boundary-acl', FALSE, $5),
		       ($6, '203.0.113.51', 'GET', $2, 200, 1, NULL, 'recent-acl', FALSE, $7)`,
		oldID, cleanupPath, now.Add(-30*24*time.Hour-time.Minute),
		boundaryID, now.Add(-30*24*time.Hour+time.Minute),
		recentID, now.Add(-24*time.Hour)); err != nil {
		t.Fatalf("写入保留期测试访问日志失败: %v", err)
	}
	removed, err := srv.AccessLog.CleanupExpired(context.Background(), now)
	if err != nil {
		t.Fatalf("CleanupExpired 失败: %v", err)
	}
	if removed < 1 {
		t.Fatalf("应至少逻辑删除预置的超期记录，实际 removed=%d", removed)
	}
	deletedOf := func(id int64) bool {
		t.Helper()
		var deleted bool
		if err := srv.Pool.QueryRow(context.Background(),
			"SELECT is_deleted FROM access_logs WHERE id = $1", id).Scan(&deleted); err != nil {
			t.Fatalf("读取访问日志行 %d 失败: %v", id, err)
		}
		return deleted
	}
	if oldDeleted, boundaryDeleted, recentDeleted := deletedOf(oldID), deletedOf(boundaryID), deletedOf(recentID); !oldDeleted || boundaryDeleted || recentDeleted {
		t.Fatalf("保留期清理结果不符: old_deleted=%v boundary_deleted=%v recent_deleted=%v", oldDeleted, boundaryDeleted, recentDeleted)
	}
	status, _, payload, raw := admin.Call(http.MethodGet, "/api/v1/admin/access-logs?path="+cleanupPath, false, nil)
	testkit.ExpectStatus(t, status, http.StatusOK, raw)
	items, _ := payload["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("清理后列表应只剩 2 条保留期内日志（边界内 + 近期），实际 %d 条: %s", len(items), raw)
	}
	ids := map[string]bool{}
	for _, entry := range items {
		if item, _ := entry.(map[string]any); item != nil {
			ids[testkit.MustString(t, item, "request_id")] = true
		}
	}
	if !ids["boundary-acl"] || !ids["recent-acl"] || ids["old-acl"] {
		t.Fatalf("清理后列表内容不符: %s", raw)
	}
}

func mustNextID(t *testing.T, srv *testkit.Server) int64 {
	t.Helper()
	id, err := srv.IDs.Next()
	if err != nil {
		t.Fatalf("生成雪花 ID 失败: %v", err)
	}
	return id
}
