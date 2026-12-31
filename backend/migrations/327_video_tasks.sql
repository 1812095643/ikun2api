ALTER TABLE groups ADD COLUMN IF NOT EXISTS video_policy JSONB;
CREATE TABLE IF NOT EXISTS video_tasks (
 id TEXT PRIMARY KEY, user_id BIGINT NOT NULL, api_key_id BIGINT NOT NULL, group_id BIGINT NOT NULL,
 account_id BIGINT NOT NULL, provider TEXT NOT NULL, model TEXT NOT NULL, upstream_id TEXT,
 idem TEXT, digest TEXT NOT NULL, pool TEXT NOT NULL, phase TEXT NOT NULL, funds TEXT NOT NULL,
 version BIGINT NOT NULL DEFAULT 1, snapshot JSONB NOT NULL, recover_at TIMESTAMPTZ,
 settle_after TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 ingress BIGINT NOT NULL DEFAULT 0, egress BIGINT NOT NULL DEFAULT 0, UNIQUE(user_id,api_key_id,idem)
);
CREATE INDEX IF NOT EXISTS video_tasks_recover ON video_tasks(recover_at,id) WHERE recover_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS video_tasks_settle ON video_tasks(settle_after,id) WHERE settle_after IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS video_tasks_remote ON video_tasks(account_id,provider,user_id,api_key_id,upstream_id) WHERE upstream_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS video_tasks_owner ON video_tasks(user_id,created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS video_tasks_time ON video_tasks(created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS video_tasks_active ON video_tasks(account_id,pool,user_id,api_key_id) WHERE funds='reserved';
CREATE INDEX IF NOT EXISTS video_tasks_lookup ON video_tasks(api_key_id,upstream_id) WHERE upstream_id IS NOT NULL;
