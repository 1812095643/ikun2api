<template>
  <component :is="isFullscreen ? 'div' : AppLayout" :class="isFullscreen ? 'min-h-screen' : ''">
    <AntConfigProvider :theme="opsTheme">
      <div class="ops-workspace" :class="{ 'ops-fullscreen': isFullscreen }">
        <AntTabs v-if="navigationReady" :active-key="activeTab" class="ops-page-tabs" :animated="false" @update:active-key="selectTab">
          <AntTabPane v-if="opsEnabled" key="overview" :tab="t('admin.ops.workspace.overview')">
            <div class="ops-pane">
              <AntAlert v-if="errorMessage" type="error" show-icon :message="errorMessage" />
              <OpsDashboardSkeleton v-if="!hasLoadedOnce" />
              <OpsDashboardHeader
                v-else
                :overview="overview"
                :host-live="activeTab === 'overview' && visibility === 'visible' && adminSettingsStore.opsRealtimeMonitoringEnabled"
                :platform="platform"
                :group-id="groupId"
                :time-range="timeRange"
                :loading="loading"
                :last-updated="lastUpdated"
                :thresholds="metricThresholds"
                :auto-refresh-enabled="autoRefreshEnabled"
                :auto-refresh-countdown="autoRefreshCountdown"
                :fullscreen="isFullscreen"
                :custom-start-time="customStartTime"
                :custom-end-time="customEndTime"
                @update:time-range="onTimeRangeChange"
                @update:platform="onPlatformChange"
                @update:group="onGroupChange"
                @update:custom-time-range="onCustomTimeRangeChange"
                @refresh="fetchData"
                @open-request-details="handleOpenRequestDetails"
                @open-error-details="openErrorDetails"
                @open-connections="openConnections"
                @open-settings="openSettings('general')"
                @open-alert-rules="alertEditorId = null; showAlertRulesCard = true"
                @enter-fullscreen="enterFullscreen"
                @exit-fullscreen="exitFullscreen"
              />

              <section v-if="hasLoadedOnce" class="ops-trend-grid" :aria-label="t('admin.ops.workspace.trends')">
                <div class="ops-trend-pair ops-trend-pair--traffic">
                  <OpsThroughputTrendChart
                    :points="throughputTrend?.points ?? []"
                    :by-platform="throughputTrend?.by_platform ?? []"
                    :top-groups="throughputTrend?.top_groups ?? []"
                    :loading="loadingTrend"
                    :time-range="timeRange"
                    :fullscreen="isFullscreen"
                    @select-platform="handleThroughputSelectPlatform"
                    @select-group="handleThroughputSelectGroup"
                    @open-details="handleOpenRequestDetails"
                  />
                  <OpsConcurrencyCard :platform-filter="platform" :group-id-filter="groupId" :refresh-token="dashboardRefreshToken" />
                </div>
                <div class="ops-trend-pair">
                  <OpsErrorTrendChart
                    :points="errorTrend?.points ?? []"
                    :loading="loadingErrorTrend"
                    :time-range="timeRange"
                    @open-request-errors="openErrorDetails('request')"
                    @open-upstream-errors="openErrorDetails('upstream')"
                  />
                  <OpsErrorDistributionChart
                    :data="errorDistribution"
                    :loading="loadingErrorDistribution"
                    @open-details="openErrorDetails('request')"
                  />
                </div>
                <div class="ops-trend-pair ops-trend-pair--equal">
                  <OpsLatencyChart :latency-data="latencyHistogram" :loading="loadingLatency" />
                  <OpsSwitchRateTrendChart
                    :points="switchTrend?.points ?? []"
                    :loading="loadingSwitchTrend"
                    :time-range="switchTrendTimeRange"
                    :fullscreen="isFullscreen"
                  />
                </div>
              </section>

              <OpsOpenAITokenStatsCard v-if="hasLoadedOnce && showOpenAITokenStats"
                :platform-filter="platform" :group-id-filter="groupId" :refresh-token="dashboardRefreshToken" />
            </div>
          </AntTabPane>

          <AntTabPane v-if="opsEnabled && (showAlertEvents || activeTab === 'incidents')" key="incidents" :tab="t('admin.ops.enhanced.title')">
            <OpsIncidentEvents v-if="opsReady" :active="activeTab === 'incidents'" :filters="incidentFilters"
              :refresh-token="listRefreshToken" :time-range="timeRange" @change-time="onTimeRangeChange"
              @clear-scope="platform = ''; groupId = null" @settings="openSettings('monitor')" />
          </AntTabPane>

          <AntTabPane v-if="opsEnabled" key="logs" :tab="t('admin.ops.systemLogs.title')">
            <OpsSystemLogTable v-if="opsReady" :active="activeTab === 'logs'"
              :platform-filter="platform" :refresh-token="listRefreshToken" />
          </AntTabPane>

          <AntTabPane key="audit" :tab="t('nav.auditLogs')">
            <OpsAuditLogPane :active="activeTab === 'audit'" />
          </AntTabPane>
        </AntTabs>

        <!-- Settings Dialog (hidden in fullscreen mode) -->
        <template v-if="!isFullscreen && opsEnabled">
          <OpsSettingsDialog :show="showSettingsDialog" :initial-section="settingsSection" @close="showSettingsDialog = false" @saved="onSettingsSaved" />

          <BusinessDrawer :open="showAlertRulesCard" :title="t('admin.ops.alertRules.title')" :width="1100" class="ops-drawer" @close="showAlertRulesCard = false">
            <OpsAlertRulesCard v-if="showAlertRulesCard" :initial-rule-id="alertEditorId" />
          </BusinessDrawer>

          <OpsErrorDetailsModal
            :show="showErrorDetails"
            :time-range="timeRange"
            :custom-start-time="customStartTime"
            :custom-end-time="customEndTime"
            :platform="platform"
            :group-id="groupId"
            :error-type="errorDetailsType"
            :resume-state="resumeListState"
            @update:show="showErrorDetails = $event"
            @openErrorDetail="openError"
          />

          <OpsErrorDetailModal v-model:show="showErrorModal" :error-id="selectedErrorId" :error-type="errorDetailsType" :back-to-list="detailReturnTarget !== null" @back="handleBackToList" />

          <OpsRequestDetailsModal
            v-model="showRequestDetails"
            :time-range="timeRange"
            :preset="requestDetailsPreset"
            :custom-start-time="customStartTime"
            :custom-end-time="customEndTime"
            :platform="platform"
            :group-id="groupId"
            :resume-state="resumeListState"
            @openErrorDetail="openError"
          />
        </template>
        <ConnectionDiagnosticsPanel v-if="!isFullscreen && connectionScope" :initial="connectionScope"
          :from-platform="!!platform && !connectionScope.request_id" @close="closeConnections" />
      </div>
    </AntConfigProvider>
  </component>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, provide, ref, shallowRef, watch } from 'vue'
