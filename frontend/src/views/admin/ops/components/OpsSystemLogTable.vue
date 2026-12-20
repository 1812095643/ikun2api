<script setup lang="ts">
import AntInputNumber from 'ant-design-vue/es/input-number'
import { computed, inject, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue'
import { DeleteOutlined, FilterOutlined, ReloadOutlined, SearchOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntSelect from 'ant-design-vue/es/select'
import AntInput from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import AntEmpty from 'ant-design-vue/es/empty'
import AntAlert from 'ant-design-vue/es/alert'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AuditConfirmDrawer from '@/components/admin/business/AuditConfirmDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import type { Column } from '@/components/common/types'
import { openConnectionKey } from '../utils/connectionScope'
import { parseTimeRangeMinutes } from '../utils/opsFormatters'
import { useI18n } from 'vue-i18n'
import LogRetentionSelect from './LogRetentionSelect.vue'
import { opsAPI, type OpsRuntimeLogConfig, type OpsSystemLog, type OpsSystemLogSinkHealth, type OpsSystemLogCleanupRequest } from '@/api/admin/ops'
import { useAppStore } from '@/stores'
import { extractApiErrorMessage } from '@/utils/apiError'

const appStore = useAppStore()
const { t } = useI18n()

const openConnection = inject(openConnectionKey, null)

const props = withDefaults(defineProps<{
  platformFilter?: string
  refreshToken?: number
  active?: boolean
}>(), {
  platformFilter: '',
  refreshToken: 0,
  active: true
})

const loading = ref(false)
const logs = ref<OpsSystemLog[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const health = shallowRef<OpsSystemLogSinkHealth>()
const healthLoading = ref(false)

const runtimeOpen = ref(false)
const resetRuntimeOpen = ref(false)
const runtimeLoading = ref(false)
const runtimeConfigLoaded = ref(false)
const runtimeSaving = ref(false)
const runtimeConfig = reactive<OpsRuntimeLogConfig>({
  level: 'info',
  persist_access_logs: false,
  enable_sampling: false,
  sampling_initial: 100,
  sampling_thereafter: 100,
  caller: true,
  stacktrace_level: 'error',
  retention_days: 30,
  request_retention_days: 90
})

const filters = reactive({
  time_range: '1h' as '5m' | '30m' | '1h' | '6h' | '24h' | '7d' | '30d',
  start_time: '',
  end_time: '',
  host: '',
  level: '',
  component: '',
  request_id: '',
  client_request_id: '',
  user_id: '',
  api_key_id: '',
  account_id: '',
  platform: props.platformFilter,
  model: '',
  q: ''
})

const initialFilters = { ...filters }
const advancedOpen = ref(false)
const advancedCount = computed(() => ([
  'start_time', 'end_time', 'component', 'request_id', 'client_request_id', 'user_id', 'api_key_id', 'account_id', 'platform', 'model'
] as const).filter(key => String(filters[key] ?? '').trim()).length)
const applied = shallowRef({ ...filters })
const lastCleanupScope = shallowRef<OpsSystemLogCleanupRequest | null>(null)
const pendingCleanup = shallowRef<OpsSystemLogCleanupRequest | null>(null)
const filtersChanged = computed(() => JSON.stringify(filters) !== JSON.stringify(applied.value))
const cleaning = ref(false)
const cleanupMessage = computed(() => {
  const scope = pendingCleanup.value
  return t('admin.ops.systemLogs.cleanupConfirm') + (scope ? ' ' + formatTime(scope.start_time || '') + ' – ' + formatTime(scope.end_time || '') : '')
})

const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('admin.ops.systemLogs.time'), width: 182 },
  { key: 'host', label: t('admin.ops.systemLogs.host'), width: 154 },
  { key: 'level', label: t('admin.ops.systemLogs.level'), width: 83 },
  { key: 'message', label: t('admin.ops.systemLogs.logDetails') }
])
const runtimeLevelOptions = [
  { value: 'debug', label: 'debug' },
  { value: 'info', label: 'info' },
  { value: 'warn', label: 'warn' },
  { value: 'error', label: 'error' }
]

