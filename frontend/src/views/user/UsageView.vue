<template>
  <AppLayout>
    <div class="usage-page">
      <UsageOverview>
        <UsageStatsCards :stats="usageStats" :loading="endpointStatsLoading" :show-account-cost="false" strike-standard-cost />
        <AntAlert v-if="!usageStats && !endpointStatsLoading" type="warning" show-icon :message="t('usage.statsUnavailable')" />
        <UsageAnalysis :trend="trendData" :loading="chartsLoading" :granularity="granularity" @granularity-change="changeGranularity">
          <template #models="{ metric }">
            <ModelDistributionChart :metric="metric" usage-layout :model-stats="requestedModelStats" :select-model="selectModel"
              :loading="modelStatsLoading" :enable-breakdown="false" :show-account-cost="false" />
          </template>
          <template #groups="{ metric }">
            <GroupDistributionChart :metric="metric" usage-layout :group-stats="groupStats" :select-group="selectGroup"
              :loading="chartsLoading" :enable-breakdown="false" :show-account-cost="false" />
          </template>
          <template #endpoints="{ metric }">
            <EndpointDistributionChart :metric="metric" usage-layout :endpoint-stats="inboundEndpointStats"
              :loading="endpointStatsLoading" :enable-breakdown="false" :show-account-cost="false" />
          </template>
        </UsageAnalysis>
      </UsageOverview>

      <UsageRecordsPanel :active="activeTab" :options="detailTabs" :start-date="startDate" :end-date="endDate"
        @select="selectDetailTab" @range-change="onDateRangeChange">
        <template #actions>
          <AntButton :loading="activeTab === 'errors' ? errorLoading : loading" @click="refreshData">
            <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
          </AntButton>
          <VideoRecords/>
          <AntButton @click="resetFilters">{{ t('common.reset') }}</AntButton>
          <UsageSettingsMenu kind="filter" :label="t('usage.filterSettings')" :options="filterSettings" can-reset
            @toggle="toggleFilter" @reset="resetFilterVisibility" />
          <UsageSettingsMenu kind="column" :key="activeTab" :label="t('admin.users.columnSettings')" :options="columnSettings"
            @toggle="toggleCurrentColumn" />
          <AntButton v-if="activeTab === 'usage'" type="primary" :loading="exporting" @click="exportToCSV">
            <template #icon><DownloadOutlined /></template>{{ t('usage.exportCsv') }}
          </AntButton>
        </template>

        <UsageFilterLayout class="usage-record-filters">
          <template v-if="activeTab === 'errors'">
            <div v-if="isFilterVisible('api_key_id')" class="usage-filter-field" data-testid="usage-filter-field-api_key_id">
              <span class="usage-filter-label">{{ t('usage.errors.keyName') }}</span>
              <UsageSelect v-model="filters.api_key_id" :options="errorKeyOptions" :label="t('usage.errors.keyName')" searchable @change="applyFilters" />
            </div>
            <div v-if="isFilterVisible('model')" class="usage-filter-field" data-testid="usage-filter-field-model">
              <span class="usage-filter-label">{{ t('usage.errors.model') }}</span>
              <UsageSelect v-model="filters.model" :options="errorModelOptions" :label="t('usage.errors.model')"
                creatable :placeholder="t('usage.errors.modelPlaceholder')" @change="applyFilters" />
            </div>
            <div v-if="isFilterVisible('category')" class="usage-filter-field" data-testid="usage-filter-field-category">
              <span class="usage-filter-label">{{ t('usage.errors.category') }}</span>
              <UsageSelect v-model="errorFilter.category" :options="errorCategoryOptions" :label="t('usage.errors.category')" @change="applyErrorFilters" />
            </div>
            <div v-if="isFilterVisible('status_code')" class="usage-filter-field" data-testid="usage-filter-field-status_code">
              <span class="usage-filter-label">{{ t('usage.errors.status') }}</span>
              <UsageSelect v-model="errorFilter.status_code" :options="errorStatusOptions" :label="t('usage.errors.status')" @change="applyErrorFilters" />
            </div>
          </template>
          <template v-else>
            <div v-if="filters.request_id || isFilterVisible('api_key_id')" class="usage-filter-field" data-testid="usage-filter-field-api_key_id">
              <span class="usage-filter-label">{{ t('usage.apiKeyFilter') }}</span>
              <button v-if="filters.request_id" type="button" class="text-xs text-blue-500" @click="filters.request_id = undefined; applyFilters()">{{ t('nav.onlyChatRequest') }} ×</button>
              <UsageSelect v-model="filters.api_key_id" :options="apiKeyOptions" :label="t('usage.apiKeyFilter')" searchable @change="filters.request_id=undefined;applyFilters()" />
            </div>
            <div v-if="isFilterVisible('model')" class="usage-filter-field" data-testid="usage-filter-field-model">
              <span class="usage-filter-label">{{ t('usage.model') }}</span>
              <UsageSelect v-model="filters.model" :options="modelOptions" :label="t('usage.model')" searchable @change="applyFilters" />
            </div>
            <div v-if="isFilterVisible('group_id')" class="usage-filter-field" data-testid="usage-filter-field-group_id">
              <span class="usage-filter-label">{{ t('admin.usage.group') }}</span>
              <UsageSelect v-model="filters.group_id" :options="groupOptions" :label="t('admin.usage.group')" searchable @change="applyFilters" />
            </div>
            <div v-if="isFilterVisible('request_type')" class="usage-filter-field" data-testid="usage-filter-field-request_type">
              <span class="usage-filter-label">{{ t('usage.type') }}</span>
              <UsageSelect v-model="filters.request_type" :options="requestTypeOptions" :label="t('usage.type')" @change="applyFilters" />
            </div>
            <div v-if="isFilterVisible('native_compaction_v2')" class="usage-filter-field" data-testid="usage-filter-field-native_compaction_v2">
              <span class="usage-filter-label">{{ t('usage.compactionFilter') }}</span>
              <UsageSelect v-model="filters.native_compaction_v2" :options="compactionOptions" :label="t('usage.compactionFilter')" @change="applyFilters" />
            </div>
            <div v-if="subscriptionFeatureEnabled && isFilterVisible('billing_type')" class="usage-filter-field" data-testid="usage-filter-field-billing_type">
              <span class="usage-filter-label">{{ t('admin.usage.billingType') }}</span>
              <UsageSelect v-model="filters.billing_type" :options="billingTypeOptions" :label="t('admin.usage.billingType')" @change="applyFilters" />
            </div>
            <div v-if="isFilterVisible('billing_mode')" class="usage-filter-field" data-testid="usage-filter-field-billing_mode">
              <span class="usage-filter-label">{{ t('admin.usage.billingMode') }}</span>
              <UsageSelect v-model="filters.billing_mode" :options="billingModeOptions" :label="t('admin.usage.billingMode')" @change="applyFilters" />
            </div>
          </template>
        </UsageFilterLayout>

        <template v-if="activeTab === 'usage'">
          <UsageTable flat :data="usageLogs" :loading="loading" :columns="visibleColumns" server-side-sort
            :show-account-billing="false" :show-upstream-endpoint="false" default-sort-key="created_at" default-sort-order="desc"
            @sort="handleSort" @ipGeoBatchFailed="handleIpGeoBatchFailed" />
          <UsagePagination :page="pagination.page" :total="pagination.total" :page-size="pagination.page_size" :loading="loading"
            @update:page="handlePageChange" @update:pageSize="handlePageSizeChange" />
        </template>
        <UserErrorRequestsTable v-else-if="errorViewEnabled" :rows="errorRows" :total="errorTotal" :loading="errorLoading"
          :page="errorPage" :page-size="errorPageSize" :visible-column-keys="errVisibleColumnKeys"
          @sort="onErrorSort" @update:page="onErrorPage" @update:pageSize="onErrorPageSize" @ipGeoBatchFailed="handleIpGeoBatchFailed" />
      </UsageRecordsPanel>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import VideoRecords from '@/components/usage/VideoRecords.vue'
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import { DownloadOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { useAppStore } from '@/stores/app'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { keysAPI, usageAPI, userGroupsAPI } from '@/api'
import AppLayout from '@/components/layout/AppLayout.vue'
import type { SelectOption } from '@/components/common/Select.vue'
import UsageStatsCards from '@/components/admin/usage/UsageStatsCards.vue'
import UsageTable from '@/components/admin/usage/UsageTable.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import GroupDistributionChart from '@/components/charts/GroupDistributionChart.vue'
import EndpointDistributionChart from '@/components/charts/EndpointDistributionChart.vue'
import UsageAnalysis from '@/components/usage/UsageAnalysis.vue'
import UsageOverview from '@/components/usage/UsageOverview.vue'
import UsageRecordsPanel from '@/components/usage/UsageRecordsPanel.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import UsageSettingsMenu from '@/components/usage/UsageSettingsMenu.vue'
import UsageSelect from '@/components/usage/UsageSelect.vue'
import UsageFilterLayout from '@/components/usage/UsageFilterLayout.vue'
import { useUsageFilterVisibility } from '@/composables/useUsageFilterVisibility'
import UserErrorRequestsTable from '@/components/user/UserErrorRequestsTable.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { formatReasoningEffort } from '@/utils/format'
import dayjs from 'dayjs'
import { useRoute } from 'vue-router'
import { isUsageCalendarDate, last24Hours, getUsageRangeGranularity, usageRangeFilename, type UsageDateRangeValue } from '@/utils/usageDateRange'
import { getBillingModeLabel, getDisplayBillingMode as resolveDisplayBillingMode } from '@/utils/billingMode'
import { resolveUsageRequestType, requestTypeToLegacyStream } from '@/utils/usageRequestType'
import type {
  ApiKey,
  EndpointStat,
  Group,
  GroupStat,
  ModelStat,
  TrendDataPoint,
  UsageLog,
  UsageQueryParams,
  UsageStatsResponse,
  UserErrorRequest,
} from '@/types'
import type { Column } from '@/components/common/types'
import { COMMON_ERROR_STATUS_CODES } from '@/utils/errorBadges'
import '@/styles/usage.css'

const { t } = useI18n()
const appStore = useAppStore()


const usageStats = ref<UsageStatsResponse | null>(null)
const usageLogs = ref<UsageLog[]>([])
const trendData = ref<TrendDataPoint[]>([])
const requestedModelStats = ref<ModelStat[]>([])
const groupStats = ref<GroupStat[]>([])
const inboundEndpointStats = ref<EndpointStat[]>([])

const loading = ref(false)
const chartsLoading = ref(false)
const modelStatsLoading = ref(false)
const endpointStatsLoading = ref(true)
const exporting = ref(false)
const errorRows = ref<UserErrorRequest[]>([])
const errorLoading = ref(false)
const errorPage = ref(1)
const errorPageSize = ref(20)
const errorSortBy = ref('created_at')
const errorSortOrder = ref<'asc' | 'desc'>('desc')
const errorTotal = ref(0)
const errorFilter = ref<{ category: string; status_code: number | null }>({ category: '', status_code: null })

const errorKeyOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allKeys') },
  ...apiKeys.value.map((k) => ({ value: k.id, label: k.name })),
])

