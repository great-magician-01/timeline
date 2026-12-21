-- 0029_external_agent_mcp：外部 Agent 模式（MCP 写回）。
--
-- 说明：
--   1. ai_profiles 增加 agent_mode（server 默认 / external），存量 AI 默认保持服务端模式，无需回填。
--   2. ai_tasks 的 trigger_type 约束增加 external_mcp；新增两个可空列承载外部动作的请求指纹与来源凭证。
--   3. 新增 ai_agent_credentials：每 AI 可签发多把机器凭证，只保存令牌哈希与前缀，吊销只置 revoked_at。
--   4. 普通事务迁移：无外键、无业务时间默认值、无物理删除、无 CONCURRENTLY。

ALTER TABLE timeline.ai_profiles ADD COLUMN agent_mode TEXT NOT NULL DEFAULT 'server';
ALTER TABLE timeline.ai_profiles ADD CONSTRAINT ai_profiles_agent_mode_check CHECK (agent_mode IN ('server', 'external'));

ALTER TABLE timeline.ai_tasks ADD COLUMN external_request_hash TEXT;
ALTER TABLE timeline.ai_tasks ADD COLUMN external_credential_id BIGINT;

ALTER TABLE timeline.ai_tasks DROP CONSTRAINT ai_tasks_trigger_check;
ALTER TABLE timeline.ai_tasks ADD CONSTRAINT ai_tasks_trigger_check CHECK (
    trigger_type IN ('manual', 'schedule', 'mention', 'comment', 'proactive', 'retry', 'group_mention', 'group_schedule', 'external_mcp')
);

CREATE TABLE timeline.ai_agent_credentials (
    id            BIGINT PRIMARY KEY,
    ai_id         BIGINT NOT NULL,
    name          TEXT NOT NULL,
    token_prefix  TEXT NOT NULL,
    token_hash    TEXT NOT NULL,
    scopes        TEXT[] NOT NULL DEFAULT '{}',
    expires_at    TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    last_used_at  TIMESTAMPTZ,
    created_by    BIGINT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX ai_agent_credentials_token_hash_unique ON timeline.ai_agent_credentials (token_hash);
CREATE INDEX ai_agent_credentials_ai_active ON timeline.ai_agent_credentials (ai_id, id DESC) WHERE revoked_at IS NULL;
CREATE INDEX ai_tasks_external ON timeline.ai_tasks (ai_id, id DESC) WHERE trigger_type = 'external_mcp';
