<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import dayjs, { type Dayjs } from 'dayjs'
import { CalendarOutlined, ReloadOutlined, SearchOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInput from 'ant-design-vue/es/input'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import { invoicesAPI } from '@/api/invoices'
import { useAppStore, useAuthStore } from '@/stores'
import { extractApiErrorMessage, extractI18nErrorMessage } from '@/utils/apiError'
import InvoiceStatsStrip from './InvoiceStatsStrip.vue'
import InvoiceRequestTable from './InvoiceRequestTable.vue'
import UserInvoiceRequestList from './UserInvoiceRequestList.vue'
import InvoiceHeadersPanel from './InvoiceHeadersPanel.vue'
import InvoiceDetailDialog from './InvoiceDetailDialog.vue'
import AdminInvoiceDetailDrawer from './AdminInvoiceDetailDrawer.vue'
import InvoiceTemplateDialog from './InvoiceTemplateDialog.vue'
import { invoiceID, invoiceStatuses } from '@/types/invoices'
import type { InvoiceApproval, InvoiceRequest, InvoiceSavedHeader, InvoiceTemplate, InvoiceStats } from '@/types/invoices'
import type { InvoiceAction } from './adminInvoiceUi'
import '@/styles/workspace.css'

const props = withDefaults(defineProps<{ admin?: boolean; section?: 'requests' | 'headers'; active?: boolean }>(), {
  section: 'requests',
  active: true,
})
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()
const statusId = useId()
const compact = useMediaQuery('(max-width: 640px)')
const records = shallowRef<InvoiceRequest[]>([])
const headers = shallowRef<InvoiceSavedHeader[]>([])
const template = shallowRef<InvoiceTemplate>()
const activeInvoice = shallowRef<InvoiceRequest>()
const adminDetail = shallowRef<{ id: number; action?: InvoiceAction }>()
const detailKey = ref(0)
const settingsOpen = ref(false)
const page = reactive({ number: 1, size: 20, total: 0 })
const status = ref('')
const filters = reactive({ search: '', from: '', to: '' })
const appliedSearch = ref('')
const dateOpen = ref(false)
const stats = shallowRef<InvoiceStats>()
const loading = ref(false)
const headersLoading = ref(false)
const detailLoading = ref(false)
const templateLoading = ref(false)
const busy = ref(false)
const error = ref('')
const statsError = ref('')
const templateError = ref('')
const dialogError = ref('')
const enabled = computed(() => app.cachedPublicSettings?.invoice_enabled === true)
const filtered = computed(() => Boolean(appliedSearch.value || status.value || filters.from || filters.to))
const dateLabel = computed(() => {
  if (filters.from && filters.to) return filters.from === filters.to ? filters.from : filters.from + ' → ' + filters.to
  if (filters.from) return t('invoices.from') + '：' + filters.from
  return filters.to ? t('invoices.to') + '：' + filters.to : ''
})
const statusOptions = computed(() => [
  { value: '', label: t('invoices.all') },
  ...invoiceStatuses.map(value => ({ value, label: t('invoices.status.' + value) })),
])
const attentionStatuses = ['pending_review', 'needs_revision', 'awaiting_issue', 'delivery_failed']
const adminStatusOptions = computed(() => [
  statusOptions.value[0],
  { label: t('invoices.workQueue'), options: statusOptions.value.filter(option => attentionStatuses.includes(option.value)) },
  { label: t('invoices.statusList'), options: statusOptions.value.filter(option => option.value && !attentionStatuses.includes(option.value)) },
])
let listGeneration = 0
let detailGeneration = 0
let statsGeneration = 0
let searchTimer: ReturnType<typeof setTimeout> | undefined

async function loadRequests() {
  const generation = ++listGeneration
  loading.value = true
  error.value = ''
  try {
    const data = await invoicesAPI.list(!!props.admin, {
      page: page.number, page_size: page.size, status: status.value || undefined,
      ...(props.admin ? { search: appliedSearch.value || undefined, from: filters.from || undefined, to: filters.to || undefined } : {}),
    })
    if (generation !== listGeneration) return
    const lastPage = Math.max(1, Math.ceil(data.total / page.size))
    if (page.number > lastPage) {
      page.number = lastPage
      void loadRequests()
      return
    }
    records.value = data.items ?? []
    page.total = data.total
  } catch (err) {
    if (generation === listGeneration) error.value = extractI18nErrorMessage(err, t, 'invoices.errors', t('invoices.loadFailed'))
  } finally {
    if (generation === listGeneration) loading.value = false
  }
}

function changePage(number: number, size = page.size) {
  page.number = size === page.size ? number : 1
  page.size = size
  void loadRequests()
}

function applyFilters() {
  clearTimeout(searchTimer)
  appliedSearch.value = filters.search.trim()
  changePage(1)
}
function searchInput(value: string) {
  filters.search = value
  clearTimeout(searchTimer)
  if (!value.trim()) applyFilters()
  else searchTimer = setTimeout(applyFilters, 280)
}
function clearDates() {
  filters.from = ''
  filters.to = ''
  dateOpen.value = false
  applyFilters()
}
function resetFilters() {
  filters.search = ''
  status.value = ''
  clearDates()
}
function changeDate(key: 'from' | 'to', value: string | Dayjs | null) {
  filters[key] = typeof value === 'string' ? value : ''
  applyFilters()
}
const invalidStart = (date: Dayjs) => Boolean(filters.to && date.isAfter(dayjs(filters.to), 'day'))
const invalidEnd = (date: Dayjs) => Boolean(filters.from && date.isBefore(dayjs(filters.from), 'day'))

async function loadStats() {
  const generation = ++statsGeneration
  statsError.value = ''
  try {
    const data = await invoicesAPI.stats()
    if (generation === statsGeneration) stats.value = data
  } catch {
    if (generation === statsGeneration) statsError.value = t('invoices.statsUnavailable')
  }
}

function refreshAdmin() {
  if (filters.search.trim() !== appliedSearch.value) applyFilters()
  else void loadRequests()
  void loadStats()
}

async function loadHeaders() {
  headersLoading.value = true
  error.value = ''
  try { headers.value = await invoicesAPI.headers() }
  catch (err) { error.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
  finally { headersLoading.value = false }
}

async function loadTemplate() {
  if (templateLoading.value) return
  templateLoading.value = true
  templateError.value = ''
  try { template.value = await invoicesAPI.template() }
  catch (err) { templateError.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
  finally { templateLoading.value = false }
}

async function openSettings() {
  if (!template.value) await loadTemplate()
  if (!template.value) {
    if (templateError.value) app.showError(templateError.value)
    return
  }
  dialogError.value = ''
  settingsOpen.value = true
}

async function showDetail(id: number, isCurrent = () => true) {
  if (busy.value) return
  const generation = ++detailGeneration
  detailLoading.value = true
  if (!props.admin) error.value = ''
  dialogError.value = ''
  try {
    const result = await invoicesAPI.detail(!!props.admin, id)
    if (generation !== detailGeneration || !isCurrent()) return
    activeInvoice.value = result
    detailKey.value++
  } catch (err) {
    if (generation !== detailGeneration || !isCurrent()) return
    const message = extractI18nErrorMessage(err, t, 'invoices.errors', t('invoices.loadFailed'))
    if (props.admin || activeInvoice.value) dialogError.value = message
    else error.value = message
  } finally {
    if (generation === detailGeneration) detailLoading.value = false
  }
}

function openAdminDetail(id: number, action?: InvoiceAction) {
  if (busy.value) return
  activeInvoice.value = undefined
  adminDetail.value = { id, action }
  void showDetail(id)
}
function refreshAdminDetail() {
  if (!adminDetail.value || busy.value) return
  if (activeInvoice.value) adminDetail.value = { id: adminDetail.value.id }
  void showDetail(adminDetail.value.id)
}
function closeDetail() {
  detailGeneration++
  detailLoading.value = false
  activeInvoice.value = undefined
  adminDetail.value = undefined
  if (route.query.request) {
    const query = { ...route.query }
    delete query.request
    void router.replace({ query })
  }
}

async function mutate(fn: () => Promise<InvoiceRequest | void>, success?: string) {
  if (busy.value) return
  busy.value = true
  dialogError.value = ''
  try {
    const updated = await fn()
    settingsOpen.value = false
    if (updated) {
      activeInvoice.value = updated
      if (adminDetail.value) adminDetail.value = { id: updated.id }
      detailKey.value++
      void loadRequests()
      if (props.admin) void loadStats()
    }
    if (success) app.showSuccess(t(success))
  } catch (err) { dialogError.value = extractI18nErrorMessage(err, t, 'invoices.errors', t('invoices.actionFailed')) }
  finally { busy.value = false }
}

function saveTemplate(input: InvoiceTemplate) {
  return mutate(async () => {
    await invoicesAPI.saveTemplate(input)
    template.value = { ...input }
    await app.fetchPublicSettings(true).catch(() => {})
  }, 'invoices.saved')
}
function review(input: InvoiceApproval) {
  const id = activeInvoice.value?.id
  if (id) return mutate(() => invoicesAPI.review(id, input), 'invoices.updated')
}
function reject(note: string) {
  const current = activeInvoice.value
  if (current) return mutate(() => invoicesAPI.reject(current.id, current.version, note), 'invoices.updated')
}
function removeRejected() {
  const current = activeInvoice.value
  if (current?.status !== 'rejected') return
  return mutate(async () => {
    await invoicesAPI.removeRejected(current.id, current.version)
    closeDetail()
    void loadRequests()
    void loadStats()
  }, 'invoices.updated')
}
function revise(note: string, email: string, amount: string) {
  const current = activeInvoice.value
  if (current) return mutate(() => invoicesAPI.revise(current.id, current.version, note, email, amount))
}
function confirm() {
  const current = activeInvoice.value
  if (current) return mutate(() => invoicesAPI.confirm(current.id, current.version))
}
function payBalance(usd: string) {
  const current = activeInvoice.value
  if (!current || current.balance_payment_usd !== usd) return
  return mutate(async () => {
    const updated = await invoicesAPI.payBalance(current.id, current.version, usd)
    void auth.refreshUser().catch(() => {})
    return updated
  }, 'invoices.paid')
}
function resend() {
  const id = activeInvoice.value?.id
  if (id) return mutate(() => invoicesAPI.resend(id), 'invoices.resendQueued')
}
function upload(number: string, file: File) {
  const id = activeInvoice.value?.id
  if (id) return mutate(() => invoicesAPI.upload(id, number, file), 'invoices.updated')
}
function pay() {
  const id = activeInvoice.value?.id
  if (id) void router.push({ path: '/purchase', query: { invoice_id: String(id) } })
}

onMounted(() => {
  if (props.admin) {
    refreshAdmin()
    void loadTemplate()
  }
})
onBeforeUnmount(() => {
  clearTimeout(searchTimer)
  listGeneration++
  statsGeneration++
  detailGeneration++
})

watch(() => props.admin ? route.query.request : undefined, raw => {
  const id = invoiceID(raw)
  if (id && adminDetail.value?.id !== id) openAdminDetail(id)
}, { immediate: true })
watch(() => props.active ? props.section : undefined, section => {
  if (props.admin) return
  if (section === 'requests') void loadRequests()
  else if (section === 'headers') void loadHeaders()
}, { immediate: true })

watch(() => props.active && props.section === 'requests'
  ? [route.query.request, route.query.fee_order] as const : undefined, async (link, _, onCleanup) => {
  if (props.admin) return
  if (!link) {
    activeInvoice.value = undefined
    return
  }
  let current = true
  onCleanup(() => { current = false })
  const id = invoiceID(link[0])
  if (id) {
    await showDetail(id, () => current)
    return
  }
  const feeOrder = invoiceID(link[1])
  if (!feeOrder) return
  try {
    const result = await invoicesAPI.list(false, { fee_order: feeOrder, page: 1, page_size: 1 })
    if (!current) return
    if (result.items[0]) await router.replace({ query: { tab: 'invoices', request: String(result.items[0].id) } })
    else error.value = t('invoices.noRequests')
  } catch (err) {
    if (current) error.value = extractApiErrorMessage(err, t('invoices.loadFailed'))
  }
}, { immediate: true })
</script>

<template>
  <div :class="admin ? 'admin-invoice-workspace' : 'billing-invoice-workspace'">
    <AntCard v-if="admin" :body-style="{ padding: 0 }">
      <InvoiceStatsStrip :stats="stats" />
      <AntAlert v-if="statsError" class="admin-invoice-alert" type="warning" show-icon :message="statsError">
        <template #action><AntButton size="small" type="link" @click="loadStats">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <div class="admin-invoice-toolbar" role="search" :aria-label="t('invoices.search')">
        <AntInput :value="filters.search" class="admin-invoice-search" allow-clear :maxlength="150"
          :aria-label="t('invoices.search')" :placeholder="t('invoices.search')" @update:value="searchInput" @press-enter="applyFilters">
          <template #prefix><SearchOutlined /></template>
        </AntInput>
        <AntSelect :id="statusId" v-model:value="status" :options="adminStatusOptions" class="admin-invoice-status"
          :aria-label="t('invoices.statusList')" :dropdown-match-select-width="false" @change="applyFilters" />
        <AntButton :type="dateOpen || dateLabel ? 'primary' : 'default'" :ghost="Boolean(dateLabel && !dateOpen)"
          :aria-expanded="dateOpen" aria-controls="admin-invoice-dates" @click="dateOpen = !dateOpen">
          <template #icon><CalendarOutlined /></template>{{ t('invoices.dateFilter') }}
        </AntButton>
        <AntButton v-if="filtered" type="link" class="admin-invoice-clear" @click="resetFilters">{{ t('invoices.clearFilters') }}</AntButton>
        <AntButton :loading="loading" @click="refreshAdmin">
          <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
        </AntButton>
        <AntButton :loading="templateLoading" @click="openSettings">
          <template #icon><SettingOutlined /></template>{{ t('invoices.previewSettings') }}
        </AntButton>
      </div>
      <div v-if="dateOpen || dateLabel" id="admin-invoice-dates" class="admin-invoice-dates">
        <template v-if="dateOpen">
          <AntDatePicker :value="filters.from || undefined" value-format="YYYY-MM-DD" :placeholder="t('invoices.from')"
            :aria-label="t('invoices.from')" :disabled-date="invalidStart" @change="value => changeDate('from', value)" />
          <AntDatePicker :value="filters.to || undefined" value-format="YYYY-MM-DD" :placeholder="t('invoices.to')"
            :aria-label="t('invoices.to')" :disabled-date="invalidEnd" @change="value => changeDate('to', value)" />
        </template>
        <AntTag v-else closable @close.prevent="clearDates">{{ dateLabel }}</AntTag>
      </div>
      <AntAlert v-if="error" class="admin-invoice-alert" type="warning" show-icon :message="error">
        <template #action><AntButton size="small" type="link" @click="refreshAdmin">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <template v-else>
        <InvoiceRequestTable :requests="records" :loading="loading" :filtered="filtered" @detail="openAdminDetail" @clear="resetFilters" />
        <footer v-if="page.total > 0" class="admin-invoice-pagination">
          <span>{{ t('invoices.requestCount', { count: page.total }) }}</span>
          <AntPagination :current="page.number" :page-size="page.size" :total="page.total" :simple="compact"
            :show-size-changer="!compact" :page-size-options="['10', '20', '50', '100']" size="small" :disabled="loading" @change="changePage" />
        </footer>
      </template>
    </AntCard>
    <template v-else>
      <template v-if="section === 'requests'">
        <div class="billing-invoice-toolbar">
          <slot name="navigation" />
          <label class="sr-only" :for="statusId">{{ t('invoices.statusList') }}</label>
          <AntSelect :id="statusId" v-model:value="status" :options="statusOptions" class="billing-invoice-filter" @change="changePage(1)" />
          <AntButton :loading="loading" @click="changePage(page.number)">
            <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
          </AntButton>
        </div>
        <AntAlert v-if="error" type="error" show-icon :message="error" />
        <AntAlert v-if="!enabled" type="info" show-icon :message="t('invoices.createDisabled')" />
        <UserInvoiceRequestList :requests="records" :loading="loading" @detail="showDetail" />
        <AntPagination v-if="page.total > 0" class="billing-invoice-pagination" :current="page.number" :page-size="page.size"
          :total="page.total" :show-size-changer="false" @change="changePage" />
      </template>
      <InvoiceHeadersPanel v-else-if="props.active" :headers="headers" :loading="headersLoading" :email="auth.user?.email ?? ''" @updated="loadHeaders">
        <template #navigation><slot name="navigation" /></template>
        <template v-if="error" #notice><AntAlert type="error" show-icon :message="error" /></template>
      </InvoiceHeadersPanel>
    </template>

    <AdminInvoiceDetailDrawer v-if="admin && adminDetail" :key="adminDetail.id" :id="adminDetail.id" :invoice="activeInvoice"
      :initial-action="adminDetail.action" :template="template" :busy="busy" :loading="detailLoading" :error="dialogError"
      :template-loading="templateLoading" :template-error="templateError" @close="closeDetail" @refresh="refreshAdminDetail"
      @reload-template="loadTemplate" @review="review" @reject="reject" @remove="removeRejected" @upload="upload" />
    <InvoiceDetailDialog v-if="!admin && activeInvoice && props.active" :key="detailKey" :invoice="activeInvoice"
      :busy="busy || detailLoading" :error="dialogError" @close="closeDetail" @refresh="showDetail(activeInvoice.id)"
      @confirm="confirm" @revise="revise" @resend="resend" :online-payment="app.cachedPublicSettings?.payment_enabled"
      @pay="pay" @pay-balance="payBalance" />
    <InvoiceTemplateDialog v-if="settingsOpen && template" :template="template" :busy="busy" :error="dialogError"
      @close="settingsOpen = false" @save="saveTemplate" />
  </div>
</template>

<style scoped>
.admin-invoice-workspace { min-width: 0; }
.admin-invoice-toolbar, .admin-invoice-dates, .admin-invoice-pagination {
  display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 10px 14px;
}
.admin-invoice-toolbar, .admin-invoice-dates { border-bottom: 1px solid var(--ikun-line); }
.admin-invoice-search { flex: 1 1 240px; min-width: min(100%, 215px); }
.admin-invoice-search :deep(.ant-input-prefix) { color: var(--ikun-muted); }
.admin-invoice-status { width: 154px; }
.admin-invoice-toolbar .ant-btn, .admin-invoice-toolbar :deep(.anticon), .admin-invoice-toolbar :deep(.ant-btn-icon) {
  display: inline-flex; align-items: center; justify-content: center;
}
.admin-invoice-clear { padding-inline: 4px; }
.admin-invoice-dates :deep(.ant-picker) { width: 166px; }
.admin-invoice-dates :deep(.ant-tag) { margin-inline-end: 0; }
.admin-invoice-alert { margin: 12px 14px; }
.admin-invoice-pagination {
  justify-content: space-between; border-top: 1px solid var(--ikun-line);
  color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px);
}
.billing-invoice-workspace { display: grid; gap: 14px; }
.billing-invoice-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 12px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.billing-invoice-filter { width: 148px; margin-inline-start: auto; }
.billing-invoice-pagination { justify-self: end; }
@media (max-width: 640px) {
  .admin-invoice-toolbar, .admin-invoice-dates, .admin-invoice-pagination { padding-inline: 10px; }
  .admin-invoice-toolbar .admin-invoice-search { flex-basis: 100%; }
  .admin-invoice-status { flex: 1 1 130px; min-width: 110px; }
  .admin-invoice-dates :deep(.ant-picker) { flex: 1 1 115px; min-width: 0; }
}
@container (max-width: 550px) {
  .billing-invoice-toolbar :deep(.ant-segmented) { width: 100%; }
  .billing-invoice-toolbar :deep(.ant-segmented-item) { flex: 1; }
  .billing-invoice-filter { flex: 1; margin-inline-start: 0; }
}
</style>
