ALTER TABLE claude_web_turns
    ADD COLUMN IF NOT EXISTS compact_summary_hash VARCHAR(64) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_claude_web_compact_summary
    ON claude_web_turns(conversation_id, compact_summary_hash)
    WHERE compact_summary_hash <> '' AND state IN ('completed', 'delivered');