// 模型候选取自当前已加载错误中出现过的模型；creatable 允许输入任意片段做后端模糊。
const errorModelOptions = computed<SelectOption[]>(() => {
  const seen = new Set<string>()
  const opts: SelectOption[] = []
  for (const r of errorRows.value) {
    if (r.model && !seen.has(r.model)) {
      seen.add(r.model)
      opts.push({ value: r.model, label: r.model })
    }
  }
  return opts
})

const errorCategoryCodes = ['auth', 'rate_limit', 'quota', 'invalid_request', 'service_unavailable', 'upstream', 'internal', 'cyber']

const errorCategoryOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('usage.errors.allCategories') },
  ...errorCategoryCodes.map((c) => ({ value: c, label: t('usage.errors.categories.' + c) })),
])

// 状态码候选用固定常用列表(与管理端 UsageFilters 共用常量),不受当前页数据限制:
// 后端 status_code 过滤对全量生效,若只列当前页出现过的码,用户就选不到仅在后续页的码。
const errorStatusOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allStatuses') },
  ...COMMON_ERROR_STATUS_CODES.map((c) => ({ value: c, label: String(c) })),
])

const applyErrorFilters = () => {
  errorPage.value = 1
  void loadErrors()
}

let abortController: AbortController | null = null
let chartReqSeq = 0
let statsReqSeq = 0
let errorReqSeq = 0
let modelStatsReqSeq = 0

