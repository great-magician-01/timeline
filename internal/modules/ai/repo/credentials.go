package repo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CredentialRow 是 ai_agent_credentials 的行结构（含哈希，仅模块内部使用）。
type CredentialRow struct {
	ID          int64
	AIID        int64
	Name        string
	TokenPrefix string
	TokenHash   string
	Scopes      []string
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	LastUsedAt  *time.Time
	CreatedBy   int64
	CreatedAt   time.Time
}

// CredentialInsert 描述一把新签发的机器凭证；TokenHash 为令牌的 SHA-256 十六进制摘要。
type CredentialInsert struct {
	ID          int64
	AIID        int64
	Name        string
	TokenPrefix string
	TokenHash   string
	Scopes      []string
	ExpiresAt   *time.Time
	CreatedBy   int64
	CreatedAt   time.Time
}

const credentialColumns = `id, ai_id, name, token_prefix, token_hash, scopes, expires_at, revoked_at, last_used_at, created_by, created_at`

// credentialScanner 同时覆盖 pgx.Row 与 pgx.Rows 的 Scan 方法。
type credentialScanner interface{ Scan(dest ...any) error }

func scanCredential(row credentialScanner) (CredentialRow, error) {
	var item CredentialRow
	err := row.Scan(&item.ID, &item.AIID, &item.Name, &item.TokenPrefix, &item.TokenHash, &item.Scopes,
		&item.ExpiresAt, &item.RevokedAt, &item.LastUsedAt, &item.CreatedBy, &item.CreatedAt)
	return item, err
}

// InsertCredential 写入一把机器凭证。哈希唯一索引冲突由调用方按内部错误处理。
func (s *Store) InsertCredential(ctx context.Context, in CredentialInsert) error {
	scopes := in.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	_, err := s.exec(ctx).Exec(ctx, `
		INSERT INTO ai_agent_credentials (
			id, ai_id, name, token_prefix, token_hash, scopes, expires_at, created_by, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		in.ID, in.AIID, in.Name, in.TokenPrefix, in.TokenHash, scopes, in.ExpiresAt, in.CreatedBy, in.CreatedAt)
	return err
}

// ListCredentialsByAI 按 ID 倒序读取某个 AI 的全部凭证（含已吊销）。
func (s *Store) ListCredentialsByAI(ctx context.Context, aiID int64) ([]CredentialRow, error) {
	rows, err := s.exec(ctx).Query(ctx, `
		SELECT `+credentialColumns+` FROM ai_agent_credentials WHERE ai_id = $1 ORDER BY id DESC`, aiID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CredentialRow, 0)
	for rows.Next() {
		item, scanErr := scanCredential(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetActiveCredentialByHash 按令牌哈希读取未吊销凭证；不存在返回 ErrNotFound。
func (s *Store) GetActiveCredentialByHash(ctx context.Context, tokenHash string) (CredentialRow, error) {
	item, err := scanCredential(s.exec(ctx).QueryRow(ctx, `
		SELECT `+credentialColumns+` FROM ai_agent_credentials
		WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash))
	if errors.Is(err, pgx.ErrNoRows) {
		return CredentialRow{}, ErrNotFound
	}
	if err != nil {
		return CredentialRow{}, err
	}
	return item, nil
}

// CredentialExists 判断凭证是否属于该 AI（用于区分不存在与重复吊销）。
func (s *Store) CredentialExists(ctx context.Context, aiID, credentialID int64) (bool, error) {
	var exists bool
	err := s.exec(ctx).QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM ai_agent_credentials WHERE id = $1 AND ai_id = $2)`,
		credentialID, aiID).Scan(&exists)
	return exists, err
}

// RevokeCredential 吊销某个 AI 名下的一把凭证（只置 revoked_at）；返回是否实际发生变更。
func (s *Store) RevokeCredential(ctx context.Context, aiID, credentialID int64, at time.Time) (bool, error) {
	tag, err := s.exec(ctx).Exec(ctx, `
		UPDATE ai_agent_credentials SET revoked_at = $3
		WHERE id = $1 AND ai_id = $2 AND revoked_at IS NULL`, credentialID, aiID, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// RevokeAllCredentialsForAI 吊销某个 AI 全部未吊销凭证，返回受影响数量。
func (s *Store) RevokeAllCredentialsForAI(ctx context.Context, aiID int64, at time.Time) (int, error) {
	tag, err := s.exec(ctx).Exec(ctx, `
		UPDATE ai_agent_credentials SET revoked_at = $2 WHERE ai_id = $1 AND revoked_at IS NULL`, aiID, at)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// TouchCredentialLastUsed 更新凭证的最后使用时间（认证成功时调用）。
func (s *Store) TouchCredentialLastUsed(ctx context.Context, credentialID int64, at time.Time) error {
	_, err := s.exec(ctx).Exec(ctx, `
		UPDATE ai_agent_credentials SET last_used_at = $2 WHERE id = $1`, credentialID, at)
	return err
}