import { useDebounceFn, useDocumentVisibility, useIntervalFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import AntConfigProvider from 'ant-design-vue/es/config-provider'
import AntAlert from 'ant-design-vue/es/alert'
import AntTabs from 'ant-design-vue/es/tabs'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import type { ConnectionQuery } from '@/api/admin/connectionDiagnostics'
import { monitoringRange, openConnectionKey, requestScope } from './utils/connectionScope'
import '@/styles/admin-ops.css'
import {
  opsAPI,
  type OpsDashboardOverview,
  type OpsErrorDistributionResponse,
  type OpsErrorTrendResponse,
  type OpsLatencyHistogramResponse,
  type OpsThroughputTrendResponse,
  type OpsMetricThresholds
} from '@/api/admin/ops'
import { useAdminSettingsStore, useAppStore } from '@/stores'
import OpsDashboardHeader from './components/OpsDashboardHeader.vue'
import OpsDashboardSkeleton from './components/OpsDashboardSkeleton.vue'
import OpsConcurrencyCard from './components/OpsConcurrencyCard.vue'
import OpsErrorDetailModal from './components/OpsErrorDetailModal.vue'
import OpsErrorDistributionChart from './components/OpsErrorDistributionChart.vue'
import OpsErrorDetailsModal from './components/OpsErrorDetailsModal.vue'
import OpsErrorTrendChart from './components/OpsErrorTrendChart.vue'
import OpsLatencyChart from './components/OpsLatencyChart.vue'
import OpsThroughputTrendChart from './components/OpsThroughputTrendChart.vue'
import OpsSwitchRateTrendChart from './components/OpsSwitchRateTrendChart.vue'
import OpsOpenAITokenStatsCard from './components/OpsOpenAITokenStatsCard.vue'
import OpsRequestDetailsModal, { type OpsRequestDetailsPreset } from './components/OpsRequestDetailsModal.vue'
import OpsSettingsDialog from './components/OpsSettingsDialog.vue'
import OpsAlertRulesCard from './components/OpsAlertRulesCard.vue'

const AntTabPane = AntTabs.TabPane
const OpsAuditLogPane = defineAsyncComponent(() => import('./components/OpsAuditLogPane.vue'))
const OpsIncidentEvents = defineAsyncComponent(() => import('./components/OpsIncidentEvents.vue'))
const OpsSystemLogTable = defineAsyncComponent(() => import('./components/OpsSystemLogTable.vue'))
const ConnectionDiagnosticsPanel = defineAsyncComponent(() => import('@/components/admin/diagnostics/ConnectionDiagnosticsPanel.vue'))
const opsTheme = { token: { fontSize: 14, fontSizeSM: 12, fontSizeLG: 16 } }
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const adminSettingsStore = useAdminSettingsStore()
const visibility = useDocumentVisibility()
const { t } = useI18n()

const opsEnabled = computed(() => adminSettingsStore.opsMonitoringEnabled)
const navigationReady = ref(false)
const opsReady = ref(false)

type TimeRange = '5m' | '30m' | '1h' | '6h' | '24h' | 'custom'
const allowedTimeRanges = new Set<TimeRange>(['5m', '30m', '1h', '6h', '24h', 'custom'])

type QueryMode = 'auto' | 'raw' | 'preagg'
const allowedQueryModes = new Set<QueryMode>(['auto', 'raw', 'preagg'])

const loading = ref(true)
const hasLoadedOnce = ref(false)
const errorMessage = ref('')
const lastUpdated = ref<Date | null>(null)

const timeRange = ref<TimeRange>('1h')
const platform = ref<string>('')
const groupId = ref<number | null>(null)
const queryMode = ref<QueryMode>('auto')
const customStartTime = ref<string | null>(null)
const customEndTime = ref<string | null>(null)
const incidentFilters = computed(() => ({
  platform: platform.value || undefined, group_id: groupId.value ?? undefined,
  ...(timeRange.value === 'custom' && customStartTime.value && customEndTime.value
    ? { start_time: customStartTime.value, end_time: customEndTime.value }
    : { time_range: timeRange.value === 'custom' ? '1h' : timeRange.value })
}))
const switchTrendWindowHours = 5
const switchTrendTimeRange = `${switchTrendWindowHours}h`
const switchTrendWindowMs = switchTrendWindowHours * 60 * 60 * 1000

const QUERY_KEYS = {
  timeRange: 'tr',
  start: 'start_time',
  end: 'end_time',
  platform: 'platform',
  groupId: 'group_id',
  queryMode: 'mode',
  fullscreen: 'fullscreen',

  // Deep links
  openErrorDetails: 'open_error_details',
  errorType: 'error_type',
  alertRuleId: 'alert_rule_id',
  openAlertRules: 'open_alert_rules'
} as const

const isApplyingRouteQuery = ref(false)
const isSyncingRouteQuery = ref(false)

// Fullscreen mode
const isFullscreen = computed(() => {
  const val = route.query[QUERY_KEYS.fullscreen]
  return opsEnabled.value && route.query.tab !== 'audit' && (val === '1' || val === 'true')
})

function exitFullscreen() {
  const nextQuery = { ...route.query }
  delete nextQuery[QUERY_KEYS.fullscreen]
  router.replace({ query: nextQuery })
}

function enterFullscreen() {
  const nextQuery = { ...route.query, [QUERY_KEYS.fullscreen]: '1' }
  router.replace({ query: nextQuery })
}

function handleKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && isFullscreen.value) {
    exitFullscreen()
  }
}

