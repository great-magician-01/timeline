package server_test

// 固定管理员启动初始化与注册审核的隔离集成测试。
//
// 每个子测试使用一次性空库 schema（跑完全部迁移后启动完整 HTTP 服务），
// 通过 App.Bootstrap 触发启动初始化，验证 admin 账号自动创建、注册 pending 审核流程、
// 旧版首注册超管降级与保留用户名保护。

import (
	"context"
	"net/http"
	"testing"

	"github.com/great-magician-01/timeline/internal/modules/auth/domain"
	"github.com/great-magician-01/timeline/internal/shared/model"
	"github.com/great-magician-01/timeline/internal/testkit"
)

func TestAdminBootstrapIntegration(t *testing.T) {
	t.Run("空库启动自动初始化 admin 超管且只创建一次", func(t *testing.T) {
		srv := testkit.NewIsolatedServer(t, "adminboot")
		ctx := context.Background()

		report := srv.App.Bootstrap(ctx)
		if !report.Created || report.Username != domain.AdminUsername || report.Password == "" {
			t.Fatalf("首次启动应创建 admin：%+v", report)
		}
		if err := domain.ValidatePassword(report.Password); err != nil {
			t.Fatalf("随机初始密码应满足密码策略: %v", err)
		}
		again := srv.App.Bootstrap(ctx)
		if again.Created || again.Password != "" {
			t.Fatalf("再次启动不应重置 admin 密码：%+v", again)
		}

		var role, status, passwordHash string
		var isSuper bool
		if err := srv.Pool.QueryRow(ctx,
			`SELECT role, is_super_admin, status, password_hash FROM users WHERE LOWER(username) = 'admin'`).
			Scan(&role, &isSuper, &status, &passwordHash); err != nil {
			t.Fatalf("读取 admin 账号失败: %v", err)
		}
		if role != model.RoleAdmin || !isSuper || status != model.StatusActive {
			t.Fatalf("admin 数据库字段不符: role=%s super=%v status=%s", role, isSuper, status)
		}
		if passwordHash == report.Password || !domain.PasswordMatches(passwordHash, report.Password) {
			t.Fatal("admin 必须只保存 bcrypt 哈希且与返回的随机密码匹配")
		}
		var superAdmins int
		if err := srv.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_super_admin`).Scan(&superAdmins); err != nil {
			t.Fatalf("统计超管失败: %v", err)
		}
		if superAdmins != 1 {
			t.Fatalf("超级管理员数 = %d，期望 1", superAdmins)
		}

		admin := srv.Client(t)
		admin.LoginAndSetCSRF(domain.AdminUsername, report.Password)
		statusCode, _, payload, raw := admin.Call(http.MethodGet, "/api/v1/auth/me", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)
		me := testkit.MustUser(t, payload)
		if me["role"] != model.RoleAdmin || me["is_super_admin"] != true {
			t.Fatalf("admin 登录后应返回超管私有资料: %s", raw)
		}
		statusCode, _, _, raw = admin.Call(http.MethodGet, "/api/v1/admin/users", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)

		// 公开资料不暴露 is_super_admin：未登录 401，登录后的其他用户可读且不含该字段。
		guest := srv.Client(t)
		statusCode, _, _, raw = guest.Call(http.MethodGet, "/api/v1/users/admin", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusUnauthorized, raw)
		viewer := srv.Client(t)
		viewer.RegisterAndLogin("profile_viewer", "profile-viewer@example.com")
		statusCode, _, payload, raw = viewer.Call(http.MethodGet, "/api/v1/users/admin", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)
		if publicUser, ok := payload["user"].(map[string]any); ok {
			if _, exists := publicUser["is_super_admin"]; exists {
				t.Fatalf("公开资料不应返回 is_super_admin: %s", raw)
			}
		}
	})

	t.Run("注册需管理员审核通过后才生效", func(t *testing.T) {
		srv := testkit.NewIsolatedServer(t, "adminreview")
		ctx := context.Background()
		report := srv.App.Bootstrap(ctx)
		admin := srv.Client(t)
		admin.LoginAndSetCSRF(report.Username, report.Password)

		applicant := srv.Client(t)
		statusCode, _, payload, raw := applicant.Register("review_user", "review@example.com", testkit.DefaultUserPassword)
		testkit.ExpectStatus(t, statusCode, http.StatusCreated, raw)
		user := testkit.MustUser(t, payload)
		if user["status"] != model.StatusPending || user["role"] != model.RoleUser {
			t.Fatalf("注册后应为待审核普通用户: %s", raw)
		}
		if _, exists := user["is_super_admin"]; exists {
			t.Fatalf("注册账号响应不应包含 is_super_admin: %s", raw)
		}
		applicantID := testkit.MustString(t, user, "id")

		// 游客一律 401；待审核账号对其他登录用户的主页与子路由均不可见（404），不能泄露存在性。
		guest := srv.Client(t)
		statusCode, _, _, raw = guest.Call(http.MethodGet, "/api/v1/users/review_user", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusUnauthorized, raw)
		statusCode, _, _, raw = admin.Call(http.MethodGet, "/api/v1/users/review_user", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusNotFound, raw)
		statusCode, _, _, raw = admin.Call(http.MethodGet, "/api/v1/users/review_user/posts", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusNotFound, raw)
		statusCode, _, _, raw = admin.Call(http.MethodGet, "/api/v1/users/review_user/followers", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusNotFound, raw)

		// 审核前不能登录。
		statusCode, _, payload, raw = applicant.Login("review_user", testkit.DefaultUserPassword)
		testkit.ExpectStatus(t, statusCode, http.StatusForbidden, raw)
		if code := testkit.ErrorCode(payload); code != "account_pending" {
			t.Fatalf("待审核账号登录应返回 account_pending，实际 %q: %s", code, raw)
		}

		// 管理后台按待审核筛选能查到。
		statusCode, _, payload, raw = admin.Call(http.MethodGet, "/api/v1/admin/users?status=pending", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)
		if !testkit.ListContains(payload, "id", applicantID) {
			t.Fatalf("待审核列表缺少新注册账号: %s", raw)
		}

		// 管理员通过审核后账号生效。
		statusCode, _, payload, raw = admin.Call(http.MethodPost,
			"/api/v1/admin/users/"+applicantID+"/approve", true, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)
		if approved := testkit.MustUser(t, payload); approved["status"] != model.StatusActive {
			t.Fatalf("审核通过后状态应为 active: %s", raw)
		}
		// 重复审核返回 409 invalid_state。
		statusCode, _, payload, raw = admin.Call(http.MethodPost,
			"/api/v1/admin/users/"+applicantID+"/approve", true, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusConflict, raw)
		if code := testkit.ErrorCode(payload); code != "invalid_state" {
			t.Fatalf("重复审核应返回 invalid_state，实际 %q: %s", code, raw)
		}
		applicant.LoginAndSetCSRF("review_user", testkit.DefaultUserPassword)
		statusCode, _, _, raw = guest.Call(http.MethodGet, "/api/v1/users/review_user", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusUnauthorized, raw)
		statusCode, _, _, raw = applicant.Call(http.MethodGet, "/api/v1/users/review_user", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)

		// 审计记录可按动作筛选。
		statusCode, _, payload, raw = admin.Call(http.MethodGet, "/api/v1/admin/audit-logs?action_type=user_approve", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)
		if !testkit.ListContains(payload, "action_type", "user_approve") {
			t.Fatalf("审计日志缺少 user_approve: %s", raw)
		}

		// 拒绝流程：拒绝后状态 rejected、不能登录、不能再次通过。
		rejectedClient := srv.Client(t)
		statusCode, _, payload, raw = rejectedClient.Register("reject_user", "reject@example.com", testkit.DefaultUserPassword)
		testkit.ExpectStatus(t, statusCode, http.StatusCreated, raw)
		rejectedID := testkit.MustString(t, testkit.MustUser(t, payload), "id")
		statusCode, _, payload, raw = admin.Call(http.MethodPost,
			"/api/v1/admin/users/"+rejectedID+"/reject", true, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)
		if rejected := testkit.MustUser(t, payload); rejected["status"] != model.StatusRejected {
			t.Fatalf("拒绝后状态应为 rejected: %s", raw)
		}
		statusCode, _, payload, raw = rejectedClient.Login("reject_user", testkit.DefaultUserPassword)
		testkit.ExpectStatus(t, statusCode, http.StatusForbidden, raw)
		if code := testkit.ErrorCode(payload); code != "account_rejected" {
			t.Fatalf("已拒绝账号登录应返回 account_rejected，实际 %q: %s", code, raw)
		}
		statusCode, _, _, raw = admin.Call(http.MethodPost,
			"/api/v1/admin/users/"+rejectedID+"/approve", true, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusConflict, raw)
		statusCode, _, payload, raw = admin.Call(http.MethodGet, "/api/v1/admin/audit-logs?action_type=user_reject", false, nil)
		testkit.ExpectStatus(t, statusCode, http.StatusOK, raw)
		if !testkit.ListContains(payload, "action_type", "user_reject") {
			t.Fatalf("审计日志缺少 user_reject: %s", raw)
		}
	})

	t.Run("关闭注册开关时空库也拒绝注册且 admin 用户名保留", func(t *testing.T) {
		srv := testkit.NewIsolatedServer(t, "adminclosed")
		ctx := context.Background()
		if _, err := srv.Pool.Exec(ctx, `
			INSERT INTO system_settings (key, value, updated_at)
			VALUES ('registration.enabled', 'false'::jsonb, $1)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at`,
			srv.Clock.Now()); err != nil {
			t.Fatalf("关闭测试注册开关失败: %v", err)
		}
		guest := srv.Client(t)
		statusCode, _, payload, raw := guest.Register("closed_user", "closed@example.com", testkit.DefaultUserPassword)
		testkit.ExpectStatus(t, statusCode, http.StatusForbidden, raw)
		if code := testkit.ErrorCode(payload); code != "forbidden" {
			t.Fatalf("关闭注册应返回 forbidden，实际 %q: %s", code, raw)
		}

		if _, err := srv.Pool.Exec(ctx,
			`UPDATE system_settings SET value = 'true'::jsonb, updated_at = $1 WHERE key = 'registration.enabled'`,
			srv.Clock.Now()); err != nil {
			t.Fatalf("开启测试注册开关失败: %v", err)
		}
		statusCode, _, payload, raw = guest.Register("Admin", "admin2@example.com", testkit.DefaultUserPassword)
		testkit.ExpectStatus(t, statusCode, http.StatusBadRequest, raw)
		if code := testkit.ErrorCode(payload); code != "validation_failed" {
			t.Fatalf("保留用户名应返回 validation_failed，实际 %q: %s", code, raw)
		}
	})

	t.Run("旧版首注册超管在 admin 初始化时降级", func(t *testing.T) {
		srv := testkit.NewIsolatedServer(t, "adminlegacy")
		ctx := context.Background()
		insertTestUser(t, srv, "legacy_root", "legacy@example.com", model.RoleAdmin, true, model.StatusActive)

		report := srv.App.Bootstrap(ctx)
		if !report.Created || report.DemotedUsername != "legacy_root" {
			t.Fatalf("应创建 admin 并降级旧超管：%+v", report)
		}
		var role, status string
		var isSuper bool
		if err := srv.Pool.QueryRow(ctx,
			`SELECT role, is_super_admin, status FROM users WHERE username = 'legacy_root'`).
			Scan(&role, &isSuper, &status); err != nil {
			t.Fatalf("读取旧超管失败: %v", err)
		}
		if role != model.RoleUser || isSuper {
			t.Fatalf("旧超管应降级为普通用户: role=%s super=%v", role, isSuper)
		}
		var superAdmins int
		if err := srv.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_super_admin`).Scan(&superAdmins); err != nil {
			t.Fatalf("统计超管失败: %v", err)
		}
		if superAdmins != 1 {
			t.Fatalf("超级管理员数 = %d，期望 1", superAdmins)
		}
	})

	t.Run("admin 用户名被普通用户占用时不静默提权", func(t *testing.T) {
		srv := testkit.NewIsolatedServer(t, "adminoccupied")
		ctx := context.Background()
		insertTestUser(t, srv, "admin", "real-admin@example.com", model.RoleUser, false, model.StatusActive)

		report := srv.App.Bootstrap(ctx)
		if report.Created || report.Password != "" {
			t.Fatalf("用户名被占用时不应返回新凭据: %+v", report)
		}
		var role, status string
		var isSuper bool
		if err := srv.Pool.QueryRow(ctx,
			`SELECT role, is_super_admin, status FROM users WHERE username = 'admin'`).
			Scan(&role, &isSuper, &status); err != nil {
			t.Fatalf("读取 admin 占用账号失败: %v", err)
		}
		if role != model.RoleUser || isSuper {
			t.Fatalf("不得静默提权被占用的 admin 账号: role=%s super=%v", role, isSuper)
		}
		var superAdmins int
		if err := srv.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_super_admin`).Scan(&superAdmins); err != nil {
			t.Fatalf("统计超管失败: %v", err)
		}
		if superAdmins != 0 {
			t.Fatalf("不应产生超级管理员，实际 %d", superAdmins)
		}
	})
}

// insertTestUser 直接写库准备固定账号（仅用于启动初始化场景的测试准备）。
func insertTestUser(t *testing.T, srv *testkit.Server, username, email, role string, super bool, status string) int64 {
	t.Helper()
	id, err := srv.IDs.Next()
	if err != nil {
		t.Fatalf("生成测试用户 ID 失败: %v", err)
	}
	hash, err := domain.HashPassword(testkit.DefaultUserPassword)
	if err != nil {
		t.Fatalf("生成测试密码哈希失败: %v", err)
	}
	now := srv.Clock.Now()
	if _, err := srv.Pool.Exec(context.Background(), `
		INSERT INTO users (id, username, email, password_hash, nickname, role, is_super_admin,
			is_ai, status, require_follow_approval, token_version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $2, $5, $6, FALSE, $7, FALSE, 1, $8, $8)`,
		id, username, email, hash, role, super, status, now); err != nil {
		t.Fatalf("插入测试用户 %s 失败: %v", username, err)
	}
	return id
}
