package app

import (
	"context"
	"testing"

	"github.com/great-magician-01/timeline/internal/modules/auth/domain"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
	"github.com/great-magician-01/timeline/internal/shared/model"
)

func TestEnsureAdminCreatesAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	svc, users, _, _, _ := newTestService(t, true)

	result, err := svc.EnsureAdmin(ctx)
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if !result.Created || result.Username != domain.AdminUsername || result.Password == "" {
		t.Fatalf("首次初始化结果不符: %+v", result)
	}
	if err := domain.ValidatePassword(result.Password); err != nil {
		t.Fatalf("初始密码必须满足密码策略: %v", err)
	}
	if len(result.Password) != 32 {
		t.Fatalf("初始密码长度 = %d，期望 32", len(result.Password))
	}
	created, err := users.ByUsername(ctx, domain.AdminUsername)
	if err != nil {
		t.Fatalf("读取已创建 admin 失败: %v", err)
	}
	if created.Role != model.RoleAdmin || !created.IsSuperAdmin || created.Status != model.StatusActive || created.IsAI {
		t.Fatalf("admin 账号字段不符: %+v", created)
	}
	if created.Email != builtinAdminEmail || created.Nickname != "管理员" || created.TokenVersion != 1 {
		t.Fatalf("admin 账号默认字段不符: %+v", created)
	}
	if created.PasswordHash == "" || created.PasswordHash == result.Password || !domain.PasswordMatches(created.PasswordHash, result.Password) {
		t.Fatal("admin 密码必须只保存 bcrypt 哈希且与返回的随机密码匹配")
	}
	if supers, _ := users.CountSuperAdmins(ctx); supers != 1 {
		t.Fatalf("超级管理员数 = %d，期望 1", supers)
	}

	again, err := svc.EnsureAdmin(ctx)
	if err != nil {
		t.Fatalf("重复 EnsureAdmin: %v", err)
	}
	if again.Created || again.Password != "" || again.Username != domain.AdminUsername {
		t.Fatalf("重复调用不应重置密码或返回新密码: %+v", again)
	}
	reloaded, _ := users.ByID(ctx, created.ID)
	if reloaded.PasswordHash != created.PasswordHash {
		t.Fatal("重复调用不得修改已有 admin 密码")
	}
}

func TestEnsureAdminDemotesLegacySuperAdmin(t *testing.T) {
	ctx := context.Background()
	svc, users, _, _, _ := newTestService(t, true)
	legacy := mustCreateUser(t, users, model.User{
		ID: 50, Username: "legacy_root", Role: model.RoleAdmin, IsSuperAdmin: true,
	})

	result, err := svc.EnsureAdmin(ctx)
	if err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	if !result.Created || result.DemotedUsername != "legacy_root" {
		t.Fatalf("旧超管降级结果不符: %+v", result)
	}
	legacyAfter, _ := users.ByID(ctx, legacy.ID)
	if legacyAfter.Role != model.RoleUser || legacyAfter.IsSuperAdmin {
		t.Fatalf("旧版首注册超管应降级为普通用户: %+v", legacyAfter)
	}
	admin, _ := users.ByUsername(ctx, domain.AdminUsername)
	if !admin.IsSuperAdmin || admin.Role != model.RoleAdmin {
		t.Fatalf("admin 应成为唯一超管: %+v", admin)
	}
	if supers, _ := users.CountSuperAdmins(ctx); supers != 1 {
		t.Fatalf("超级管理员数 = %d，期望 1", supers)
	}
}

func TestEnsureAdminExistingAdminBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("已存在超管 admin 时跳过且不改密码", func(t *testing.T) {
		svc, users, _, _, _ := newTestService(t, true)
		existing := mustCreateUser(t, users, model.User{
			ID: 1, Username: "admin", Email: "admin@example.com",
			PasswordHash: "existing-hash", Role: model.RoleAdmin, IsSuperAdmin: true,
		})
		result, err := svc.EnsureAdmin(ctx)
		if err != nil {
			t.Fatalf("EnsureAdmin: %v", err)
		}
		if result.Created || result.Password != "" || result.Username != "admin" {
			t.Fatalf("已存在 admin 应跳过且不返回密码: %+v", result)
		}
		stored, _ := users.ByID(ctx, existing.ID)
		if stored.PasswordHash != "existing-hash" {
			t.Fatal("已存在 admin 的密码不得被重置")
		}
	})

	t.Run("admin 被普通用户占用时不静默提权", func(t *testing.T) {
		svc, users, _, _, _ := newTestService(t, true)
		squatter := mustCreateUser(t, users, model.User{ID: 1, Username: "Admin", Role: model.RoleUser})
		if _, err := svc.EnsureAdmin(ctx); !apperr.IsKind(err, apperr.KindInternal) {
			t.Fatalf("被占用时应返回 Internal，实际: %v", err)
		}
		stored, _ := users.ByID(ctx, squatter.ID)
		if stored.Role != model.RoleUser || stored.IsSuperAdmin {
			t.Fatalf("不得提升已占用 admin 用户名的账号: %+v", stored)
		}
		if supers, _ := users.CountSuperAdmins(ctx); supers != 0 {
			t.Fatalf("不应产生超管，实际 %d", supers)
		}
	})

	t.Run("admin 被 AI 账号占用时失败", func(t *testing.T) {
		svc, users, _, _, _ := newTestService(t, true)
		mustCreateUser(t, users, model.User{ID: 1, Username: "admin", IsAI: true})
		if _, err := svc.EnsureAdmin(ctx); !apperr.IsKind(err, apperr.KindInternal) {
			t.Fatalf("AI 占用 admin 时应返回 Internal，实际: %v", err)
		}
	})
}