let dashboardFetchController: AbortController | null = null
let dashboardFetchSeq = 0

function isCanceledRequest(err: unknown): boolean {
  return (
    !!err &&
    typeof err === 'object' &&
    'code' in err &&
    (err as Record<string, unknown>).code === 'ERR_CANCELED'
  )
}

function abortDashboardFetch() {
  if (dashboardFetchController) {
    dashboardFetchController.abort()
    dashboardFetchController = null
  }
}

const readQueryString = (key: string): string => {
  const value = route.query[key]
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

const readQueryNumber = (key: string): number | null => {
  const raw = readQueryString(key)
  if (!raw) return null
  const n = Number.parseInt(raw, 10)
  return Number.isFinite(n) ? n : null
}

const applyRouteQueryToState = () => {
  const nextTimeRange = readQueryString(QUERY_KEYS.timeRange) as TimeRange
  const start = readQueryString(QUERY_KEYS.start)
  const end = readQueryString(QUERY_KEYS.end)
  const hasCustomRange = nextTimeRange === 'custom' && Date.parse(start) < Date.parse(end)
  timeRange.value = allowedTimeRanges.has(nextTimeRange) && (nextTimeRange !== 'custom' || hasCustomRange) ? nextTimeRange : '1h'
  customStartTime.value = hasCustomRange ? start : null
  customEndTime.value = hasCustomRange ? end : null

  platform.value = readQueryString(QUERY_KEYS.platform) || ''

  const groupIdRaw = readQueryNumber(QUERY_KEYS.groupId)
  groupId.value = typeof groupIdRaw === 'number' && groupIdRaw > 0 ? groupIdRaw : null

  const nextMode = readQueryString(QUERY_KEYS.queryMode)
  if (nextMode && allowedQueryModes.has(nextMode as QueryMode)) {
    queryMode.value = nextMode as QueryMode
  } else {
    const fallback = adminSettingsStore.opsQueryModeDefault || 'auto'
    queryMode.value = allowedQueryModes.has(fallback as QueryMode) ? (fallback as QueryMode) : 'auto'
  }

}

const buildQueryFromState = () => {
  const next: Record<string, any> = { ...route.query }

  Object.values(QUERY_KEYS).forEach((k) => {
    delete next[k]
  })

  if (timeRange.value !== '1h') next[QUERY_KEYS.timeRange] = timeRange.value
  if (timeRange.value === 'custom') {
    next[QUERY_KEYS.start] = customStartTime.value
    next[QUERY_KEYS.end] = customEndTime.value
  }
  if (isFullscreen.value) next[QUERY_KEYS.fullscreen] = '1'
  if (platform.value) next[QUERY_KEYS.platform] = platform.value
  if (typeof groupId.value === 'number' && groupId.value > 0) next[QUERY_KEYS.groupId] = String(groupId.value)
  if (queryMode.value !== 'auto') next[QUERY_KEYS.queryMode] = queryMode.value

  return next
}

const syncQueryToRoute = useDebounceFn(async () => {
  if (isApplyingRouteQuery.value || route.name !== 'AdminOps') return
  const nextQuery = buildQueryFromState()

  const curr = route.query as Record<string, any>
  const nextKeys = Object.keys(nextQuery)
  const currKeys = Object.keys(curr)
  const sameLength = nextKeys.length === currKeys.length
  const sameValues = sameLength && nextKeys.every((k) => String(curr[k] ?? '') === String(nextQuery[k] ?? ''))
  if (sameValues) return

  try {
    isSyncingRouteQuery.value = true
    await router.replace({ query: nextQuery })
  } finally {
    isSyncingRouteQuery.value = false
  }
}, 250)

const overview = ref<OpsDashboardOverview | null>(null)
const metricThresholds = ref<OpsMetricThresholds | null>(null)

const throughputTrend = ref<OpsThroughputTrendResponse | null>(null)
const loadingTrend = ref(false)

const switchTrend = ref<OpsThroughputTrendResponse | null>(null)
const loadingSwitchTrend = ref(false)

const latencyHistogram = ref<OpsLatencyHistogramResponse | null>(null)
const loadingLatency = ref(false)

const errorTrend = ref<OpsErrorTrendResponse | null>(null)
const loadingErrorTrend = ref(false)

const errorDistribution = ref<OpsErrorDistributionResponse | null>(null)
const loadingErrorDistribution = ref(false)

const selectedErrorId = ref<number | null>(null)
const showErrorModal = ref(false)

const showErrorDetails = ref(false)
const errorDetailsType = ref<'request' | 'upstream'>('request')

const showRequestDetails = ref(false)
const requestDetailsPreset = ref<OpsRequestDetailsPreset>({
  title: '',
  kind: 'all',
  sort: 'created_at_desc'
})

// 记录单条错误详情来自哪个列表，便于"返回列表"时重新打开对应弹窗并保留状态。
type DetailReturnTarget = 'errorList' | 'requestList' | null
const detailReturnTarget = ref<DetailReturnTarget>(null)

// 从详情返回时，列表弹窗应保留上一次的筛选/分页状态而非重置。
const resumeListState = ref(false)

const showSettingsDialog = ref(false)
const showAlertRulesCard = ref(false)
const alertEditorId = ref<number | null>(null)
const settingsSection = ref<'general' | 'monitor'>('general')
function openSettings(section: typeof settingsSection.value) {
  settingsSection.value = section
  showSettingsDialog.value = true
}

applyRouteQueryToState()

watch(() => [route.query.open_alert_rules, route.query.alert_rule_id, route.query.open_error_details, route.query.error_type], () => {
  if (route.name !== 'AdminOps' || route.query.tab === 'audit') return
  const ruleId = readQueryNumber(QUERY_KEYS.alertRuleId)
  if (['1', 'true'].includes(readQueryString(QUERY_KEYS.openAlertRules)) || (ruleId && ruleId > 0)) {
    alertEditorId.value = ruleId
    showAlertRulesCard.value = true
  }
  if (['1', 'true'].includes(readQueryString(QUERY_KEYS.openErrorDetails))) {
    errorDetailsType.value = readQueryString(QUERY_KEYS.errorType) === 'upstream' ? 'upstream' : 'request'
    showErrorDetails.value = true
  }
}, { immediate: true })

const connectionScope = shallowRef<ConnectionQuery | null>(null)
function openConnections() {
  connectionScope.value = {
    ...monitoringRange(timeRange.value, customStartTime.value, customEndTime.value),
    group_id: groupId.value ?? undefined
  }
}
provide(openConnectionKey, row => { connectionScope.value = requestScope(row) })

// 保留原连接诊断链接上的查询条件，抽屉关闭时只移除诊断专用参数。
const connectionPanel = computed(() => route.name === 'AdminOps' && route.query.panel === 'connections')
watch(
  () => [connectionPanel.value, route.query.request_id, route.query.account_id, route.query.user_id,
    route.query.group_id, route.query.model, route.query.start_time, route.query.end_time] as const,
  ([linked], previous) => {
    if (!linked) {
      if (previous?.[0]) connectionScope.value = null
      return
    }
    if (isFullscreen.value) return
    const start = readQueryString(QUERY_KEYS.start)
    const end = readQueryString(QUERY_KEYS.end)
    connectionScope.value = {
      ...monitoringRange(timeRange.value, customStartTime.value, customEndTime.value),
      ...(Date.parse(start) < Date.parse(end) ? { start_time: start, end_time: end } : {}),
      request_id: readQueryString('request_id') || undefined,
      account_id: readQueryNumber('account_id') || undefined,
      user_id: readQueryNumber('user_id') || undefined,
      group_id: readQueryNumber(QUERY_KEYS.groupId) || undefined,
      model: readQueryString('model') || undefined
    }
  },
  { immediate: true }
)

function closeConnections() {
  connectionScope.value = null
  if (route.query.panel !== 'connections') return
  const query = { ...route.query }
  for (const key of ['panel', 'request_id', 'account_id', 'user_id', 'model']) delete query[key]
  void router.replace({ query, hash: route.hash })
}

// Auto refresh settings
const showAlertEvents = ref(true)
const opsTabs = ['overview', 'incidents', 'logs', 'audit'] as const
type OpsTab = (typeof opsTabs)[number]
function isOpsTab(value: unknown): value is OpsTab {
  return opsTabs.some(tab => tab === value)
}
const activeTab = computed<OpsTab>(() => {
  if (!opsEnabled.value) return 'audit'
  if (isFullscreen.value) return 'overview'
  const tab = readQueryString('tab')
  if (isOpsTab(tab)) return tab
  return readQueryString('incident') ? 'incidents' : 'overview'
})

function selectTab(tab: string | number) {
  if (!isOpsTab(tab) || tab === activeTab.value) return
  const query = buildQueryFromState()
  delete query.incident
  if (tab === 'overview') delete query.tab
  else query.tab = tab
  void router.push({ query, hash: route.hash })
}
const showOpenAITokenStats = ref(false)
const autoRefreshEnabled = ref(false)
const autoRefreshIntervalMs = ref(30000) // default 30 seconds
const autoRefreshCountdown = ref(0)

// Used to trigger child component refreshes in a single shared cadence.
const dashboardRefreshToken = ref(0)
const listRefreshToken = ref(0)

// Countdown timer (drives auto refresh; updates every second)
const { pause: pauseCountdown, resume: resumeCountdown } = useIntervalFn(
  () => {
    if (!autoRefreshEnabled.value) return
    if (!opsReady.value || !opsEnabled.value || activeTab.value === 'audit') return
    if (activeTab.value === 'overview' && loading.value) return

    if (autoRefreshCountdown.value <= 0) {
      if (activeTab.value === 'overview') void fetchData()
      else {
        listRefreshToken.value++
        autoRefreshCountdown.value = Math.floor(autoRefreshIntervalMs.value / 1000)
      }
      return
    }

    autoRefreshCountdown.value -= 1
  },
  1000,
  { immediate: false }
)

// Load ops dashboard presentation settings from backend.
async function loadDashboardAdvancedSettings() {
  try {
    const settings = await opsAPI.getAdvancedSettings()
    showAlertEvents.value = settings.display_alert_events
    showOpenAITokenStats.value = settings.display_openai_token_stats
    autoRefreshEnabled.value = settings.auto_refresh_enabled
    autoRefreshIntervalMs.value = settings.auto_refresh_interval_seconds * 1000
    autoRefreshCountdown.value = settings.auto_refresh_interval_seconds
  } catch (err) {
    console.error('[OpsDashboard] Failed to load dashboard advanced settings', err)
    showAlertEvents.value = true
    showOpenAITokenStats.value = false
    autoRefreshEnabled.value = false
    autoRefreshIntervalMs.value = 30000
    autoRefreshCountdown.value = 0
  }
}

function handleThroughputSelectPlatform(nextPlatform: string) {
  platform.value = nextPlatform || ''
  groupId.value = null
}

function handleThroughputSelectGroup(nextGroupId: number) {
  const id = Number.isFinite(nextGroupId) && nextGroupId > 0 ? nextGroupId : null
  groupId.value = id
}

function handleOpenRequestDetails(preset?: OpsRequestDetailsPreset) {
  const basePreset: OpsRequestDetailsPreset = {
    title: t('admin.ops.requestDetails.title'),
    kind: 'all',
    sort: 'created_at_desc'
  }

  requestDetailsPreset.value = { ...basePreset, ...(preset ?? {}) }
  if (!requestDetailsPreset.value.title) requestDetailsPreset.value.title = basePreset.title
  // Ensure only one modal visible at a time.
  showErrorDetails.value = false
  showErrorModal.value = false
  showRequestDetails.value = true
}

function openErrorDetails(kind: 'request' | 'upstream') {
  errorDetailsType.value = kind
  // Ensure only one modal visible at a time.
  showRequestDetails.value = false
  showErrorModal.value = false
  showErrorDetails.value = true
}

function onTimeRangeChange(v: string | number | boolean | null) {
  if (typeof v !== 'string') return
  if (!allowedTimeRanges.has(v as TimeRange)) return
  timeRange.value = v as TimeRange
}

function onCustomTimeRangeChange(startTime: string, endTime: string) {
  customStartTime.value = startTime
  customEndTime.value = endTime
}

async function onSettingsSaved() {
  await loadDashboardAdvancedSettings()
  if (activeTab.value === 'overview') {
    void loadThresholds()
    void fetchData()
  } else listRefreshToken.value++
}

function onPlatformChange(v: string | number | boolean | null) {
  platform.value = typeof v === 'string' ? v : ''
}

function onGroupChange(v: string | number | boolean | null) {
  if (v === null) {
    groupId.value = null
    return
  }
  if (typeof v === 'number') {
    groupId.value = v > 0 ? v : null
    return
  }
  if (typeof v === 'string') {
    const n = Number.parseInt(v, 10)
    groupId.value = Number.isFinite(n) && n > 0 ? n : null
  }
}

function openError(id: number) {
  selectedErrorId.value = id
  // 记录来源列表，便于详情页"返回列表"。
  detailReturnTarget.value = showRequestDetails.value ? 'requestList' : showErrorDetails.value ? 'errorList' : null
  // Ensure only one modal visible at a time.
  showErrorDetails.value = false
  showRequestDetails.value = false
  showErrorModal.value = true
}

// 从单条错误详情返回其来源列表，重新打开关联弹窗（保留筛选/分页状态）。
function handleBackToList() {
  const target = detailReturnTarget.value
  resumeListState.value = true
  if (target === 'requestList') {
    showErrorModal.value = false
    showErrorDetails.value = false
    showRequestDetails.value = true
  } else if (target === 'errorList') {
    showErrorModal.value = false
    showRequestDetails.value = false
    showErrorDetails.value = true
  }
  detailReturnTarget.value = null
  // 子组件 watch 在本次 show 变化中消费 resumeState 后复位，保证下次手动打开仍会重置筛选。
  window.setTimeout(() => {
    resumeListState.value = false
  }, 0)
}

function buildApiParams() {
  const params: any = {
    platform: platform.value || undefined,
    group_id: groupId.value ?? undefined,
    mode: queryMode.value
  }

  if (timeRange.value === 'custom') {
    if (customStartTime.value && customEndTime.value) {
      params.start_time = customStartTime.value
      params.end_time = customEndTime.value
    } else {
      // Safety fallback: avoid sending time_range=custom (backend may not support it)
      params.time_range = '1h'
    }
  } else {
    params.time_range = timeRange.value
  }

  return params
}

function buildSwitchTrendParams() {
  const params: any = {
    platform: platform.value || undefined,
    group_id: groupId.value ?? undefined,
    mode: queryMode.value
  }
  const endTime = new Date()
  const startTime = new Date(endTime.getTime() - switchTrendWindowMs)
  params.start_time = startTime.toISOString()
  params.end_time = endTime.toISOString()
  return params
}

async function refreshOverviewWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  try {
    const data = await opsAPI.getDashboardOverview(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    overview.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    overview.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadOverview'))
  }
}

async function refreshSwitchTrendWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  loadingSwitchTrend.value = true
  try {
    const data = await opsAPI.getThroughputTrend(buildSwitchTrendParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    switchTrend.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    switchTrend.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadSwitchTrend'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingSwitchTrend.value = false
    }
  }
}

