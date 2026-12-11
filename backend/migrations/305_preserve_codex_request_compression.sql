-- 304 是本站合入 v0.2.28 时的迁移，以它的执行时间区分旧账号和新版创建的账号。
-- 旧版对发往官方 Codex Responses 的请求自动使用 zstd。保留已有开关值，允许管理员随后关闭。
WITH upgraded AS (
    UPDATE accounts
       SET extra = jsonb_set(extra, '{codex_request_compression}', 'true'::jsonb),
           updated_at = NOW()
     WHERE platform = 'openai'
       AND type IN ('oauth', 'setup-token')
       AND deleted_at IS NULL
       AND created_at < (
           SELECT applied_at FROM schema_migrations
           WHERE filename = '304_ollama_cloud_channel_monitor_provider.sql'
       )
       AND jsonb_typeof(extra) = 'object'
       AND NOT (extra ? 'codex_request_compression')
    RETURNING id
)
INSERT INTO scheduler_outbox (event_type, account_id)
SELECT 'account_changed', id FROM upgraded;
