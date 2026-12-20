-- 保留升级前的可见性选择；旧设置和主动探测记录留存，不清理历史数据。
ALTER TABLE channel_monitor_v2_config
    ADD COLUMN hide_throughput BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN hide_user_ranking BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE channel_monitor_v2_config
SET hide_throughput = COALESCE((
        SELECT LOWER(BTRIM(value)) NOT IN ('false', '0', 'off', 'disabled')
        FROM settings WHERE key = 'channel_monitor_hide_throughput'
    ), TRUE),
    hide_user_ranking = COALESCE((
        SELECT LOWER(BTRIM(value)) IN ('true', '1', 'on', 'enabled')
        FROM settings WHERE key = 'channel_monitor_hide_user_ranking'
    ), FALSE)
WHERE id = 1;
