<script setup lang="ts">
import { computed, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs, { type Dayjs } from 'dayjs'
import { DeleteOutlined, EyeOutlined, FilterOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import { adminAPI, type AuditLog } from '@/api/admin'
import { totpAPI } from '@/api'
import AuditConfirmDrawer from '@/components/admin/business/AuditConfirmDrawer.vue'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { useAppStore } from '@/stores'
import { auditActionLabel } from '@/utils/auditAction'
import OpsAuditLogDetails from './OpsAuditLogDetails.vue'

const props = defineProps<{ active: boolean }>()
const { t } = useI18n()
const app = useAppStore()

const defaultFilters = { q: '', actor_email: '', action: '', client_ip: '', method: '', auth_method: '', success: '' }
const filters = reactive({ ...defaultFilters })
const advancedOpen = shallowRef(false)
const advancedCount = computed(() => [filters.action, filters.client_ip, filters.method, filters.auth_method].filter(value => value.trim()).length)

const logs = shallowRef<AuditLog[]>([])
const loading = shallowRef(false)
const loaded = shallowRef(false)
const total = shallowRef(0)
const page = shallowRef(1)
const pageSize = shallowRef(20)
const listError = shallowRef('')
const formatTime = (raw: string) => raw && dayjs(raw).isValid() ? dayjs(raw).format('YYYY-MM-DD HH:mm:ss') : raw || '—'
const actionLabel = (action: string) => auditActionLabel(action, t)
const statusColor = (status: number) => status >= 500 ? 'error' : status >= 400 ? 'warning' : 'success'

const TIME_RANGE_MINUTES: Record<string, number> = { '30m': 30, '1h': 60, '6h': 360, '24h': 1440, '7d': 10080, '30d': 43200 }
const timeRange = shallowRef('')
const customRange = shallowRef<[Dayjs, Dayjs]>()
const rangeOpen = shallowRef(false)
const startDraft = ref<Dayjs>()
const endDraft = ref<Dayjs>()
const validRange = computed(() => !!startDraft.value && !!endDraft.value && startDraft.value.isBefore(endDraft.value))
const timeOptions = computed(() => [
  { value: '', label: t('admin.audit.filters.all') },
  ...Object.keys(TIME_RANGE_MINUTES).map(value => ({ value, label: t('admin.ops.timeRange.' + value) })),
  {
    value: 'custom',
    label: timeRange.value === 'custom' && customRange.value
      ? customRange.value.map(point => point.format('MM-DD HH:mm')).join(' – ')
      : t('admin.ops.timeRange.custom')
  }
])

const authLabels = new Map([['jwt', 'JWT'], ['admin_api_key', 'Admin API Key'], ['mcp_oauth', 'MCP OAuth']])
const authMethodLabel = (method: string) => authLabels.get(method) || method
const methodOptions = computed(() => [
  { value: '', label: t('admin.audit.filters.all') },
  ...['POST', 'PUT', 'PATCH', 'DELETE', 'GET'].map(value => ({ value, label: value }))
])
const authOptions = computed(() => [
  { value: '', label: t('admin.audit.filters.all') },
  ...Array.from(authLabels, ([value, label]) => ({ value, label }))
])
const resultOptions = computed(() => [
  { value: '', label: t('admin.audit.filters.all') },
  { value: 'true', label: t('admin.audit.filters.resultSuccess') },
  { value: 'false', label: t('admin.audit.filters.resultFailure') }
])
const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('admin.audit.columns.time'), width: 164 },
  { key: 'actor', label: t('admin.audit.columns.actor'), width: 180 },
  { key: 'action', label: t('admin.audit.columns.action') },
  { key: 'status_code', label: t('admin.audit.columns.result'), width: 72, align: 'center' },
  { key: 'latency_ms', label: t('admin.audit.detail.latency'), width: 80, align: 'right' },
  { key: 'client_ip', label: t('admin.audit.columns.clientIp'), width: 135 },
  { key: 'actions', label: t('common.actions'), width: 64, align: 'center' }
])

