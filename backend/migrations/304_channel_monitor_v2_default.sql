-- 195 在同一事务写入默认值和迁移记录，仅更新仍保留该写入时间的 V1 配置。
UPDATE settings AS s
SET value = 'v2', updated_at = NOW()
FROM schema_migrations AS m
WHERE m.filename = '195_channel_monitor_mode.sql'
  AND s.key = 'channel_monitor_mode'
  AND s.value = 'v1'
  AND s.updated_at = m.applied_at;

INSERT INTO settings (key, value)
VALUES ('channel_monitor_mode', 'v2')
ON CONFLICT (key) DO NOTHING;
