<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDownOutlined, ArrowUpOutlined } from '@ant-design/icons-vue'
import AntProgress from 'ant-design-vue/es/progress'
import { opsAPI, type OpsDashboardOverview, type OpsHostResources } from '@/api/admin/ops'
import { formatMemorySizeMB, formatTrafficBytes, formatBitRate } from '../utils/opsFormatters'
import OpsMetricLabel from './OpsMetricLabel.vue'

const props = defineProps<{ overview: OpsDashboardOverview; live?: boolean; timeRange: string }>()
const { t } = useI18n()
const sample = shallowRef<OpsHostResources>()

// 只在监控总览可见时接收实时数据。重复的心跳帧不延长样本有效期。
watch(() => props.live, (live, _, cleanup) => {
  if (!live || typeof WebSocket === 'undefined') return
  let closed = false
  let timestamp = ''
  let expiry: ReturnType<typeof setTimeout> | undefined
  function reset() {
    clearTimeout(expiry)
    sample.value = undefined
  }
  const unsubscribe = opsAPI.subscribeQPS(frame => {
    if (closed || frame?.type !== 'qps_update' || !frame.data?.host || !frame.timestamp || frame.timestamp === timestamp) return
    timestamp = frame.timestamp
    sample.value = frame.data.host
    clearTimeout(expiry)
    expiry = setTimeout(reset, 15_000)
  }, {
    onClose: () => { if (!closed) reset() },
    staleTimeoutMs: 20_000, staleCheckIntervalMs: 5_000,
    maxReconnectAttempts: 3
  })
  cleanup(() => {
    closed = true
    unsubscribe()
    reset()
  })
}, { immediate: true })

const snapshot = computed(() => props.overview.system_metrics)
const disk = computed(() => sample.value?.disk_usage_percent != null ? sample.value : snapshot.value)
const diskPercent = computed(() => disk.value?.disk_usage_percent)
const diskTone = computed(() => {
  if (diskPercent.value == null) return ''
  if (diskPercent.value >= 95) return 'critical'
  if (diskPercent.value >= 85) return 'warning'
  return 'normal'
})

const traffic = computed(() => props.overview.network_traffic)
const coverage = computed(() => {
  const seconds = (Date.parse(props.overview.end_time) - Date.parse(props.overview.start_time)) / 1000
  if (!traffic.value || !(seconds > 0)) return ''
  const percent = Math.floor(traffic.value.covered_seconds * 100 / seconds)
  return percent >= 100 ? '' : t('admin.ops.trafficCoverage', { percent: percent || '<1' })
})
const network = computed(() => {
  const liveRate = sample.value?.network_tx_bps != null && sample.value?.network_rx_bps != null
  const source = liveRate ? sample.value : snapshot.value
  return [
    { key: 'bandwidth', tx: source?.network_tx_bps, rx: source?.network_rx_bps, live: liveRate },
    { key: 'traffic', tx: traffic.value?.tx_bytes, rx: traffic.value?.rx_bytes, live: false }
  ].map(({ key, tx, rx, live }) => {
    const rate = key === 'bandwidth'
    const total = tx != null && rx != null && tx >= 0 && rx >= 0 ? tx + rx : null
    const [value, unit] = formatTrafficBytes(total, rate).split(' ')
    return {
      key, value, unit, live,
      label: rate ? t('admin.ops.bandwidth') : t('admin.ops.totalTraffic'),
      tip: rate ? t('admin.ops.tooltips.bandwidth') : t('admin.ops.tooltips.traffic'),
      tag: rate ? t(live ? 'admin.ops.hostLive' : 'admin.ops.hostSnapshot') : t('admin.ops.timeRange.' + props.timeRange),
      extra: rate ? formatBitRate(total) : coverage.value,
      share: total && tx != null ? tx / total * 100 : null,
      txLabel: rate ? t('admin.ops.tx') : t('admin.ops.egressTraffic'),
      rxLabel: rate ? t('admin.ops.rx') : t('admin.ops.ingressTraffic'),
      tx: formatTrafficBytes(tx, rate), rx: formatTrafficBytes(rx, rate)
    }
  })
})
</script>

