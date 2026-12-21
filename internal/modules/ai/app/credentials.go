package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/great-magician-01/timeline/internal/modules/ai/repo"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
)

const (
	// agentTokenPrefix 是外部 Agent 令牌的统一前缀，便于密钥扫描识别。
	agentTokenPrefix = "tlk_"
	// agentTokenBytes 是令牌随机部分的字节数（256 位熵）。
	agentTokenBytes = 32
	// agentTokenDisplayPrefixRunes 是持久化展示前缀的长度（含 tlk_）。
	agentTokenDisplayPrefixRunes = 8
	// maxAgentCredentialNameRunes 是凭证名称长度上限。
	maxAgentCredentialNameRunes = 100
)

// CreateAgentCredentialInput 是签发外部 Agent 凭证的输入。
type CreateAgentCredentialInput struct {
	Name      string
	Scopes    []string
	ExpiresAt *time.Time
}

// CreatedAgentCredential 是签发结果：Token 为明文，只返回这一次。
type CreatedAgentCredential struct {
	Credential contracts.AgentCredential
	Token      string
}

// CreateAgentCredential 为指定 AI 签发一把机器凭证；明文令牌只在本次返回值中出现。
func (s *Service) CreateAgentCredential(ctx context.Context, adminID, aiID int64, in CreateAgentCredentialInput) (CreatedAgentCredential, error) {
	at := s.now()
	details := map[string]string{}
	name := strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxAgentCredentialNameRunes {
		details["name"] = "凭证名称需为 1-100 个字符"
	}
	scopes, scopeErr := normalizeAgentScopes(in.Scopes)
	if scopeErr != "" {
		details["scopes"] = scopeErr
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(at) {
		details["expires_at"] = "过期时间必须晚于当前时间"
	}
	if len(details) > 0 {
		return CreatedAgentCredential{}, validationError(details)
	}
	token, err := generateAgentToken()
	if err != nil {
		return CreatedAgentCredential{}, internalError(err, "生成凭证令牌失败")
	}
	tokenHash := HashAgentToken(token)
	prefix := token
	if runes := []rune(token); len(runes) > agentTokenDisplayPrefixRunes {
		prefix = string(runes[:agentTokenDisplayPrefixRunes])
	}
	var created CreatedAgentCredential
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if err := s.ensureAIUser(txCtx, aiID); err != nil {
			return err
		}
		credentialID, err := s.newID()
		if err != nil {
			return err
		}
		if err := s.repo.InsertCredential(txCtx, repo.CredentialInsert{
			ID: credentialID, AIID: aiID, Name: name, TokenPrefix: prefix, TokenHash: tokenHash,
			Scopes: scopes, ExpiresAt: in.ExpiresAt, CreatedBy: adminID, CreatedAt: at,
		}); err != nil {
			return internalError(err, "写入凭证失败")
		}
		if err := s.writeAudit(txCtx, adminID, contracts.AuditActionAgentCredentialCreate, targetAI, &aiID,
			map[string]any{"credential_id": formatID(credentialID), "name": name, "scopes": scopes, "token_prefix": prefix}, at); err != nil {
			return err
		}
		created = CreatedAgentCredential{
			Token: token,
			Credential: contracts.AgentCredential{
				ID: credentialID, AIID: aiID, Name: name, TokenPrefix: prefix, Scopes: scopes,
				ExpiresAt: in.ExpiresAt, CreatedAt: at,
			},
		}
		return nil
	})
	if err != nil {
		return CreatedAgentCredential{}, err
	}
	return created, nil
}

// ListAgentCredentials 列出某个 AI 的全部凭证元数据（不含令牌与哈希）。
func (s *Service) ListAgentCredentials(ctx context.Context, aiID int64) ([]contracts.AgentCredential, error) {
	if err := s.ensureAIUser(ctx, aiID); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListCredentialsByAI(ctx, aiID)
	if err != nil {
		return nil, internalError(err, "读取凭证列表失败")
	}
	items := make([]contracts.AgentCredential, 0, len(rows))
	for _, row := range rows {
		items = append(items, credentialToContract(row))
	}
	return items, nil
}

