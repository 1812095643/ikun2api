<script setup lang="ts">
import { ref, computed, onMounted, shallowRef } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import { ApiOutlined, ClockCircleOutlined, DashboardOutlined, DatabaseOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'

import { adminAPI } from '@/api/admin'
import { ticketAPI } from '@/api/workspace'
import type {
  DashboardStats,
  TrendDataPoint,
  ModelStat,
  UserUsageTrendPoint,
  UserSpendingRankingItem
} from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import DashboardMetricStrip from '@/components/dashboard/DashboardMetricStrip.vue'
import DashboardCostMetric from '@/components/dashboard/DashboardCostMetric.vue'
import DashboardFilters from '@/components/dashboard/DashboardFilters.vue'
import DashboardTrendPanel from '@/components/dashboard/DashboardTrendPanel.vue'
import DashboardSegmented from '@/components/dashboard/DashboardSegmented.vue'
import AdminDashboardHealth from '@/components/dashboard/AdminDashboardHealth.vue'
import BusinessReportDashboardPanel from '@/components/dashboard/BusinessReportDashboardPanel.vue'
import { formatTrendBucket } from '@/components/dashboard/formatTrendBucket'
import { formatCompactNumber } from '@/utils/format'
import { getConsoleFontFamily } from '@/utils/consoleTypography'
import '@/styles/dashboard.css'

import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
} from '@/utils/siteChart'
import { Line } from 'vue-chartjs'

// Register Chart.js components
ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
)

const { t, locale } = useI18n()
const appStore = useAppStore()
const router = useRouter()
const adminTickets = ticketAPI(true)
const stats = ref<DashboardStats | null>(null)
const unreadTickets = shallowRef<number | null>(null)
const loading = ref(false)
const chartsLoading = ref(false)
const snapshotFailed = shallowRef(false)
const userTrendLoading = ref(false)
const userTrendFailed = shallowRef(false)
const rankingLoading = ref(false)
const rankingError = ref(false)

// Chart data
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const userTrend = ref<UserUsageTrendPoint[]>([])
const userTrendMetric = ref<'tokens' | 'actual_cost'>('tokens')
const userTrendOptions = computed(() => [
  { value: 'tokens' as const, label: t('admin.dashboard.tokens') },
  { value: 'actual_cost' as const, label: t('admin.dashboard.actualSpending') },
])
const rankingItems = ref<UserSpendingRankingItem[]>([])
const rankingTotalActualCost = ref(0)
const rankingTotalRequests = ref(0)
const rankingTotalTokens = ref(0)
let chartLoadSeq = 0
let usersTrendLoadSeq = 0
let rankingLoadSeq = 0
let ticketLoadSeq = 0
const rankingLimit = 12

// Helper function to format date in local timezone
const formatLocalDate = (date: Date): string => {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

const getLast24HoursRangeDates = (): { start: string; end: string } => {
  const end = new Date()
  const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
  return {
    start: formatLocalDate(start),
    end: formatLocalDate(end)
  }
}

// Date range
const granularity = ref<'day' | 'hour'>('hour')
const defaultRange = getLast24HoursRangeDates()
const startDate = ref(defaultRange.start)
const endDate = ref(defaultRange.end)

const root = document.documentElement
const isDarkMode = shallowRef(root.classList.contains('dark'))
useMutationObserver(root, () => { isDarkMode.value = root.classList.contains('dark') }, {
  attributes: true, attributeFilter: ['class'],
})

// Chart colors
const chartColors = computed(() => ({
  text: isDarkMode.value ? '#e5e7eb' : '#374151',
  grid: isDarkMode.value ? '#333941' : '#e7ebf0'
}))

// Line chart options (for user trend chart)
const lineOptions = computed(() => ({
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
      itemSort: (a: any, b: any) => {
        const aValue = typeof a?.raw === 'number' ? a.raw : Number(a?.parsed?.y ?? 0)
        const bValue = typeof b?.raw === 'number' ? b.raw : Number(b?.parsed?.y ?? 0)
        return bValue - aValue
      },
      callbacks: {
        label: (context: any) => {
          return `${context.dataset.label}: ${formatUserTrendValue(Number(context.raw))}`
        }
      }
    }
  },
  scales: {
    x: {
      grid: { display: false },
      ticks: {
        color: chartColors.value.text,
        autoSkip: true,
        autoSkipPadding: 16,
        maxTicksLimit: 6,
        minRotation: 0,
        maxRotation: 0,
        callback: formatUserTrendTick,
        font: {
          size: 12
        }
      }
    },
    y: {
      beginAtZero: true,
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        font: {
          size: 12
        },
        callback: (value: string | number) => formatUserTrendValue(Number(value))
      }
    }
  }
}))

