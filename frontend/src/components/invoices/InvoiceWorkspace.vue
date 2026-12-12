<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import { invoicesAPI } from '@/api/invoices'
import { useAppStore, useAuthStore } from '@/stores'
import { extractApiErrorMessage } from '@/utils/apiError'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import InvoiceStatsStrip from './InvoiceStatsStrip.vue'
import InvoiceRequestTable from './InvoiceRequestTable.vue'
import UserInvoiceRequestList from './UserInvoiceRequestList.vue'
import InvoiceHeadersPanel from './InvoiceHeadersPanel.vue'
import InvoiceDetailDialog from './InvoiceDetailDialog.vue'
import InvoiceTemplateDialog from './InvoiceTemplateDialog.vue'
import InvoiceUploadDialog from './InvoiceUploadDialog.vue'
import { invoiceID, invoiceStatuses } from '@/types/invoices'
import type { InvoiceApproval, InvoiceRequest, InvoiceSavedHeader, InvoiceTemplate, InvoiceStats } from '@/types/invoices'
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
const records = shallowRef<InvoiceRequest[]>([])
const headers = shallowRef<InvoiceSavedHeader[]>([])
const template = shallowRef<InvoiceTemplate>()
const active = shallowRef<InvoiceRequest>()
const detailKey = ref(0)
const overlay = ref<'template' | 'upload'>()
const page = reactive({ number: 1, size: 20, total: 0 })
const status = ref('')
const filters = reactive({ search: '', from: '', to: '' })
const appliedFilters = ref({ ...filters })
const stats = shallowRef<InvoiceStats>()
const quick = shallowRef<{kind:'reject'|'delete'; row: InvoiceRequest}>()
const quickNote = ref('')
function search(reset = false) {
  if (reset) { Object.assign(filters, { search:'', from:'', to:'' }); status.value = '' }
  appliedFilters.value = { ...filters }
  changePage(1)
}
let statsGeneration = 0
async function loadStats() {
  if (!props.admin) return
  const version = ++statsGeneration
  try { const data = await invoicesAPI.stats(); if (version === statsGeneration) stats.value = data }
  catch (err) { if (version === statsGeneration) error.value = extractApiErrorMessage(err,t('invoices.loadFailed')) }
}
function openQuick(kind: 'reject'|'delete', row: InvoiceRequest) {
  quick.value = { kind, row }; quickNote.value = ''; dialogError.value = ''
}
async function runQuick() {
  const action = quick.value
  if (!action || busy.value) return
  busy.value = true; dialogError.value = ''
  try {
    if (action.kind === 'reject') await invoicesAPI.reject(action.row.id, action.row.version, quickNote.value)
    else await invoicesAPI.removeRejected(action.row.id, action.row.version)
    quick.value = undefined
    if (action.kind === 'delete' && records.value.length === 1 && page.number > 1) page.number--
    await Promise.all([loadRequests(),loadStats()]); app.showSuccess(t('invoices.updated'))
  } catch (err) { dialogError.value = extractApiErrorMessage(err, t('invoices.actionFailed')) }
  finally { busy.value = false }
}
const loading = ref(false)
const headersLoading = ref(false)
const detailLoading = ref(false)
const busy = ref(false)
const error = ref('')
const dialogError = ref('')
const enabled = computed(() => app.cachedPublicSettings?.invoice_enabled === true)
const statusOptions = computed(() => [
  { value: '', label: t('invoices.all') },
  ...invoiceStatuses.map(value => ({ value, label: t('invoices.status.' + value) })),
])
let listGeneration = 0
let detailGeneration = 0

async function loadRequests() {
  const generation = ++listGeneration
  loading.value = true
  error.value = ''
  try {
    const data = await invoicesAPI.list(!!props.admin, { page: page.number, page_size: page.size, status: status.value || undefined, ...(props.admin ? appliedFilters.value : {}) })
    if (generation === listGeneration) {
      records.value = data.items
      page.total = data.total
    }
  } catch (err) {
    if (generation === listGeneration) error.value = extractApiErrorMessage(err, t('invoices.loadFailed'))
  } finally {
    if (generation === listGeneration) loading.value = false
  }
}

