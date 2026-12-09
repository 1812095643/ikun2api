<script setup lang="ts">
import { computed, onMounted, shallowRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import { useAppStore, useAuthStore } from '@/stores'
import { useBillingOrders } from '@/composables/useBillingOrders'
import { invoicesAPI } from '@/api/invoices'
import { paymentAPI } from '@/api/payment'
import { billingSources, INVOICE_CURRENCY, invoiceID, type BillingOrder, type BillingSource, type InvoiceApplication, type InvoiceFundingSelection, type InvoicePolicy, type InvoiceSavedHeader } from '@/types/invoices'
import { extractApiErrorMessage, extractI18nErrorMessage } from '@/utils/apiError'
import { formatPaymentAmount } from '@/components/payment/currency'
import BillingOrderList from './BillingOrderList.vue'
import BillingInvoiceSummary from './BillingInvoiceSummary.vue'
import InvoiceApplicationDialog from './InvoiceApplicationDialog.vue'
import { compareInvoiceAmounts, fundingKey, fundingNumber, MAX_INVOICE_SOURCES } from './invoiceFunding'

const props = defineProps<{ active: boolean }>()
const emit = defineEmits<{ invoice: [id: number] }>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()
const controlsId = useId()
const { query, data, loading, error, refresh, filter, paginate } = useBillingOrders()
const search = shallowRef('')
const selected = shallowRef(new Map<string, InvoiceFundingSelection>())
const application = shallowRef<{ items: readonly InvoiceFundingSelection[]; policy?: InvoicePolicy }>()
const headers = shallowRef<InvoiceSavedHeader[]>([])
const busy = shallowRef(false)
const openingApplication = shallowRef(false)
const dialogError = shallowRef('')
const refundProviders = shallowRef(new Set<string>())
const action = shallowRef<{ kind: 'cancel' | 'refund'; order: BillingOrder }>()
const refundReason = shallowRef('')

const items = computed(() => Array.from(selected.value.values()))
const selectedKeys = computed(() => new Set(selected.value.keys()))
const policy = computed(() => data.value?.policy)
const invoiceEnabled = computed(() => data.value?.invoice_enabled === true)
const sourceOptions = computed(() => [
  { value: '', label: t('invoices.allSources') },
  ...billingSources.map(value => ({ value, label: t('invoices.sources.' + value) })),
])
const statusOptions = computed(() => [
  { value: '', label: t('invoices.all') },
  ...['PENDING', 'PAID', 'RECHARGING', 'COMPLETED', 'FAILED', 'EXPIRED', 'CANCELLED',
    'REFUND_REQUESTED', 'REFUNDING', 'REFUND_PENDING', 'PARTIALLY_REFUNDED', 'REFUNDED', 'REFUND_FAILED'].map(value => ({
    value, label: t('payment.status.' + value.toLowerCase()),
  })),
])

watch(() => props.active, active => {
  if (!active) {
    application.value = undefined
    action.value = undefined
  } else if (data.value) {
    void refresh()
  }
})

function removeSelection(key: string) {
  const next = new Map(selected.value)
  next.delete(key)
  selected.value = next
}

function selectOrder(order: BillingOrder, checked: boolean) {
  const key = fundingKey(order)
  if (!checked) return removeSelection(key)
  if (!invoiceEnabled.value || !order.available) return
  if (selected.value.size >= MAX_INVOICE_SOURCES && !selected.value.has(key)) {
    app.showWarning(t('invoices.selectionLimit', { count: MAX_INVOICE_SOURCES }))
    return
  }
  selected.value = new Map(selected.value).set(key, { ...order, available: order.available })
}

// 刷新后替换当前页的已选额度。跨页勾选保留，提交时由服务端锁定并校验。
watch(data, page => {
  if (!page?.invoice_enabled) {
    selected.value = new Map()
    return
  }
  if (!selected.value.size) return
  const next = new Map(selected.value)
  for (const order of page.items) {
    const key = fundingKey(order)
    if (!next.has(key)) continue
    if (order.available) next.set(key, { ...order, available: order.available })
    else next.delete(key)
  }
  selected.value = next
})

async function openApplication(sources: readonly InvoiceFundingSelection[], rules = policy.value) {
  if (!sources.length || openingApplication.value || application.value) return
  openingApplication.value = true
  dialogError.value = ''
  try {
    headers.value = await invoicesAPI.headers()
    if (props.active) application.value = { items: sources, policy: rules }
  } catch (err) {
    app.showError(extractApiErrorMessage(err, t('invoices.loadFailed')))
  } finally {
    openingApplication.value = false
  }
}

function applyOrder(order: BillingOrder) {
  if (!order.available || !invoiceEnabled.value) return
  if (items.value.length || (policy.value && compareInvoiceAmounts(order.available, policy.value.minimum) < 0)) {
    selectOrder(order, true)
  } else {
    void openApplication([{ ...order, available: order.available }])
  }
}

function submitSearch() {
  const keyword = search.value.trim()
  if (keyword !== query.search || query.page !== 1) filter({ search: keyword })
  else void refresh()
}

function updateSearch(value: string) {
  search.value = value
  if (!value && query.search) filter({ search: '' })
}

async function submitInvoice(input: InvoiceApplication) {
  if (busy.value) return
  busy.value = true
  dialogError.value = ''
  try {
    const invoice = await invoicesAPI.create(input)
    application.value = undefined
    selected.value = new Map()
    app.showSuccess(t('invoices.submitted'))
    void refresh()
    emit('invoice', invoice.id)
  } catch (err) {
    dialogError.value = extractApiErrorMessage(err, t('invoices.actionFailed'))
  } finally {
    busy.value = false
  }
}

async function openPaymentOrder(id: number) {
  const { data: order } = await paymentAPI.getOrder(id)
  const eligibleStatus = order.status === 'COMPLETED' || order.status === 'PARTIALLY_REFUNDED'
  if (eligibleStatus && order.order_type !== 'invoice_fee') {
    const result = await invoicesAPI.eligible(INVOICE_CURRENCY, undefined, id)
    const eligible = result.orders.find(row => row.id === id)
    if (!props.active || invoiceID(route.query.source_order) !== id) return
    if (eligible && (data.value?.invoice_enabled ?? app.cachedPublicSettings?.invoice_enabled)) {
      const source = order.order_type === 'subscription' ? 'subscription' : 'online'
      const item = { id, source, available: eligible.available } satisfies InvoiceFundingSelection
      selected.value = new Map([[fundingKey(item), item]])
      if (compareInvoiceAmounts(eligible.available, result.policy.minimum) >= 0) {
        await openApplication([item], result.policy)
      }
      return
    }
  }
  const existing = await invoicesAPI.list(false, { order_id: id, page: 1, page_size: 1 })
  if (!props.active || invoiceID(route.query.source_order) !== id) return
  if (existing.items[0]) emit('invoice', existing.items[0].id)
  else app.showInfo(t('invoices.emptyOrders'))
}

watch(() => props.active ? invoiceID(route.query.source_order) : undefined, async id => {
  if (!id) return
  try {
    await openPaymentOrder(id)
  } catch (err) {
    app.showError(extractApiErrorMessage(err, t('invoices.loadFailed')))
  } finally {
    if (props.active && invoiceID(route.query.source_order) === id) {
      await router.replace({ query: { ...route.query, source_order: undefined } })
    }
  }
}, { immediate: true })

function openOrderAction(kind: 'cancel' | 'refund', order: BillingOrder) {
  action.value = { kind, order }
  refundReason.value = ''
  dialogError.value = ''
}

async function confirmOrderAction() {
  const target = action.value
  if (!target || busy.value) return
  const reason = refundReason.value.trim()
  if (target.kind === 'refund' && !reason) return
  busy.value = true
  dialogError.value = ''
  try {
    if (target.kind === 'cancel') await paymentAPI.cancelOrder(target.order.id)
    else await paymentAPI.requestRefund(target.order.id, { reason })
    action.value = undefined
    app.showSuccess(t('common.success'))
    await refresh()
  } catch (err) {
    dialogError.value = extractI18nErrorMessage(err, t, 'payment.errors', t('invoices.actionFailed'))
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  try {
    const { data } = await paymentAPI.getRefundEligibleProviders()
    refundProviders.value = new Set(data.provider_instance_ids ?? [])
  } catch {
    // 支付渠道暂不可读时隐藏依赖渠道配置的退款操作。
  }
})
</script>

<template>
  <div class="billing-orders-panel">
    <header class="billing-ledger-toolbar">
      <slot name="navigation" />
      <form class="billing-ledger-filters" @submit.prevent="submitSearch">
        <AntInput :value="search" class="billing-ledger-search"
          :placeholder="t('invoices.orderSearch')" :aria-label="t('invoices.orderSearch')" :maxlength="128" allow-clear
          @update:value="updateSearch">
          <template #prefix><SearchOutlined aria-hidden="true" /></template>
        </AntInput>
        <label class="sr-only" :for="controlsId + '-source'">{{ t('invoices.sourceFilter') }}</label>
        <AntSelect :id="controlsId + '-source'" :value="query.source" :options="sourceOptions" @change="value => filter({ source: value as BillingSource | '' })" />
        <label class="sr-only" :for="controlsId + '-status'">{{ t('payment.orders.status') }}</label>
        <AntSelect :id="controlsId + '-status'" :value="query.status" :options="statusOptions" @change="value => filter({ status: String(value) })" />
        <AntButton html-type="submit">{{ t('invoices.find') }}</AntButton>
        <AntButton :loading="loading" :aria-label="t('common.refresh')" @click="refresh">
          <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
        </AntButton>
      </form>
    </header>
    <AntAlert v-if="error" type="error" show-icon :message="error" />
    <div class="billing-ledger-grid" :class="{ 'with-invoice-summary': invoiceEnabled }">
      <div class="billing-ledger-main">
        <AntSpin :spinning="loading">
          <BillingOrderList v-if="data?.items.length" :orders="data.items" :selected-keys="selectedKeys"
            :invoices-enabled="invoiceEnabled" :policy="policy" :refund-providers="refundProviders"
            @select="selectOrder" @apply="applyOrder" @invoice="emit('invoice', $event)" @cancel="openOrderAction('cancel', $event)" @refund="openOrderAction('refund', $event)" />
          <AntEmpty v-else-if="!error" class="billing-ledger-empty" :description="t('invoices.noMatchingOrders')" />
        </AntSpin>
        <div v-if="data && data.total > 0" class="billing-ledger-footer">
          <span>{{ t('invoices.orderCount', { count: data.total }) }}</span>
          <AntPagination :current="query.page" :page-size="query.page_size" :total="data.total" :disabled="loading"
            :page-size-options="['10', '20', '50']" show-size-changer @change="paginate" />
        </div>
      </div>
      <BillingInvoiceSummary v-if="invoiceEnabled" :items="items" :policy="policy" :loading="openingApplication"
        @apply="openApplication(items)" @remove="removeSelection" @clear="selected = new Map()" />
    </div>
    <InvoiceApplicationDialog v-if="active && application" :items="application.items" :policy="application.policy" :headers="headers"
      :email="auth.user?.email ?? ''" :busy="busy" :error="dialogError"
      @close="application = undefined" @submit="submitInvoice" />
    <AntModal v-if="active && action" :open="true" :title="t(action.kind === 'cancel' ? 'payment.orders.cancel' : 'payment.orders.requestRefund')"
      :confirm-loading="busy" :closable="!busy" :mask-closable="!busy" :keyboard="!busy"
      :cancel-text="t('common.cancel')" :ok-text="t('common.confirm')"
      :ok-button-props="{ disabled: action.kind === 'refund' && !refundReason.trim(), danger: action.kind === 'cancel' }"
      @cancel="action = undefined" @ok="confirmOrderAction">
      <p v-if="action.kind === 'cancel'">{{ t('payment.confirmCancel') }}</p>
      <template v-else>
        <p class="billing-order-action-meta">{{ fundingNumber(action.order) }} · {{ formatPaymentAmount(Number(action.order.pay_amount), action.order.currency, locale) }}</p>
        <label class="billing-refund-field">
          <span>{{ t('payment.refundReason') }}</span>
          <AntInput.TextArea v-model:value="refundReason" :rows="3" :placeholder="t('payment.refundReasonPlaceholder')" />
        </label>
      </template>
      <AntAlert v-if="dialogError" class="billing-order-action-error" type="error" show-icon :message="dialogError" />
    </AntModal>
  </div>
</template>

<style scoped>
.billing-orders-panel { display: grid; gap: 14px; }
.billing-ledger-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding: 12px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.billing-ledger-filters { display: grid; flex: 1 1 465px; grid-template-columns: minmax(138px, 1fr) minmax(108px, auto) minmax(108px, auto) auto auto; align-items: center; gap: 8px; min-width: 0; }
.billing-ledger-search .anticon { color: var(--ikun-muted); }
.billing-ledger-grid { display: grid; min-width: 0; gap: 14px; }
.billing-ledger-main { min-width: 0; overflow: hidden; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.billing-ledger-empty { display: grid; justify-items: center; margin: 0; padding: 30px 16px; }
.billing-ledger-footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 10px; padding: 10px 14px; border-block-start: 1px solid var(--ikun-line); color: var(--ikun-muted); font-size: 12px; }
.billing-ledger-footer .ant-pagination { margin: 0; }
.billing-order-action-meta { color: var(--ikun-muted); font-variant-numeric: tabular-nums; }
.billing-refund-field { display: grid; gap: 8px; }
.billing-order-action-error { margin-block-start: 12px; }
@container (min-width: 790px) {
  .billing-ledger-grid.with-invoice-summary { grid-template-columns: minmax(0, 1fr) minmax(205px, .36fr); align-items: start; }
}
@container (max-width: 550px) {
  .billing-ledger-toolbar :deep(.ant-segmented) { width: 100%; }
  .billing-ledger-toolbar :deep(.ant-segmented-item) { flex: 1; }
  .billing-ledger-filters { grid-template-columns: repeat(2, minmax(0, 1fr)) auto; }
  .billing-ledger-search { grid-column: 1 / 3; }
  .billing-ledger-filters > button[type="submit"] { grid-column: 3; grid-row: 1; }
}
</style>