async function refreshThroughputTrendWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  loadingTrend.value = true
  try {
    const data = await opsAPI.getThroughputTrend(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    throughputTrend.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    throughputTrend.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadThroughputTrend'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingTrend.value = false
    }
  }
}

async function refreshCoreSnapshotWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  loadingTrend.value = true
  loadingErrorTrend.value = true
  try {
    const data = await opsAPI.getDashboardSnapshotV2(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    overview.value = data.overview
    throughputTrend.value = data.throughput_trend
    errorTrend.value = data.error_trend
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    // Fallback to legacy split endpoints when snapshot endpoint is unavailable.
    await Promise.all([
      refreshOverviewWithCancel(fetchSeq, signal),
      refreshThroughputTrendWithCancel(fetchSeq, signal),
      refreshErrorTrendWithCancel(fetchSeq, signal)
    ])
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingTrend.value = false
      loadingErrorTrend.value = false
    }
  }
}

async function refreshLatencyHistogramWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  loadingLatency.value = true
  try {
    const data = await opsAPI.getLatencyHistogram(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    latencyHistogram.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    latencyHistogram.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadLatencyHistogram'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingLatency.value = false
    }
  }
}

async function refreshErrorTrendWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  loadingErrorTrend.value = true
  try {
    const data = await opsAPI.getErrorTrend(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    errorTrend.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    errorTrend.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadErrorTrend'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingErrorTrend.value = false
    }
  }
}

