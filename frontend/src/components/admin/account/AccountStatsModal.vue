<template>
  <AccountDrawer
    :show="show"
    :title="t('admin.accounts.usageStatistics')"
    :account="account"
    width="extra-wide"
    @close="handleClose"
  >
    <template v-if="account" #status>
      <AntBadge :status="account.status === 'active' ? 'success' : account.status === 'error' ? 'error' : 'default'"
        :text="t(`admin.accounts.status.${account.status}`)" />
    </template>
    <div class="account-stats">
      <AntSpin v-if="loading" class="py-12" />
      <AntAlert v-else-if="loadFailed" type="error" show-icon :message="t('admin.accounts.statsLoadFailed')">
        <template #action><AntButton size="small" @click="loadStats">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <template v-else-if="stats">
        <div class="stats-summary">
          <div v-for="metric in mainMetrics" :key="metric.label">
            <span>{{ metric.label }}</span>
            <strong>{{ metric.value }}</strong>
            <div class="summary-hints">
              <small>{{ metric.hint }}</small>
              <small v-if="metric.standard">{{ metric.standard }}</small>
            </div>
          </div>
        </div>
        <div class="stats-details">
          <AntCard v-for="section in details" :key="section.label" :title="section.label" size="small">
            <div v-for="item in section.rows" :key="item.label" class="stats-row" :data-testid="item.id">
              <span>{{ item.label }}</span><b :class="{ 'text-red-500': item.warning }">{{ item.value }}</b>
            </div>
          </AntCard>
        </div>
        <AntCard :title="t('admin.accounts.stats.usageTrend')" size="small">
          <div class="stats-trend">
            <Line v-if="trendChartData" :data="trendChartData" :options="lineChartOptions" />
            <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.dashboard.noDataAvailable')" />
          </div>
        </AntCard>
        <AntCard size="small" class="stats-distribution" :body-style="{ padding: 0 }">
          <AntTabs size="small" :tab-bar-gutter="20" :aria-label="t('dashboard.usageDistribution')">
            <template #rightExtra>
              <AntSegmented v-model:value="metric" size="small" :aria-label="t('usage.distributionMetric')"
                :options="[{ value: 'tokens', label: t('admin.dashboard.metricTokens') }, { value: 'actual_cost', label: t('admin.dashboard.metricActualCost') }]" />
            </template>
            <AntTabPane key="models" :tab="t('usage.modelDistributionTab')">
              <ModelDistributionChart usage-layout :model-stats="stats.models || []" :metric="metric" v-bind="breakdown" />
            </AntTabPane>
            <AntTabPane key="inbound" :tab="t('usage.inboundEndpoint')">
              <EndpointDistributionChart usage-layout :endpoint-stats="stats.endpoints || []" :metric="metric" v-bind="breakdown" />
            </AntTabPane>
            <AntTabPane key="upstream" :tab="t('usage.upstreamEndpoint')">
              <EndpointDistributionChart usage-layout source="upstream" :endpoint-stats="[]"
                :upstream-endpoint-stats="stats.upstream_endpoints || []" :metric="metric" v-bind="breakdown" />
            </AntTabPane>
          </AntTabs>
        </AntCard>
      </template>
      <AntEmpty v-else :description="t('admin.accounts.stats.noData')" />
    </div>
    <template #footer>
      <span class="account-drawer-summary stats-period">{{ t('admin.accounts.last30DaysUsage') }}</span>
      <AntButton @click="handleClose">{{ t('common.close') }}</AntButton>
    </template>
  </AccountDrawer>
</template>

<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import { ref, watch, computed } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import AntSegmented from 'ant-design-vue/es/segmented'
import { getConsoleFontFamily } from '@/utils/consoleTypography'
import { useI18n } from 'vue-i18n'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler
} from '@/utils/siteChart'
import { Line } from 'vue-chartjs'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import AntCard from 'ant-design-vue/es/card'
import AntBadge from 'ant-design-vue/es/badge'
import AntAlert from 'ant-design-vue/es/alert'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import EndpointDistributionChart from '@/components/charts/EndpointDistributionChart.vue'
import { adminAPI } from '@/api/admin'
import type { Account, AccountUsageStatsResponse } from '@/types'

ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler
)

const { t } = useI18n()