// User trend chart data
const userTrendChartData = computed(() => {
  if (!userTrend.value?.length) return null

  const getDisplayName = (point: UserUsageTrendPoint): string => {
    const username = point.username?.trim()
    if (username) {
      return username
    }

    const email = point.email?.trim()
    if (email) {
      return email
    }

    return t('admin.redeem.userPrefix', { id: point.user_id })
  }

  // Group by user_id to avoid merging different users with the same display name
  const userGroups = new Map<number, { name: string; data: Map<string, number> }>()
  const allDates = new Set<string>()

  userTrend.value.forEach((point) => {
    allDates.add(point.date)
    const key = point.user_id
    if (!userGroups.has(key)) {
      userGroups.set(key, { name: getDisplayName(point), data: new Map() })
    }
    userGroups.get(key)!.data.set(point.date, userTrendMetric.value === 'tokens' ? point.tokens : point.actual_cost)
  })

  const sortedDates = Array.from(allDates).sort()
  const colors = [
    '#3b82f6',
    '#10b981',
    '#f59e0b',
    '#ef4444',
    '#8b5cf6',
    '#ec4899',
    '#14b8a6',
    '#f97316',
    '#6366f1',
    '#84cc16',
    '#06b6d4',
    '#a855f7'
  ]

  const datasets = Array.from(userGroups.values()).map((group, idx) => ({
    label: group.name,
    data: sortedDates.map((date) => group.data.get(date) || 0),
    borderColor: colors[idx % colors.length],
    backgroundColor: `${colors[idx % colors.length]}20`,
    fill: false,
    tension: 0.3
  }))

  return {
    labels: sortedDates,
    datasets
  }
})

function formatUserTrendTick(value: string | number): string {
  const dates = userTrendChartData.value?.labels
  if (!dates?.length) return ''
  const singleDay = dates[0].slice(0, 10) === dates[dates.length - 1].slice(0, 10)
  return formatTrendBucket(dates[Number(value)] ?? '', singleDay)
}

// Format helpers
const formatUserTrendValue = (value: number): string =>
  userTrendMetric.value === 'tokens' ? formatTokens(value) : `$${formatCost(value)}`