async function refreshErrorDistributionWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  loadingErrorDistribution.value = true
  try {
    const data = await opsAPI.getErrorDistribution(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    errorDistribution.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    errorDistribution.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadErrorDistribution'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingErrorDistribution.value = false
    }
  }
}

async function refreshDeferredPanels(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  await Promise.all([
    refreshLatencyHistogramWithCancel(fetchSeq, signal),
    refreshErrorDistributionWithCancel(fetchSeq, signal)
  ])
}

function isOpsDisabledError(err: unknown): boolean {
  return (
    !!err &&
    typeof err === 'object' &&
    'code' in err &&
    typeof (err as Record<string, unknown>).code === 'string' &&
    (err as Record<string, unknown>).code === 'OPS_DISABLED'
  )
}

async function fetchData() {
  if (!opsReady.value || !opsEnabled.value || activeTab.value !== 'overview') return

  abortDashboardFetch()
  const fetchSeq = ++dashboardFetchSeq
  const controller = new AbortController()
  dashboardFetchController = controller

  loading.value = true
  errorMessage.value = ''
  try {
    await Promise.all([
      refreshCoreSnapshotWithCancel(fetchSeq, controller.signal),
      refreshSwitchTrendWithCancel(fetchSeq, controller.signal),
    ])
    if (fetchSeq !== dashboardFetchSeq) return

    if (overview.value) lastUpdated.value = new Date()

    // Trigger child component refreshes using the same cadence as the header.
    dashboardRefreshToken.value += 1

    // Reset auto refresh countdown after successful fetch
    if (autoRefreshEnabled.value) {
      autoRefreshCountdown.value = Math.floor(autoRefreshIntervalMs.value / 1000)
    }

    // Defer non-core visual panels to reduce initial blocking.
    void refreshDeferredPanels(fetchSeq, controller.signal)
  } catch (err) {
    if (!isOpsDisabledError(err)) {
      console.error('[ops] failed to fetch dashboard data', err)
      errorMessage.value = t('admin.ops.failedToLoadData')
    }
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loading.value = false
      hasLoadedOnce.value = true
    }
  }
}

