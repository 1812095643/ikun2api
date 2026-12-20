<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import dayjs, { type Dayjs } from 'dayjs'
import { CalendarOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import AppLayout from '@/components/layout/AppLayout.vue'
import AdminOrderTable from '@/components/admin/payment/AdminOrderTable.vue'
import AdminOrderDrawer from '@/components/admin/payment/AdminOrderDrawer.vue'
import type { OrderAction, OrderDrawerRequest } from '@/components/admin/payment/adminOrderPresentation'
import { adminPaymentAPI } from '@/api/admin/payment'
import type { AdminPaymentOrder, OrderStatus, PaymentOrderDateScope } from '@/types/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const orders = ref<AdminPaymentOrder[]>([])
const loading = ref(false)
const listError = ref('')
const pagination = reactive({ page: 1, size: 20, total: 0 })
const drawer = shallowRef<OrderDrawerRequest | null>(null)
const dateOpen = ref(false)
const dateDraft = reactive({ start: '', end: '', scope: 'created' as PaymentOrderDateScope })
let searchTimer: ReturnType<typeof setTimeout> | undefined
let controller: AbortController | undefined

const filterKeys = ['keyword', 'status', 'payment_type', 'order_type', 'user_id', 'start_date', 'end_date', 'date_scope', 'timezone'] as const
type FilterKey = typeof filterKeys[number]
const statuses: OrderStatus[] = [
  'PENDING', 'PAID', 'RECHARGING', 'COMPLETED', 'EXPIRED', 'CANCELLED', 'FAILED',
  'REFUND_REQUESTED', 'REFUNDING', 'REFUND_PENDING', 'PARTIALLY_REFUNDED', 'REFUNDED', 'REFUND_FAILED',
]
const fulfillmentOption = 'paid-failed'
const attentionStatuses = [
  { value: 'REFUND_REQUESTED', key: 'reviewRefunds' },
  { value: 'REFUND_PENDING', key: 'orderRefundPendingFilter' },
  { value: 'REFUND_FAILED', key: 'retryRefunds' },
  { value: fulfillmentOption, key: 'retryFulfillment' },
] as const

function routeText(key: string) {
  const value = route.query[key]
  return typeof value === 'string' ? value : ''
}
function positiveId(value: string) {
  const id = /^\d+$/.test(value) ? Number(value) : 0
  return Number.isSafeInteger(id) && id > 0 ? id : undefined
}

const search = ref(routeText('keyword'))
const userId = computed(() => positiveId(routeText('user_id')))
const scope = computed<PaymentOrderDateScope>(() => routeText('date_scope') === 'paid' ? 'paid' : 'created')
const browserTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone
const timezone = computed(() => routeText('timezone') || browserTimezone)
const hasDate = computed(() => Boolean(routeText('start_date') || routeText('end_date')))
const dateLabel = computed(() => {
  const start = routeText('start_date')
  const end = routeText('end_date')
  if (start && end) {
    return t(scope.value === 'paid' ? 'payment.admin.orderPaidRange' : 'payment.admin.orderCreatedRange',
      { range: start === end ? start : start + ' → ' + end })
  }
  return scope.value === 'paid' ? t('payment.admin.paidOrdersOnly') : ''
})
const filtered = computed(() => filterKeys.some(key => key !== 'timezone' && routeText(key)))
const statusValue = computed(() => routeText('status') === 'FAILED' && scope.value === 'paid'
  ? fulfillmentOption : routeText('status'))
const scopeOptions = computed(() => [
  { value: 'created', label: t('payment.orders.createdAt') },
  { value: 'paid', label: t('payment.admin.paidAt') },
])

function withSelected(values: readonly string[], selected: string, label: (value: string) => string) {
  return [...new Set(selected ? [...values, selected] : values)].map(value => ({ value, label: label(value) }))
}
const statusOptions = computed(() => [
  { value: '', label: t('payment.admin.allStatuses') },
  {
    label: t('payment.admin.attentionTitle'),
    options: attentionStatuses.map(({ value, key }) => ({ value, label: t('payment.admin.' + key) })),
  },
  {
    label: t('payment.orders.status'),
    options: withSelected(statuses, routeText('status'), value => t('payment.status.' + value.toLowerCase(), value))
      .filter(option => !attentionStatuses.some(status => status.value === option.value)),
  },
])
const methods = computed(() => withSelected(['alipay', 'wxpay', 'stripe', 'airwallex', 'easypay', 'alipay_direct', 'wxpay_direct'],
  routeText('payment_type'), value => t('payment.methods.' + value, value)))
const types = computed(() => withSelected(['balance', 'subscription', 'invoice_fee'], routeText('order_type'), value => t(
  value === 'balance' ? 'payment.admin.balanceOrder' : value === 'subscription' ? 'payment.admin.subscriptionOrder'
    : value === 'invoice_fee' ? 'invoices.payment' : value,
)))

function applyFilters(patch: Partial<Record<FilterKey, string | undefined>> = {}, closeDetail = false) {
  clearTimeout(searchTimer)
  const query: LocationQueryRaw = { ...route.query }
  for (const [key, value] of Object.entries({ keyword: search.value.trim(), ...patch })) {
    if (value) query[key] = value
    else delete query[key]
  }
  if (closeDetail) delete query.order_id
  void router.replace({ query })
}

function updateSearch(event: Event) {
  search.value = (event.target as HTMLInputElement).value
  clearTimeout(searchTimer)
  if (!search.value.trim()) applyFilters()
  else searchTimer = setTimeout(() => applyFilters(), 280)
}

function updateStatus(value: unknown) {
  const status = typeof value === 'string' ? value : ''
  const patch: Partial<Record<FilterKey, string | undefined>> = { status }
  if (status === fulfillmentOption) {
    patch.status = 'FAILED'
    patch.date_scope = 'paid'
  } else if (statusValue.value === fulfillmentOption && !hasDate.value) {
    patch.date_scope = undefined
  }
  applyFilters(patch)
}

function resetDateDraft() {
  dateDraft.start = routeText('start_date')
  dateDraft.end = routeText('end_date')
  dateDraft.scope = scope.value
}
function toggleDates() {
  if (!dateOpen.value) resetDateDraft()
  dateOpen.value = !dateOpen.value
}

const completeRange = computed(() => Boolean(dateDraft.start) === Boolean(dateDraft.end))
const invalidRange = computed(() => Boolean(dateDraft.start && dateDraft.end &&
  (dateDraft.end < dateDraft.start || dayjs(dateDraft.end).diff(dayjs(dateDraft.start), 'day') >= 366)))
const disableStart = (value: Dayjs) => Boolean(dateDraft.end && value.isAfter(dayjs(dateDraft.end), 'day'))
const disableEnd = (value: Dayjs) => Boolean(dateDraft.start && value.isBefore(dayjs(dateDraft.start), 'day'))

function applyDates() {
  if (!completeRange.value || invalidRange.value) return
  applyFilters({
    start_date: dateDraft.start, end_date: dateDraft.end, date_scope: dateDraft.scope === 'paid' ? 'paid' : undefined,
    timezone: dateDraft.start ? timezone.value : undefined,
  })
  dateOpen.value = false
}
function clearDate() {
  dateOpen.value = false
  applyFilters({ start_date: undefined, end_date: undefined, date_scope: undefined, timezone: undefined })
}
function clearFilters() {
  search.value = ''
  clearTimeout(searchTimer)
  const query = { ...route.query }
  for (const key of filterKeys) delete query[key]
  dateOpen.value = false
  void router.replace({ query })
}

async function loadOrders() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  loading.value = true
  listError.value = ''
  try {
    const { data } = await adminPaymentAPI.getOrders({
      page: pagination.page, page_size: pagination.size,
      keyword: routeText('keyword') || undefined, status: routeText('status') || undefined,
      payment_type: routeText('payment_type') || undefined, order_type: routeText('order_type') || undefined,
      user_id: userId.value, start_date: routeText('start_date') || undefined,
      end_date: routeText('end_date') || undefined, timezone: hasDate.value ? timezone.value : undefined,
      date_scope: routeText('date_scope') ? scope.value : undefined,
    }, { signal: request.signal })
    if (request.signal.aborted) return
    const lastPage = Math.max(1, Math.ceil(data.total / pagination.size))
    if (pagination.page > lastPage) {
      pagination.page = lastPage
      void loadOrders()
      return
    }
    orders.value = data.items || []
    pagination.total = data.total || 0
  } catch (err) {
    if (!request.signal.aborted) {
      orders.value = []
      pagination.total = 0
      listError.value = extractI18nErrorMessage(err, t, 'payment.errors', t('payment.admin.orderListUnavailable'))
    }
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

function refresh() {
  if (search.value.trim() !== routeText('keyword')) applyFilters()
  else void loadOrders()
}
function changePage(page: number, size: number) {
  pagination.page = size === pagination.size ? page : 1
  pagination.size = size
  void loadOrders()
}

function openOrder(order: AdminPaymentOrder, action?: OrderAction) {
  drawer.value = { id: order.id, order, action }
}
function closeOrder() {
  drawer.value = null
  if (route.query.order_id) applyFilters({}, true)
}
function filterUser(id: number) {
  drawer.value = null
  applyFilters({ user_id: String(id) }, true)
}

watch(() => routeText('keyword'), value => { search.value = value })
watch(filterKeys.map(key => () => routeText(key)), () => {
  pagination.page = 1
  void loadOrders()
}, { immediate: true })
watch(() => routeText('order_id'), value => {
  const id = positiveId(value)
  drawer.value = id ? { id, order: orders.value.find(order => order.id === id) } : null
}, { immediate: true })

onBeforeUnmount(() => {
  clearTimeout(searchTimer)
  controller?.abort()
})
</script>

<template>
  <AppLayout>
    <AntCard class="orders-workspace" :body-style="{ padding: 0 }">
      <div class="orders-toolbar" role="search" :aria-label="t('payment.admin.searchOrders')">
        <AntInput :value="search" allow-clear class="order-search" :placeholder="t('payment.admin.orderSearchPlaceholder')"
          :aria-label="t('payment.admin.orderSearchPlaceholder')" @change="updateSearch" @press-enter="applyFilters()">
          <template #prefix><SearchOutlined /></template>
        </AntInput>
        <AntSelect class="order-select" :value="statusValue" :options="statusOptions" :dropdown-match-select-width="false"
          :aria-label="t('payment.orders.status')" :allow-clear="Boolean(statusValue)" @change="updateStatus" />
        <AntSelect class="order-select" :value="routeText('payment_type') || undefined" :options="methods"
          :placeholder="t('payment.admin.allPaymentTypes')" :aria-label="t('payment.admin.allPaymentTypes')" allow-clear
          @change="value => applyFilters({ payment_type: String(value || '') })" />
        <AntSelect class="order-select" :value="routeText('order_type') || undefined" :options="types"
          :placeholder="t('payment.admin.allOrderTypes')" :aria-label="t('payment.admin.allOrderTypes')" allow-clear
          @change="value => applyFilters({ order_type: String(value || '') })" />
        <AntButton class="order-date-button" :type="dateOpen || dateLabel ? 'primary' : 'default'"
          :ghost="Boolean(dateLabel && !dateOpen)" :aria-expanded="dateOpen" aria-controls="order-date-filters"
          @click="toggleDates">
          <template #icon><CalendarOutlined /></template>{{ t('payment.admin.orderDateFilter') }}
        </AntButton>
        <AntButton v-if="filtered" type="link" class="order-clear" @click="clearFilters">
          {{ t('payment.admin.clearOrderFilters') }}
        </AntButton>
        <AntButton :loading="loading" class="order-refresh" @click="refresh">
          <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
        </AntButton>
      </div>

      <div v-if="dateOpen" id="order-date-filters" class="order-date-filters">
        <AntSelect v-model:value="dateDraft.scope" :options="scopeOptions" class="order-select"
          :aria-label="t('payment.admin.orderDateFilter')" />
        <AntDatePicker :value="dateDraft.start || undefined" value-format="YYYY-MM-DD" class="order-date-field"
          :placeholder="t('payment.admin.orderStartDate')" :aria-label="t('payment.admin.orderStartDate')"
          :disabled-date="disableStart" @change="value => { dateDraft.start = typeof value === 'string' ? value : '' }" />
        <AntDatePicker :value="dateDraft.end || undefined" value-format="YYYY-MM-DD" class="order-date-field"
          :placeholder="t('payment.admin.orderEndDate')" :aria-label="t('payment.admin.orderEndDate')"
          :disabled-date="disableEnd" @change="value => { dateDraft.end = typeof value === 'string' ? value : '' }" />
        <AntButton type="primary" :disabled="!completeRange || invalidRange" @click="applyDates">{{ t('common.apply') }}</AntButton>
        <span v-if="timezone" class="order-date-zone">{{ t('payment.admin.timezoneLabel', { timezone }) }}</span>
        <AntAlert v-if="invalidRange || !completeRange" type="info" show-icon class="order-date-note"
          :message="t(invalidRange ? 'payment.admin.dashboardRangeLimit' : 'payment.admin.orderRangeIncomplete')" />
      </div>

      <div v-if="dateLabel || userId" class="order-filter-tags">
        <AntTag v-if="dateLabel" closable @close.prevent="clearDate">{{ dateLabel }}</AntTag>
        <AntTag v-if="userId" closable @close.prevent="applyFilters({ user_id: undefined })">
          {{ t('payment.admin.orderUserFilter', { id: userId }) }}
        </AntTag>
      </div>

      <AntAlert v-if="listError" class="order-list-error" type="warning" show-icon :message="listError">
        <template #action><AntButton type="link" size="small" @click="refresh">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <AdminOrderTable v-else :orders="orders" :loading="loading" :page="pagination.page" :page-size="pagination.size"
        :total="pagination.total" :date-scope="scope" :timezone="timezone" :filtered="filtered"
        @open="openOrder" @page="changePage" @clear="clearFilters" />
    </AntCard>

    <AdminOrderDrawer :request="drawer" :timezone="timezone" :scoped-user-id="userId" @close="closeOrder"
      @filter-user="filterUser" @updated="loadOrders" />
  </AppLayout>
</template>

<style scoped>
.orders-workspace { min-width: 0; overflow: hidden; }
.orders-toolbar, .order-filter-tags, .order-date-filters {
  display: flex; flex-wrap: wrap; align-items: center; gap: 8px;
}
.orders-toolbar { padding: 10px 14px; border-bottom: 1px solid var(--ikun-line); }
.orders-workspace :deep(.ant-btn), .orders-workspace :deep(.anticon), .orders-workspace :deep(.ant-btn-icon) {
  align-items: center; justify-content: center;
}
.order-refresh, .order-date-button, .order-clear,
.order-refresh :deep(.anticon), .order-date-button :deep(.anticon),
.order-refresh :deep(.ant-btn-icon), .order-date-button :deep(.ant-btn-icon) {
  display: inline-flex; align-items: center; justify-content: center;
}
.order-search { flex: 1 1 240px; min-width: min(100%, 216px); }
.order-search :deep(.ant-input-prefix) { color: var(--ikun-muted); }
.order-select { flex: 0 1 145px; min-width: 118px; }
.order-clear { padding-inline: 4px; }
.order-date-filters { padding: 9px 14px; border-bottom: 1px solid var(--ikun-line); }
.order-date-field { width: 144px; }
.order-date-zone { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); }
.order-date-note { width: 100%; padding-block: 3px; }
.order-filter-tags { padding: 8px 14px; border-bottom: 1px solid var(--ikun-line); }
.order-filter-tags :deep(.ant-tag) { margin-inline-end: 0; }
.order-list-error { margin: 12px 14px; }
@media (max-width: 640px) {
  .orders-toolbar, .order-date-filters, .order-filter-tags { padding-inline: 10px; }
  .orders-toolbar .order-select { flex: 1 1 120px; min-width: 0; }
  .orders-toolbar .order-search { flex-basis: 100%; }
  .order-date-filters .order-select { flex: 1 0 100%; }
  .order-date-field { flex: 1 1 110px; min-width: 0; }
}
</style>
