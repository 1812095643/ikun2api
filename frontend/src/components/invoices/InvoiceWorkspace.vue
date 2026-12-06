<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { invoicesAPI } from '@/api/invoices'
import { paymentAPI } from '@/api/payment'
import { useAppStore, useAuthStore } from '@/stores'
import { extractApiErrorMessage } from '@/utils/apiError'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import InvoiceStatsStrip from './InvoiceStatsStrip.vue'
import InvoiceRequestTable from './InvoiceRequestTable.vue'
import InvoiceApplicationDialog from './InvoiceApplicationDialog.vue'
import InvoiceHeadersPanel from './InvoiceHeadersPanel.vue'
import InvoiceDetailDialog from './InvoiceDetailDialog.vue'
import InvoiceTemplateDialog from './InvoiceTemplateDialog.vue'
import InvoiceUploadDialog from './InvoiceUploadDialog.vue'
import { invoiceID, invoiceStatuses } from '@/types/invoices'
import type { InvoiceApplication, InvoiceApproval, InvoiceRequest, InvoiceSavedHeader, InvoiceTemplate, InvoiceStats } from '@/types/invoices'
import { normalizePaymentCurrency } from '@/components/payment/currency'
import '@/styles/workspace.css'

const props = defineProps<{ admin?: boolean }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()
const tab = ref<'requests' | 'headers'>('requests')
const records = shallowRef<InvoiceRequest[]>([])
const headers = shallowRef<InvoiceSavedHeader[]>([])
const template = shallowRef<InvoiceTemplate>()
const active = shallowRef<InvoiceRequest>()
const source = shallowRef<{id: number; amount: string; currency: string}>()
const detailKey = ref(0)
const overlay = ref<'apply'|'template'|'upload'>()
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
const busy = ref(false)
const error = ref('')
const dialogError = ref('')
const enabled = computed(() => app.cachedPublicSettings?.invoice_enabled === true)
const statusOptions = computed(() => [
  { value: '', label: t('invoices.all') },
  ...invoiceStatuses.map(value => ({ value, label: t('invoices.status.' + value) })),
])
let listGeneration = 0

