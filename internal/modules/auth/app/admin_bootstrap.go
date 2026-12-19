package app

import (
	"context"

	"github.com/great-magician-01/timeline/internal/modules/auth/domain"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/model"
)

// 固定管理员账号的占位邮箱：users_identity_check 要求人类账号 email 非空；
// 使用保留的 .invalid 顶级域，避免与真实邮箱冲突。
const builtinAdminEmail = "admin@timeline.invalid"

// AdminInitResult 是启动初始化固定管理员账号的结果。
// Password 只在本次创建成功时返回给启动入口输出到控制台，绝不写入日志或数据库明文。
type AdminInitResult struct {
	Created         bool
	Username        string
	Password        string
	DemotedUsername string
}

// EnsureAdmin 在服务启动时确保固定管理员账号 admin 存在：
//   - 不存在：生成强随机密码（bcrypt 存储），在事务内获取 advisory lock 后复核，
//     将旧版首注册产生的超级管理员降级为普通用户，再创建 admin（role=admin、
//     is_super_admin=true、status=active），返回明文密码供控制台一次性输出；
//   - 已存在且为人类超级管理员：跳过，不重置密码（返回空密码）；
//   - 已存在但不是超级管理员（或为 AI 账号）：不静默提权/覆盖，返回内部错误提示人工处理。
//
// 并发多实例启动由 advisory lock + users_username_unique / users_single_super_admin 约束兜底。
func (s *Service) EnsureAdmin(ctx context.Context) (AdminInitResult, error) {
	if err := s.requireRepos(); err != nil {
		return AdminInitResult{}, err
	}
	if s.tx == nil || s.locks == nil || s.ids == nil {
		return AdminInitResult{}, apperr.Internal("auth 管理员初始化依赖未初始化")
	}

	existing, err := s.users.ByUsername(ctx, domain.AdminUsername)
	if err == nil {
		if !existing.IsAI && existing.Role == domain.RoleAdmin && existing.IsSuperAdmin {
			return AdminInitResult{Username: existing.Username}, nil
		}
		return AdminInitResult{}, apperr.Internal("admin 账号已被非超级管理员账号占用，无法自动初始化，请人工处理")
	}
	if !isNotFound(err) {
		return AdminInitResult{}, internal(err, "查询管理员账号失败")
	}

	password, err := domain.GenerateStrongPassword()
	if err != nil {
		return AdminInitResult{}, internal(err, "生成管理员初始密码失败")
	}
	passwordHash, err := domain.HashPassword(password)
	if err != nil {
		return AdminInitResult{}, internal(err, "生成管理员密码哈希失败")
	}
	userID, err := s.ids.Next()
	if err != nil {
		return AdminInitResult{}, internal(err, "生成管理员用户 ID 失败")
	}

	var result AdminInitResult
	err = s.tx.WithTx(ctx, func(txCtx context.Context) error {
		if err := s.locks.AcquireBootstrapLock(txCtx); err != nil {
			return internal(err, "获取管理员初始化锁失败")
		}
		// 锁内复核：另一实例可能已完成初始化。
		existing, err := s.users.ByUsername(txCtx, domain.AdminUsername)
		if err == nil {
			if !existing.IsAI && existing.Role == domain.RoleAdmin && existing.IsSuperAdmin {
				result = AdminInitResult{Username: existing.Username}
				return nil
			}
			return apperr.Internal("admin 账号已被非超级管理员账号占用，无法自动初始化，请人工处理")
		}
		if !isNotFound(err) {
			return internal(err, "复核管理员账号失败")
		}

		now := s.now()
		// 旧版首注册机制已移除：把遗留的超级管理员降级为普通用户，确保 admin 是唯一超管。
		legacy, err := s.users.FindSuperAdmin(txCtx)
		if err == nil {
			if err := s.users.DemoteSuperAdmin(txCtx, legacy.ID, now); err != nil {
				return internal(err, "降级旧超级管理员失败")
			}
			result.DemotedUsername = legacy.Username
		} else if !isNotFound(err) {
			return internal(err, "查询旧超级管理员失败")
		}

		role, isSuperAdmin := domain.RoleAdmin, true
		if err := domain.ValidateSuperAdminInvariant(role, isSuperAdmin, false); err != nil {
			return err
		}
		created := model.User{
			ID:           userID,
			Username:     domain.AdminUsername,
			Email:        builtinAdminEmail,
			PasswordHash: passwordHash,
			Nickname:     "管理员",
			Role:         role,
			IsSuperAdmin: isSuperAdmin,
			Status:       domain.StatusActive,
			TokenVersion: 1,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := s.users.Insert(txCtx, created); err != nil {
			return err
		}
		result.Created = true
		result.Username = created.Username
		result.Password = password
		return nil
	})
	if err != nil {
		return AdminInitResult{}, err
	}
	if result.Created {
		// 只记录账号名；密码明文只通过返回值交给启动入口输出到控制台，绝不写入日志文件。
		s.log.Info("已自动初始化固定管理员账号", "username", result.Username)
	}
	if result.DemotedUsername != "" {
		s.log.Warn("旧版超级管理员已降级为普通用户", "username", result.DemotedUsername)
	}
	return result, nil
}