const props = defineProps<{
  show: boolean
  account: Account | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const loading = ref(false)
const stats = ref<AccountUsageStatsResponse | null>(null)

const metric = ref<'tokens' | 'actual_cost'>('tokens')
// 明细沿用该账号有记录的日期范围，避免展开后查询到其他账号的用量。
const breakdown = computed(() => ({
  filters: { account_id: props.account?.id },
  startDate: stats.value?.history?.[0]?.date,
  endDate: stats.value?.history?.[stats.value.history.length - 1]?.date,
}))
const root = document.documentElement
const isDarkMode = ref(root.classList.contains('dark'))
useMutationObserver(root, () => { isDarkMode.value = root.classList.contains('dark') }, { attributes: true, attributeFilter: ['class'] })
const chartColors = computed(() => ({
  text: isDarkMode.value ? '#e5e7eb' : '#374151',
  grid: isDarkMode.value ? '#374151' : '#e5e7eb'
}))

// Line chart data
const trendChartData = computed(() => {
  if (!stats.value?.history?.length) return null

  // 运维监控关闭时后端不下发 upstream_errors，此时不画这条线。
  const hasUpstreamErrors = stats.value.summary.total_upstream_errors != null
  const upstreamErrorDatasets = hasUpstreamErrors
    ? [
        {
          label: t('admin.accounts.stats.upstreamErrors'),
          data: stats.value.history.map((h) => h.upstream_errors ?? 0),
          borderColor: '#ef4444',
          backgroundColor: 'rgba(239, 68, 68, 0.1)',
          fill: false,
          tension: 0.3,
          yAxisID: 'y1'
        }
      ]
    : []

  return {
    labels: stats.value.history.map((h) => h.label),
    datasets: [
      {
        label: t('usage.accountBilled') + ' (USD)',
        data: stats.value.history.map((h) => h.actual_cost),
        borderColor: '#3b82f6',
        backgroundColor: 'rgba(59, 130, 246, 0.1)',
        fill: true,
        tension: 0.3,
        yAxisID: 'y'
      },
      {
        label: t('usage.userBilled') + ' (USD)',
        data: stats.value.history.map((h) => h.user_cost),
        borderColor: '#10b981',
        backgroundColor: 'rgba(16, 185, 129, 0.08)',
        fill: false,
        tension: 0.3,
        borderDash: [5, 5],
        yAxisID: 'y'
      },
      {
        label: t('admin.accounts.stats.requests'),
        data: stats.value.history.map((h) => h.requests),
        borderColor: '#f97316',
        backgroundColor: 'rgba(249, 115, 22, 0.1)',
        fill: false,
        tension: 0.3,
        yAxisID: 'y1'
      },
      ...upstreamErrorDatasets
    ]
  }
})

// Line chart options with dual Y-axis
const lineChartOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  font: { family: getConsoleFontFamily() },
  interaction: {
    intersect: false,
    mode: 'index' as const
  },
  plugins: {
    legend: {
      position: 'top' as const,
      labels: {
        color: chartColors.value.text,
        usePointStyle: true,
        pointStyle: 'circle',
        padding: 15,
        font: {
          size: 13
        }
      }
    },
    tooltip: {
      callbacks: {
        label: (context: any) => {
          const label = context.dataset.label || ''
          const value = context.raw
          if (label.includes('USD')) {
            return `${label}: $${formatCost(value)}`
          }
          return `${label}: ${formatNumber(value)}`
        }
      }
    }
  },
  scales: {
    x: {
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        font: {
          size: 12
        },
        maxRotation: 45,
        minRotation: 0
      }
    },
    y: {
      type: 'linear' as const,
      display: true,
      position: 'left' as const,
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: '#3b82f6',
        font: {
          size: 12
        },
        callback: (value: string | number) => '$' + formatCost(Number(value))
      },
      title: {
        display: true,
        text: t('usage.accountBilled') + ' (USD)',
        color: '#3b82f6',
        font: {
          size: 13
        }
      }
    },
    y1: {
      type: 'linear' as const,
      display: true,
      position: 'right' as const,
      grid: {
        drawOnChartArea: false
      },
      ticks: {
        color: '#f97316',
        font: {
          size: 12
        },
        callback: (value: string | number) => formatNumber(Number(value))
      },
      title: {
        display: true,
        text: t('admin.accounts.stats.requests'),
        color: '#f97316',
        font: {
          size: 13
        }
      }
    }
  }
}))

const loadFailed = ref(false)
let requestVersion = 0
async function loadStats() {
  const version = ++requestVersion
  stats.value = null
  if (!props.show || !props.account) return
  metric.value = 'tokens'
  loadFailed.value = false
  loading.value = true
  try {
    const result = await adminAPI.accounts.getStats(props.account.id, 30)
    if (version === requestVersion) stats.value = result?.summary ? result : null
  } catch {
    if (version === requestVersion) loadFailed.value = true
  } finally {
    if (version === requestVersion) loading.value = false
  }
}
watch([() => props.show, () => props.account?.id], loadStats, { immediate: true })

const handleClose = () => {
  emit('close')
}

// Format helpers
const formatCost = (value: number): string => {
  if (value >= 1000) {
    return (value / 1000).toFixed(2) + 'K'
  } else if (value >= 1) {
    return value.toFixed(2)
  } else if (value >= 0.01) {
    return value.toFixed(3)
  }
  return value.toFixed(4)
}

const formatNumber = (value: number): string => {
  if (value >= 1_000_000) {
    return (value / 1_000_000).toFixed(2) + 'M'
  } else if (value >= 1_000) {
    return (value / 1_000).toFixed(2) + 'K'
  }
  return value.toLocaleString()
}