async function loadRequests() {
  const generation = ++listGeneration
  loading.value = true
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
  try { headers.value = await invoicesAPI.headers() }
  catch (err) { error.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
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

function switchTab(value: typeof tab.value) {
  tab.value = value
  error.value = ''
  if (value === 'headers') void loadHeaders()
}

async function showDetail(id: number) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  dialogError.value = ''
  try {
    active.value = await invoicesAPI.detail(!!props.admin, id)
    detailKey.value++
  } catch (err) {
    const message = extractApiErrorMessage(err, t('invoices.loadFailed'))
    if (active.value) dialogError.value = message
    else error.value = message
  } finally { busy.value = false }
}

function closeDetail() {
  active.value = undefined
  if (route.query.request) {
    const query = { ...route.query }
    delete query.request
    void router.replace({ query })
  }
}

function openApply() {
  source.value = undefined
  dialogError.value = ''
  overlay.value = 'apply'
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

function create(input: InvoiceApplication) {
  return mutate(() => invoicesAPI.create(input), 'invoices.submitted')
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

async function loadFromOrder(id: number) {
  try {
    const { data: order } = await paymentAPI.getOrder(id)
    const currency = normalizePaymentCurrency(order.currency)
    if (enabled.value && ['COMPLETED','PARTIALLY_REFUNDED'].includes(order.status) && order.order_type !== 'invoice_fee') {
      const { orders } = await invoicesAPI.eligible(currency, undefined, id)
      if (orders.length) {
        source.value = { id, amount: orders[0].available, currency }; dialogError.value = ''; overlay.value = 'apply'; return
      }
    }
    const result = await invoicesAPI.list(false, { order_id: id, page: 1, page_size: 20 })
    if (result.items[0]) await showDetail(result.items[0].id)
    else error.value = t('invoices.emptyOrders')
  } catch (err) { error.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
}

onMounted(async () => {
  await Promise.all([loadRequests(), loadStats(), props.admin ? loadTemplate() : loadHeaders()])
  const detail = invoiceID(route.query.request)
  const order = invoiceID(route.query.source_order)
  const feeOrder = invoiceID(route.query.fee_order)
  if (detail) await showDetail(detail)
  else if (!props.admin && feeOrder) {
    try {
      const result = await invoicesAPI.list(false, { fee_order: feeOrder, page: 1, page_size: 1 })
      if (result.items[0]) {
        await router.replace({ query: { request: String(result.items[0].id) } })
        await showDetail(result.items[0].id)
      }
    } catch (err) { error.value = extractApiErrorMessage(err,t('invoices.loadFailed')) }
  } else if (!props.admin && route.query.merge === '1' && enabled.value) {
    openApply(); const query = { ...route.query }; delete query.merge; void router.replace({query})
  } else if (!props.admin && order) {
    await loadFromOrder(order)
    const query = { ...route.query }
    delete query.source_order
    void router.replace({ query })
  }
})
</script>

<template>
  <div class="workspace space-y-4">
    <InvoiceStatsStrip v-if="admin" :stats="stats" />
    <div class="flex flex-wrap items-center gap-3">
      <div v-if="!admin" class="inline-flex items-center gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-800" role="group" :aria-label="t('invoices.title')">
        <button v-for="item in (['requests','headers'] as const)" :key="item" type="button" :aria-pressed="tab === item"
          class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors"
          :class="tab === item ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white' : 'text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'"
          @click="switchTab(item)">{{ t(item === 'requests' ? 'invoices.applications' : 'invoices.titles') }}</button>
      </div>
      <template v-if="tab === 'requests'">
        <form v-if="admin" id="invoice-search" class="flex min-w-0 flex-1 flex-wrap items-center gap-2" @submit.prevent="search()">
          <input v-model.trim="filters.search" type="search" :aria-label="t('invoices.search')" :placeholder="t('invoices.search')" maxlength="150" class="input min-w-44 flex-1" />
          <Select v-model="status" :options="statusOptions" class="w-36" @change="search()" />
          <label class="sr-only" for="inv-from">{{ t('invoices.from') }}</label><input id="inv-from" v-model="filters.from" :max="filters.to || undefined" type="date" class="input w-auto" />
          <span aria-hidden="true">–</span><label class="sr-only" for="inv-to">{{ t('invoices.to') }}</label><input id="inv-to" v-model="filters.to" :min="filters.from || undefined" type="date" class="input w-auto" />
          <button type="submit" class="btn btn-secondary">{{ t('invoices.find') }}</button><button type="button" class="btn btn-secondary" @click="search(true)">{{ t('common.reset') }}</button>
        </form>
        <Select v-else v-model="status" :options="statusOptions" class="w-44" @change="changePage(1)" />
        <div class="ml-auto flex flex-wrap items-center gap-2">
          <button class="btn btn-secondary" type="button" :disabled="loading" @click="changePage(page.number); loadStats()"><Icon name="refresh" size="sm" />{{ t('common.refresh') }}</button>
          <button v-if="admin && template" class="btn btn-secondary" type="button" @click="dialogError = ''; overlay = 'template'">{{ t('invoices.previewSettings') }}</button>
          <button v-if="!admin && enabled" class="btn btn-primary" type="button" @click="openApply"><Icon name="plus" size="sm" />{{ t('invoices.apply') }}</button>
        </div>
      </template>
    </div>

    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <template v-if="tab === 'requests'">
      <p v-if="!admin && !enabled" class="rounded-lg bg-gray-100 px-4 py-3 text-sm dark:bg-dark-800">{{ t('invoices.createDisabled') }}</p>
      <InvoiceRequestTable :requests="records" :loading="loading" :admin="!!admin" @detail="showDetail" @quick="openQuick" />
      <Pagination v-if="page.total > 0" :page="page.number" :page-size="page.size" :total="page.total"
        @update:page="changePage" @update:page-size="size => { page.size = size; changePage(1) }" />
    </template>
    <InvoiceHeadersPanel v-else :headers="headers" :email="auth.user?.email ?? ''" @updated="loadHeaders" />

    <WorkspaceDialog v-if="quick" :open="true" :busy="busy" :title="t(quick.kind === 'delete' ? 'invoices.deleteRequest' : 'invoices.reject') + ' #' + quick.row.id" @update:open="quick = undefined">
      <form id="invoice-quick" class="space-y-3" @submit.prevent="runQuick"><label v-if="quick.kind === 'reject'" class="block"><span class="input-label">{{ t('invoices.rejectReason') }}</span><textarea v-model.trim="quickNote" class="input" maxlength="1000" required /></label><p v-else class="text-sm">{{ t('invoices.deleteHint') }}</p>
        <p v-if="dialogError" role="alert" class="text-sm text-red-600">{{ dialogError }}</p></form>
      <template #footer><button type="button" class="btn btn-secondary" :disabled="busy" @click="quick = undefined">{{ t('common.cancel') }}</button><button type="submit" form="invoice-quick" class="btn btn-danger" :disabled="busy">{{ t(quick.kind === 'delete' ? 'common.delete' : 'invoices.reject') }}</button></template>
    </WorkspaceDialog>
    <InvoiceApplicationDialog v-if="overlay === 'apply'" :headers="headers" :source="source" :email="auth.user?.email ?? ''"
      :busy="busy" :error="dialogError" @close="overlay = undefined" @submit="create" />
    <InvoiceDetailDialog v-if="active" :key="detailKey" :invoice="active" :admin="!!admin" :template="template"
      :busy="busy" :error="overlay ? '' : dialogError" @close="closeDetail" @refresh="showDetail(active.id)"
      @confirm="confirm" @revise="revise" @resend="resend" :online-payment="app.cachedPublicSettings?.payment_enabled" @pay="pay" @pay-balance="payBalance" @review="review" @reject="reject" @upload="openUpload" />
    <InvoiceTemplateDialog v-if="overlay === 'template' && template" :template="template" :busy="busy" :error="dialogError" @close="overlay = undefined" @save="saveTemplate" />
    <InvoiceUploadDialog v-if="overlay === 'upload' && active" :number="active.number" :busy="busy" :error="dialogError" @close="overlay = undefined" @submit="upload" />
  </div>
</template>
