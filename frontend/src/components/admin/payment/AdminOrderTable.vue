<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { EyeOutlined, RollbackOutlined, SyncOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import type { AdminPaymentOrder, PaymentOrderDateScope } from '@/types/payment'
import AdminOrderAmount from './AdminOrderAmount.vue'
import { createOrderDateFormatter, orderAction, orderActionKey, orderKindKey, orderStatusColor, type OrderAction } from './adminOrderPresentation'

const props = defineProps<{
  orders: AdminPaymentOrder[]
  loading: boolean
  page: number
  pageSize: number
  total: number
  dateScope: PaymentOrderDateScope
  timezone?: string
  filtered: boolean
}>()
const emit = defineEmits<{
  open: [order: AdminPaymentOrder, action?: OrderAction]
  page: [page: number, size: number]
  clear: []
}>()
const { t, locale } = useI18n()
const compact = useMediaQuery('(max-width: 640px)')
const formatDate = computed(() => createOrderDateFormatter(locale.value, props.timezone))
const dateTitle = computed(() => t(props.dateScope === 'paid' ? 'payment.admin.paidAt' : 'payment.orders.createdAt'))
const dateOf = (order: AdminPaymentOrder) => formatDate.value(props.dateScope === 'paid' ? order.paid_at : order.created_at)
const columns = computed<ColumnsType>(() => [
  { key: 'number', title: t('payment.orders.orderNo'), width: compact.value ? undefined : '17%' },
  ...(!compact.value ? [{ key: 'user', title: t('payment.admin.colUser') }] : []),
  { key: 'amount', title: t('payment.admin.orderPayAmount'), width: compact.value ? '44%' : 164, align: 'right' },
  ...(!compact.value ? [
    { key: 'method', title: t('payment.orders.paymentMethod'), width: 114 },
    { key: 'status', title: t('payment.orders.status'), width: 102 },
    { key: 'date', title: dateTitle.value, width: 136 },
    { key: 'actions', title: t('common.actions'), width: 112, align: 'center' as const },
  ] : []),
])

function quickAction(order: AdminPaymentOrder) {
  if (order.status === 'PENDING' || order.status === 'COMPLETED') return
  return orderAction(order)
}
function quickLabel(order: AdminPaymentOrder, action: OrderAction) {
  return t(action === 'queryRefund' ? 'payment.admin.orderCheckRefund' : orderActionKey(order, action))
}
const rows = computed(() => props.orders.map(order => {
  const action = quickAction(order)
  return { id: order.id, order, action, label: action ? quickLabel(order, action) : '' }
}))
function showCredit(order: AdminPaymentOrder) {
  return (!order.order_type || order.order_type === 'balance') &&
    (order.currency !== 'USD' || order.amount !== order.pay_amount || Boolean(order.bonus_amount))
}
</script>

<template>
  <AntTable
    class="orders-table"
    :columns="columns"
    :data-source="rows"
    :loading="loading"
    :pagination="false"
    :scroll="{ x: compact ? '100%' : 865 }"
    row-key="id"
    table-layout="fixed"
    size="middle"
  >
    <template #bodyCell="{ column, record: { order: row, action, label } }">
      <template v-if="column.key === 'number'">
        <button type="button" class="order-number" @click="emit('open', row)">
          {{ row.out_trade_no || '#' + row.id }}
        </button>
        <span v-if="row.out_trade_no" class="order-meta">#{{ row.id }}</span>
        <template v-if="compact">
          <span class="order-meta order-user" :title="row.user_email || row.user_name">{{ row.user_email || row.user_name || '#' + row.user_id }}</span>
          <span class="order-meta">{{ t(orderKindKey(row.order_type)) }} · {{ dateOf(row) }}</span>
          <AntButton v-if="action" type="link" size="small" class="order-mobile-action" @click="emit('open', row, action)">
            {{ label }}
          </AntButton>
        </template>
      </template>
      <template v-else-if="column.key === 'user'">
        <span class="order-user" :title="row.user_email || row.user_name">{{ row.user_email || row.user_name || '#' + row.user_id }}</span>
        <span v-if="row.user_email || row.user_name" class="order-meta order-user-id" :title="row.user_name">
          <template v-if="row.user_email && row.user_name">{{ row.user_name }} · </template>#{{ row.user_id }}
        </span>
      </template>
      <template v-else-if="column.key === 'amount'">
        <AdminOrderAmount :amount="row.pay_amount" :currency="row.currency" />
        <span v-if="showCredit(row)" class="order-credit">
          {{ t('payment.admin.orderCredit') }} <AdminOrderAmount :amount="row.amount" currency="USD" />
        </span>
        <AntTag v-if="compact" class="order-status order-status-mobile" :color="orderStatusColor(row.status)">
          {{ t('payment.status.' + row.status.toLowerCase(), row.status) }}
        </AntTag>
      </template>
      <template v-else-if="column.key === 'method'">
        <span class="order-wrap">{{ row.payment_type ? t('payment.methods.' + row.payment_type, row.payment_type) : '—' }}</span>
        <span class="order-meta">{{ t(orderKindKey(row.order_type)) }}</span>
      </template>
      <AntTag v-else-if="column.key === 'status'" class="order-status" :color="orderStatusColor(row.status)">
        {{ t('payment.status.' + row.status.toLowerCase(), row.status) }}
      </AntTag>
      <time v-else-if="column.key === 'date'" class="order-date"
        :datetime="dateScope === 'paid' ? row.paid_at : row.created_at">{{ dateOf(row) }}</time>
      <div v-else-if="column.key === 'actions'" class="order-row-actions">
        <AntButton type="text" class="order-row-action" @click="emit('open', row)">
          <template #icon><EyeOutlined /></template>{{ t('common.view') }}
        </AntButton>
        <AntButton v-if="action" type="link" class="order-row-action"
          :title="t(orderActionKey(row, action))" @click="emit('open', row, action)">
          <template #icon>
            <RollbackOutlined v-if="action === 'refund'" /><SyncOutlined v-else />
          </template>
          {{ label }}
        </AntButton>
      </div>
    </template>

    <template #emptyText>
      <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
        :description="t(filtered ? 'payment.admin.orderNoMatches' : 'payment.admin.orderEmpty')">
        <AntButton v-if="filtered && !loading" size="small" @click="emit('clear')">
          {{ t('payment.admin.clearOrderFilters') }}
        </AntButton>
      </AntEmpty>
    </template>
  </AntTable>
  <footer v-if="total > 0" class="order-table-footer">
    <span>{{ t('payment.admin.orderResults', { total }) }}</span>
    <AntPagination :current="page" :page-size="pageSize" :total="total" :simple="compact" :show-size-changer="!compact"
      :page-size-options="['10', '20', '50', '100']" :disabled="loading" size="small" @change="(next, size) => emit('page', next, size)" />
  </footer>
</template>

<style scoped>
.orders-table :deep(.ant-table-cell) { vertical-align: middle; }
.order-number {
  display: block; max-width: 100%; text-align: start; color: var(--ikun-accent, #1677ff);
  overflow-wrap: anywhere; line-height: 1.35; padding: 0; background: transparent; border: 0;
}
.order-number:hover { text-decoration: underline; text-underline-offset: .2em; }
.order-wrap, .order-meta { display: block; overflow-wrap: anywhere; line-height: 1.35; }
.order-user {
  display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical;
  overflow: hidden; word-break: break-all; line-height: 1.35;
}
.order-user-id { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.order-meta, .order-credit, .order-table-footer { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); }
.order-meta, .order-credit { margin-top: 3px; }
.order-credit { display: block; white-space: nowrap; }
.order-status { margin-inline-end: 0; white-space: normal; text-wrap: balance; }
.order-status-mobile { display: table; margin-block-start: 5px; margin-inline: auto 0; }
.order-date { color: var(--ikun-muted); font-variant-numeric: tabular-nums; font-size: var(--ikun-text-caption, 12px); white-space: nowrap; }
.order-row-actions { display: flex; align-items: center; justify-content: center; gap: 2px; }
.order-row-actions .order-row-action {
  min-width: 40px; height: auto; padding: 4px; display: inline-flex; flex-direction: column;
  justify-content: center; align-items: center; gap: 4px; font-size: 12px; line-height: 1.25; white-space: normal;
}
.order-row-action :deep(.anticon), .order-row-action :deep(.ant-btn-icon) {
  display: inline-flex; align-items: center; justify-content: center; margin-inline: 0; font-size: 14px; line-height: 1;
}
.order-row-action :deep(.anticon + span), .order-row-action :deep(.ant-btn-icon + span) { margin-inline-start: 0; }
.order-mobile-action { display: inline-flex; align-items: center; padding-inline: 0; margin-top: 3px; }
.order-table-footer {
  display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 12px;
  padding: 10px 14px; border-top: 1px solid var(--ikun-line);
}
@media (max-width: 640px) {
  .orders-table :deep(.ant-table-cell) { padding: 9px 10px; }
  .order-credit { white-space: normal; }
}
</style>
