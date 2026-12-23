-- 旧记录和未取得有效样本的时段保留 NULL，与零流量区分。
ALTER TABLE ops_system_metrics
  ADD COLUMN IF NOT EXISTS disk_used_mb BIGINT,
  ADD COLUMN IF NOT EXISTS disk_total_mb BIGINT,
  ADD COLUMN IF NOT EXISTS disk_free_mb BIGINT,
  ADD COLUMN IF NOT EXISTS disk_usage_percent DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS network_rx_bytes BIGINT,
  ADD COLUMN IF NOT EXISTS network_tx_bytes BIGINT,
  ADD COLUMN IF NOT EXISTS network_sample_start TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS network_sample_end TIMESTAMPTZ;

COMMENT ON COLUMN ops_system_metrics.disk_used_mb IS '服务数据分区已用空间（MiB）';
COMMENT ON COLUMN ops_system_metrics.disk_total_mb IS '服务数据分区容量，不含系统保留空间（MiB）';
COMMENT ON COLUMN ops_system_metrics.disk_free_mb IS '服务数据分区可用空间（MiB）';
COMMENT ON COLUMN ops_system_metrics.disk_usage_percent IS '服务数据分区使用率（%）';
COMMENT ON COLUMN ops_system_metrics.network_rx_bytes IS '采样区间内非回环网卡接收的字节增量';
COMMENT ON COLUMN ops_system_metrics.network_tx_bytes IS '采样区间内非回环网卡发送的字节增量';