function getLast24HoursRangeDates() {
  const { start, end } = last24Hours()
  return { start: start.toISOString(), end: end.toISOString() }
}

const query = useRoute()?.query ?? {}
const keyId = Number(query.api_key_id)
const today = dayjs().format('YYYY-MM-DD')
const isCalendarDate = (value: unknown): value is string => typeof value === 'string' && isUsageCalendarDate(value) && dayjs(value).format('YYYY-MM-DD') === value
const defaultRange = isCalendarDate(query.start) && isCalendarDate(query.end) && query.start <= query.end
  ? { start: query.start, end: query.end }
  : query.period === 'today' ? { start: today, end: today }
  : query.period === '30d' ? { start: dayjs().subtract(29, 'day').format('YYYY-MM-DD'), end: today }
    : getLast24HoursRangeDates()
const startDate = ref(defaultRange.start)
const endDate = ref(defaultRange.end)
const granularity = ref<'day' | 'hour'>(getUsageRangeGranularity(startDate.value, endDate.value))

const activeTab = ref<'usage' | 'errors'>('usage')
const errorViewEnabled = computed(() => appStore.cachedPublicSettings?.allow_user_view_error_requests ?? false)
const detailTabs = computed(() => [
  { value: 'usage' as const, label: t('usage.tabs.usage') },
  ...(errorViewEnabled.value ? [{ value: 'errors' as const, label: t('usage.tabs.errors') }] : []),
])