watch([timeRange, platform, groupId, queryMode, customStartTime, customEndTime], () => {
  if (!isApplyingRouteQuery.value) void syncQueryToRoute()
})

watch([opsReady, activeTab, timeRange, platform, groupId, queryMode, customStartTime, customEndTime], ([ready, tab], previous) => {
  if (!ready) return
  if (!opsEnabled.value || tab !== 'overview') {
    if (previous[1] === 'overview') {
      // 离开总览时停止后台拉取，避免抢占日志和告警列表的查询。
      ++dashboardFetchSeq
      abortDashboardFetch()
      loading.value = false
    }
    return
  }
  if (!previous[0] || previous[1] !== 'overview') void loadThresholds()
  void fetchData()
})

watch(() => route.query, () => {
  if (isSyncingRouteQuery.value) return
  isApplyingRouteQuery.value = true
  applyRouteQueryToState()
  isApplyingRouteQuery.value = false
}, { flush: 'sync' })

onMounted(async () => {
  // Fullscreen mode: listen for ESC key
  window.addEventListener('keydown', handleKeydown)

  await adminSettingsStore.fetch()
  navigationReady.value = route.name === 'AdminOps'
})

watch([opsReady, opsEnabled, () => route.query.open_notifications], ([ready, enabled, show]) => {
  if (!ready || !enabled || show !== '1') return
  openSettings('monitor')
  const query = { ...route.query }
  delete query.open_notifications
  void router.replace({ query })
}, { immediate: true })

const needsMonitoring = computed(() => navigationReady.value && opsEnabled.value && activeTab.value !== 'audit')
let initializingMonitoring = false
watch(needsMonitoring, async enabled => {
  if (!enabled || opsReady.value || initializingMonitoring) return
  initializingMonitoring = true
  try {
    await loadDashboardAdvancedSettings()
    opsReady.value = route.name === 'AdminOps' && opsEnabled.value
  } finally {
    initializingMonitoring = false
  }
})

async function loadThresholds() {
  try {
    const thresholds = await opsAPI.getMetricThresholds()
    metricThresholds.value = thresholds || null
  } catch (err) {
    console.warn('[OpsDashboard] Failed to load thresholds', err)
    metricThresholds.value = null
  }
}

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
  ++dashboardFetchSeq
  abortDashboardFetch()
  pauseCountdown()
})

// Watch auto refresh settings changes
watch(autoRefreshEnabled, (enabled) => {
  if (enabled) {
    autoRefreshCountdown.value = Math.floor(autoRefreshIntervalMs.value / 1000)
    resumeCountdown()
  } else {
    pauseCountdown()
    autoRefreshCountdown.value = 0
  }
})

</script>
