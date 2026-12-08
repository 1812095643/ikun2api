-- 同一客户端会话只允许有一个当前聊天。旧聊天保留原账号、轮次和最后请求时间，仍由空闲任务清理。
ALTER TABLE claude_web_conversations
    ADD COLUMN compact_retired BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN compact_seed_hash VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN compact_carry_ids UUID[] NOT NULL DEFAULT '{}';
CREATE UNIQUE INDEX idx_claude_web_current_client_session
    ON claude_web_conversations(scope_hash, client_hash) WHERE client_hash <> '' AND NOT compact_retired;
DROP INDEX idx_claude_web_client_session;
CREATE INDEX idx_claude_web_retired_summary
    ON claude_web_conversations(scope_hash,client_hash,compact_seed_hash) WHERE compact_retired AND compact_seed_hash <> '';