const stacktraceLevelOptions = [
  { value: 'none', label: 'none' },
  { value: 'error', label: 'error' },
  { value: 'fatal', label: 'fatal' }
]

const timeRangeOptions = [
  { value: '5m', label: '5m' },
  { value: '30m', label: '30m' },
  { value: '1h', label: '1h' },
  { value: '6h', label: '6h' },
  { value: '24h', label: '24h' },
  { value: '7d', label: '7d' },
  { value: '30d', label: '30d' }
]

const filterLevelOptions = computed(() => [
  { value: '', label: t('admin.ops.systemLogs.all') },
  { value: 'debug', label: 'debug' },
  { value: 'info', label: 'info' },
  { value: 'warn', label: 'warn' },
  { value: 'error', label: 'error' }
])

const levelColor = (level: string) => {
  const value = (level || '').toLowerCase()
  if (value === 'error' || value === 'fatal') return 'error'
  if (value === 'warn' || value === 'warning') return 'warning'
  return value === 'debug' ? 'default' : 'processing'
}

const formatTime = (value: string) => {
  if (!value) return '-'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  return d.toLocaleString()
}

const getExtraString = (extra: Record<string, any> | undefined, key: string) => {
  if (!extra) return ''
  const v = extra[key]
  if (v == null) return ''
  if (typeof v === 'string') return v.trim()
  if (typeof v === 'number' || typeof v === 'boolean') return String(v)
  return ''
}

const formatSystemLogDetail = (row: OpsSystemLog) => {
  const parts: string[] = []
  const msg = String(row.message || '').trim()
  if (msg) parts.push(msg)

  const extra = row.extra || {}
  const statusCode = getExtraString(extra, 'status_code')
  const latencyMs = getExtraString(extra, 'latency_ms')
  const method = getExtraString(extra, 'method')
  const path = getExtraString(extra, 'path')
  const clientIP = getExtraString(extra, 'client_ip')
  const protocol = getExtraString(extra, 'protocol')

  const accessParts: string[] = []
  if (statusCode) accessParts.push(`status=${statusCode}`)
  if (latencyMs) accessParts.push(`latency_ms=${latencyMs}`)
  if (method) accessParts.push(`method=${method}`)
  if (path) accessParts.push(`path=${path}`)
  if (clientIP) accessParts.push(`ip=${clientIP}`)
  if (protocol) accessParts.push(`proto=${protocol}`)
  if (accessParts.length > 0) parts.push(accessParts.join(' '))

  const corrParts: string[] = []
  if (row.request_id) corrParts.push(`req=${row.request_id}`)
  if (row.client_request_id) corrParts.push(`client_req=${row.client_request_id}`)
  if (row.user_id != null) corrParts.push(`user=${row.user_id}`)
  if (row.api_key_id != null) corrParts.push(`key=${row.api_key_id}`)
  if (row.account_id != null) corrParts.push(`acc=${row.account_id}`)
  if (row.platform) corrParts.push(`platform=${row.platform}`)
  if (row.model) corrParts.push(`model=${row.model}`)
  if (corrParts.length > 0) parts.push(corrParts.join(' '))

  const errors = getExtraString(extra, 'errors')
  if (errors) parts.push(`errors=${errors}`)
  const err = getExtraString(extra, 'err') || getExtraString(extra, 'error')
  if (err) parts.push(`error=${err}`)

  // 用空格拼接，交给 CSS 自动换行，尽量“填满再换行”。
  return parts.join('  ')
}

const toRFC3339 = (value: string) => {
  if (!value) return undefined
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) throw new Error(t('admin.ops.invalidRange'))
  return d.toISOString()
}

