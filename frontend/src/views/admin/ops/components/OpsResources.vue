<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import type { OpsDashboardOverview } from '@/api/admin/ops'
import { formatMemorySizeMB } from '../utils/opsFormatters'
import OpsMetricLabel from './OpsMetricLabel.vue'

const props = defineProps<{ overview: OpsDashboardOverview; fullscreen?: boolean }>()
const { t } = useI18n()
const overview = computed(() => props.overview)
const systemMetrics = computed(() => overview.value.system_metrics)
function formatTimeShort(ts?: string | null): string {
  if (!ts) return '-'
  const d = new Date(ts)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleTimeString()
}

const cpuPercentValue = computed<number | null>(() => {
  const v = systemMetrics.value?.cpu_usage_percent
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const cpuPercentClass = computed(() => {
  const v = cpuPercentValue.value
  if (v == null) return 'text-gray-900 dark:text-white'
  if (v >= 95) return 'text-rose-600 dark:text-rose-400'
  if (v >= 80) return 'text-yellow-600 dark:text-yellow-400'
  return 'text-emerald-600 dark:text-emerald-400'
})

const memPercentValue = computed<number | null>(() => {
  const v = systemMetrics.value?.memory_usage_percent
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const memPercentClass = computed(() => {
  const v = memPercentValue.value
  if (v == null) return 'text-gray-900 dark:text-white'
  if (v >= 95) return 'text-rose-600 dark:text-rose-400'
  if (v >= 85) return 'text-yellow-600 dark:text-yellow-400'
  return 'text-emerald-600 dark:text-emerald-400'
})

const dbConnActiveValue = computed<number | null>(() => {
  const v = systemMetrics.value?.db_conn_active
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const dbConnIdleValue = computed<number | null>(() => {
  const v = systemMetrics.value?.db_conn_idle
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const dbConnWaitingValue = computed<number | null>(() => {
  const v = systemMetrics.value?.db_conn_waiting
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const dbConnOpenValue = computed<number | null>(() => {
  if (dbConnActiveValue.value == null || dbConnIdleValue.value == null) return null
  return dbConnActiveValue.value + dbConnIdleValue.value
})

const dbMaxOpenConnsValue = computed<number | null>(() => {
  const v = systemMetrics.value?.db_max_open_conns
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const dbUsagePercent = computed<number | null>(() => {
  if (dbConnOpenValue.value == null || dbMaxOpenConnsValue.value == null || dbMaxOpenConnsValue.value <= 0) return null
  return Math.min(100, Math.max(0, (dbConnOpenValue.value / dbMaxOpenConnsValue.value) * 100))
})

const dbMiddleLabel = computed(() => {
  if (systemMetrics.value?.db_ok === false) return 'FAIL'
  if (dbUsagePercent.value != null) return `${dbUsagePercent.value.toFixed(0)}%`
  if (systemMetrics.value?.db_ok === true) return t('admin.ops.ok')
  return t('admin.ops.noData')
})

const dbMiddleClass = computed(() => {
  if (systemMetrics.value?.db_ok === false) return 'text-rose-600 dark:text-rose-400'
  if (dbUsagePercent.value != null) {
    if (dbUsagePercent.value >= 90) return 'text-rose-600 dark:text-rose-400'
    if (dbUsagePercent.value >= 70) return 'text-yellow-600 dark:text-yellow-400'
    return 'text-emerald-600 dark:text-emerald-400'
  }
  if (systemMetrics.value?.db_ok === true) return 'text-emerald-600 dark:text-emerald-400'
  return 'text-gray-900 dark:text-white'
})

const redisConnTotalValue = computed<number | null>(() => {
  const v = systemMetrics.value?.redis_conn_total
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const redisConnIdleValue = computed<number | null>(() => {
  const v = systemMetrics.value?.redis_conn_idle
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const redisConnActiveValue = computed<number | null>(() => {
  if (redisConnTotalValue.value == null || redisConnIdleValue.value == null) return null
  return Math.max(redisConnTotalValue.value - redisConnIdleValue.value, 0)
})

const redisPoolSizeValue = computed<number | null>(() => {
  const v = systemMetrics.value?.redis_pool_size
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const redisUsagePercent = computed<number | null>(() => {
  if (redisConnTotalValue.value == null || redisPoolSizeValue.value == null || redisPoolSizeValue.value <= 0) return null
  return Math.min(100, Math.max(0, (redisConnTotalValue.value / redisPoolSizeValue.value) * 100))
})

const redisMiddleLabel = computed(() => {
  if (systemMetrics.value?.redis_ok === false) return 'FAIL'
  if (redisUsagePercent.value != null) return `${redisUsagePercent.value.toFixed(0)}%`
  if (systemMetrics.value?.redis_ok === true) return t('admin.ops.ok')
  return t('admin.ops.noData')
})

const redisMiddleClass = computed(() => {
  if (systemMetrics.value?.redis_ok === false) return 'text-rose-600 dark:text-rose-400'
  if (redisUsagePercent.value != null) {
    if (redisUsagePercent.value >= 90) return 'text-rose-600 dark:text-rose-400'
    if (redisUsagePercent.value >= 70) return 'text-yellow-600 dark:text-yellow-400'
    return 'text-emerald-600 dark:text-emerald-400'
  }
  if (systemMetrics.value?.redis_ok === true) return 'text-emerald-600 dark:text-emerald-400'
  return 'text-gray-900 dark:text-white'
})

const goroutineCountValue = computed<number | null>(() => {
  const v = systemMetrics.value?.goroutine_count
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const goroutinesWarnThreshold = 8_000
const goroutinesCriticalThreshold = 15_000

const goroutineStatus = computed<'ok' | 'warning' | 'critical' | 'unknown'>(() => {
  const n = goroutineCountValue.value
  if (n == null) return 'unknown'
  if (n >= goroutinesCriticalThreshold) return 'critical'
  if (n >= goroutinesWarnThreshold) return 'warning'
  return 'ok'
})

const goroutineStatusLabel = computed(() => {
  switch (goroutineStatus.value) {
    case 'ok':
      return t('admin.ops.ok')
    case 'warning':
      return t('common.warning')
    case 'critical':
      return t('common.critical')
    default:
      return t('admin.ops.noData')
  }
})

const goroutineStatusClass = computed(() => {
  switch (goroutineStatus.value) {
    case 'ok':
      return 'text-emerald-600 dark:text-emerald-400'
    case 'warning':
      return 'text-yellow-600 dark:text-yellow-400'
    case 'critical':
      return 'text-rose-600 dark:text-rose-400'
    default:
      return 'text-gray-900 dark:text-white'
  }
})

const jobHeartbeats = computed(() => overview.value?.job_heartbeats ?? [])

const jobsStatus = computed<'ok' | 'warn' | 'unknown'>(() => {
  const list = jobHeartbeats.value
  if (!list.length) return 'unknown'
  for (const hb of list) {
    if (!hb) continue
    if (hb.last_error_at && (!hb.last_success_at || hb.last_error_at > hb.last_success_at)) return 'warn'
  }
  return 'ok'
})

const jobsWarnCount = computed(() => {
  let warn = 0
  for (const hb of jobHeartbeats.value) {
    if (!hb) continue
    if (hb.last_error_at && (!hb.last_success_at || hb.last_error_at > hb.last_success_at)) warn++
  }
  return warn
})

const jobsStatusLabel = computed(() => {
  switch (jobsStatus.value) {
    case 'ok':
      return t('admin.ops.ok')
    case 'warn':
      return t('common.warning')
    default:
      return t('admin.ops.noData')
  }
})

const jobsStatusClass = computed(() => {
  switch (jobsStatus.value) {
    case 'ok':
      return 'text-emerald-600 dark:text-emerald-400'
    case 'warn':
      return 'text-yellow-600 dark:text-yellow-400'
    default:
      return 'text-gray-900 dark:text-white'
  }
})

const showJobsDetails = ref(false)

const resources = computed(() => {
  const sm = systemMetrics.value
  return [
    {
      key: 'cpu', label: 'CPU', tip: t('admin.ops.tooltips.cpu'), tone: cpuPercentClass.value,
      value: cpuPercentValue.value == null ? '—' : cpuPercentValue.value.toFixed(1) + '%',
      lines: [t('common.warning') + ' 80%', t('common.critical') + ' 95%']
    },
    {
      key: 'memory', label: t('admin.ops.memory'), tip: t('admin.ops.tooltips.memory'), tone: memPercentClass.value,
      value: memPercentValue.value == null ? '—' : memPercentValue.value.toFixed(1) + '%',
      lines: [sm?.memory_used_mb == null || sm.memory_total_mb == null ? '—' : formatMemorySizeMB(sm.memory_used_mb) + ' / ' + formatMemorySizeMB(sm.memory_total_mb)]
    },
    {
      key: 'db', label: t('admin.ops.db'), tip: t('admin.ops.tooltips.db'), tone: dbMiddleClass.value, value: dbMiddleLabel.value,
      lines: [
        t('admin.ops.conns') + ' ' + (dbConnOpenValue.value ?? '—') + ' / ' + (dbMaxOpenConnsValue.value ?? '—'),
        t('admin.ops.active') + ' ' + (dbConnActiveValue.value ?? '—'), t('admin.ops.idle') + ' ' + (dbConnIdleValue.value ?? '—'),
        ...(dbConnWaitingValue.value == null ? [] : [t('admin.ops.waiting') + ' ' + dbConnWaitingValue.value])
      ]
    },
    {
      key: 'redis', label: 'Redis', tip: t('admin.ops.tooltips.redis'), tone: redisMiddleClass.value, value: redisMiddleLabel.value,
      lines: [
        t('admin.ops.conns') + ' ' + (redisConnTotalValue.value ?? '—') + ' / ' + (redisPoolSizeValue.value ?? '—'),
        ...(redisConnActiveValue.value == null ? [] : [t('admin.ops.active') + ' ' + redisConnActiveValue.value]),
        ...(redisConnIdleValue.value == null ? [] : [t('admin.ops.idle') + ' ' + redisConnIdleValue.value])
      ]
    },
    {
      key: 'goroutines', label: t('admin.ops.goroutines'), tip: t('admin.ops.tooltips.goroutines'), tone: goroutineStatusClass.value, value: goroutineStatusLabel.value,
      lines: [
        t('admin.ops.current') + ' ' + (goroutineCountValue.value ?? '—'), t('common.warning') + ' ' + goroutinesWarnThreshold,
        t('common.critical') + ' ' + goroutinesCriticalThreshold,
        ...(sm?.concurrency_queue_depth == null ? [] : [t('admin.ops.queue') + ' ' + sm.concurrency_queue_depth])
      ]
    },
    {
      key: 'jobs', label: t('admin.ops.jobs'), tip: t('admin.ops.tooltips.jobs'), tone: jobsStatusClass.value, value: jobsStatusLabel.value,
      lines: [t('common.total') + ' ' + jobHeartbeats.value.length, t('common.warning') + ' ' + jobsWarnCount.value]
    }
  ]
})
</script>

<template>
  <section class="ops-resources">
    <div v-for="item in resources" :key="item.key" class="ops-tile">
      <div class="ops-metric-head">
        <OpsMetricLabel :label="item.label" :tip="!fullscreen && item.tip" />
        <AntButton v-if="item.key === 'jobs' && !fullscreen" type="link" size="small" @click="showJobsDetails = true">{{ t('admin.ops.requestDetails.details') }}</AntButton>
      </div>
      <div class="ops-value" :class="item.tone">{{ item.value }}</div>
      <div v-if="!fullscreen" class="ops-resource-details">
        <span v-for="line in item.lines" :key="line">{{ line }}</span>
      </div>
    </div>
  </section>
  <BusinessDrawer :open="showJobsDetails" :title="t('admin.ops.jobs')" :width="660" class="ops-drawer" @close="showJobsDetails = false">
    <AntEmpty v-if="!jobHeartbeats.length" :description="t('admin.ops.noData')" />
    <article v-for="hb in jobHeartbeats" :key="hb.job_name" class="ops-job">
      <div class="ops-row">
        <span class="ops-wrap">{{ hb.job_name }}</span>
        <span v-if="hb.last_duration_ms != null" class="ops-caption">{{ hb.last_duration_ms }} ms</span>
        <span class="ops-caption">{{ formatTimeShort(hb.updated_at) }}</span>
      </div>
      <div class="ops-row ops-caption">
        <span>{{ t('admin.ops.lastSuccess') }} {{ formatTimeShort(hb.last_success_at) }}</span>
        <span>{{ t('admin.ops.lastError') }} {{ formatTimeShort(hb.last_error_at) }}</span>
        <span>{{ t('admin.ops.result') }} {{ hb.last_result || '—' }}</span>
      </div>
      <AntAlert v-if="hb.last_error" type="error" :message="hb.last_error" />
    </article>
  </BusinessDrawer>
</template>
