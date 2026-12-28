package repo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// GetAgentMode 读取 AI 的 Agent 运行模式；资料行不存在视为 server。
func (s *Store) GetAgentMode(ctx context.Context, aiID int64) (string, error) {
	var mode string
	err := s.exec(ctx).QueryRow(ctx, `SELECT agent_mode FROM ai_profiles WHERE user_id = $1`, aiID).Scan(&mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return "server", nil
	}
	if err != nil {
		return "", err
	}
	return mode, nil
}

// GetAgentStateForUpdate 在当前事务内对 ai_profiles 行加 FOR UPDATE 锁并返回模式与启用状态；
// 行不存在返回 (server, false, nil)。该行锁与模式切换、停用 AI 共用，用于串行化外部动作。
func (s *Store) GetAgentStateForUpdate(ctx context.Context, aiID int64) (string, bool, error) {
	var mode string
	var enabled bool
	err := s.exec(ctx).QueryRow(ctx, `
		SELECT agent_mode, is_enabled FROM ai_profiles WHERE user_id = $1 FOR UPDATE`, aiID).Scan(&mode, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return "server", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return mode, enabled, nil
}

// EnsureAndLockAgentProfile 保证资料行存在并对该行加 FOR UPDATE 锁，返回当前模式。
// 模式切换在修改前调用，确保与外部动作用例互斥。
func (s *Store) EnsureAndLockAgentProfile(ctx context.Context, aiID int64, at time.Time) (string, error) {
	if _, err := s.exec(ctx).Exec(ctx, `
		INSERT INTO ai_profiles (user_id, created_at, updated_at) VALUES ($1, $2, $2)
		ON CONFLICT (user_id) DO NOTHING`, aiID, at); err != nil {
		return "", err
	}
	var mode string
	if err := s.exec(ctx).QueryRow(ctx, `
		SELECT agent_mode FROM ai_profiles WHERE user_id = $1 FOR UPDATE`, aiID).Scan(&mode); err != nil {
		return "", err
	}
	return mode, nil
}

// SetAgentMode 写入 AI 的 Agent 运行模式。调用方须在同一事务内先加锁。
func (s *Store) SetAgentMode(ctx context.Context, aiID int64, mode string, at time.Time) error {
	_, err := s.exec(ctx).Exec(ctx, `
		UPDATE ai_profiles SET agent_mode = $2, updated_at = $3 WHERE user_id = $1`, aiID, mode, at)
	return err
}