function buildLogScope() {
  const source = applied.value
  const scope: OpsSystemLogCleanupRequest = {}
  for (const key of ['host', 'level', 'component', 'request_id', 'client_request_id', 'platform', 'model', 'q'] as const) {
    if (source[key].trim()) scope[key] = source[key].trim()
  }
  for (const key of ['user_id', 'api_key_id', 'account_id'] as const) {
    if (!source[key].trim()) continue
    const id = Number(source[key])
    if (!Number.isSafeInteger(id) || id < 1) throw new Error(t('admin.ops.systemLogs.invalidID'))
    scope[key] = id
  }
  // 清理与成功加载的列表使用同一组时间边界，不能扩大到窗口之外。
  const hasScope = Object.keys(scope).length > 0 || !!source.start_time || !!source.end_time
  const end = toRFC3339(source.end_time) ?? new Date().toISOString()
  const minutes = source.end_time ? 60
    : source.time_range === '7d' ? 10080
    : source.time_range === '30d' ? 43200
    : parseTimeRangeMinutes(source.time_range)
  const start = toRFC3339(source.start_time) ?? new Date(Date.parse(end) - minutes * 60000).toISOString()
  return { scope: { ...scope, start_time: start, end_time: end }, hasScope }
}

let logFetchSeq = 0
const fetchLogs = async () => {
  if (!props.active) return
  const seq = ++logFetchSeq
  loading.value = true
  try {
    const { scope, hasScope } = buildLogScope()
    if (Date.parse(scope.start_time) > Date.parse(scope.end_time)) throw new Error(t('admin.ops.invalidRange'))
    const res = await opsAPI.listSystemLogs({ ...scope, page: page.value, page_size: pageSize.value })
    if (seq !== logFetchSeq) return
    logs.value = res.items || []
    total.value = res.total || 0
    lastCleanupScope.value = hasScope && total.value > 0 ? scope : null
  } catch (err: any) {
    if (seq !== logFetchSeq) return
    lastCleanupScope.value = null
    appStore.showError(err?.response?.data?.detail || err?.message || t('admin.ops.systemLogs.loadFailed'))
  } finally {
    if (seq === logFetchSeq) loading.value = false
  }
}

const fetchHealth = async () => {
  if (!props.active || healthLoading.value) return
  healthLoading.value = true
  try {
    health.value = await opsAPI.getSystemLogSinkHealth()
  } catch {
    // 日志读取与采集健康状态分别显示。
  } finally {
    healthLoading.value = false
  }
}

function openRuntimeConfig() {
  runtimeOpen.value = true
  void loadRuntimeConfig()
}

const loadRuntimeConfig = async () => {
  runtimeLoading.value = true
  runtimeConfigLoaded.value = false
  try {
    const cfg = await opsAPI.getRuntimeLogConfig()
    runtimeConfig.level = cfg.level
    runtimeConfig.persist_access_logs = cfg.persist_access_logs
    runtimeConfig.enable_sampling = cfg.enable_sampling
    runtimeConfig.sampling_initial = cfg.sampling_initial
    runtimeConfig.sampling_thereafter = cfg.sampling_thereafter
    runtimeConfig.caller = cfg.caller
    runtimeConfig.stacktrace_level = cfg.stacktrace_level
    runtimeConfig.retention_days = cfg.retention_days
    runtimeConfig.request_retention_days = cfg.request_retention_days ?? 90
    runtimeConfigLoaded.value = true
  } catch (err: any) {
    console.error('[OpsSystemLogTable] Failed to load runtime log config', err)
    appStore.showError(t('admin.ops.systemLogs.runtimeConfigLoadFailed'))
  } finally {
    runtimeLoading.value = false
  }
}

