CREATE TABLE IF NOT EXISTS claude_web_conversations (
    id UUID PRIMARY KEY,
    scope_hash VARCHAR(64) NOT NULL,
    client_hash VARCHAR(64) NOT NULL DEFAULT '',
    config_hash VARCHAR(64) NOT NULL,
    account_id BIGINT NOT NULL REFERENCES accounts(id),
    org_uuid VARCHAR(64) NOT NULL,
    web_uuid UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(scope_hash, client_hash, id)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_claude_web_client_session
    ON claude_web_conversations(scope_hash, client_hash)
    WHERE client_hash <> '';
CREATE INDEX IF NOT EXISTS idx_claude_web_scope
    ON claude_web_conversations(scope_hash);

CREATE TABLE IF NOT EXISTS claude_web_turns (
    id UUID PRIMARY KEY,
    conversation_id UUID NOT NULL REFERENCES claude_web_conversations(id) ON DELETE CASCADE,
    parent_uuid VARCHAR(64) NOT NULL,
    request_hash VARCHAR(64) NOT NULL,
    history_hash VARCHAR(64) NOT NULL DEFAULT '',
    prompt_hash VARCHAR(64) NOT NULL,
    assistant_uuid VARCHAR(64) NOT NULL DEFAULT '',
    state VARCHAR(16) NOT NULL CHECK (state IN ('prepared','sent','completed','delivered','unknown','failed')),
    response_cipher TEXT NOT NULL DEFAULT '',
    usage JSONB NOT NULL DEFAULT '{}',
    request_id VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '24 hours',
    UNIQUE(conversation_id, parent_uuid, request_hash)
);
CREATE INDEX IF NOT EXISTS idx_claude_web_delivered_history
    ON claude_web_turns(history_hash, conversation_id)
    WHERE state = 'delivered';
CREATE UNIQUE INDEX IF NOT EXISTS idx_claude_web_credential_identity
    ON accounts((extra->>'claude_web_credential_hash'))
    WHERE platform='anthropic' AND type='web' AND deleted_at IS NULL
        AND COALESCE(extra->>'claude_web_credential_hash','') <> '';