<template>
  <section class="ops-host-grid">
    <article class="ops-tile host-card" :class="diskTone">
      <header class="ops-metric-head">
        <OpsMetricLabel :label="t('admin.ops.disk')" :tip="t('admin.ops.tooltips.disk')" />
        <small v-if="diskTone === 'critical' || diskTone === 'warning'" class="disk-status">
          {{ t(diskTone === 'critical' ? 'admin.ops.diskCritical' : 'admin.ops.diskWarning') }}
        </small>
        <small v-else-if="diskPercent != null">{{ t(sample?.disk_usage_percent != null ? 'admin.ops.hostLive' : 'admin.ops.hostSnapshot') }}</small>
      </header>
      <div class="host-value">
        <strong class="disk-value">{{ diskPercent == null ? '—' : diskPercent.toFixed(1) }}<small v-if="diskPercent != null">%</small></strong>
        <small v-if="disk?.disk_total_mb != null">{{ t('admin.ops.diskCapacity', { size: formatMemorySizeMB(disk.disk_total_mb) }) }}</small>
      </div>
      <AntProgress class="host-bar" :percent="diskPercent ?? 0" :show-info="false" :stroke-width="5"
        stroke-color="var(--disk-color)" trail-color="var(--ikun-line)" />
      <dl>
        <div><dt>{{ t('admin.ops.diskUsed') }}</dt><dd>{{ disk?.disk_used_mb == null ? '—' : formatMemorySizeMB(disk.disk_used_mb) }}</dd></div>
        <div><dt>{{ t('admin.ops.free') }}</dt><dd class="disk-free">{{ disk?.disk_free_mb == null ? '—' : formatMemorySizeMB(disk.disk_free_mb) }}</dd></div>
      </dl>
    </article>
    <article v-for="item in network" :key="item.key" class="ops-tile host-card">
      <header class="ops-metric-head">
        <OpsMetricLabel :label="item.label" :tip="item.tip" />
        <small :class="{ 'host-live': item.live }">{{ item.tag }}</small>
      </header>
      <div class="host-value">
        <strong>{{ item.value }}<small v-if="item.unit">{{ item.unit }}</small></strong>
        <small v-if="item.extra">{{ item.extra }}</small>
      </div>
      <div class="direction-bar" :class="{ sampled: item.share != null }" aria-hidden="true">
        <span :style="{ width: (item.share ?? 0) + '%' }" />
      </div>
      <dl>
        <div><dt><ArrowUpOutlined class="out" />{{ item.txLabel }}</dt><dd>{{ item.tx }}</dd></div>
        <div><dt><ArrowDownOutlined class="in" />{{ item.rxLabel }}</dt><dd>{{ item.rx }}</dd></div>
      </dl>
    </article>
  </section>
</template>

<style scoped>
.host-card {
  --out: #3484dd;
  --in: #0eab91;
  --disk-color: var(--in);
  display: grid;
  grid-template-rows: auto auto 5px 1fr;
  gap: 7px;
  align-items: center;
  font-variant-numeric: tabular-nums;
}
.host-card.critical { --disk-color: #e05260; }
.host-card.warning { --disk-color: #ca841c; }
.host-card :is(.disk-status, .disk-value), .critical .disk-free, .warning .disk-free { color: var(--disk-color); }
.host-card .ops-metric-head, .host-value { flex-wrap: wrap; }
.host-card .host-live { display: inline-flex; align-items: center; gap: 5px; }
.host-live::before { content: ''; width: 6px; height: 6px; background: var(--in); border-radius: 50%; }
.host-value { display: flex; align-items: baseline; justify-content: space-between; gap: 0 6px; }
.host-value strong { font-size: 18px; font-weight: 600; line-height: 24px; color: var(--ikun-text); }
.host-value strong small { margin-inline-start: 4px; font-weight: 400; }
.host-card .host-bar { display: flex; align-items: center; line-height: 0; margin: 0; }
.direction-bar { height: 5px; border-radius: 4px; background: var(--ikun-line); overflow: hidden; }
.direction-bar.sampled { background: var(--in); }
.direction-bar span { display: block; height: 100%; background: var(--out); }
@media (prefers-reduced-motion: no-preference) {
  .direction-bar span { transition: width .3s ease; }
}
.host-card dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 0; gap: 6px; }
.host-card dl > div { display: flex; flex-direction: column; align-items: flex-start; }
.host-card dl > div:last-child { align-items: flex-end; }
.host-card dt { display: inline-flex; align-items: center; gap: 3px; font-size: 12px; color: var(--ikun-muted); }
.host-card dd { margin: 0; font-size: 13px; white-space: nowrap; color: var(--ikun-text); }
.out { color: var(--out); }
.in { color: var(--in); }
@container ops (min-width: 1250px) {
  .host-card dl > div { flex-direction: row; align-items: baseline; gap: 6px; }
  .host-card dl > div:last-child { justify-content: flex-end; }
}
</style>