const saveRuntimeConfig = async () => {
  if (!runtimeConfigLoaded.value || runtimeLoading.value || runtimeSaving.value) return
  if (!Number.isInteger(runtimeConfig.retention_days) || runtimeConfig.retention_days < 1 || runtimeConfig.retention_days > 3650 ||
      !Number.isInteger(runtimeConfig.request_retention_days) || runtimeConfig.request_retention_days < 0 || runtimeConfig.request_retention_days > 3650) {
    appStore.showError(t('admin.ops.systemLogs.retentionDaysInvalid'))
    return
  }
  runtimeSaving.value = true
  try {
    const saved = await opsAPI.updateRuntimeLogConfig({ ...runtimeConfig })
    runtimeConfig.level = saved.level
    runtimeConfig.persist_access_logs = saved.persist_access_logs
    runtimeConfig.enable_sampling = saved.enable_sampling
    runtimeConfig.sampling_initial = saved.sampling_initial
    runtimeConfig.sampling_thereafter = saved.sampling_thereafter
    runtimeConfig.caller = saved.caller
    runtimeConfig.stacktrace_level = saved.stacktrace_level
    runtimeConfig.retention_days = saved.retention_days
    runtimeConfig.request_retention_days = saved.request_retention_days ?? 90
    appStore.showSuccess(t('admin.ops.systemLogs.runtimeConfigActive'))
    runtimeOpen.value = false
  } catch (err: any) {
    console.error('[OpsSystemLogTable] Failed to save runtime log config', err)
    appStore.showError(err?.response?.data?.detail || t('admin.ops.systemLogs.runtimeConfigSaveFailed'))
  } finally {
    runtimeSaving.value = false
  }
}

const resetRuntimeConfig = async () => {
  if (runtimeSaving.value) return

  runtimeSaving.value = true
  try {
    const saved = await opsAPI.resetRuntimeLogConfig()
    runtimeConfig.level = saved.level
    runtimeConfig.persist_access_logs = saved.persist_access_logs
    runtimeConfig.enable_sampling = saved.enable_sampling
    runtimeConfig.sampling_initial = saved.sampling_initial
    runtimeConfig.sampling_thereafter = saved.sampling_thereafter
    runtimeConfig.caller = saved.caller
    runtimeConfig.stacktrace_level = saved.stacktrace_level
    runtimeConfig.retention_days = saved.retention_days
    runtimeConfig.request_retention_days = saved.request_retention_days ?? 90
    resetRuntimeOpen.value = false
    runtimeConfigLoaded.value = true
    appStore.showSuccess(t('admin.ops.systemLogs.runtimeConfigReset'))
    await fetchHealth()
  } catch (err: any) {
    console.error('[OpsSystemLogTable] Failed to reset runtime log config', err)
    appStore.showError(err?.response?.data?.detail || t('admin.ops.systemLogs.runtimeConfigResetFailed'))
  } finally {
    runtimeSaving.value = false
  }
}

const cleanupCurrentFilter = async () => {
  const payload = pendingCleanup.value
  if (!payload || cleaning.value) return
  cleaning.value = true
  try {
    const res = await opsAPI.cleanupSystemLogs(payload)
    pendingCleanup.value = null
    appStore.showSuccess(t('admin.ops.systemLogs.cleanupSuccess', { count: res.deleted || 0 }))
    page.value = 1
    await Promise.all([fetchLogs(), fetchHealth()])
  } catch (err: any) {
    console.error('[OpsSystemLogTable] Failed to cleanup logs', err)
    appStore.showError(
      extractApiErrorMessage(err, t('admin.ops.systemLogs.cleanupFailed'), {
        OPS_SYSTEM_LOG_CLEANUP_FILTER_REQUIRED: t('admin.ops.systemLogs.cleanupFilterRequired')
      })
    )
  } finally {
    cleaning.value = false
  }
}

const resetFilters = () => {
  Object.assign(filters, initialFilters, { platform: props.platformFilter || '' })
  applyFilters()
}

watch(() => props.platformFilter, (value, previous) => {
  if (filters.platform !== previous || applied.value.platform !== previous) return
  filters.platform = value
  applied.value = { ...applied.value, platform: value }
  page.value = 1
  void fetchLogs()
})

watch(() => props.refreshToken, () => {
  fetchLogs()
  fetchHealth()
})

const onPageChange = (next: number) => {
  page.value = next
  fetchLogs()
}