const filters = ref<UsageQueryParams>({
  api_key_id: keyId === -1 || (Number.isSafeInteger(keyId) && keyId > 0) ? keyId : undefined,
  request_id: typeof query.request_id === 'string' && /^client:[0-9a-f-]{36}$/.test(query.request_id) ? query.request_id : undefined,
  model: typeof query.model === 'string' && query.model.length <= 200 ? query.model : undefined,
  start_date: startDate.value,
  end_date: endDate.value,
  request_type: undefined,
  native_compaction_v2: null,
  billing_type: null,
  billing_mode: null,
})

const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
})
const sortState = reactive({
  sort_by: 'created_at',
  sort_order: 'desc' as 'asc' | 'desc',
})

const requestTypeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allTypes') },
  { value: 'ws_v2', label: t('usage.ws') },
  { value: 'live', label: t('usage.live') },
  { value: 'stream', label: t('usage.stream') },
  { value: 'sync', label: t('usage.sync') },
])
const compactionOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.allCompactionTypes') },
  { value: true, label: t('usage.compactionOnly') },
])
// 订阅功能关闭后只剩余额计费，「计费类型」筛选（余额/订阅）失去意义，整块隐藏。
const subscriptionFeatureEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.subscription))
const billingTypeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allBillingTypes') },
  { value: 0, label: t('admin.usage.billingTypeBalance') },
  { value: 1, label: t('admin.usage.billingTypeSubscription') },
])
const billingModeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allBillingModes') },
  { value: 'token', label: t('admin.usage.billingModeToken') },
  { value: 'per_request', label: t('admin.usage.billingModePerRequest') },
  { value: 'image', label: t('admin.usage.billingModeImage') },
  { value: 'video', label: t('admin.usage.billingModeVideo') },
])

const apiKeys = ref<ApiKey[]>([])
const groups = ref<Group[]>([])
const modelOptionValues = ref<string[]>([])

const apiKeyOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.allApiKeys') },
  { value: -1, label: t('nav.webChat') },
  ...apiKeys.value.map((key) => ({ value: key.id, label: key.name })),
])
const groupOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allGroups') },
  ...groups.value.map((group) => ({ value: group.id, label: group.name })),
])
const modelOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allModels') },
  ...modelOptionValues.value.map((model) => ({ value: model, label: model })),
])

const normalizedFilters = computed<UsageQueryParams>(() => {
  const requestType = filters.value.request_type
  const legacyStream = requestType ? requestTypeToLegacyStream(requestType) : filters.value.stream
  return {
    ...filters.value,
    start_date: startDate.value,
    end_date: endDate.value,
    stream: legacyStream === null ? undefined : legacyStream,
  }
})

const buildUsageListParams = (page: number, pageSize: number): UsageQueryParams => ({
  page,
  page_size: pageSize,
  ...normalizedFilters.value,
  sort_by: sortState.sort_by,
  sort_order: sortState.sort_order,
})

const loadLogs = async () => {
  abortController?.abort()
  const controller = new AbortController()
  abortController = controller
  loading.value = true
  try {
    const res = await usageAPI.query(buildUsageListParams(pagination.page, pagination.page_size), {
      signal: controller.signal,
    })
    if (!controller.signal.aborted) {
      usageLogs.value = res.items
      pagination.total = res.total
    }
  } catch (error: any) {
    if (error?.name !== 'AbortError' && error?.code !== 'ERR_CANCELED') {
      appStore.showError(t('usage.failedToLoad'))
    }
  } finally {
    if (abortController === controller) loading.value = false
  }
}

const loadStats = async () => {
  const seq = ++statsReqSeq
  usageStats.value = null
  endpointStatsLoading.value = true
  try {
    const stats = await usageAPI.getStats(normalizedFilters.value)
    if (seq !== statsReqSeq) return
    usageStats.value = stats
    inboundEndpointStats.value = stats.endpoints || []
  } catch (error) {
    if (seq !== statsReqSeq) return
    console.error('Failed to load usage stats:', error)
    inboundEndpointStats.value = []
  } finally {
    if (seq === statsReqSeq) endpointStatsLoading.value = false
  }
}

