CREATE TABLE IF NOT EXISTS admin_ai_task_authorizations (
    id UUID PRIMARY KEY,
    task_id UUID NOT NULL,
    agent_id VARCHAR(32) NOT NULL CHECK (agent_id IN ('meijiaoyang', 'zhengxiatou')),
    admin_user_id BIGINT NOT NULL CHECK (admin_user_id > 0),
    session_id VARCHAR(128) NOT NULL CHECK (length(session_id) > 0),
    token_version BIGINT NOT NULL CHECK (token_version >= 0),
    session_expires_at TIMESTAMPTZ NOT NULL,
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    tool_names JSONB NOT NULL CHECK (jsonb_typeof(tool_names) = 'array'),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_admin_ai_task_authorizations_task_agent
    ON admin_ai_task_authorizations (task_id, agent_id, expires_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS idx_admin_ai_task_authorizations_active_scope
    ON admin_ai_task_authorizations (task_id, agent_id)
    WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS admin_ai_tool_approvals (
    id UUID PRIMARY KEY,
    task_id UUID NOT NULL,
    invocation_id UUID NOT NULL,
    agent_id VARCHAR(32) NOT NULL CHECK (agent_id IN ('meijiaoyang', 'zhengxiatou')),
    admin_user_id BIGINT NOT NULL CHECK (admin_user_id > 0),
    session_id VARCHAR(128) NOT NULL CHECK (length(session_id) > 0),
    tool_name VARCHAR(128) NOT NULL,
    approval_mode VARCHAR(24) NOT NULL CHECK (approval_mode IN ('preview', 'step_up')),
    tool_spec_hash BYTEA NOT NULL CHECK (octet_length(tool_spec_hash) = 32),
    arguments_json JSONB NOT NULL CHECK (octet_length(arguments_json::text) <= 65536),
    arguments_hash BYTEA NOT NULL CHECK (octet_length(arguments_hash) = 32),
    target_json JSONB NOT NULL CHECK (octet_length(target_json::text) <= 65536),
    target_hash BYTEA NOT NULL CHECK (octet_length(target_hash) = 32),
    resource_version_json JSONB NOT NULL CHECK (octet_length(resource_version_json::text) <= 65536),
    resource_version_hash BYTEA NOT NULL CHECK (octet_length(resource_version_hash) = 32),
    state VARCHAR(16) NOT NULL CHECK (state IN ('pending', 'approved', 'rejected', 'consumed', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL,
    decided_by BIGINT,
    decision_session_id VARCHAR(128),
    decided_at TIMESTAMPTZ,
    consumed_at TIMESTAMPTZ,
    operation_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (task_id, invocation_id)
);

CREATE INDEX IF NOT EXISTS idx_admin_ai_tool_approvals_admin_pending
    ON admin_ai_tool_approvals (admin_user_id, expires_at DESC)
    WHERE state = 'pending';

CREATE INDEX IF NOT EXISTS idx_admin_ai_tool_approvals_task
    ON admin_ai_tool_approvals (task_id, created_at DESC);

CREATE TABLE IF NOT EXISTS admin_ai_tool_operations (
    id UUID PRIMARY KEY,
    approval_id UUID NOT NULL UNIQUE REFERENCES admin_ai_tool_approvals(id) ON DELETE RESTRICT,
    task_id UUID NOT NULL,
    invocation_id UUID NOT NULL,
    admin_user_id BIGINT NOT NULL CHECK (admin_user_id > 0),
    agent_id VARCHAR(32) NOT NULL CHECK (agent_id IN ('meijiaoyang', 'zhengxiatou')),
    tool_name VARCHAR(128) NOT NULL,
    tool_spec_hash BYTEA NOT NULL CHECK (octet_length(tool_spec_hash) = 32),
    request_hash BYTEA NOT NULL CHECK (octet_length(request_hash) = 32),
    status VARCHAR(16) NOT NULL CHECK (status IN ('executing', 'completed', 'failed', 'uncertain')),
    receipt JSONB CHECK (receipt IS NULL OR octet_length(receipt::text) <= 65536),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (task_id, invocation_id)
);

CREATE INDEX IF NOT EXISTS idx_admin_ai_tool_operations_admin_created
    ON admin_ai_tool_operations (admin_user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_admin_ai_tool_operations_task
    ON admin_ai_tool_operations (task_id, created_at DESC);
