<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { CopyOutlined, FilterOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDescriptions, { DescriptionsItem as AntDescriptionsItem } from 'ant-design-vue/es/descriptions'
import AntTag from 'ant-design-vue/es/tag'
import AntTimeline, { TimelineItem as AntTimelineItem } from 'ant-design-vue/es/timeline'
import type { AdminPaymentOrder, PaymentAuditLog } from '@/types/payment'
import { useClipboard } from '@/composables/useClipboard'
import AdminOrderAmount from './AdminOrderAmount.vue'
import { createOrderDateFormatter, orderKindKey, orderStatusColor } from './adminOrderPresentation'

const props = defineProps<{
  order: AdminPaymentOrder
  logs: PaymentAuditLog[]
  timezone?: string
  scopedUserId?: number
  locked?: boolean
}>()
const emit = defineEmits<{ filterUser: [id: number] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const formatDate = computed(() => createOrderDateFormatter(locale.value, props.timezone, true))
const baseAmount = computed(() => props.order.pay_amount / (1 + (props.order.fee_rate || 0) / 100))
const times = computed(() => [
  { key: 'payment.orders.createdAt', value: props.order.created_at },
  { key: 'payment.admin.paidAt', value: props.order.paid_at },
  { key: 'payment.admin.completedAt', value: props.order.completed_at },
  { key: 'payment.admin.expiresAt', value: props.order.expires_at },
].filter(item => item.value))
const showRefund = computed(() => Boolean(props.order.refund_amount || props.order.refund_reason || props.order.refund_requested_at))
const refundAmountLabel = computed(() => {
  if (props.order.status === 'REFUND_REQUESTED') return 'payment.admin.orderRequestedAmount'
  if (props.order.status === 'REFUNDED' || props.order.status === 'PARTIALLY_REFUNDED') return 'payment.admin.alreadyRefunded'
  return 'payment.admin.refundAmount'
})

function auditSummary(raw?: string | null) {
  if (!raw) return ''
  try {
    const fields = JSON.parse(raw)
    for (const key of ['detail', 'reason', 'error']) {
      if (typeof fields?.[key] === 'string' && fields[key].trim()) return fields[key]
    }
    return ''
  } catch {
    return raw
  }
}
</script>

<template>
  <div class="order-detail">
    <div class="order-detail-header">
      <span class="order-detail-party">{{ order.user_email || order.user_name || '#' + order.user_id }}</span>
      <AntTag class="order-detail-status" :color="orderStatusColor(order.status)">
        {{ t('payment.status.' + order.status.toLowerCase(), order.status) }}
      </AntTag>
      <AntButton v-if="scopedUserId !== order.user_id" type="link" size="small" class="order-detail-button" :disabled="locked"
        @click="emit('filterUser', order.user_id)">
        <template #icon><FilterOutlined /></template>{{ t('payment.admin.orderFilterUser') }}
      </AntButton>
    </div>

    <dl class="order-detail-amounts">
      <div>
        <dt>{{ t(order.paid_at ? 'payment.orders.payAmount' : 'payment.admin.orderPayAmount') }}</dt>
        <dd><AdminOrderAmount :amount="order.pay_amount" :currency="order.currency" /></dd>
      </div>
      <div v-if="order.order_type !== 'invoice_fee'">
        <dt>{{ t(order.order_type === 'subscription' ? 'payment.admin.orderAmount' : 'payment.admin.orderCredit') }}</dt>
        <dd><AdminOrderAmount :amount="order.amount" currency="USD" /></dd>
      </div>
      <div v-if="order.bonus_amount && order.bonus_amount > 0">
        <dt>{{ t('payment.orders.bonusAmount') }}</dt>
        <dd><AdminOrderAmount :amount="order.bonus_amount" currency="USD" /></dd>
      </div>
    </dl>

    <AntAlert v-if="order.failed_reason && order.status === 'FAILED'" type="warning" show-icon
      :message="order.failed_reason" />

    <AntDescriptions :title="t('payment.admin.orderPaymentInfo')" size="small" layout="vertical" :column="2" :colon="false">
      <template v-if="$slots.paymentActions" #extra><slot name="paymentActions" /></template>
      <AntDescriptionsItem :label="t('payment.orders.orderNo')" :span="2">
        <span class="order-detail-value">{{ order.out_trade_no || '—' }}</span>
        <AntButton v-if="order.out_trade_no" type="text" size="small" class="order-detail-button"
          :title="t('common.copy')" :aria-label="t('common.copy') + ' ' + t('payment.orders.orderNo')"
          @click="copyToClipboard(order.out_trade_no)">
          <template #icon><CopyOutlined /></template>
        </AntButton>
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.payment_trade_no" :label="t('payment.admin.orderGatewayNo')" :span="2">
        <span class="order-detail-value">{{ order.payment_trade_no }}</span>
        <AntButton type="text" size="small" class="order-detail-button" :title="t('common.copy')"
          :aria-label="t('common.copy') + ' ' + t('payment.admin.orderGatewayNo')"
          @click="copyToClipboard(order.payment_trade_no)">
          <template #icon><CopyOutlined /></template>
        </AntButton>
      </AntDescriptionsItem>
      <AntDescriptionsItem :label="t('payment.orders.paymentMethod')">
        {{ order.payment_type ? t('payment.methods.' + order.payment_type, order.payment_type) : '—' }}
      </AntDescriptionsItem>
      <AntDescriptionsItem :label="t('payment.orders.orderType')">
        {{ t(orderKindKey(order.order_type)) }}
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.fee_rate > 0" :label="t('payment.orders.baseAmount')">
        <AdminOrderAmount :amount="baseAmount" :currency="order.currency" />
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.fee_rate > 0" :label="t('payment.orders.fee') + ' (' + order.fee_rate + '%)'">
        <AdminOrderAmount :amount="order.pay_amount - baseAmount" :currency="order.currency" />
      </AntDescriptionsItem>
      <AntDescriptionsItem v-for="item in times" :key="item.key" :label="t(item.key)">
        <time :datetime="item.value">{{ formatDate(item.value) }}</time>
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.user_email || order.user_name" :label="t('payment.orders.userId')">
        #{{ order.user_id }}<template v-if="order.user_email && order.user_name"> · {{ order.user_name }}</template>
      </AntDescriptionsItem>
    </AntDescriptions>

    <AntDescriptions v-if="showRefund" :title="t('payment.admin.refundInfo')" size="small" layout="vertical"
      :column="2" :colon="false">
      <AntDescriptionsItem v-if="order.refund_amount > 0" :label="t(refundAmountLabel)">
        <AdminOrderAmount :amount="order.refund_amount" currency="USD" />
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.refund_at" :label="t('payment.admin.orderRefundedAt')">
        {{ formatDate(order.refund_at) }}
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.refund_requested_at" :label="t('payment.admin.refundRequestedAt')">
        {{ formatDate(order.refund_requested_at) }}
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.refund_requested_by" :label="t('payment.admin.refundRequestedBy')">
        {{ order.refund_requested_by }}
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.refund_request_reason" :label="t('payment.admin.refundRequestReason')" :span="2">
        {{ order.refund_request_reason }}
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="order.refund_reason && order.refund_reason !== order.refund_request_reason"
        :label="t('payment.admin.refundReason')" :span="2">
        {{ order.refund_reason }}
      </AntDescriptionsItem>
    </AntDescriptions>

    <section v-if="logs.length" class="order-history">
      <h3>{{ t('payment.admin.auditLogs') }}</h3>
      <AntTimeline>
        <AntTimelineItem v-for="log in logs" :key="log.id">
          <div class="order-history-line">
            <span>{{ t('payment.admin.orderEvents.' + log.action, log.action) }}</span>
            <time :datetime="log.created_at">{{ formatDate(log.created_at) }}</time>
          </div>
          <div v-if="log.operator" class="order-history-operator">{{ t('payment.admin.operator') }}：{{ log.operator }}</div>
          <div v-if="log.detail && auditSummary(log.detail)" class="order-history-detail">{{ auditSummary(log.detail) }}</div>
          <details v-if="log.detail && log.detail !== auditSummary(log.detail)" class="order-history-extra">
            <summary>{{ t('payment.admin.orderLogData') }}</summary>
            <pre>{{ log.detail }}</pre>
          </details>
        </AntTimelineItem>
      </AntTimeline>
    </section>
  </div>
</template>

<style scoped>
.order-detail { display: grid; gap: 20px; }
.order-detail-header, .order-history-line { display: flex; flex-wrap: wrap; align-items: center; gap: 5px 10px; }
.order-detail-party { min-width: 0; overflow-wrap: anywhere; }
.order-detail-status { margin-inline-end: 0; }
.order-detail-header .order-detail-button { margin-inline-start: auto; }
.order-detail-button {
  display: inline-flex; align-items: center; justify-content: center; vertical-align: middle; white-space: nowrap;
}
.order-detail-button :deep(.anticon), .order-detail-button :deep(.ant-btn-icon) {
  display: inline-flex; align-items: center; justify-content: center; line-height: 1;
}
.order-detail-value { overflow-wrap: anywhere; }
.order-detail-amounts {
  display: flex; flex-wrap: wrap; gap: 12px 24px; margin: 0;
  padding: 11px 15px; border-radius: 8px; background: var(--ikun-btn-hover-bg, rgb(127 127 127 / 8%));
}
.order-detail-amounts dt, .order-history-line time, .order-history-operator, .order-history-extra {
  color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px);
}
.order-detail-amounts dd { margin: 3px 0 0; font-size: var(--ikun-nav-font-size, 15px); }
.order-detail :deep(.ant-descriptions-item-content) { overflow-wrap: anywhere; align-items: baseline; }
.order-detail :deep(.ant-descriptions-header) { margin-bottom: 8px; }
.order-history h3 { font-size: var(--ikun-nav-font-size, 15px); margin: 0 0 12px; }
.order-history-line { justify-content: space-between; }
.order-history-detail, .order-history-extra { margin-top: 4px; overflow-wrap: anywhere; }
.order-history-extra summary { cursor: pointer; }
.order-history-extra pre { white-space: pre-wrap; overflow-wrap: anywhere; margin: 5px 0 0; }
</style>