// RevokeAgentCredential 吊销凭证（幂等：重复吊销不报错、不重复写审计）。
func (s *Service) RevokeAgentCredential(ctx context.Context, adminID, aiID, credentialID int64) error {
	at := s.now()
	return s.withTx(ctx, func(txCtx context.Context) error {
		if err := s.ensureAIUser(txCtx, aiID); err != nil {
			return err
		}
		exists, err := s.repo.CredentialExists(txCtx, aiID, credentialID)
		if err != nil {
			return internalError(err, "读取凭证失败")
		}
		if !exists {
			return apperr.NotFound("凭证不存在")
		}
		changed, err := s.repo.RevokeCredential(txCtx, aiID, credentialID, at)
		if err != nil {
			return internalError(err, "吊销凭证失败")
		}
		if !changed {
			return nil
		}
		return s.writeAudit(txCtx, adminID, contracts.AuditActionAgentCredentialRevoke, targetAI, &aiID,
			map[string]any{"credential_id": formatID(credentialID)}, at)
	})
}

// AuthenticateAgentToken 校验外部 Agent Bearer 令牌（入参为令牌的 SHA-256 十六进制摘要）。
// 未知、已吊销、已过期、账号不可用一律返回同一种未认证错误，不区分原因。
func (s *Service) AuthenticateAgentToken(ctx context.Context, tokenHash string, at time.Time) (contracts.AgentIdentity, error) {
	if tokenHash == "" {
		return contracts.AgentIdentity{}, apperr.Unauthenticated("凭证无效")
	}
	row, err := s.repo.GetActiveCredentialByHash(ctx, tokenHash)
	if errors.Is(err, repo.ErrNotFound) {
		return contracts.AgentIdentity{}, apperr.Unauthenticated("凭证无效")
	}
	if err != nil {
		return contracts.AgentIdentity{}, internalError(err, "读取凭证失败")
	}
	if row.ExpiresAt != nil && !at.Before(*row.ExpiresAt) {
		return contracts.AgentIdentity{}, apperr.Unauthenticated("凭证无效")
	}
	user, err := s.deps.Users.GetUser(ctx, row.AIID)
	if err != nil {
		if apperr.IsKind(err, apperr.KindNotFound) {
			return contracts.AgentIdentity{}, apperr.Unauthenticated("凭证无效")
		}
		return contracts.AgentIdentity{}, internalError(err, "读取凭证账号失败")
	}
	if !user.IsAI || !user.IsActive() {
		return contracts.AgentIdentity{}, apperr.Unauthenticated("凭证无效")
	}
	if err := s.repo.TouchCredentialLastUsed(ctx, row.ID, at); err != nil && s.deps.Log != nil {
		s.deps.Log.Warn("更新凭证最后使用时间失败", "credential_id", row.ID, "err", err)
	}
	scopes := append([]string{}, row.Scopes...)
	return contracts.AgentIdentity{AIID: row.AIID, CredentialID: row.ID, Scopes: scopes}, nil
}

// HashAgentToken 计算令牌的 SHA-256 十六进制摘要；数据库只保存该摘要。
func HashAgentToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// generateAgentToken 生成带固定前缀的高熵随机令牌。
func generateAgentToken() (string, error) {
	buf := make([]byte, agentTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return agentTokenPrefix + hex.EncodeToString(buf), nil
}

// normalizeAgentScopes 归一化 scope 列表：空列表默认授予全部首版 scope；去重并校验取值。
func normalizeAgentScopes(in []string) ([]string, string) {
	if len(in) == 0 {
		return []string{contracts.AgentScopePostWrite, contracts.AgentScopeCommentWrite}, ""
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		scope := strings.TrimSpace(raw)
		if !contracts.ValidAgentScope(scope) {
			return nil, "scope 只能是 post:write 或 comment:write"
		}
		if _, ok := seen[scope]; ok {
			continue
		}
		seen[scope] = struct{}{}
		out = append(out, scope)
	}
	return out, ""
}

func credentialToContract(row repo.CredentialRow) contracts.AgentCredential {
	scopes := row.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return contracts.AgentCredential{
		ID: row.ID, AIID: row.AIID, Name: row.Name, TokenPrefix: row.TokenPrefix,
		Scopes: scopes, ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt,
		LastUsedAt: row.LastUsedAt, CreatedAt: row.CreatedAt,
	}
}