async function loadHeaders() {
  headersLoading.value = true
  error.value = ''
  try { headers.value = await invoicesAPI.headers() }
  catch (err) { error.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
  finally { headersLoading.value = false }
}

async function loadTemplate() {
  try { template.value = await invoicesAPI.template() }
  catch (err) { error.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
}

function changePage(number: number) {
  page.number = number
  error.value = ''
  void loadRequests()
}

async function showDetail(id: number, isCurrent = () => true) {
  if (busy.value) return
  const generation = ++detailGeneration
  detailLoading.value = true
  error.value = ''
  dialogError.value = ''
  try {
    const result = await invoicesAPI.detail(!!props.admin, id)
    if (generation !== detailGeneration || !isCurrent()) return
    active.value = result
    detailKey.value++
  } catch (err) {
    if (generation !== detailGeneration || !isCurrent()) return
    const message = extractApiErrorMessage(err, t('invoices.loadFailed'))
    if (active.value) dialogError.value = message
    else error.value = message
  } finally {
    if (generation === detailGeneration) detailLoading.value = false
  }
}

function closeDetail() {
  detailGeneration++
  detailLoading.value = false
  active.value = undefined
  if (route.query.request) {
    const query = { ...route.query }
    delete query.request
    void router.replace({ query })
  }
}

function openUpload() {
  dialogError.value = ''
  overlay.value = 'upload'
}

async function mutate(fn: () => Promise<InvoiceRequest | void>, success?: string) {
  if (busy.value) return
  busy.value = true
  dialogError.value = ''
  try {
    const updated = await fn()
    overlay.value = undefined
    if (updated) {
      active.value = updated
      detailKey.value++
      void loadRequests()
      void loadStats()
    }
    if (success) app.showSuccess(t(success))
  } catch (err) { dialogError.value = extractApiErrorMessage(err, t('invoices.actionFailed')) }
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
  const id = active.value?.id
  if (id) return mutate(() => invoicesAPI.review(id, input), 'invoices.updated')
}
function reject(note: string) {
  const current = active.value
  if (current) return mutate(() => invoicesAPI.reject(current.id, current.version, note))
}
function revise(note: string, email: string, amount: string) {
  const current = active.value
  if (current) return mutate(() => invoicesAPI.revise(current.id, current.version, note, email, amount))
}
function confirm() {
  const current = active.value
  if (current) return mutate(() => invoicesAPI.confirm(current.id, current.version))
}
function payBalance(usd: string) {
  const current = active.value
  if (!current || current.balance_payment_usd !== usd) return
  return mutate(async () => {
    const updated = await invoicesAPI.payBalance(current.id, current.version, usd)
    void auth.refreshUser().catch(() => {})
    return updated
  }, 'invoices.paid')
}
function resend() {
  const id = active.value?.id
  if (id) return mutate(() => invoicesAPI.resend(id), 'invoices.resendQueued')
}
function upload(number: string, file: File) {
  const id = active.value?.id
  if (id) return mutate(() => invoicesAPI.upload(id, number, file))
}
function pay() {
  const id = active.value?.id
  if (id) void router.push({ path: '/purchase', query: { invoice_id: String(id) } })
}

onMounted(async () => {
  if (!props.admin) return
  await Promise.all([loadRequests(), loadStats(), loadTemplate()])
  const detail = invoiceID(route.query.request)
  if (detail) await showDetail(detail)
})

watch(() => props.active ? props.section : undefined, section => {
  if (props.admin) return
  if (section === 'requests') void loadRequests()
  else if (section === 'headers') void loadHeaders()
}, { immediate: true })

watch(() => props.active && props.section === 'requests'
  ? [route.query.request, route.query.fee_order] as const : undefined, async (link, _, onCleanup) => {
  if (props.admin) return
  if (!link) {
    active.value = undefined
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
  <div :class="admin ? 'workspace space-y-4' : 'billing-invoice-workspace'">
    <InvoiceStatsStrip v-if="admin" :stats="stats" />
    <div v-if="admin" class="flex flex-wrap items-center gap-3">
        <form id="invoice-search" class="flex min-w-0 flex-1 flex-wrap items-center gap-2" @submit.prevent="search()">
          <input v-model.trim="filters.search" type="search" :aria-label="t('invoices.search')" :placeholder="t('invoices.search')" maxlength="150" class="input min-w-44 flex-1" />
          <Select v-model="status" :options="statusOptions" class="w-36" @change="search()" />
          <label class="sr-only" for="inv-from">{{ t('invoices.from') }}</label><input id="inv-from" v-model="filters.from" :max="filters.to || undefined" type="date" class="input w-auto" />
          <span aria-hidden="true">–</span><label class="sr-only" for="inv-to">{{ t('invoices.to') }}</label><input id="inv-to" v-model="filters.to" :min="filters.from || undefined" type="date" class="input w-auto" />
          <button type="submit" class="btn btn-secondary">{{ t('invoices.find') }}</button><button type="button" class="btn btn-secondary" @click="search(true)">{{ t('common.reset') }}</button>
        </form>
        <div class="ml-auto flex flex-wrap items-center gap-2">
          <button class="btn btn-secondary" type="button" :disabled="loading" @click="changePage(page.number); loadStats()"><Icon name="refresh" size="sm" />{{ t('common.refresh') }}</button>
          <button v-if="template" class="btn btn-secondary" type="button" @click="dialogError = ''; overlay = 'template'">{{ t('invoices.previewSettings') }}</button>
        </div>
    </div>
    <div v-else-if="section === 'requests'" class="billing-invoice-toolbar">
      <slot name="navigation" />
      <label class="sr-only" :for="statusId">{{ t('invoices.statusList') }}</label>
      <AntSelect :id="statusId" v-model:value="status" :options="statusOptions" class="billing-invoice-filter" @change="changePage(1)" />
      <AntButton :loading="loading" @click="changePage(page.number)">
        <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
      </AntButton>
    </div>

    <template v-if="section === 'requests'">
      <AntAlert v-if="error" type="error" show-icon :message="error" />
      <AntAlert v-if="!admin && !enabled" type="info" show-icon :message="t('invoices.createDisabled')" />
      <InvoiceRequestTable v-if="admin" :requests="records" :loading="loading" admin @detail="showDetail" @quick="openQuick" />
      <UserInvoiceRequestList v-else :requests="records" :loading="loading" @detail="showDetail" />
      <Pagination v-if="admin && page.total > 0" :page="page.number" :page-size="page.size" :total="page.total"
        @update:page="changePage" @update:page-size="size => { page.size = size; changePage(1) }" />
      <AntPagination v-else-if="page.total > 0" class="billing-invoice-pagination" :current="page.number" :page-size="page.size" :total="page.total"
        :show-size-changer="false" @change="changePage" />
    </template>
    <InvoiceHeadersPanel v-else-if="props.active" :headers="headers" :loading="headersLoading" :email="auth.user?.email ?? ''" @updated="loadHeaders">
      <template #navigation><slot name="navigation" /></template>
      <template v-if="error" #notice><AntAlert type="error" show-icon :message="error" /></template>
    </InvoiceHeadersPanel>

    <WorkspaceDialog v-if="quick" :open="true" :busy="busy" :title="t(quick.kind === 'delete' ? 'invoices.deleteRequest' : 'invoices.reject') + ' #' + quick.row.id" @update:open="quick = undefined">
      <form id="invoice-quick" class="space-y-3" @submit.prevent="runQuick"><label v-if="quick.kind === 'reject'" class="block"><span class="input-label">{{ t('invoices.rejectReason') }}</span><textarea v-model.trim="quickNote" class="input" maxlength="1000" required /></label><p v-else class="text-sm">{{ t('invoices.deleteHint') }}</p>
        <p v-if="dialogError" role="alert" class="text-sm text-red-600">{{ dialogError }}</p></form>
      <template #footer><button type="button" class="btn btn-secondary" :disabled="busy" @click="quick = undefined">{{ t('common.cancel') }}</button><button type="submit" form="invoice-quick" class="btn btn-danger" :disabled="busy">{{ t(quick.kind === 'delete' ? 'common.delete' : 'invoices.reject') }}</button></template>
    </WorkspaceDialog>
    <InvoiceDetailDialog v-if="active && props.active" :key="detailKey" :invoice="active" :admin="!!admin" :template="template"
      :busy="busy || detailLoading" :error="overlay ? '' : dialogError" @close="closeDetail" @refresh="showDetail(active.id)"
      @confirm="confirm" @revise="revise" @resend="resend" :online-payment="app.cachedPublicSettings?.payment_enabled" @pay="pay" @pay-balance="payBalance" @review="review" @reject="reject" @upload="openUpload" />
    <InvoiceTemplateDialog v-if="overlay === 'template' && template" :template="template" :busy="busy" :error="dialogError" @close="overlay = undefined" @save="saveTemplate" />
    <InvoiceUploadDialog v-if="overlay === 'upload' && active" :number="active.number" :busy="busy" :error="dialogError" @close="overlay = undefined" @submit="upload" />
  </div>
</template>

<style scoped>
.billing-invoice-workspace { display: grid; gap: 14px; }
.billing-invoice-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 12px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.billing-invoice-filter { width: 148px; margin-inline-start: auto; }
.billing-invoice-pagination { justify-self: end; }
@container (max-width: 550px) {
  .billing-invoice-toolbar :deep(.ant-segmented) { width: 100%; }
  .billing-invoice-toolbar :deep(.ant-segmented-item) { flex: 1; }
  .billing-invoice-filter { flex: 1; margin-inline-start: 0; }
}
</style>