func TestEnsureAdminDependencyAndErrorGuards(t *testing.T) {
	ctx := context.Background()
	if _, err := (&Service{}).EnsureAdmin(ctx); !apperr.IsKind(err, apperr.KindInternal) {
		t.Fatalf("缺少仓储应返回 Internal，实际: %v", err)
	}

	svc, users, sessions, _, _ := newTestService(t, true)
	for name, mutate := range map[string]func(*Service){
		"缺少事务管理器":   func(s *Service) { s.tx = nil },
		"缺少初始化锁":    func(s *Service) { s.locks = nil },
		"缺少 ID 生成器": func(s *Service) { s.ids = nil },
	} {
		t.Run(name, func(t *testing.T) {
			broken := &Service{users: users, sessions: sessions, tx: svc.tx, locks: svc.locks, ids: svc.ids, clock: svc.clock, log: svc.log}
			mutate(broken)
			if _, err := broken.EnsureAdmin(ctx); !apperr.IsKind(err, apperr.KindInternal) {
				t.Fatalf("应返回 Internal，实际: %v", err)
			}
		})
	}

	t.Run("初始化锁失败", func(t *testing.T) {
		svc.locks = failingLocker{}
		t.Cleanup(func() { svc.locks = fakeLocker{} })
		if _, err := svc.EnsureAdmin(ctx); !apperr.IsKind(err, apperr.KindInternal) {
			t.Fatalf("锁失败应返回 Internal，实际: %v", err)
		}
	})

	t.Run("ID 生成失败", func(t *testing.T) {
		svc.ids = failingIDs{}
		t.Cleanup(func() { svc.ids = &fakeIDs{} })
		if _, err := svc.EnsureAdmin(ctx); !apperr.IsKind(err, apperr.KindInternal) {
			t.Fatalf("ID 失败应返回 Internal，实际: %v", err)
		}
	})
}

func TestGetUserByUsernameHidesPendingAndRejected(t *testing.T) {
	ctx := context.Background()
	svc, users, _, _, _ := newTestService(t, true)
	active := mustCreateUser(t, users, model.User{ID: 1, Username: "active_user"})
	pending := mustCreateUser(t, users, model.User{ID: 2, Username: "pending_user", Status: model.StatusPending})
	rejected := mustCreateUser(t, users, model.User{ID: 3, Username: "rejected_user", Status: model.StatusRejected})

	got, err := svc.GetUserByUsername(ctx, active.Username)
	if err != nil || got.ID != active.ID {
		t.Fatalf("active 用户应按用户名可见: %+v err=%v", got, err)
	}
	for _, hidden := range []model.User{pending, rejected} {
		if _, err := svc.GetUserByUsername(ctx, hidden.Username); !apperr.IsKind(err, apperr.KindNotFound) {
			t.Fatalf("状态 %s 账号按用户名读取应返回 NotFound，实际: %v", hidden.Status, err)
		}
		// 按 ID 的内部读取仍可用（管理端/审计等依赖）。
		if byID, err := svc.GetUser(ctx, hidden.ID); err != nil || byID.ID != hidden.ID {
			t.Fatalf("按 ID 内部读取应保留: %+v err=%v", byID, err)
		}
	}
}

