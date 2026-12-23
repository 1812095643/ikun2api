<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import { BellOutlined, FullscreenExitOutlined, FullscreenOutlined, LinkOutlined, ReloadOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntPopover from 'ant-design-vue/es/popover'
import AntProgress from 'ant-design-vue/es/progress'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import OpsMetricLabel from './OpsMetricLabel.vue'
import OpsResources from './OpsResources.vue'
import OpsHostCards from './OpsHostCards.vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import { adminAPI } from '@/api'
import { opsAPI, type OpsDashboardOverview, type OpsMetricThresholds, type OpsRealtimeTrafficSummary } from '@/api/admin/ops'
import type { OpsRequestDetailsPreset } from './OpsRequestDetailsModal.vue'
import { useAdminSettingsStore } from '@/stores'
import { formatNumber } from '@/utils/format'

type RealtimeWindow = '1min' | '5min' | '30min' | '1h'

interface Props {
  overview?: OpsDashboardOverview | null
  hostLive?: boolean
  platform: string
  groupId: number | null
  timeRange: string
  loading: boolean
  lastUpdated: Date | null
  thresholds?: OpsMetricThresholds | null // 阈值配置
  autoRefreshEnabled?: boolean
  autoRefreshCountdown?: number
  fullscreen?: boolean
  customStartTime?: string | null
  customEndTime?: string | null
}

interface Emits {
  (e: 'update:platform', value: string): void
  (e: 'update:group', value: number | null): void
  (e: 'update:timeRange', value: string): void
  (e: 'openConnections'): void
  (e: 'update:customTimeRange', startTime: string, endTime: string): void
  (e: 'refresh'): void
  (e: 'openRequestDetails', preset?: OpsRequestDetailsPreset): void
  (e: 'openErrorDetails', kind: 'request' | 'upstream'): void
  (e: 'openSettings'): void
  (e: 'openAlertRules'): void
  (e: 'enterFullscreen'): void
  (e: 'exitFullscreen'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()
const adminSettingsStore = useAdminSettingsStore()

const realtimeWindow = ref<RealtimeWindow>('1min')

const overview = computed(() => props.overview ?? null)

const REALTIME_WINDOW_MINUTES: Record<RealtimeWindow, number> = {
  '1min': 1,
  '5min': 5,
  '30min': 30,
  '1h': 60
}

const TOOLBAR_RANGE_MINUTES: Record<string, number> = {
  '5m': 5,
  '30m': 30,
  '1h': 60,
  '6h': 6 * 60,
  '24h': 24 * 60
}

const availableRealtimeWindows = computed(() => {
  const toolbarMinutes = TOOLBAR_RANGE_MINUTES[props.timeRange] ?? 60
  return (['1min', '5min', '30min', '1h'] as const).filter((w) => REALTIME_WINDOW_MINUTES[w] <= toolbarMinutes)
})

watch(
  () => props.timeRange,
  () => { realtimeWindow.value = '1min' },
  { flush: 'sync' }
)

// --- Filters ---

const showCustomTimeRangeDialog = ref(false)
const customStart = ref(dayjs().subtract(1, 'hour'))
const customEnd = ref(dayjs())
const validRange = computed(() => customStart.value?.isBefore(customEnd.value))

function formatCustomTimeRangeLabel(startTime: string, endTime: string): string {
  const start = new Date(startTime)
  const end = new Date(endTime)
  const formatDate = (d: Date) => {
    const month = String(d.getMonth() + 1).padStart(2, '0')
    const day = String(d.getDate()).padStart(2, '0')
    const hour = String(d.getHours()).padStart(2, '0')
    const minute = String(d.getMinutes()).padStart(2, '0')
    return `${month}-${day} ${hour}:${minute}`
  }
  return `${formatDate(start)} ~ ${formatDate(end)}`
}

const groups = ref<Array<{ id: number; name: string; platform: string }>>([])

const platformOptions = computed(() => [
  { value: '', label: t('admin.groups.allPlatforms') },
  ...CONCRETE_PLATFORM_OPTIONS
])

const timeRangeOptions = computed(() => [
  { value: '5m', label: t('admin.ops.timeRange.5m') },
  { value: '30m', label: t('admin.ops.timeRange.30m') },
  { value: '1h', label: t('admin.ops.timeRange.1h') },
  { value: '6h', label: t('admin.ops.timeRange.6h') },
  { value: '24h', label: t('admin.ops.timeRange.24h') },
  {
    value: 'custom',
    label: props.timeRange === 'custom' && props.customStartTime && props.customEndTime
      ? `${t('admin.ops.timeRange.custom')} (${formatCustomTimeRangeLabel(props.customStartTime, props.customEndTime)})`
      : t('admin.ops.timeRange.custom')
  }
])

const groupOptions = computed(() => {
  const filtered = props.platform ? groups.value.filter((g) => g.platform === props.platform) : groups.value
  return [{ value: 0, label: t('admin.groups.allGroups') }, ...filtered.map((g) => ({ value: g.id, label: g.name }))]
})

watch(
  () => props.platform,
  (newPlatform) => {
    if (!newPlatform) return
    const currentGroup = groups.value.find((g) => g.id === props.groupId)
    if (currentGroup && currentGroup.platform !== newPlatform) {
      emit('update:group', null)
    }
  }
)

onMounted(async () => {
  try {
    const list = await adminAPI.groups.getAll()
    groups.value = list.map((g) => ({ id: g.id, name: g.name, platform: g.platform }))
  } catch (e) {
    console.error('[OpsDashboardHeader] Failed to load groups', e)
    groups.value = []
  }
})

function handleTimeRangeChange(value: unknown) {
  if (value !== 'custom') {
    emit('update:timeRange', String(value))
    return
  }
  customStart.value = props.customStartTime ? dayjs(props.customStartTime) : dayjs().subtract(1, 'hour')
  customEnd.value = props.customEndTime ? dayjs(props.customEndTime) : dayjs()
  showCustomTimeRangeDialog.value = true
}

function handleCustomTimeRangeConfirm() {
  if (!validRange.value) return
  emit('update:customTimeRange', customStart.value.toISOString(), customEnd.value.toISOString())
  emit('update:timeRange', 'custom')
  showCustomTimeRangeDialog.value = false
}

function openDetails(preset?: OpsRequestDetailsPreset) {
  emit('openRequestDetails', preset)
}

function openErrorDetails(kind: 'request' | 'upstream') {
  emit('openErrorDetails', kind)
}

// --- Threshold checking helpers ---
type ThresholdLevel = 'normal' | 'warning' | 'critical'

function getSLAThresholdLevel(slaPercent: number | null): ThresholdLevel {
  if (slaPercent == null) return 'normal'
  const threshold = props.thresholds?.sla_percent_min
  if (threshold == null) return 'normal'

  // SLA is "higher is better":
  // - below threshold => critical
  // - within +0.1% buffer => warning
  const warningBuffer = 0.1

  if (slaPercent < threshold) return 'critical'
  if (slaPercent < threshold + warningBuffer) return 'warning'
  return 'normal'
}

function getTTFTThresholdLevel(ttftMs: number | null): ThresholdLevel {
  if (ttftMs == null) return 'normal'
  const threshold = props.thresholds?.ttft_p99_ms_max
  if (threshold == null) return 'normal'
  if (ttftMs >= threshold) return 'critical'
  if (ttftMs >= threshold * 0.8) return 'warning'
  return 'normal'
}

function getRequestErrorRateThresholdLevel(errorRatePercent: number | null): ThresholdLevel {
  if (errorRatePercent == null) return 'normal'
  const threshold = props.thresholds?.request_error_rate_percent_max
  if (threshold == null) return 'normal'
  if (errorRatePercent >= threshold) return 'critical'
  if (errorRatePercent >= threshold * 0.8) return 'warning'
  return 'normal'
}

function getUpstreamErrorRateThresholdLevel(upstreamErrorRatePercent: number | null): ThresholdLevel {
  if (upstreamErrorRatePercent == null) return 'normal'
  const threshold = props.thresholds?.upstream_error_rate_percent_max
  if (threshold == null) return 'normal'
  if (upstreamErrorRatePercent >= threshold) return 'critical'
  if (upstreamErrorRatePercent >= threshold * 0.8) return 'warning'
  return 'normal'
}

function getThresholdColorClass(level: ThresholdLevel): string {
  switch (level) {
    case 'critical':
      return 'text-red-600 dark:text-red-400'
    case 'warning':
      return 'text-yellow-600 dark:text-yellow-400'
    default:
      return 'text-green-600 dark:text-green-400'
  }
}

// --- Realtime / Overview labels ---

const totalRequestsLabel = computed(() => formatNumber(overview.value?.request_count_total ?? 0))
const totalTokensLabel = computed(() => formatNumber(overview.value?.token_consumed ?? 0))

const realtimeTrafficSummary = ref<OpsRealtimeTrafficSummary | null>(null)
let realtimeSeq = 0

function makeZeroRealtimeTrafficSummary(): OpsRealtimeTrafficSummary {
  const now = new Date().toISOString()
  return {
    window: realtimeWindow.value,
    start_time: now,
    end_time: now,
    platform: props.platform,
    group_id: props.groupId,
    qps: { current: 0, peak: 0, avg: 0 },
    tps: { current: 0, peak: 0, avg: 0 }
  }
}

async function loadRealtimeTrafficSummary() {
  const seq = ++realtimeSeq
  if (!adminSettingsStore.opsRealtimeMonitoringEnabled) {
    realtimeTrafficSummary.value = makeZeroRealtimeTrafficSummary()
    return
  }
  try {
    const res = await opsAPI.getRealtimeTrafficSummary(realtimeWindow.value, props.platform, props.groupId)
    if (seq !== realtimeSeq) return
    if (res && res.enabled === false) {
      adminSettingsStore.setOpsRealtimeMonitoringEnabledLocal(false)
    }
    realtimeTrafficSummary.value = res?.summary ?? null
  } catch (err) {
    if (seq !== realtimeSeq) return
    console.error('[OpsDashboardHeader] Failed to load realtime traffic summary', err)
    realtimeTrafficSummary.value = null
  }
}

watch(
  [realtimeWindow, () => props.platform, () => props.groupId, () => props.timeRange, () => adminSettingsStore.opsRealtimeMonitoringEnabled],
  loadRealtimeTrafficSummary,
  { immediate: true }
)
watch(() => props.autoRefreshCountdown, seconds => {
  if (props.autoRefreshEnabled && seconds === 0) void loadRealtimeTrafficSummary()
})

function handleToolbarRefresh() {
  void loadRealtimeTrafficSummary()
  emit('refresh')
}

const displayRealTimeQps = computed(() => {
  const v = realtimeTrafficSummary.value?.qps?.current
  return typeof v === 'number' && Number.isFinite(v) ? v : 0
})

const displayRealTimeTps = computed(() => {
  const v = realtimeTrafficSummary.value?.tps?.current
  return typeof v === 'number' && Number.isFinite(v) ? v : 0
})

const realtimeQpsPeakLabel = computed(() => {
  const v = realtimeTrafficSummary.value?.qps?.peak
  return typeof v === 'number' && Number.isFinite(v) ? v.toFixed(1) : '-'
})
const realtimeTpsPeakLabel = computed(() => {
  const v = realtimeTrafficSummary.value?.tps?.peak
  return typeof v === 'number' && Number.isFinite(v) ? v.toFixed(1) : '-'
})
const realtimeQpsAvgLabel = computed(() => {
  const v = realtimeTrafficSummary.value?.qps?.avg
  return typeof v === 'number' && Number.isFinite(v) ? v.toFixed(1) : '-'
})
const realtimeTpsAvgLabel = computed(() => {
  const v = realtimeTrafficSummary.value?.tps?.avg
  return typeof v === 'number' && Number.isFinite(v) ? v.toFixed(1) : '-'
})

const qpsAvgLabel = computed(() => {
  const v = overview.value?.qps?.avg
  if (typeof v !== 'number') return '-'
  return v.toFixed(1)
})

const tpsAvgLabel = computed(() => {
  const v = overview.value?.tps?.avg
  if (typeof v !== 'number') return '-'
  return v.toFixed(1)
})

const slaPercent = computed(() => {
  const v = overview.value?.sla
  if (typeof v !== 'number') return null
  if ((overview.value?.request_count_sla ?? 0) <= 0) return null
  return v * 100
})

const errorRatePercent = computed(() => {
  const v = overview.value?.error_rate
  if (typeof v !== 'number') return null
  return v * 100
})

const upstreamErrorRatePercent = computed(() => {
  const v = overview.value?.upstream_error_rate
  if (typeof v !== 'number') return null
  return v * 100
})

const rates = computed(() => [
  { label: t('admin.ops.current'), qps: displayRealTimeQps.value.toFixed(1), tps: displayRealTimeTps.value.toFixed(1) },
  { label: t('admin.ops.peak'), qps: realtimeQpsPeakLabel.value, tps: realtimeTpsPeakLabel.value },
  { label: t('admin.ops.average'), qps: realtimeQpsAvgLabel.value, tps: realtimeTpsAvgLabel.value }
])

type MetricRow = { name: string; value: string | number; unit?: string; tone?: string }
type Metric = { key: string; label: string; tip: string; open: () => void; value?: string; tone?: string; unit?: string; rows: MetricRow[] }

function latencyMetric(kind: 'duration' | 'ttft'): Metric {
  const ttft = kind === 'ttft'
  const data = overview.value?.[kind]
  const tone = (ms?: number | null) => ttft && ms != null ? getThresholdColorClass(getTTFTThresholdLevel(ms)) : ''
  const fields = [['P95', 'p95_ms'], ['P90', 'p90_ms'], ['P50', 'p50_ms'], ['Avg', 'avg_ms'], ['Max', 'max_ms']] as const
  return {
    key: kind, label: ttft ? 'TTFT' : t('admin.ops.latencyDuration'),
    tip: t(ttft ? 'admin.ops.tooltips.ttft' : 'admin.ops.tooltips.latency'),
    open: () => openDetails(ttft
      ? { title: t('admin.ops.ttftLabel'), kind: 'success', sort: 'ttft_desc' }
      : { title: t('admin.ops.latencyDuration'), sort: 'duration_desc' }),
    value: String(data?.p99_ms ?? '—'), tone: tone(data?.p99_ms), unit: 'ms (P99)',
    rows: fields.map(([name, key]) => ({ name, value: data?.[key] ?? '—', tone: tone(data?.[key]), unit: 'ms' }))
  }
}

const slaColor = computed(() => ({ normal: '#10b981', warning: '#f59e0b', critical: '#ef4444' })[getSLAThresholdLevel(slaPercent.value)])
const metrics = computed<Metric[]>(() => {
  const ov = overview.value
  const title = t('admin.ops.requestDetails.title')
  return [
    {
      key: 'requests', label: t('admin.ops.requestsTitle'), tip: t('admin.ops.tooltips.totalRequests'),
      open: () => openDetails({ title }),
      rows: [
        { name: t('admin.ops.requests'), value: totalRequestsLabel.value },
        { name: t('admin.ops.tokens'), value: totalTokensLabel.value },
        { name: t('admin.ops.avgQps'), value: qpsAvgLabel.value },
        { name: t('admin.ops.avgTps'), value: tpsAvgLabel.value }
      ]
    },
    {
      key: 'sla', label: 'SLA', tip: t('admin.ops.tooltips.sla'), open: () => openDetails({ title, kind: 'error' }),
      value: slaPercent.value == null ? '—' : slaPercent.value.toFixed(3) + '%',
      tone: slaPercent.value == null ? '' : getThresholdColorClass(getSLAThresholdLevel(slaPercent.value)),
      rows: [{ name: t('admin.ops.exceptions'), value: formatNumber((ov?.request_count_sla ?? 0) - (ov?.success_count ?? 0)) }]
    },
    {
      key: 'errors', label: t('admin.ops.requestErrors'), tip: t('admin.ops.tooltips.errors'), open: () => openErrorDetails('request'),
      value: errorRatePercent.value == null ? '—' : errorRatePercent.value.toFixed(2) + '%',
      tone: getThresholdColorClass(getRequestErrorRateThresholdLevel(errorRatePercent.value)),
      rows: [
        { name: t('admin.ops.errorCount'), value: formatNumber(ov?.error_count_sla ?? 0) },
        { name: t('admin.ops.businessLimited'), value: formatNumber(ov?.business_limited_count ?? 0) }
      ]
    },
    latencyMetric('duration'),
    latencyMetric('ttft'),
    {
      key: 'upstream', label: t('admin.ops.upstreamErrors'), tip: t('admin.ops.tooltips.upstreamErrors'), open: () => openErrorDetails('upstream'),
      value: upstreamErrorRatePercent.value == null ? '—' : upstreamErrorRatePercent.value.toFixed(2) + '%',
      tone: getThresholdColorClass(getUpstreamErrorRateThresholdLevel(upstreamErrorRatePercent.value)),
      rows: [
        { name: t('admin.ops.upstreamExclusions'), value: formatNumber(ov?.upstream_error_count_excl_429_529 ?? 0) },
        { name: '429 / 529', value: formatNumber((ov?.upstream_429_count ?? 0) + (ov?.upstream_529_count ?? 0)) }
      ]
    }
  ]
})

const isSystemIdle = computed(() => {
  const ov = overview.value
  if (!ov) return true
  const qps = ov.qps?.current
  const errorRate = ov.error_rate ?? 0
  return (qps ?? 0) === 0 && errorRate === 0
})

const healthScoreValue = computed<number | null>(() => {
  const v = overview.value?.health_score
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})

const healthScoreColor = computed(() => {
  if (isSystemIdle.value) return '#9ca3af' // gray-400
  const score = healthScoreValue.value
  if (score == null) return '#9ca3af'
  if (score >= 90) return '#10b981' // green
  if (score >= 60) return '#f59e0b' // yellow
  return '#ef4444' // red
})

const healthScoreClass = computed(() => {
  if (isSystemIdle.value) return 'text-gray-400'
  const score = healthScoreValue.value
  if (score == null) return 'text-gray-400'
  if (score >= 90) return 'text-green-500'
  if (score >= 60) return 'text-yellow-500'
  return 'text-red-500'
})

interface DiagnosisItem {
  type: 'critical' | 'warning' | 'info'
  message: string
  impact: string
  action?: string
}

const diagnosisReport = computed<DiagnosisItem[]>(() => {
  const ov = overview.value
  if (!ov) return []

  const report: DiagnosisItem[] = []

  if (isSystemIdle.value) {
    report.push({
      type: 'info',
      message: t('admin.ops.diagnosis.idle'),
      impact: t('admin.ops.diagnosis.idleImpact')
    })
    return report
  }

  // Resource diagnostics (highest priority)
  const sm = ov.system_metrics
  if (sm) {
    if (sm.db_ok === false) {
      report.push({
        type: 'critical',
        message: t('admin.ops.diagnosis.dbDown'),
        impact: t('admin.ops.diagnosis.dbDownImpact'),
        action: t('admin.ops.diagnosis.dbDownAction')
      })
    }
    if (sm.redis_ok === false) {
      report.push({
        type: 'warning',
        message: t('admin.ops.diagnosis.redisDown'),
        impact: t('admin.ops.diagnosis.redisDownImpact'),
        action: t('admin.ops.diagnosis.redisDownAction')
      })
    }

    const cpuPct = sm.cpu_usage_percent ?? 0
    if (cpuPct > 90) {
      report.push({
        type: 'critical',
        message: t('admin.ops.diagnosis.cpuCritical', { usage: cpuPct.toFixed(1) }),
        impact: t('admin.ops.diagnosis.cpuCriticalImpact'),
        action: t('admin.ops.diagnosis.cpuCriticalAction')
      })
    } else if (cpuPct > 80) {
      report.push({
        type: 'warning',
        message: t('admin.ops.diagnosis.cpuHigh', { usage: cpuPct.toFixed(1) }),
        impact: t('admin.ops.diagnosis.cpuHighImpact'),
        action: t('admin.ops.diagnosis.cpuHighAction')
      })
    }

    const memPct = sm.memory_usage_percent ?? 0
    if (memPct > 90) {
      report.push({
        type: 'critical',
        message: t('admin.ops.diagnosis.memoryCritical', { usage: memPct.toFixed(1) }),
        impact: t('admin.ops.diagnosis.memoryCriticalImpact'),
        action: t('admin.ops.diagnosis.memoryCriticalAction')
      })
    } else if (memPct > 85) {
      report.push({
        type: 'warning',
        message: t('admin.ops.diagnosis.memoryHigh', { usage: memPct.toFixed(1) }),
        impact: t('admin.ops.diagnosis.memoryHighImpact'),
        action: t('admin.ops.diagnosis.memoryHighAction')
      })
    }
  }

  const ttftP99 = ov.ttft?.p99_ms ?? 0
  if (ttftP99 > 500) {
    report.push({
      type: 'warning',
      message: t('admin.ops.diagnosis.ttftHigh', { ttft: ttftP99.toFixed(0) }),
      impact: t('admin.ops.diagnosis.ttftHighImpact'),
      action: t('admin.ops.diagnosis.ttftHighAction')
    })
  }

  // Error rate diagnostics (adjusted thresholds)
  const upstreamRatePct = (ov.upstream_error_rate ?? 0) * 100
  if (upstreamRatePct > 5) {
    report.push({
      type: 'critical',
      message: t('admin.ops.diagnosis.upstreamCritical', { rate: upstreamRatePct.toFixed(2) }),
      impact: t('admin.ops.diagnosis.upstreamCriticalImpact'),
      action: t('admin.ops.diagnosis.upstreamCriticalAction')
    })
  } else if (upstreamRatePct > 2) {
    report.push({
      type: 'warning',
      message: t('admin.ops.diagnosis.upstreamHigh', { rate: upstreamRatePct.toFixed(2) }),
      impact: t('admin.ops.diagnosis.upstreamHighImpact'),
      action: t('admin.ops.diagnosis.upstreamHighAction')
    })
  }

  const errorPct = (ov.error_rate ?? 0) * 100
  if (errorPct > 3) {
    report.push({
      type: 'critical',
      message: t('admin.ops.diagnosis.errorHigh', { rate: errorPct.toFixed(2) }),
      impact: t('admin.ops.diagnosis.errorHighImpact'),
      action: t('admin.ops.diagnosis.errorHighAction')
    })
  } else if (errorPct > 0.5) {
    report.push({
      type: 'warning',
      message: t('admin.ops.diagnosis.errorElevated', { rate: errorPct.toFixed(2) }),
      impact: t('admin.ops.diagnosis.errorElevatedImpact'),
      action: t('admin.ops.diagnosis.errorElevatedAction')
    })
  }

  // SLA diagnostics
  const slaPct = (ov.sla ?? 0) * 100
  if (slaPct < 90) {
    report.push({
      type: 'critical',
      message: t('admin.ops.diagnosis.slaCritical', { sla: slaPct.toFixed(2) }),
      impact: t('admin.ops.diagnosis.slaCriticalImpact'),
      action: t('admin.ops.diagnosis.slaCriticalAction')
    })
  } else if (slaPct < 98) {
    report.push({
      type: 'warning',
      message: t('admin.ops.diagnosis.slaLow', { sla: slaPct.toFixed(2) }),
      impact: t('admin.ops.diagnosis.slaLowImpact'),
      action: t('admin.ops.diagnosis.slaLowAction')
    })
  }

  // Health score diagnostics (lowest priority)
  if (healthScoreValue.value != null) {
    if (healthScoreValue.value < 60) {
      report.push({
        type: 'critical',
        message: t('admin.ops.diagnosis.healthCritical', { score: healthScoreValue.value }),
        impact: t('admin.ops.diagnosis.healthCriticalImpact'),
        action: t('admin.ops.diagnosis.healthCriticalAction')
      })
    } else if (healthScoreValue.value < 90) {
      report.push({
        type: 'warning',
        message: t('admin.ops.diagnosis.healthLow', { score: healthScoreValue.value }),
        impact: t('admin.ops.diagnosis.healthLowImpact'),
        action: t('admin.ops.diagnosis.healthLowAction')
      })
    }
  }

  if (report.length === 0) {
    report.push({
      type: 'info',
      message: t('admin.ops.diagnosis.healthy'),
      impact: t('admin.ops.diagnosis.healthyImpact')
    })
  }

  return report
})

</script>

<template>
  <AntCard class="ops-overview" size="small">
    <header class="ops-heading">
      <div class="ops-row ops-status">
        <span v-if="fullscreen">{{ t('admin.ops.title') }}</span>
        <AntBadge :status="loading ? 'processing' : overview ? 'success' : 'warning'" />
        <span v-if="loading">{{ t('admin.ops.loadingText') }}</span>
        <span v-else-if="overview">{{ t('admin.ops.ready') }}</span>
        <span v-if="lastUpdated">{{ t('common.refresh') }} · {{ lastUpdated.toLocaleString() }}</span>
        <span v-if="autoRefreshEnabled">{{ t('admin.ops.autoRefreshRemaining', { seconds: autoRefreshCountdown }) }}</span>
      </div>
      <div class="ops-row ops-actions">
        <template v-if="!fullscreen">
          <AntButton @click="emit('openConnections')">
            <template #icon><LinkOutlined /></template>{{ t('connections.title') }}
          </AntButton>
          <AntButton @click="emit('openAlertRules')">
            <template #icon><BellOutlined /></template>{{ t('admin.ops.alertRules.manage') }}
          </AntButton>
          <AntButton @click="emit('openSettings')">
            <template #icon><SettingOutlined /></template>{{ t('common.settings') }}
          </AntButton>
        </template>
        <AntButton type="text" :title="t(fullscreen ? 'admin.ops.exitFullscreen' : 'admin.ops.fullscreen.enter')"
          :aria-label="t(fullscreen ? 'admin.ops.exitFullscreen' : 'admin.ops.fullscreen.enter')"
          @click="fullscreen ? emit('exitFullscreen') : emit('enterFullscreen')">
          <template #icon><FullscreenExitOutlined v-if="fullscreen" /><FullscreenOutlined v-else /></template>
        </AntButton>
      </div>
      <div v-if="!fullscreen" class="ops-row ops-filters">
        <AntSelect :value="platform" :options="platformOptions" :aria-label="t('admin.groups.allPlatforms')"
          @update:value="emit('update:platform', String($event))" />
        <AntSelect :value="groupId ?? 0" :options="groupOptions" :aria-label="t('admin.groups.allGroups')" show-search
          option-filter-prop="label" :dropdown-match-select-width="false" @update:value="emit('update:group', Number($event) || null)" />
        <AntSelect :value="timeRange" :options="timeRangeOptions" :aria-label="t('admin.ops.systemLogs.timeRange')"
          :dropdown-match-select-width="false" @select="handleTimeRangeChange" />
        <AntButton :loading="loading" :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="handleToolbarRefresh">
          <template #icon><ReloadOutlined /></template>
        </AntButton>
      </div>
    </header>

    <AntAlert v-if="!overview && !loading" type="warning" show-icon :message="t('admin.ops.noSnapshot')" />
    <div v-if="overview" class="ops-summary">
      <section class="ops-live ops-tile">
        <div class="ops-health">
          <AntPopover :title="t('admin.ops.diagnosis.title')" :trigger="['hover', 'click', 'focus']" placement="bottom">
            <template #content>
              <div class="ops-diagnosis">
                <div v-for="(item, idx) in diagnosisReport" :key="idx">
                  <AntBadge :status="item.type === 'critical' ? 'error' : item.type === 'warning' ? 'warning' : 'processing'" />
                  {{ item.message }}
                  <p>{{ item.impact }}</p>
                  <p v-if="item.action">{{ item.action }}</p>
                </div>
              </div>
            </template>
            <AntButton type="text" class="ops-health-button" :aria-label="t('admin.ops.diagnosis.title')">
              <AntProgress type="circle" :size="fullscreen ? 138 : 100" :stroke-width="8" :stroke-color="healthScoreColor"
                :percent="isSystemIdle || healthScoreValue == null ? 100 : healthScoreValue">
                <template #format>
                  <span class="ops-score" :class="healthScoreClass">{{ isSystemIdle ? t('admin.ops.idleStatus') : (healthScoreValue ?? '—') }}</span>
                  <span class="ops-caption">{{ t('admin.ops.health') }}</span>
                </template>
              </AntProgress>
            </AntButton>
          </AntPopover>
          <template v-if="!fullscreen">
            <OpsMetricLabel :label="t('admin.ops.healthCondition')" :tip="t('admin.ops.healthHelp')" />
            <span :class="healthScoreClass">{{ isSystemIdle ? t('admin.ops.idleStatus') : healthScoreValue == null ? '—' : healthScoreValue >= 90 ? t('admin.ops.healthyStatus') : t('admin.ops.riskyStatus') }}</span>
          </template>
        </div>
        <div class="ops-realtime">
          <div class="ops-row">
            <AntBadge :status="adminSettingsStore.opsRealtimeMonitoringEnabled ? 'processing' : 'default'" />
            <OpsMetricLabel :label="t('admin.ops.realtime.title')" :tip="!fullscreen && t('admin.ops.tooltips.qps')" />
          </div>
          <AntSegmented v-model:value="realtimeWindow" size="small" :options="availableRealtimeWindows" :aria-label="t('admin.ops.realtime.title')" />
          <div class="ops-rates">
            <div v-for="rate in rates" :key="rate.label">
              <div class="ops-caption">{{ rate.label }}</div>
              <span>{{ rate.qps }} <small>QPS</small></span>
              <span>{{ rate.tps }} <small>{{ t('admin.ops.tps') }}</small></span>
            </div>
          </div>
        </div>
      </section>
      <section class="ops-metrics">
        <div v-for="metric in metrics" :key="metric.key" class="ops-tile ops-metric">
          <div class="ops-metric-head">
            <OpsMetricLabel :label="metric.label" :tip="!fullscreen && metric.tip" />
            <AntButton v-if="!fullscreen" size="small" type="link" @click="metric.open">{{ t('admin.ops.requestDetails.details') }}</AntButton>
          </div>
          <div v-if="metric.value" class="ops-value" :class="metric.tone">
            {{ metric.value }} <small v-if="metric.unit">{{ metric.unit }}</small>
          </div>
          <AntProgress v-if="metric.key === 'sla'" :show-info="false" size="small"
            :stroke-color="slaColor" :percent="Math.max(0, ((slaPercent ?? 0) - 90) * 10)" />
          <dl>
            <div v-for="item in metric.rows" :key="item.name">
              <dt>{{ item.name }}</dt>
              <dd :class="item.tone">{{ item.value }} <small v-if="item.unit">{{ item.unit }}</small></dd>
            </div>
          </dl>
        </div>
      </section>
    </div>
    <template v-if="overview">
      <OpsHostCards :overview="overview" :live="hostLive" :time-range="timeRange" />
      <OpsResources :overview="overview" :fullscreen="fullscreen" />
    </template>
    <BusinessDrawer :open="showCustomTimeRangeDialog" :title="t('admin.ops.timeRange.custom')" :width="420" class="ops-drawer" @close="showCustomTimeRangeDialog = false">
      <div class="ops-field-stack">
        <label>{{ t('admin.ops.customTimeRange.startTime') }}
          <AntDatePicker v-model:value="customStart" show-time :allow-clear="false" />
        </label>
        <label>{{ t('admin.ops.customTimeRange.endTime') }}
          <AntDatePicker v-model:value="customEnd" show-time :allow-clear="false" />
        </label>
        <AntAlert v-if="!validRange" show-icon type="warning" :message="t('admin.ops.invalidRange')" />
      </div>
      <template #footer>
        <AntButton @click="showCustomTimeRangeDialog = false">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :disabled="!validRange" @click="handleCustomTimeRangeConfirm">{{ t('common.confirm') }}</AntButton>
      </template>
    </BusinessDrawer>
  </AntCard>
</template>
