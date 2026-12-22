-- 沿用原渠道、目标、密文、队列及消息映射。新增索引只覆盖汇报，旧发送器不会领取。
CREATE INDEX IF NOT EXISTS ops_monitor_report_ready
 ON ops_monitor_notification_outbox(kind,next_attempt,lease_until)
 WHERE state IN ('report_pending','report_leased');
CREATE INDEX IF NOT EXISTS ops_monitor_report_history
 ON ops_monitor_notification_outbox(next_attempt)
 WHERE kind IN ('agent_report','agent_summary');
