-- 0028_access_logs：独立 IP 访问日志（管理端只读展示；保留 30 天，由周期任务逻辑清理）。
-- 约定：无外键；user_id 为逻辑引用（NULL 表示未登录访问）；所有时间由应用显式写入，
-- created_at 不设数据库默认值；清理只置 is_deleted = TRUE，不做物理删除。
CREATE TABLE timeline.access_logs (
    id          BIGINT PRIMARY KEY,
    ip          TEXT NOT NULL,
    method      TEXT NOT NULL,
    path        TEXT NOT NULL,
    status      INTEGER NOT NULL,
    latency_ms  INTEGER NOT NULL,
    user_id     BIGINT,
    request_id  TEXT NOT NULL DEFAULT '',
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT access_logs_status_check CHECK (status >= 0 AND status <= 599),
    CONSTRAINT access_logs_latency_check CHECK (latency_ms >= 0)
);

-- 管理端列表：只读未清理行，按 id 倒序游标分页。
CREATE INDEX access_logs_active_id ON timeline.access_logs (id DESC) WHERE NOT is_deleted;
-- 管理端按 IP / 登录用户筛选。
CREATE INDEX access_logs_ip ON timeline.access_logs (ip, id DESC) WHERE NOT is_deleted;
CREATE INDEX access_logs_user ON timeline.access_logs (user_id, id DESC) WHERE user_id IS NOT NULL AND NOT is_deleted;
-- 保留期清理任务：按 (created_at, id) 顺序扫描未清理行并分批逻辑删除。
CREATE INDEX access_logs_retention ON timeline.access_logs (created_at, id) WHERE NOT is_deleted;