function selectTime(value: unknown) {
  if (value === 'custom') {
    const end = dayjs()
    const [from, to] = customRange.value ?? [end.subtract(1, 'hour'), end]
    startDraft.value = from
    endDraft.value = to
    rangeOpen.value = true
  } else if (typeof value === 'string') {
    timeRange.value = value
    search()
  }
}
function applyRange() {
  if (!validRange.value || !startDraft.value || !endDraft.value) return
  customRange.value = [startDraft.value, endDraft.value]
  timeRange.value = 'custom'
  rangeOpen.value = false
  search()
}
function buildTimeQuery() {
  if (timeRange.value === 'custom' && customRange.value) {
    const [start, end] = customRange.value
    return { start_time: start.toISOString(), end_time: end.toISOString() }
  }
  const minutes = TIME_RANGE_MINUTES[timeRange.value]
  return minutes ? { start_time: dayjs().subtract(minutes, 'minute').toISOString() } : {}
}

let listVersion = 0
async function fetchLogs() {
  if (!props.active) return
  const version = ++listVersion
  loading.value = true
  listError.value = ''
  try {
    const result = await adminAPI.audit.list({
      page: page.value, page_size: pageSize.value, ...buildTimeQuery(),
      q: filters.q.trim() || undefined, actor_email: filters.actor_email.trim() || undefined,
      action: filters.action.trim() || undefined, client_ip: filters.client_ip.trim() || undefined,
      method: filters.method || undefined, auth_method: filters.auth_method || undefined, success: filters.success || undefined
    })
    if (version !== listVersion) return
    logs.value = result.items ?? []
    total.value = result.total
    loaded.value = true
  } catch (error) {
    if (version !== listVersion) return
    listError.value = error instanceof Error ? error.message : t('admin.audit.loadFailed')
  } finally {
    if (version === listVersion) loading.value = false
  }
}
function search() { page.value = 1; void fetchLogs() }
function resetFilters() {
  Object.assign(filters, defaultFilters)
  timeRange.value = ''
  customRange.value = undefined
  search()
}
function changePage(value: number) { page.value = value; void fetchLogs() }
function changePageSize(value: number) { pageSize.value = value; search() }

const detailOpen = shallowRef(false)
const detailLoading = shallowRef(false)
const detail = shallowRef<AuditLog>()
let detailVersion = 0
async function openDetail(id: number) {
  const version = ++detailVersion
  detailOpen.value = true
  detailLoading.value = true
  detail.value = undefined
  try {
    const result = await adminAPI.audit.get(id)
    if (version === detailVersion) detail.value = result
  } catch (error) {
    if (version !== detailVersion) return
    detailOpen.value = false
    app.showError(error instanceof Error ? error.message : t('admin.audit.loadFailed'))
  } finally {
    if (version === detailVersion) detailLoading.value = false
  }
}
function closeDetail() {
  detailVersion++
  detailOpen.value = false
  detailLoading.value = false
}

const clearConfirmOpen = shallowRef(false)
const totpOpen = shallowRef(false)
const totpCode = shallowRef('')
const clearing = shallowRef(false)
const checkingTotp = shallowRef(false)
const validTotp = computed(() => /^[0-9]{6}$/.test(totpCode.value.trim()))
let checkVersion = 0

// 清理仍须账户已开启 2FA，且由原接口验证实时验证码。
async function checkClear() {
  if (checkingTotp.value || clearing.value) return
  const version = ++checkVersion
  checkingTotp.value = true
  try {
    const status = await totpAPI.getStatus()
    if (version !== checkVersion || !props.active) return
    if (status.enabled) clearConfirmOpen.value = true
    else app.showError(t('stepUp.notEnabled'))
  } catch (error) {
    if (version === checkVersion) app.showError(error instanceof Error ? error.message : t('admin.audit.loadFailed'))
  } finally {
    if (version === checkVersion) checkingTotp.value = false
  }
}
function openTotpPrompt() {
  clearConfirmOpen.value = false
  totpCode.value = ''
  totpOpen.value = true
}
function closeTotpPrompt() {
  if (clearing.value) return
  totpCode.value = ''
  totpOpen.value = false
}
async function submitClear() {
  if (!props.active || !totpOpen.value || !validTotp.value || clearing.value) return
  clearing.value = true
  try {
    const result = await adminAPI.audit.clear(totpCode.value.trim())
    totpOpen.value = false
    loaded.value = false
    logs.value = []
    total.value = 0
    app.showSuccess(t('admin.audit.clearConfirm.success', { count: result.deleted }))
    search()
  } catch (error) {
    app.showError(error instanceof Error ? error.message : t('admin.audit.clearConfirm.failed'))
  } finally {
    totpCode.value = ''
    clearing.value = false
  }
}