const loadModelStats = async () => {
  const seq = ++modelStatsReqSeq
  modelStatsLoading.value = true
  try {
    const response = await usageAPI.getDashboardModels({
      ...normalizedFilters.value,
      model_source: 'requested',
    })
    if (seq !== modelStatsReqSeq) return
    requestedModelStats.value = response.models || []
    refreshModelOptions(response.models || [])
  } catch (error) {
    if (seq !== modelStatsReqSeq) return
    console.error('Failed to load model stats:', error)
    requestedModelStats.value = []
  } finally {
    if (seq === modelStatsReqSeq) modelStatsLoading.value = false
  }
}

const loadChartData = async () => {
  const seq = ++chartReqSeq
  chartsLoading.value = true
  try {
    const snapshot = await usageAPI.getDashboardSnapshotV2({
      ...normalizedFilters.value,
      granularity: granularity.value,
      include_trend: true,
      include_model_stats: false,
      include_group_stats: true,
    })
    if (seq !== chartReqSeq) return
    trendData.value = snapshot.trend || []
    groupStats.value = snapshot.groups || []
  } catch (error) {
    if (seq !== chartReqSeq) return
    console.error('Failed to load chart data:', error)
    trendData.value = []
    groupStats.value = []
  } finally {
    if (seq === chartReqSeq) chartsLoading.value = false
  }
}

const refreshModelOptions = (models: ModelStat[]) => {
  const current = filters.value.model
  const set = new Set(modelOptionValues.value)
  models.forEach((item) => {
    if (item.model) set.add(item.model)
  })
  if (current) set.add(current)
  modelOptionValues.value = Array.from(set).sort()
}

const applyFilters = () => {
  pagination.page = 1
  void loadLogs()
  void loadStats()
  void loadModelStats()
  void loadChartData()
  resetErrorRows()
}

function selectModel(model: string) {
  activeTab.value = 'usage'
  filters.value.model = model
  revealFilter('model')
  applyFilters()
}

function selectGroup(groupId: number) {
  activeTab.value = 'usage'
  filters.value.group_id = groupId
  revealFilter('group_id')
  applyFilters()
}

const refreshData = () => {
  void loadLogs()
  void loadStats()
  void loadModelStats()
  void loadChartData()
  if (activeTab.value === 'errors') void loadErrors()
}

const resetFilters = () => {
  const range = getLast24HoursRangeDates()
  startDate.value = range.start
  endDate.value = range.end
  filters.value = {
    start_date: range.start,
    end_date: range.end,
    request_type: undefined,
    native_compaction_v2: null,
    billing_type: null,
    billing_mode: null,
  }
  granularity.value = getUsageRangeGranularity(range.start, range.end)
  errorFilter.value = { category: '', status_code: null }
  applyFilters()
}

const onDateRangeChange = (range: UsageDateRangeValue) => {
  startDate.value = range.startDate
  endDate.value = range.endDate
  filters.value.start_date = range.startDate
  filters.value.end_date = range.endDate
  granularity.value = getUsageRangeGranularity(range.startDate, range.endDate)
  applyFilters()
}

function changeGranularity(value: 'day' | 'hour') {
  if (granularity.value === value) return
  granularity.value = value
  void loadChartData()
}

const handlePageChange = (page: number) => {
  pagination.page = page
  void loadLogs()
}

const handlePageSizeChange = (pageSize: number) => {
  pagination.page_size = pageSize
  pagination.page = 1
  void loadLogs()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  sortState.sort_by = key
  sortState.sort_order = order
  pagination.page = 1
  void loadLogs()
}

const handleIpGeoBatchFailed = () => {
  appStore.showError(t('usage.ipGeo.batchFailed'))
}

const getRequestTypeExportText = (log: UsageLog): string => {
  const requestType = resolveUsageRequestType(log)
  if (requestType === 'cyber') return 'Cyber'
  if (requestType === 'live') return 'Live'
  if (requestType === 'ws_v2') return 'WS'
  if (requestType === 'stream') return 'Stream'
  if (requestType === 'sync') return 'Sync'
  return 'Unknown'
}

const getDisplayBillingMode = (
  row: Pick<UsageLog, 'billing_mode' | 'image_count'> | null | undefined
): string | null | undefined => resolveDisplayBillingMode(row)

