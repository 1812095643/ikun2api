-- 升级前没有独立的请求时间。给存量会话一个完整空闲窗口，不能在启动时误清正在使用的会话。
ALTER TABLE claude_web_conversations ADD COLUMN last_request_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
CREATE INDEX idx_claude_web_idle_sessions ON claude_web_conversations(last_request_at, id);

-- 本地会话及轮次删除后只保留上游删除坐标，不保存对话、凭据、用户 ID 或计费数据。
CREATE TABLE claude_web_session_deletions (
    web_uuid UUID PRIMARY KEY,
    account_id BIGINT NOT NULL,
    org_uuid VARCHAR(64) NOT NULL,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    attempts INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_claude_web_deletions_due ON claude_web_session_deletions(next_attempt_at, web_uuid);
