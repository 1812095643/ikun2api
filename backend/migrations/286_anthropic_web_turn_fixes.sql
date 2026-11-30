ALTER TABLE claude_web_turns
    ADD COLUMN IF NOT EXISTS logical_hash VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS config_hash VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS delivery_aliases JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN IF NOT EXISTS error_message TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS detached BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS recovery_parent VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS recovery_prompt_hash VARCHAR(64) NOT NULL DEFAULT '';

ALTER TABLE claude_web_turns DROP CONSTRAINT IF EXISTS claude_web_turns_state_check;
ALTER TABLE claude_web_turns ADD CONSTRAINT claude_web_turns_state_check
    CHECK (state IN ('prepared','sent','completed','delivered','unknown','failed','invalid_output','parameter_rejected','refused'));

CREATE INDEX IF NOT EXISTS idx_claude_web_pending_generation
    ON claude_web_turns(conversation_id, parent_uuid, logical_hash)
    WHERE state <> 'delivered';