const onPageSizeChange = (next: number) => {
  pageSize.value = next
  page.value = 1
  fetchLogs()
}

const applyFilters = () => {
  applied.value = { ...filters }
  page.value = 1
  void fetchLogs()
}

watch(() => props.active, active => {
  if (active) {
    void fetchLogs()
    void fetchHealth()
  } else {
    logFetchSeq++
    loading.value = false
    pendingCleanup.value = null
    runtimeOpen.value = false
    resetRuntimeOpen.value = false
  }
}, { immediate: true })
onScopeDispose(() => { logFetchSeq++ })
</script>

<template>
  <section class="ops-surface ops-list-pane" :aria-label="t('admin.ops.systemLogs.title')">
    <header class="ops-list-header">
      <div class="ops-row ops-log-health">
        <template v-if="health">
          <span class="ops-caption">{{ t('admin.ops.systemLogs.queue') }} <b>{{ health.queue_depth }}/{{ health.queue_capacity }}</b></span>
          <span class="ops-caption">{{ t('admin.ops.systemLogs.written') }} <b>{{ health.written_count }}</b></span>
          <AntTag v-if="health.dropped_count" color="warning">{{ t('admin.ops.systemLogs.dropped') }} {{ health.dropped_count }}</AntTag>
          <AntTag v-if="health.write_failed_count" color="error">{{ t('admin.ops.systemLogs.failed') }} {{ health.write_failed_count }}</AntTag>
        </template>
        <span v-else class="ops-caption">{{ t(healthLoading ? 'common.loading' : 'admin.ops.systemLogs.healthUnavailable') }}</span>
        <AntButton type="text" size="small" :loading="healthLoading" :title="t('admin.ops.systemLogs.refreshHealth')"
          :aria-label="t('admin.ops.systemLogs.refreshHealth')" @click="fetchHealth">
          <template #icon><ReloadOutlined /></template>
        </AntButton>
      </div>
      <div class="ops-row">
        <AntButton type="text" danger :disabled="loading || !lastCleanupScope || filtersChanged" @click="pendingCleanup = lastCleanupScope">
          <template #icon><DeleteOutlined /></template>{{ t('admin.ops.systemLogs.cleanCurrentFilters') }}
        </AntButton>
        <AntButton @click="openRuntimeConfig">
          <template #icon><SettingOutlined /></template>{{ t('admin.ops.systemLogs.runtimeConfigShort') }}
        </AntButton>
      </div>
    </header>
    <form class="ops-list-filters" @submit.prevent="applyFilters">
      <AntAlert v-if="health?.last_error" type="warning" show-icon :message="t('admin.ops.systemLogs.latestWriteError') + ' ' + health.last_error" />
      <div class="ops-log-toolbar">
        <div class="ops-log-primary">
          <label>{{ t('admin.ops.systemLogs.timeRange') }}<AntSelect v-model:value="filters.time_range" :options="timeRangeOptions" /></label>
          <label>{{ t('admin.ops.systemLogs.level') }}<AntSelect v-model:value="filters.level" :options="filterLevelOptions" /></label>
          <label>{{ t('admin.ops.systemLogs.host') }}<AntInput v-model:value="filters.host" allow-clear /></label>
          <label>{{ t('admin.ops.systemLogs.keyword') }}<AntInput v-model:value="filters.q" allow-clear :placeholder="t('admin.ops.systemLogs.keywordPlaceholder')" /></label>
        </div>
        <div class="ops-row ops-list-actions">
          <AntButton type="primary" html-type="submit" :loading="loading">
            <template #icon><SearchOutlined /></template>{{ t('admin.ops.systemLogs.search') }}
          </AntButton>
          <AntButton :aria-expanded="advancedOpen" aria-controls="ops-log-advanced" @click="advancedOpen = !advancedOpen">
            <template #icon><FilterOutlined /></template>{{ t('admin.ops.moreFilters') }}<template v-if="advancedCount"> · {{ advancedCount }}</template>
          </AntButton>
          <AntButton type="text" @click="resetFilters">{{ t('common.reset') }}</AntButton>
        </div>
      </div>
      <div v-show="advancedOpen" id="ops-log-advanced" class="ops-log-advanced">
        <div class="ops-fields">
          <label>{{ t('admin.ops.systemLogs.startTime') }}<AntDatePicker v-model:value="filters.start_time" value-format="YYYY-MM-DDTHH:mm:ss" show-time /></label>
          <label>{{ t('admin.ops.systemLogs.endTime') }}<AntDatePicker v-model:value="filters.end_time" value-format="YYYY-MM-DDTHH:mm:ss" show-time /></label>
          <label>{{ t('admin.ops.systemLogs.component') }}<AntInput v-model:value="filters.component" :placeholder="t('admin.ops.systemLogs.componentPlaceholder')" /></label>
          <label>{{ t('connections.request') }}<AntInput v-model:value="filters.request_id" /></label>
          <label>client_request_id<AntInput v-model:value="filters.client_request_id" /></label>
          <label>{{ t('connections.user') }}<AntInput v-model:value="filters.user_id" inputmode="numeric" /></label>
          <label>{{ t('admin.ops.systemLogs.keyId') }}<AntInput v-model:value="filters.api_key_id" inputmode="numeric" /></label>
          <label>{{ t('connections.account') }}<AntInput v-model:value="filters.account_id" inputmode="numeric" /></label>
          <label>{{ t('admin.ops.systemLogs.platform') }}<AntInput v-model:value="filters.platform" /></label>
          <label>{{ t('admin.ops.systemLogs.model') }}<AntInput v-model:value="filters.model" /></label>
        </div>
      </div>
    </form>
    <DataTable fluid class="ops-log-table" :columns="columns" :data="logs" :loading="loading" row-key="id">
      <template #cell-created_at="{ row }"><span class="whitespace-nowrap">{{ formatTime(row.created_at) }}</span></template>
      <template #cell-host="{ row }"><span class="ops-wrap">{{ row.host || '—' }}</span></template>
      <template #cell-level="{ row }"><AntTag :color="levelColor(row.level)">{{ row.level }}</AntTag></template>
      <template #cell-message="{ row }">
        <span class="ops-wrap">{{ formatSystemLogDetail(row) }}</span>
        <div v-if="openConnection && row.request_id"><AntButton type="link" size="small" class="ops-table-link" @click="openConnection?.(row)">{{ t('connections.title') }}</AntButton></div>
      </template>
      <template #mobile-row="{ row }">
        <div class="ops-row ops-caption">
          <AntTag :color="levelColor(row.level)">{{ row.level }}</AntTag>
          <span>{{ formatTime(row.created_at) }}</span>
          <span v-if="row.host" class="ops-wrap">{{ row.host }}</span>
        </div>
        <p class="ops-wrap">{{ formatSystemLogDetail(row) }}</p>
        <div v-if="openConnection && row.request_id">
          <AntButton type="link" size="small" class="ops-table-link" @click="openConnection?.(row)">{{ t('connections.title') }}</AntButton>
        </div>
      </template>
      <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.ops.systemLogs.empty')" /></template>
    </DataTable>
    <UsagePagination :total="total" :page="page" :page-size="pageSize" :loading="loading"
      @update:page="onPageChange" @update:page-size="onPageSizeChange" />

    <BusinessDrawer :open="active && runtimeOpen" :width="650" :busy="runtimeSaving" class="ops-drawer" :title="t('admin.ops.systemLogs.runtimeConfigShort')" @close="runtimeOpen = false">
      <div v-if="runtimeLoading" class="py-5 text-center"><AntSpin /></div>
      <div v-else-if="runtimeConfigLoaded" class="ops-field-stack">
      <div class="ops-fields ops-log-config">
        <label class="text-xs text-gray-600 dark:text-gray-300">
          {{ t('admin.ops.systemLogs.level') }}
          <AntSelect v-model:value="runtimeConfig.level" class="mt-1" :options="runtimeLevelOptions" />
        </label>
        <label class="text-xs text-gray-600 dark:text-gray-300">
          {{ t('admin.ops.systemLogs.stacktraceThreshold') }}
          <AntSelect v-model:value="runtimeConfig.stacktrace_level" class="mt-1" :options="stacktraceLevelOptions" />
        </label>
        <label class="text-xs text-gray-600 dark:text-gray-300">
          {{ t('admin.ops.systemLogs.samplingInitial') }}
          <AntInputNumber v-model:value="runtimeConfig.sampling_initial" :min="1" class="mt-1" />
        </label>
        <label class="text-xs text-gray-600 dark:text-gray-300">
          {{ t('admin.ops.systemLogs.samplingThereafter') }}
          <AntInputNumber v-model:value="runtimeConfig.sampling_thereafter" :min="1" class="mt-1" />
        </label>
        <label class="text-xs text-gray-600 dark:text-gray-300">
          {{ t('admin.ops.systemLogs.retentionDays') }}
          <LogRetentionSelect v-model="runtimeConfig.retention_days" :label="t('admin.ops.systemLogs.retentionDays')" class="mt-1" />
          <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('admin.ops.systemLogs.retentionDaysHint') }}</span>
        </label>
        <label class="text-xs text-gray-600 dark:text-gray-300">
          {{ t('admin.ops.systemLogs.requestRetentionDays') }}
          <LogRetentionSelect v-model="runtimeConfig.request_retention_days" :label="t('admin.ops.systemLogs.requestRetentionDays')" allow-forever class="mt-1" />
          <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('admin.ops.systemLogs.requestRetentionDaysHint') }}</span>
        </label>
        <div class="ops-log-options">
          <AntCheckbox v-model:checked="runtimeConfig.caller">{{ t('admin.ops.systemLogs.caller') }}</AntCheckbox>
          <AntCheckbox v-model:checked="runtimeConfig.enable_sampling">{{ t('admin.ops.systemLogs.sampling') }}</AntCheckbox>
          <AntCheckbox v-model:checked="runtimeConfig.persist_access_logs">{{ t('admin.ops.systemLogs.persistAccessLogs') }}</AntCheckbox>
        </div>
      </div>

        <p class="ops-caption">{{ t('admin.ops.systemLogs.persistAccessLogsHint') }}</p>
      </div>
      <AntAlert v-else type="error" show-icon :message="t('admin.ops.systemLogs.runtimeConfigLoadFailed')">
        <template #action><AntButton size="small" @click="loadRuntimeConfig">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <template #footer>
        <AntButton class="mr-auto" :disabled="runtimeSaving || runtimeLoading" @click="resetRuntimeOpen = true">{{ t('admin.ops.systemLogs.resetDefaults') }}</AntButton>
        <AntButton :disabled="runtimeSaving" @click="runtimeOpen = false">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :loading="runtimeSaving" :disabled="runtimeLoading || !runtimeConfigLoaded" @click="saveRuntimeConfig">{{ t('admin.ops.systemLogs.saveAndApply') }}</AntButton>
      </template>
    </BusinessDrawer>
    <AuditConfirmDrawer :open="active && resetRuntimeOpen" :busy="runtimeSaving" :title="t('admin.ops.systemLogs.resetDefaults')"
      :message="t('admin.ops.systemLogs.resetRuntimeConfigConfirm')" :confirm-text="t('common.confirm')"
      @close="resetRuntimeOpen = false" @confirm="resetRuntimeConfig" />
    <AuditConfirmDrawer :open="active && !!pendingCleanup" :busy="cleaning" :title="t('admin.ops.systemLogs.cleanCurrentFilters')"
      :message="cleanupMessage" :confirm-text="t('common.confirm')"
      @close="pendingCleanup = null" @confirm="cleanupCurrentFilter" />
  </section>
</template>
