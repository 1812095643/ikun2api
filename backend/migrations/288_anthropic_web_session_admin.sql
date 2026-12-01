ALTER TABLE claude_web_conversations
    ADD COLUMN IF NOT EXISTS model TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS verify_requested_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS closed_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_claude_web_conversations_account
    ON claude_web_conversations(account_id, created_at DESC, id DESC);