func TestSetUserStatusRejectsPendingAndRejected(t *testing.T) {
	ctx := context.Background()
	svc, users, _, _, clk := newTestService(t, true)
	admin := mustCreateUser(t, users, model.User{ID: 1, Username: "mod", Role: model.RoleAdmin})
	for _, status := range []string{model.StatusPending, model.StatusRejected} {
		target := mustCreateUser(t, users, model.User{ID: 5, Username: "target_" + status, Status: status})
		if _, err := svc.SetUserStatus(ctx, contracts.UserStatusInput{
			ActorID: admin.ID, TargetID: target.ID, Suspend: true, At: clk.Now(),
		}); !apperr.IsKind(err, apperr.KindValidation) {
			t.Fatalf("状态 %s 不应允许停用，实际: %v", status, err)
		}
	}
}

func TestReviewRegistrationFlow(t *testing.T) {
	ctx := context.Background()
	svc, users, _, audit, clk := newTestService(t, true)
	admin := mustCreateUser(t, users, model.User{ID: 1, Username: "mod", Role: model.RoleAdmin})
	pending := mustCreateUser(t, users, model.User{ID: 2, Username: "applicant", Status: model.StatusPending})
	now := clk.Now()

	updated, err := svc.ReviewRegistration(ctx, contracts.UserReviewInput{
		ActorID: admin.ID, TargetID: pending.ID, Approve: true, At: now,
	})
	if err != nil {
		t.Fatalf("审核通过失败: %v", err)
	}
	if updated.Status != model.StatusActive {
		t.Fatalf("通过后状态 = %q，期望 active", updated.Status)
	}
	stored, _ := users.ByID(ctx, pending.ID)
	if stored.Status != model.StatusActive {
		t.Fatalf("仓储中状态 = %q，期望 active", stored.Status)
	}
	if len(audit.entries) != 1 || audit.entries[0].Action != contracts.AuditActionUserApprove ||
		audit.entries[0].AdminID != admin.ID || audit.entries[0].TargetID == nil || *audit.entries[0].TargetID != pending.ID {
		t.Fatalf("审核通过审计不符: %+v", audit.entries)
	}

	_, err = svc.ReviewRegistration(ctx, contracts.UserReviewInput{
		ActorID: admin.ID, TargetID: pending.ID, Approve: true, At: now,
	})
	if appErr, ok := apperr.AsKind(err); !ok || appErr.Kind != apperr.KindConflict || appErr.Code != "invalid_state" {
		t.Fatalf("非待审核账号再次审核应返回 409 invalid_state，实际: %v", err)
	}
	if len(audit.entries) != 1 {
		t.Fatalf("失败审核不应写审计: %+v", audit.entries)
	}

	pending2 := mustCreateUser(t, users, model.User{ID: 3, Username: "applicant2", Status: model.StatusPending})
	rejected, err := svc.ReviewRegistration(ctx, contracts.UserReviewInput{
		ActorID: admin.ID, TargetID: pending2.ID, Approve: false, At: now,
	})
	if err != nil {
		t.Fatalf("审核拒绝失败: %v", err)
	}
	if rejected.Status != model.StatusRejected {
		t.Fatalf("拒绝后状态 = %q，期望 rejected", rejected.Status)
	}
	if len(audit.entries) != 2 || audit.entries[1].Action != contracts.AuditActionUserReject {
		t.Fatalf("审核拒绝审计不符: %+v", audit.entries)
	}

	plain := mustCreateUser(t, users, model.User{ID: 10, Username: "plain"})
	pending3 := mustCreateUser(t, users, model.User{ID: 11, Username: "applicant3", Status: model.StatusPending})
	if _, err := svc.ReviewRegistration(ctx, contracts.UserReviewInput{
		ActorID: plain.ID, TargetID: pending3.ID, Approve: true, At: now,
	}); !apperr.IsKind(err, apperr.KindForbidden) {
		t.Fatalf("非管理员审核应返回 Forbidden，实际: %v", err)
	}

	aiPending := mustCreateUser(t, users, model.User{
		ID: 12, Username: "ai_pending", IsAI: true, Role: model.RoleUser, Status: model.StatusPending,
	})
	if _, err := svc.ReviewRegistration(ctx, contracts.UserReviewInput{
		ActorID: admin.ID, TargetID: aiPending.ID, Approve: true, At: now,
	}); !apperr.IsKind(err, apperr.KindValidation) {
		t.Fatalf("AI 账号不参与审核，应返回 Validation，实际: %v", err)
	}
	if _, err := (&Service{users: users, sessions: newFakeSessionRepo(users)}).ReviewRegistration(ctx, contracts.UserReviewInput{
		ActorID: admin.ID, TargetID: pending3.ID, Approve: true, At: now,
	}); !apperr.IsKind(err, apperr.KindInternal) {
		t.Fatalf("事务未装配应返回 Internal，实际: %v", err)
	}
}
