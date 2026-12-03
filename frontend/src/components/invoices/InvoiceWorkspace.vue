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
import InvoiceRequestTable from './InvoiceRequestTable.vue'
import InvoiceApplicationDialog from './InvoiceApplicationDialog.vue'
import InvoiceHeadersPanel from './InvoiceHeadersPanel.vue'
import InvoiceDetailDialog from './InvoiceDetailDialog.vue'
import InvoiceTemplateDialog from './InvoiceTemplateDialog.vue'
import InvoiceUploadDialog from './InvoiceUploadDialog.vue'
import { invoiceID, invoiceStatuses } from '@/types/invoices'
import type { InvoiceApplication, InvoiceApproval, InvoiceRequest, InvoiceSavedHeader, InvoiceTemplate } from '@/types/invoices'
import { formatDecimalInputForCurrency, normalizePaymentCurrency } from '@/components/payment/currency'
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
    const data = await invoicesAPI.list(!!props.admin, { page: page.number, page_size: page.size, status: status.value || undefined })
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
    const result = await invoicesAPI.list(false, { order_id: id, page: 1, page_size: 20 })
    // 已有记录时从订单直接回到申请进度；退回后仍可用同笔订单带入新申请。
    const existing = result.items.find(item => item.status !== 'rejected')
    if (existing) {
      await showDetail(existing.id)
      return
    }
    if (!enabled.value) return
    const { data: order } = await paymentAPI.getOrder(id)
    if (order.status !== 'COMPLETED' || order.order_type === 'invoice_fee') return
    const currency = normalizePaymentCurrency(order.currency)
    source.value = { id, amount: formatDecimalInputForCurrency(order.pay_amount, currency), currency }
    dialogError.value = ''
    overlay.value = 'apply'
  } catch (err) { error.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
}

onMounted(async () => {
  await Promise.all([loadRequests(), props.admin ? loadTemplate() : loadHeaders()])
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
    <div class="flex flex-wrap items-center gap-3">
      <div v-if="!admin" class="inline-flex items-center gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-800" role="group" :aria-label="t('invoices.title')">
        <button v-for="item in (['requests','headers'] as const)" :key="item" type="button" :aria-pressed="tab === item"
          class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors"
          :class="tab === item ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white' : 'text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'"
          @click="switchTab(item)">{{ t(item === 'requests' ? 'invoices.applications' : 'invoices.titles') }}</button>
      </div>
      <template v-if="tab === 'requests'">
        <Select v-model="status" :options="statusOptions" class="w-44" @change="changePage(1)" />
        <div class="ml-auto flex flex-wrap items-center gap-2">
          <button class="btn btn-secondary" type="button" :disabled="loading" @click="changePage(page.number)"><Icon name="refresh" size="sm" />{{ t('common.refresh') }}</button>
          <button v-if="admin && template" class="btn btn-secondary" type="button" @click="dialogError = ''; overlay = 'template'">{{ t('invoices.previewSettings') }}</button>
          <button v-if="!admin && enabled" class="btn btn-primary" type="button" @click="openApply"><Icon name="plus" size="sm" />{{ t('invoices.apply') }}</button>
        </div>
      </template>
    </div>

    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <template v-if="tab === 'requests'">
      <p v-if="!admin && !enabled" class="rounded-lg bg-gray-100 px-4 py-3 text-sm dark:bg-dark-800">{{ t('invoices.createDisabled') }}</p>
      <InvoiceRequestTable :requests="records" :loading="loading" :admin="!!admin" @detail="showDetail" />
      <Pagination v-if="page.total > 0" :page="page.number" :page-size="page.size" :total="page.total"
        @update:page="changePage" @update:page-size="size => { page.size = size; changePage(1) }" />
    </template>
    <InvoiceHeadersPanel v-else :headers="headers" :email="auth.user?.email ?? ''" @updated="loadHeaders" />

    <InvoiceApplicationDialog v-if="overlay === 'apply'" :headers="headers" :source="source" :email="auth.user?.email ?? ''"
      :busy="busy" :error="dialogError" @close="overlay = undefined" @submit="create" />
    <InvoiceDetailDialog v-if="active" :key="detailKey" :invoice="active" :admin="!!admin" :template="template"
      :busy="busy" :error="overlay ? '' : dialogError" @close="closeDetail" @refresh="showDetail(active.id)"
      @confirm="confirm" @revise="revise" @resend="resend" @pay="pay" @review="review" @reject="reject" @upload="openUpload" />
    <InvoiceTemplateDialog v-if="overlay === 'template' && template" :template="template" :busy="busy" :error="dialogError" @close="overlay = undefined" @save="saveTemplate" />
    <InvoiceUploadDialog v-if="overlay === 'upload' && active" :number="active.number" :busy="busy" :error="dialogError" @close="overlay = undefined" @submit="upload" />
  </div>
</template>