watch(() => props.active, active => {
  if (active) {
    if (!loaded.value) void fetchLogs()
    return
  }
  listVersion++
  loading.value = false
  closeDetail()
  rangeOpen.value = false
  checkVersion++
  checkingTotp.value = false
  clearConfirmOpen.value = false
  totpOpen.value = false
  totpCode.value = ''
}, { immediate: true })
onScopeDispose(() => { listVersion++; detailVersion++; checkVersion++ })
</script>

<template>
  <section class="ops-surface ops-list-pane ops-audit-pane" :aria-label="t('nav.auditLogs')">
    <form class="ops-list-filters" @submit.prevent="search">
      <div class="ops-log-toolbar">
        <div class="ops-log-primary">
          <label>{{ t('admin.ops.systemLogs.timeRange') }}
            <AntSelect :value="timeRange" :options="timeOptions" :dropdown-match-select-width="false" @select="selectTime" />
          </label>
          <label>{{ t('admin.audit.filters.result') }}
            <AntSelect v-model:value="filters.success" :options="resultOptions" @change="search" />
          </label>
          <label>{{ t('admin.audit.filters.actorEmail') }}<AntInput v-model:value="filters.actor_email" allow-clear /></label>
          <label>{{ t('admin.audit.filters.q') }}
            <AntInput v-model:value="filters.q" allow-clear :placeholder="t('admin.audit.filters.qPlaceholder')" />
          </label>
        </div>
        <div class="ops-row ops-list-actions">
          <AntButton type="primary" html-type="submit" :loading="loading">
            <template #icon><SearchOutlined /></template>{{ t('common.search') }}
          </AntButton>
          <AntButton :aria-expanded="advancedOpen" aria-controls="ops-audit-advanced" @click="advancedOpen = !advancedOpen">
            <template #icon><FilterOutlined /></template>{{ t('admin.ops.moreFilters') }}<template v-if="advancedCount"> · {{ advancedCount }}</template>
          </AntButton>
          <AntButton type="text" @click="resetFilters">{{ t('common.reset') }}</AntButton>
          <AntButton type="text" danger :loading="checkingTotp" :title="t('admin.audit.clearConfirm.title')" @click="checkClear">
            <template #icon><DeleteOutlined /></template>{{ t('admin.audit.clearAll') }}
          </AntButton>
        </div>
      </div>
      <div v-show="advancedOpen" id="ops-audit-advanced" class="ops-log-advanced ops-fields">
        <label>{{ t('admin.audit.filters.action') }}<AntInput v-model:value="filters.action" allow-clear /></label>
        <label>{{ t('admin.audit.filters.clientIp') }}<AntInput v-model:value="filters.client_ip" allow-clear /></label>
        <label>{{ t('admin.audit.filters.method') }}<AntSelect v-model:value="filters.method" :options="methodOptions" @change="search" /></label>
        <label>{{ t('admin.audit.filters.authMethod') }}<AntSelect v-model:value="filters.auth_method" :options="authOptions" @change="search" /></label>
      </div>
      <AntAlert v-if="listError" type="error" show-icon :message="listError" />
    </form>

    <DataTable fluid class="ops-audit-table" :columns="columns" :data="logs" :loading="loading" row-key="id">
      <template #cell-created_at="{ value }"><span class="whitespace-nowrap">{{ formatTime(value) }}</span></template>
      <template #cell-actor="{ row }">
        <span class="ops-wrap">{{ row.actor_email || '—' }}</span>
        <div class="ops-caption">{{ [row.actor_role, authMethodLabel(row.auth_method)].filter(Boolean).join(' · ') }}</div>
      </template>
      <template #cell-action="{ row }">
        <span :title="row.action" class="ops-wrap">{{ actionLabel(row.action) }}</span>
        <div class="ops-caption ops-wrap">{{ row.method }} {{ row.path }}</div>
      </template>
      <template #cell-status_code="{ value }"><AntTag :color="statusColor(value)">{{ value }}</AntTag></template>
      <template #cell-latency_ms="{ value }"><span class="whitespace-nowrap">{{ value }} ms</span></template>
      <template #cell-client_ip="{ value }"><span class="ops-wrap">{{ value || '—' }}</span></template>
      <template #cell-actions="{ row }">
        <AntButton type="text" size="small" class="ops-row-action" @click="openDetail(row.id)">
          <template #icon><EyeOutlined /></template>{{ t('admin.audit.columns.detail') }}
        </AntButton>
      </template>
      <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.audit.empty')" /></template>
    </DataTable>
    <UsagePagination :total="total" :page="page" :page-size="pageSize" :loading="loading"
      @update:page="changePage" @update:page-size="changePageSize" />

    <BusinessDrawer :open="active && detailOpen" :title="t('admin.audit.detail.title')" :width="790" class="ops-drawer" @close="closeDetail">
      <div v-if="detailLoading" class="py-8 text-center" role="status"><AntSpin /><span class="sr-only">{{ t('common.loading') }}</span></div>
      <OpsAuditLogDetails v-else-if="detail" :entry="detail" :action="actionLabel(detail.action)" :time="formatTime(detail.created_at)"
        :auth-method="authMethodLabel(detail.auth_method)" :status-color="statusColor(detail.status_code)" />
    </BusinessDrawer>
    <BusinessDrawer :open="active && rangeOpen" :title="t('admin.ops.timeRange.custom')" :width="420" class="ops-drawer" @close="rangeOpen = false">
      <div class="ops-field-stack">
        <label>{{ t('admin.audit.filters.startTime') }}<AntDatePicker v-model:value="startDraft" show-time :allow-clear="false" /></label>
        <label>{{ t('admin.audit.filters.endTime') }}<AntDatePicker v-model:value="endDraft" show-time :allow-clear="false" /></label>
        <AntAlert v-if="!validRange" type="warning" show-icon :message="t('admin.ops.invalidRange')" />
      </div>
      <template #footer>
        <AntButton @click="rangeOpen = false">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :disabled="!validRange" @click="applyRange">{{ t('common.confirm') }}</AntButton>
      </template>
    </BusinessDrawer>
    <AuditConfirmDrawer :open="active && clearConfirmOpen" :title="t('admin.audit.clearConfirm.title')"
      :message="t('admin.audit.clearConfirm.message')" :confirm-text="t('admin.audit.clearAll')"
      @close="clearConfirmOpen = false" @confirm="openTotpPrompt" />
    <BusinessDrawer :open="active && totpOpen" :title="t('admin.audit.clearConfirm.totpTitle')" :width="420" :busy="clearing" class="ops-drawer" @close="closeTotpPrompt">
      <div class="ops-field-stack">
        <p class="ops-caption">{{ t('admin.audit.clearConfirm.totpHint') }}</p>
        <AntInput v-model:value="totpCode" inputmode="numeric" :maxlength="6" :disabled="clearing" autocomplete="one-time-code"
          :aria-label="t('admin.audit.clearConfirm.totpTitle')" placeholder="••••••" @press-enter="submitClear" />
      </div>
      <template #footer>
        <AntButton :disabled="clearing" @click="closeTotpPrompt">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" danger :disabled="!validTotp" :loading="clearing" @click="submitClear">{{ t('admin.audit.clearAll') }}</AntButton>
      </template>
    </BusinessDrawer>
  </section>
</template>
