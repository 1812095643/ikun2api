ALTER TABLE claude_web_conversations
    ADD COLUMN account_replaced BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX idx_claude_web_retired_client_session
    ON claude_web_conversations(scope_hash, client_hash) WHERE compact_retired;
