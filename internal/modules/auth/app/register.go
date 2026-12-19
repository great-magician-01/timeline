package app

import (
	"context"

	"github.com/great-magician-01/timeline/internal/modules/auth/domain"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/model"
)

// RegisterInput 是注册用例输入；IP 由 http 层传入，用于按 IP 限频。
type RegisterInput struct {
	Username string
	Email    string
	Password string
	IP       string
}

// Register 注册账号（待管理员审核）：IP 限频 → 校验 → 注册开关校验 → bcrypt（事务外）
// → INSERT。新账号固定为普通用户 role=user、status=pending，管理员审核通过后才生效；
// 不自动登录、不创建会话。固定管理员账号由启动时 EnsureAdmin 自动初始化，
// 不再由空库首注册产生超管。
func (s *Service) Register(ctx context.Context, in RegisterInput) (model.User, error) {
	if err := s.requireRepos(); err != nil {
		return model.User{}, err
	}
	if s.ids == nil {
		return model.User{}, apperr.Internal("auth 注册依赖未初始化")
	}
	if ok, retry := s.registerLimiter.Consume("ip:" + in.IP); !ok {
		return model.User{}, rateLimited(retry)
	}

	normalized, details := domain.NormalizeRegistration(domain.RegisterInput{
		Username: in.Username,
		Email:    in.Email,
		Password: in.Password,
	})
	if details != nil {
		return model.User{}, apperr.Validation("请检查注册信息").WithDetails(details)
	}

	settings, err := s.settingsSnapshot(ctx)
	if err != nil {
		return model.User{}, internal(err, "读取注册开关失败")
	}
	if !settings.RegistrationEnabled {
		return model.User{}, apperr.Forbidden("当前未开放注册")
	}

	// bcrypt 成本较高，在写库前执行；密码明文不落库。
	passwordHash, err := domain.HashPassword(normalized.Password)
	if err != nil {
		return model.User{}, apperr.Validation("密码不符合要求").
			WithDetails(map[string]string{"password": err.Error()})
	}
	userID, err := s.ids.Next()
	if err != nil {
		return model.User{}, internal(err, "生成用户 ID 失败")
	}

	now := s.now()
	created := model.User{
		ID:           userID,
		Username:     normalized.Username,
		Email:        normalized.Email,
		PasswordHash: passwordHash,
		Nickname:     normalized.Username,
		Role:         domain.RoleUser,
		Status:       model.StatusPending,
		TokenVersion: 1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.users.Insert(ctx, created); err != nil {
		return model.User{}, err
	}
	return created, nil
}