const escapeCSVValue = (value: unknown): string => {
  if (value == null) return ''
  const str = String(value)
  const escaped = str.replace(/"/g, '""')
  if (str === '-') return str
  if (/^[=+\-@\t\r]/.test(str)) return `"\'${escaped}"`
  if (/[,"\n\r]/.test(str)) return `"${escaped}"`
  return str
}

const EXPORT_PAGE_SIZE = 1000
const EXPORT_RATE_LIMIT_MAX_RETRIES = 3
const EXPORT_RATE_LIMIT_MAX_WAIT_SECONDS = 60

// 导出逐页请求计入按用户的重查询限流；429 时按 Retry-After 等待后重试同一页。
const queryExportPage = async (params: UsageQueryParams) => {
  for (let attempt = 0; ; attempt++) {
    try {
      return await usageAPI.query(params)
    } catch (error: any) {
      if (error?.status !== 429 || attempt >= EXPORT_RATE_LIMIT_MAX_RETRIES) throw error
      const waitSeconds = Math.min(
        Math.max(error.retry_after_seconds ?? EXPORT_RATE_LIMIT_MAX_WAIT_SECONDS, 1),
        EXPORT_RATE_LIMIT_MAX_WAIT_SECONDS
      )
      appStore.showInfo(t('usage.exportRateLimited', { seconds: waitSeconds }))
      await new Promise((resolve) => setTimeout(resolve, waitSeconds * 1000))
    }
  }
}

const exportToCSV = async () => {
  if (pagination.total === 0) {
    appStore.showWarning(t('usage.noDataToExport'))
    return
  }
  exporting.value = true
  appStore.showInfo(t('usage.preparingExport'))
  try {
    const allLogs: UsageLog[] = []
    const exportParams = buildUsageListParams(1, EXPORT_PAGE_SIZE)
    const totalPages = Math.ceil(pagination.total / EXPORT_PAGE_SIZE)
    for (let page = 1; page <= totalPages; page++) {
      const response = await queryExportPage({ ...exportParams, page })
      allLogs.push(...response.items)
    }
    if (allLogs.length === 0) {
      appStore.showWarning(t('usage.noDataToExport'))
      return
    }
    const headers = [
      'Time',
      'API Key Name',
      'Model',
      'Reasoning Effort',
      'Inbound Endpoint',
      'IP Address',
      'Type',
      'Billing Mode',
      'Input Tokens',
      'Output Tokens',
      'Cache Read Tokens',
      'Cache Creation Tokens',
      'Rate Multiplier',
      'Billed Cost',
      'Original Cost',
      'First Token (ms)',
      'Duration (ms)',
    ]
    const rows = allLogs.map((log) => [
      log.created_at,
      log.api_key?.name || '',
      log.model,
      formatReasoningEffort(log.reasoning_effort),
      log.inbound_endpoint || '',
      log.ip_address || '',
      getRequestTypeExportText(log),
      getBillingModeLabel(getDisplayBillingMode(log), t),
      log.input_tokens,
      log.output_tokens,
      log.cache_read_tokens,
      log.cache_creation_tokens,
      log.rate_multiplier,
      log.actual_cost.toFixed(8),
      log.total_cost.toFixed(8),
      log.first_token_ms ?? '',
      log.duration_ms ?? '',
    ].map(escapeCSVValue))
    const csvContent = [
      headers.map(escapeCSVValue).join(','),
      ...rows.map((row) => row.join(',')),
    ].join('\n')
    const blob = new Blob(['\uFEFF' + csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = window.URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `usage_${usageRangeFilename(exportParams.start_date, exportParams.end_date)}.csv`
    link.click()
    window.URL.revokeObjectURL(url)
    appStore.showSuccess(t('usage.exportSuccess'))
  } catch (error) {
    console.error('CSV Export failed:', error)
    appStore.showError(t('usage.exportFailed'))
  } finally {
    exporting.value = false
  }
}

const ALWAYS_VISIBLE = ['created_at']
const DEFAULT_HIDDEN_COLUMNS = ['user_agent']
const HIDDEN_COLUMNS_KEY = 'user-usage-hidden-columns'

const allColumns = computed<Column[]>(() => [
  { key: 'api_key', label: t('usage.apiKeyFilter'), sortable: false },
  { key: 'model', label: t('usage.model'), sortable: true },
  { key: 'reasoning_effort', label: t('usage.reasoningEffort'), sortable: false },
  { key: 'endpoint', label: t('usage.endpoint'), sortable: false },
  { key: 'group', label: t('admin.usage.group'), sortable: false },
  { key: 'stream', label: t('usage.type'), sortable: false },
  { key: 'billing_mode', label: t('admin.usage.billingMode'), sortable: false },
  { key: 'tokens', label: t('usage.tokens'), sortable: false },
  { key: 'cost', label: t('usage.cost'), sortable: false },
  { key: 'latency', label: t('usage.latency'), sortable: false },
  { key: 'created_at', label: t('usage.time'), sortable: true },
  { key: 'ip_address', label: 'IP', sortable: false },
  { key: 'user_agent', label: t('usage.userAgent'), sortable: false },
])

const hiddenColumns = reactive<Set<string>>(new Set())
const toggleableColumns = computed(() => allColumns.value.filter((col) => !ALWAYS_VISIBLE.includes(col.key)))
const visibleColumns = computed(() =>
  allColumns.value.filter((col) => ALWAYS_VISIBLE.includes(col.key) || !hiddenColumns.has(col.key))
)
const isColumnVisible = (key: string) => !hiddenColumns.has(key)
const toggleColumn = (key: string) => {
  if (hiddenColumns.has(key)) hiddenColumns.delete(key)
  else hiddenColumns.add(key)
  localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
}
const loadSavedColumns = () => {
  try {
    const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
    const values = saved ? JSON.parse(saved) as string[] : DEFAULT_HIDDEN_COLUMNS
    values.forEach((key) => hiddenColumns.add(key))
  } catch {
    DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
  }
}

// 错误请求 tab 独立列设置(机制同用量列设置,存储互不影响)
const ERR_ALWAYS_VISIBLE = ['status', 'created_at']
const ERR_DEFAULT_HIDDEN_COLUMNS = ['user_agent']
const ERR_HIDDEN_COLUMNS_KEY = 'user-usage-error-hidden-columns'

// key 须与 UserErrorRequestsTable 的 allColumns 一致
const errAllColumns = computed<Column[]>(() => [
  { key: 'key_name', label: t('usage.errors.keyName') },
  { key: 'model', label: t('usage.errors.model') },
  { key: 'endpoint', label: t('usage.errors.endpoint') },
  { key: 'client_ip', label: 'IP' },
  { key: 'group', label: t('admin.usage.group') },
  { key: 'type', label: t('usage.type') },
  { key: 'platform', label: t('usage.errors.platform') },
  { key: 'category', label: t('usage.errors.category') },
  { key: 'status', label: t('usage.errors.status') },
  { key: 'message', label: t('usage.errors.message') },
  { key: 'created_at', label: t('usage.errors.time') },
  { key: 'user_agent', label: t('usage.userAgent') },
])

const errHiddenColumns = reactive<Set<string>>(new Set())
const errToggleableColumns = computed(() =>
  errAllColumns.value.filter((col) => !ERR_ALWAYS_VISIBLE.includes(col.key))
)
const errVisibleColumnKeys = computed(() =>
  errAllColumns.value
    .filter((col) => ERR_ALWAYS_VISIBLE.includes(col.key) || !errHiddenColumns.has(col.key))
    .map((col) => col.key)
)
const isErrColumnVisible = (key: string) => !errHiddenColumns.has(key)
const toggleErrColumn = (key: string) => {
  if (errHiddenColumns.has(key)) errHiddenColumns.delete(key)
  else errHiddenColumns.add(key)
  localStorage.setItem(ERR_HIDDEN_COLUMNS_KEY, JSON.stringify([...errHiddenColumns]))
}
const loadSavedErrColumns = () => {
  try {
    const saved = localStorage.getItem(ERR_HIDDEN_COLUMNS_KEY)
    const values = saved ? (JSON.parse(saved) as string[]) : ERR_DEFAULT_HIDDEN_COLUMNS
    values.forEach((key) => errHiddenColumns.add(key))
  } catch {
    ERR_DEFAULT_HIDDEN_COLUMNS.forEach((key) => errHiddenColumns.add(key))
  }
}

// 列设置下拉按当前 tab 分发
const currentToggleableColumns = computed(() =>
  activeTab.value === 'errors' ? errToggleableColumns.value : toggleableColumns.value
)
const isCurrentColumnVisible = (key: string) =>
  activeTab.value === 'errors' ? isErrColumnVisible(key) : isColumnVisible(key)
const toggleCurrentColumn = (key: string) => {
  if (activeTab.value === 'errors') toggleErrColumn(key)
  else toggleColumn(key)
}

const columnSettings = computed(() => currentToggleableColumns.value.map(column => ({
  ...column, checked: isCurrentColumnVisible(column.key),
})))

const loadApiKeys = async () => {
  const firstPage = await keysAPI.list(1, 100)
  const keys = [...firstPage.items]
  for (let page = 2; page <= firstPage.pages && keys.length > 0; page++) {
    const response = await keysAPI.list(page, 100)
    if (response.items.length === 0) break
    keys.push(...response.items)
  }
  return keys
}

const loadFilterOptions = async () => {
  try {
    const [keys, availableGroups] = await Promise.all([
      loadApiKeys(),
      userGroupsAPI.getAvailable(),
    ])
    apiKeys.value = keys
    groups.value = availableGroups
  } catch (error) {
    console.error('Failed to load usage filter options:', error)
  }
}

const resetErrorRows = () => {
  errorPage.value = 1
  if (activeTab.value === 'errors') {
    void loadErrors()
  } else {
    ++errorReqSeq
    errorLoading.value = false
    errorRows.value = []
    errorTotal.value = 0
  }
}

const loadErrors = async () => {
  const seq = ++errorReqSeq
  errorLoading.value = true
  try {
    const resp = await usageAPI.listMyErrorRequests({
      page: errorPage.value,
      page_size: errorPageSize.value,
      start_date: startDate.value,
      end_date: endDate.value,
      model: (filters.value.model ?? '').trim() || undefined,
      category: errorFilter.value.category || undefined,
      api_key_id: filters.value.api_key_id === -1 ? undefined : filters.value.api_key_id ?? undefined,
      status_code: errorFilter.value.status_code ?? undefined,
      sort_by: errorSortBy.value,
      sort_order: errorSortOrder.value,
    })
    if (seq !== errorReqSeq) return
    errorRows.value = resp.items
    errorTotal.value = resp.total
  } catch (error) {
    if (seq !== errorReqSeq) return
    errorRows.value = []
    errorTotal.value = 0
    console.error('[UsageView] loadErrors failed:', error)
    appStore.showError(t('usage.errors.failedToLoad'))
  } finally {
    if (seq === errorReqSeq) errorLoading.value = false
  }
}

const onErrorSort = (sortBy: string, sortOrder: 'asc' | 'desc') => {
  errorSortBy.value = sortBy
  errorSortOrder.value = sortOrder
  errorPage.value = 1
  void loadErrors()
}

const onErrorPage = (page: number) => {
  errorPage.value = page
  void loadErrors()
}

const onErrorPageSize = (pageSize: number) => {
  errorPageSize.value = pageSize
  errorPage.value = 1
  void loadErrors()
}

const switchToErrors = () => {
  activeTab.value = 'errors'
  if (errorRows.value.length === 0) void loadErrors()
}

function selectDetailTab(tab: string) {
  if (tab === 'errors' && errorViewEnabled.value) switchToErrors()
  else if (tab === 'usage') activeTab.value = 'usage'
}

onMounted(() => {
  loadSavedColumns()
  loadSavedErrColumns()
  void loadFilterOptions()
  refreshData()
})

onUnmounted(() => {
  ++errorReqSeq
  abortController?.abort()
})

const { hidden: hiddenFilters, isVisible: isFilterVisible, toggle: toggleFilterVisibility, reveal: revealFilter, reset: resetFilterVisibility } = useUsageFilterVisibility('user', activeTab)
const filterOptions = computed(() => activeTab.value === 'errors' ? [
  { key: 'api_key_id', label: t('usage.errors.keyName') },
  { key: 'model', label: t('usage.errors.model') },
  { key: 'category', label: t('usage.errors.category') },
  { key: 'status_code', label: t('usage.errors.status') },
] : [
  { key: 'api_key_id', label: t('usage.apiKeyFilter') },
  { key: 'model', label: t('usage.model') },
  { key: 'group_id', label: t('admin.usage.group') },
  { key: 'request_type', label: t('usage.type') },
  { key: 'native_compaction_v2', label: t('usage.compactionFilter') },
  ...(subscriptionFeatureEnabled.value ? [{ key: 'billing_type', label: t('admin.usage.billingType') }] : []),
  { key: 'billing_mode', label: t('admin.usage.billingMode') },
])
const filterSettings = computed(() => filterOptions.value.map(option => ({
  ...option, checked: !hiddenFilters.value.includes(option.key),
})))
function toggleFilter(key: string) {
  if (toggleFilterVisibility(key)) return
  if (activeTab.value === 'errors' && (key === 'category' || key === 'status_code')) {
    const target = errorFilter.value
    const value = target[key as keyof typeof target]
    if (value === null || value === undefined || value === '') return
    Object.assign(target, { [key]: key === 'category' ? '' : null })
    applyErrorFilters()
  } else {
    const target = filters.value
    const value = target[key as keyof typeof target]
    if (value === null || value === undefined || value === '') return
    Object.assign(target, { [key]: null })
    applyFilters()
  }
}
watch(() => filterOptions.value.map(option => {
  const target = activeTab.value === 'errors' && option.key in errorFilter.value ? errorFilter.value : filters.value
  return [option.key, (target as Record<string, unknown>)[option.key]] as const
}), values => {
  for (const [key, value] of values) if (value !== null && value !== undefined && value !== '') revealFilter(key)
}, { immediate: true })

</script>
