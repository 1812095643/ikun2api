ALTER TABLE workspace_tickets
    ADD COLUMN IF NOT EXISTS human_takeover BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS support_revision BIGINT NOT NULL DEFAULT 1;

-- 只存消息发送时的站内头像快照，同一图片不按消息重复保存。
CREATE TABLE IF NOT EXISTS workspace_ticket_avatars (
    id TEXT PRIMARY KEY,
    slot SMALLINT NOT NULL UNIQUE CHECK(slot BETWEEN 1 AND 512),
    data BYTEA NOT NULL CHECK(octet_length(data) BETWEEN 1 AND 262144)
);

ALTER TABLE workspace_ticket_messages
    DROP CONSTRAINT IF EXISTS workspace_ticket_messages_author_role_check;

ALTER TABLE workspace_ticket_messages
    ADD CONSTRAINT workspace_ticket_messages_author_role_check
    CHECK (author_role IN ('user','admin','system','ai_agent'));

ALTER TABLE workspace_ticket_messages
    ADD COLUMN IF NOT EXISTS author_agent_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS author_display_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS author_avatar_id TEXT REFERENCES workspace_ticket_avatars(id),
    ADD COLUMN IF NOT EXISTS ai_source_id BIGINT,
    ADD COLUMN IF NOT EXISTS ai_reviewed_by BIGINT,
    ADD COLUMN IF NOT EXISTS ai_config_owner BIGINT,
    ADD COLUMN IF NOT EXISTS ai_sources JSONB;

CREATE UNIQUE INDEX IF NOT EXISTS workspace_ticket_one_ai_response
    ON workspace_ticket_messages(ai_source_id) WHERE ai_source_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS workspace_ai_support_settings (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    agent_id TEXT NOT NULL DEFAULT 'meijiaoyang' CHECK (agent_id IN ('meijiaoyang','zhengxiatou')),
    revision BIGINT NOT NULL DEFAULT 1,
    config_owner_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    auto_reply_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    admin_identity_mode TEXT NOT NULL DEFAULT 'team' CHECK (admin_identity_mode IN ('team','account')),
    team_name VARCHAR(96) NOT NULL DEFAULT '支持团队',
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (NOT auto_reply_enabled OR enabled)
);

INSERT INTO workspace_ai_support_settings(singleton) VALUES(TRUE) ON CONFLICT(singleton) DO NOTHING;

CREATE TABLE IF NOT EXISTS workspace_ai_support_knowledge (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slot SMALLINT NOT NULL UNIQUE CHECK (slot BETWEEN 1 AND 200),
    title VARCHAR(160) NOT NULL,
    keywords TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published')),
    auto_reply_allowed BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 1,
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (char_length(title) BETWEEN 1 AND 160),
    CHECK (char_length(keywords) <= 512),
    CHECK (char_length(content) BETWEEN 1 AND 3000),
    CHECK (NOT auto_reply_allowed OR status = 'published')
);

CREATE INDEX IF NOT EXISTS idx_workspace_ai_support_knowledge_status_updated
    ON workspace_ai_support_knowledge(status, updated_at DESC);
