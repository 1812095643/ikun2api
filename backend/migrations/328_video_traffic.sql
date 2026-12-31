ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS traffic_days jsonb NOT NULL DEFAULT '{}';
ALTER TABLE video_tasks ADD COLUMN IF NOT EXISTS last_transfer_at timestamptz;
UPDATE video_tasks SET last_transfer_at=created_at,traffic_days=jsonb_build_object(to_char(created_at,'YYYY-MM-DD'),jsonb_build_array(ingress,egress)) WHERE last_transfer_at IS NULL AND (ingress>0 OR egress>0);
CREATE INDEX IF NOT EXISTS video_tasks_transfers ON video_tasks(last_transfer_at) WHERE last_transfer_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS video_tasks_pending_pool ON video_tasks(pool) WHERE funds='reserved';
CREATE INDEX IF NOT EXISTS video_tasks_pending_user ON video_tasks(user_id) WHERE funds='reserved';
CREATE INDEX IF NOT EXISTS video_tasks_pending_key ON video_tasks(api_key_id) WHERE funds='reserved';