const formatTokens = (value: number): string => {
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const formatDuration = (ms: number): string => {
  if (ms >= 1000) {
    return `${(ms / 1000).toFixed(2)}s`
  }
  return `${Math.round(ms)}ms`
}

const label = (key: string) => t(`admin.accounts.stats.${key}`)
const cost = (value = 0) => `$${formatCost(value)}`
const mainMetrics = computed(() => {
  const summary = stats.value?.summary
  if (!summary) return []
  return [
    { label: label('totalCost'), value: cost(summary.total_cost), hint: `${t('usage.userBilled')} ${cost(summary.total_user_cost)}`, standard: `${t('admin.dashboard.standard')} ${cost(summary.total_standard_cost)}` },
    { label: label('totalRequests'), value: formatNumber(summary.total_requests), hint: `${label('avgDailyRequests')} ${formatNumber(Math.round(summary.avg_daily_requests))}` },
    { label: label('accumulatedTokens'), value: formatTokens(summary.total_tokens), hint: `${label('dailyAvgTokens')} ${formatTokens(Math.round(summary.avg_daily_tokens))}` },
    { label: label('avgDailyCost'), value: cost(summary.avg_daily_cost), hint: `${t('usage.userBilled')} ${cost(summary.avg_daily_user_cost)}` }
  ]
})
const details = computed(() => {
  const summary = stats.value?.summary
  if (!summary) return []
  const row = (label: string, value: string, id?: string, warning = false) => ({ label, value, id, warning })
  const daily = (day: typeof summary.today | typeof summary.highest_cost_day) => [
    row(t('usage.accountBilled'), cost(day?.cost)), row(t('usage.userBilled'), cost(day?.user_cost)),
    row(label('requests'), formatNumber(day?.requests || 0))
  ]
  return [
    { label: label('todayOverview'), rows: [
      ...daily(summary.today), row(label('tokens'), formatTokens(summary.today?.tokens || 0)),
      ...(summary.today_upstream_errors == null ? [] : [row(label('upstreamErrors'), formatNumber(summary.today_upstream_errors), 'today-upstream-errors', summary.today_upstream_errors > 0)])
    ] },
    { label: label('performance'), rows: [
      row(label('avgResponseTime'), formatDuration(summary.avg_duration_ms)),
      row(label('daysActive'), `${summary.actual_days_used} / ${summary.days}`),
      ...(summary.total_upstream_errors == null ? [] : [row(label('totalUpstreamErrors'), formatNumber(summary.total_upstream_errors), 'total-upstream-errors', summary.total_upstream_errors > 0)])
    ] },
    { label: label('highestCostDay'), rows: [row(label('date'), summary.highest_cost_day?.label || '-'), ...daily(summary.highest_cost_day)] },
    { label: label('highestRequestDay'), rows: [row(label('date'), summary.highest_request_day?.label || '-'), ...daily(summary.highest_request_day)] }
  ]
})
</script>

<style scoped>
.account-stats { display: grid; gap: 12px; grid-template-columns: minmax(0, 1fr); font-variant-numeric: tabular-nums; }
.stats-period { flex: 1; }
.summary-hints { display: flex; flex-wrap: wrap; gap: 0 10px; }
.summary-hints small { display: inline-block; }
.stats-summary, .stats-details { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
.stats-summary { padding-block: 0; }
.stats-summary strong { display: block; font-weight: 600; font-size: 22px; line-height: 1.6; }
.stats-summary small, .stats-summary span, .stats-row span { color: var(--ikun-muted); font-size: 13px; }
.stats-row { display: flex; justify-content: space-between; align-items: baseline; gap: 6px; line-height: 24px; }
.stats-row b { font-size: 13px; font-weight: 500; white-space: nowrap; }
.account-stats :deep(.ant-card) { min-width: 0; background: var(--ikun-panel); border-color: var(--ikun-line); }
.stats-trend { position: relative; height: clamp(180px, 21vh, 260px); display: flex; align-items: center; justify-content: center; }
.stats-distribution :deep(.ant-segmented) { background: var(--ikun-nav-hover); }
.stats-distribution :deep(.ant-segmented-item-selected), .stats-distribution :deep(.ant-segmented-thumb) { color: var(--ikun-accent); background: var(--ikun-panel); }
.stats-distribution :deep(.ant-tabs-nav) { margin: 0; padding-inline: 14px; gap: 8px; }
.stats-distribution :deep(.ant-tabs-tab) { padding-block: 12px; }
.stats-distribution :deep(.usage-distribution-data) { max-height: 310px; }
.stats-distribution :deep(.usage-chart-empty) { display: grid; place-items: center; min-height: 120px; }
@media (max-width: 840px) {
  .stats-summary, .stats-details { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 540px) {
  .stats-distribution :deep(.ant-tabs-nav) { flex-wrap: wrap; gap: 0; padding-inline: 10px; }
  .stats-distribution :deep(.ant-tabs-nav-wrap) { flex: 1 0 100%; }
  .stats-distribution :deep(.ant-tabs-extra-content) { padding-block: 6px; }
  .stats-details { grid-template-columns: minmax(0, 1fr); }
  .stats-summary strong { font-size: 19px; }
  .stats-trend { height: 230px; }
}
</style>