const formatTokens = (value: number | undefined): string => {
  if (value === undefined || value === null) return '0'
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const toFiniteNumber = (value: unknown): number => {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

const formatNumber = (value: number | null | undefined): string => {
  return toFiniteNumber(value).toLocaleString()
}

const formatCost = (value: number | null | undefined): string => {
  const safeValue = toFiniteNumber(value)
  if (safeValue >= 1000) {
    return (safeValue / 1000).toFixed(2) + 'K'
  } else if (safeValue >= 1) {
    return safeValue.toFixed(2)
  } else if (safeValue >= 0.01) {
    return safeValue.toFixed(3)
  }
  return safeValue.toFixed(4)
}

const formatDuration = (ms: number) => {
  if (ms >= 1000) {
    return { value: (ms / 1000).toFixed(2), suffix: 's' }
  }
  return { value: String(Math.round(ms)), suffix: 'ms' }
}

const goToUserUsage = (item: UserSpendingRankingItem) => {
  void router.push({
    path: '/admin/usage',
    query: {
      user_id: String(item.user_id),
      start_date: startDate.value,
      end_date: endDate.value
    }
  })
}

const overview = computed(() => {
  const data = stats.value
  if (!data) return []
  const total = (value: string) => t('dashboard.countTotal', { value })
  return [
    {
      label: t('admin.dashboard.todayRequests'), value: formatTokens(data.today_requests),
      detail: total(formatNumber(data.total_requests)), fullValue: formatNumber(data.today_requests),
      icon: ApiOutlined, tone: 'accent' as const,
    },
    {
      label: t('admin.dashboard.todayTokens'), value: formatTokens(data.today_tokens),
      detail: total(formatTokens(data.total_tokens)), fullValue: formatNumber(data.today_tokens), icon: DatabaseOutlined,
    },
    {
      label: t('admin.dashboard.avgResponse'),
      ...(data.total_requests > 0 ? formatDuration(data.average_duration_ms) : { value: '—' }),
      detail: t('admin.dashboard.todayActiveUsers', { count: formatNumber(data.active_users) }), icon: ClockCircleOutlined,
    },
  ]
})

const statsTime = computed(() => {
  const value = stats.value?.stats_updated_at
  if (!value || !Number.isFinite(Date.parse(value)) || Date.parse(value) <= 0) return ''
  return new Intl.DateTimeFormat(locale?.value, { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' }).format(new Date(value))
})

// 筛选只刷新下方统计，今日和累计指标仍使用站点口径。
const onDateRangeChange = (range: {
  startDate: string
  endDate: string
  preset: string | null
}) => {
  // Auto-select granularity based on date range
  const start = new Date(range.startDate)
  const end = new Date(range.endDate)
  const daysDiff = Math.ceil((end.getTime() - start.getTime()) / (1000 * 60 * 60 * 24))

  // If range is 1 day, use hourly granularity
  if (daysDiff <= 1) {
    granularity.value = 'hour'
  } else {
    granularity.value = 'day'
  }

  loadChartData()
}

// Load data
const loadDashboardSnapshot = async (includeStats: boolean) => {
  const currentSeq = ++chartLoadSeq
  const shouldIncludeStats = includeStats || !stats.value
  if (shouldIncludeStats && !stats.value) loading.value = true
  chartsLoading.value = true
  snapshotFailed.value = false
  try {
    const response = await adminAPI.dashboard.getSnapshotV2({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      include_stats: shouldIncludeStats,
      include_trend: true,
      include_model_stats: true,
      include_group_stats: false,
      include_users_trend: false
    })
    if (currentSeq !== chartLoadSeq) return
    if (shouldIncludeStats && response.stats) {
      stats.value = response.stats
    }
    trendData.value = response.trend || []
    modelStats.value = response.models || []
  } catch (error) {
    if (currentSeq !== chartLoadSeq) return
    snapshotFailed.value = true
    appStore.showError(t('admin.dashboard.failedToLoad'))
    console.error('Error loading dashboard snapshot:', error)
  } finally {
    if (currentSeq === chartLoadSeq) {
      loading.value = false
      chartsLoading.value = false
    }
  }
}

const setUserTrendMetric = (metric: 'tokens' | 'actual_cost') => {
  if (userTrendMetric.value === metric) return
  userTrendMetric.value = metric
  userTrend.value = []
  loadUsersTrend()
}

const loadUsersTrend = async () => {
  const currentSeq = ++usersTrendLoadSeq
  userTrendLoading.value = true
  userTrendFailed.value = false
  try {
    const response = await adminAPI.dashboard.getUserUsageTrend({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      limit: 12,
      metric: userTrendMetric.value
    })
    if (currentSeq !== usersTrendLoadSeq) return
    userTrend.value = response.trend || []
  } catch (error) {
    if (currentSeq !== usersTrendLoadSeq) return
    console.error('Error loading users trend:', error)
    userTrendFailed.value = true
    userTrend.value = []
  } finally {
    if (currentSeq === usersTrendLoadSeq) {
      userTrendLoading.value = false
    }
  }
}

const loadUserSpendingRanking = async () => {
  const currentSeq = ++rankingLoadSeq
  rankingLoading.value = true
  rankingError.value = false
  try {
    const response = await adminAPI.dashboard.getUserSpendingRanking({
      start_date: startDate.value,
      end_date: endDate.value,
      limit: rankingLimit
    })
    if (currentSeq !== rankingLoadSeq) return
    rankingItems.value = response.ranking || []
    rankingTotalActualCost.value = response.total_actual_cost || 0
    rankingTotalRequests.value = response.total_requests || 0
    rankingTotalTokens.value = response.total_tokens || 0
  } catch (error) {
    if (currentSeq !== rankingLoadSeq) return
    console.error('Error loading user spending ranking:', error)
    rankingItems.value = []
    rankingTotalActualCost.value = 0
    rankingTotalRequests.value = 0
    rankingTotalTokens.value = 0
    rankingError.value = true
  } finally {
    if (currentSeq === rankingLoadSeq) {
      rankingLoading.value = false
    }
  }
}

async function loadUnreadTickets() {
  const currentSeq = ++ticketLoadSeq
  try {
    // 工单列表按工单去重统计，导航提醒则统计未读消息条数。
    const result = await adminTickets.list({ page: 1, page_size: 1, search: '', status: '', unread_only: true })
    if (currentSeq === ticketLoadSeq) unreadTickets.value = result.stats?.unread ?? null
  } catch {
    if (currentSeq === ticketLoadSeq) unreadTickets.value = null
  }
}

const loadDashboardStats = async () => {
  await Promise.all([
    loadDashboardSnapshot(true),
    loadUsersTrend(),
    loadUserSpendingRanking(),
    loadUnreadTickets(),
  ])
}

const loadChartData = async () => {
  await Promise.all([
    loadDashboardSnapshot(false),
    loadUsersTrend(),
    loadUserSpendingRanking()
  ])
}

onMounted(() => {
  loadDashboardStats()
})
</script>

<template>
  <AppLayout>
    <div class="dash-page">
      <section class="dash-section" aria-labelledby="admin-overview-heading">
        <div class="dash-section-head">
          <h2 id="admin-overview-heading">{{ t('admin.dashboard.operatingOverview') }}</h2>
          <span v-if="stats?.stats_stale" class="dash-stale" role="status">{{ t('admin.dashboard.delayedStats') }}</span>
          <span v-if="statsTime" class="dash-panel-hint">{{ t('dashboard.updatedAt', { time: statsTime }) }}</span>
        </div>
        <DashboardMetricStrip v-if="stats" class="dash-metrics--with-costs dash-metrics--admin"
          :label="t('admin.dashboard.operatingOverview')" :items="overview">
          <template #append>
            <div class="dash-metric dash-metric--throughput ikun-metric-card">
              <dt class="ikun-metric-heading">
                <span>{{ t('admin.dashboard.lastFiveMinutes') }}</span>
                <span class="ikun-metric-icon" aria-hidden="true"><DashboardOutlined /></span>
              </dt>
              <dd class="dash-throughput-values">
                <span><strong :title="formatNumber(stats.rpm)">{{ formatCompactNumber(stats.rpm) }}</strong><small>RPM</small></span>
                <span><strong :title="formatNumber(stats.tpm)">{{ formatCompactNumber(stats.tpm) }}</strong><small>TPM</small></span>
              </dd>
            </div>
            <DashboardCostMetric :label="t('admin.dashboard.costBreakdown')" :format-amount="formatCost" show-account-cost
              :today="{ actual: stats.today_actual_cost, account: stats.today_account_cost, standard: stats.today_cost }"
              :total="{ actual: stats.total_actual_cost, account: stats.total_account_cost, standard: stats.total_cost }" />
          </template>
        </DashboardMetricStrip>
        <div v-else class="dash-panel dash-empty" :aria-busy="loading">
          <LoadingSpinner v-if="loading" />
          <span v-else role="status">{{ t('dashboard.dataUnavailable') }}</span>
        </div>
      </section>

      <section class="dash-section" aria-labelledby="admin-analysis-heading">
        <div class="dash-section-head dash-analysis-head">
          <h2 id="admin-analysis-heading">{{ t('dashboard.analysis') }}</h2>
          <DashboardFilters v-model:start-date="startDate" v-model:end-date="endDate" v-model:granularity="granularity"
            :loading="chartsLoading || userTrendLoading || rankingLoading" @range-change="onDateRangeChange"
            @granularity-change="loadChartData" @refresh="loadDashboardStats" />
        </div>
        <div class="dash-main-grid" :class="{ 'dash-main-grid--side': stats }">
          <DashboardTrendPanel :points="trendData" :loading="chartsLoading" :failed="snapshotFailed" />
          <AdminDashboardHealth v-if="stats" :stats="stats" :unread-tickets="unreadTickets" />
        </div>
        <div class="dash-detail-grid" :class="{ 'dash-detail-grid--compact': !modelStats.length && !rankingItems.length }">
          <ModelDistributionChart
            dashboard="admin" :model-stats="snapshotFailed ? [] : modelStats" :enable-ranking-view="true"
            :ranking-items="rankingItems" :ranking-total-actual-cost="rankingTotalActualCost"
            :ranking-total-requests="rankingTotalRequests" :ranking-total-tokens="rankingTotalTokens"
            :loading="chartsLoading" :distribution-error="snapshotFailed" :ranking-loading="rankingLoading" :ranking-error="rankingError"
            :start-date="startDate" :end-date="endDate" @ranking-click="goToUserUsage"
          />
          <section class="dash-panel dash-user-trend" :aria-busy="userTrendLoading">
            <div class="dash-panel-head">
              <h3>{{ t('admin.dashboard.userUsageTrend') }}</h3>
              <DashboardSegmented
                :label="t('admin.dashboard.userUsageTrend')" :options="userTrendOptions"
                :model-value="userTrendMetric" @update:model-value="setUserTrendMetric"
              />
            </div>
            <div v-if="userTrendLoading" class="dash-empty"><LoadingSpinner /></div>
            <div v-else-if="userTrendChartData" class="dash-chart">
              <Line :data="userTrendChartData" :options="lineOptions" />
            </div>
            <div v-else class="dash-empty" role="status">
              {{ t(userTrendFailed ? 'dashboard.dataUnavailable' : 'dashboard.noUsagePeriod') }}
            </div>
          </section>
        </div>
      </section>

      <section class="dash-section" aria-labelledby="business-report-dashboard-title">
        <BusinessReportDashboardPanel />
      </section>
    </div>
  </AppLayout>
</template>
