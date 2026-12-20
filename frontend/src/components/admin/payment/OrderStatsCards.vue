<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { InfoCircleOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntTooltip from 'ant-design-vue/es/tooltip'
import type { CurrencyAmounts, DashboardStats } from '@/types/payment'
import { formatPaymentAmountValue } from '@/components/payment/currency'

const props = defineProps<{ stats: DashboardStats }>()
const { t, locale } = useI18n()
const number = (value: number) => value.toLocaleString(locale.value)
const revenueAmounts = computed(() => ({
  ...Object.fromEntries(Object.keys(props.stats.previous_amount || {}).map(currency => [currency, 0])),
  ...props.stats.total_amount,
}))
const cashflow = computed(() => [
  { key: 'revenue', label: t('payment.admin.periodRevenue'), amounts: revenueAmounts.value },
  { key: 'refund', label: t('payment.admin.completedRefundAmount'), amounts: props.stats.refund_amount,
    note: t('payment.admin.refundOrdersCount', { count: number(props.stats.refund_count) }) },
  { key: 'net', label: t('payment.admin.netRevenue'), amounts: props.stats.net_amount,
    hint: t('payment.admin.netRevenueHint') },
])
const activity = computed(() => [
  { key: 'created', label: t('payment.admin.createdOrders'), value: number(props.stats.order_count),
    note: t('payment.admin.pendingOrdersCount', { count: number(props.stats.pending_orders) }) },
  { key: 'orders', label: t('payment.admin.paidOrders'), value: number(props.stats.total_count),
    note: t('payment.admin.previousOrders', { count: number(props.stats.previous_count) }) },
  { key: 'conversion', label: t('payment.admin.paidOrderRate'),
    value: props.stats.order_count ? number(props.stats.paid_order_rate) + '%' : '—',
    hint: t('payment.admin.paidOrderRateHint') },
  { key: 'users', label: t('payment.admin.payingUsers'), value: number(props.stats.paying_users),
    note: t('payment.admin.repeatPayers', { count: number(props.stats.repeat_payers) }) },
  { key: 'average', label: t('payment.admin.avgAmount'), amounts: props.stats.avg_amount },
])

function amounts(value?: CurrencyAmounts): [string, number][] {
  return Object.entries(value || {}).sort(([a], [b]) => a.localeCompare(b))
}
function money(currency: string, amount: number) {
  return formatPaymentAmountValue(amount, currency, locale.value)
}
function change(current: number, previous?: number) {
  if (!previous) return ''
  const percent = (current - previous) / previous * 100
  return (percent > 0 ? '+' : '') + percent.toFixed(1) + '%'
}
</script>

<template>
  <AntCard size="small" class="payment-summary" :aria-label="t('payment.admin.summaryLabel')">
    <dl class="payment-cashflow">
      <div v-for="item in cashflow" :key="item.key" class="payment-cash-stat"
        :class="{ 'is-net': item.key === 'net' }" :data-testid="'payment-stat-' + item.key">
        <dt class="payment-stat-label">
          {{ item.label }}
          <AntTooltip v-if="item.hint" :title="item.hint" :trigger="['hover', 'focus']">
            <AntButton type="text" size="small" :aria-label="item.hint">
              <template #icon><InfoCircleOutlined aria-hidden="true" /></template>
            </AntButton>
          </AntTooltip>
        </dt>
        <dd v-for="[currency, amount] in amounts(item.amounts)" :key="currency" class="payment-cash-amount">
          <span class="payment-cash-number" :class="{ 'is-negative': amount < 0 }">{{ money(currency, amount) }}</span>
          <span class="payment-amount-unit">{{ currency }}</span>
          <span v-if="item.key === 'revenue' && change(amount, stats.previous_amount?.[currency])" class="payment-cash-comparison"
            :title="t('payment.admin.previousPeriod')">
            {{ change(amount, stats.previous_amount?.[currency]) }}
          </span>
        </dd>
        <dd v-if="!amounts(item.amounts).length" class="payment-cash-number">0</dd>
        <dd v-if="item.note" class="payment-stat-note">{{ item.note }}</dd>
      </div>
    </dl>
    <dl class="payment-activity">
      <div v-for="item in activity" :key="item.key" class="payment-activity-stat"
        :class="{ 'is-average': item.key === 'average' }" :data-testid="'payment-stat-' + item.key">
        <dt class="payment-stat-label">
          {{ item.label }}
          <AntTooltip v-if="item.hint" :title="item.hint" :trigger="['hover', 'focus']">
            <AntButton type="text" size="small" :aria-label="item.hint">
              <template #icon><InfoCircleOutlined aria-hidden="true" /></template>
            </AntButton>
          </AntTooltip>
        </dt>
        <dd v-if="item.value" class="payment-activity-value">{{ item.value }}</dd>
        <template v-else-if="amounts(item.amounts).length">
          <dd v-for="[currency, amount] in amounts(item.amounts)" :key="currency" class="payment-activity-value">
            {{ money(currency, amount) }} <span class="payment-amount-unit">{{ currency }}</span>
          </dd>
        </template>
        <dd v-else class="payment-activity-value">—</dd>
        <dd v-if="item.note" class="payment-stat-note">{{ item.note }}</dd>
      </div>
    </dl>
  </AntCard>
</template>

<style scoped>
.payment-summary > :deep(.ant-card-body) { padding: 0; }
.payment-cashflow, .payment-activity { display: grid; margin: 0; }
.payment-cashflow { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.payment-cash-stat, .payment-activity-stat { min-width: 0; padding: 12px 16px; }
.payment-cash-stat + .payment-cash-stat { border-inline-start: 1px solid var(--ikun-line); }
.payment-cash-stat.is-net { background: color-mix(in srgb, var(--ikun-balance-bg) 68%, var(--ikun-panel)); border-start-end-radius: var(--ikun-radius); }
.payment-stat-label { display: flex; align-items: center; gap: 2px; margin-bottom: 3px; color: var(--ikun-muted); min-height: 20px; }
.payment-stat-label .ant-btn { display: inline-flex; align-items: center; justify-content: center; flex: none; color: inherit; }
.payment-stat-label :deep(.anticon) { display: inline-flex; align-items: center; line-height: 1; }
.payment-summary dd { margin: 0; }
.payment-cash-amount { display: flex; flex-wrap: wrap; align-items: baseline; column-gap: 7px; }
.payment-cash-number { color: var(--ikun-text); font-size: var(--ikun-text-md); line-height: 1.4; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.is-net .payment-cash-number { color: var(--ikun-balance-text); }
.is-net .payment-cash-number.is-negative { color: var(--ikun-notice-text); }
.payment-cash-comparison, .payment-stat-note { color: var(--ikun-muted); font-size: var(--ikun-text-caption); line-height: 1.35; }
.payment-cash-comparison { font-variant-numeric: tabular-nums; white-space: nowrap; }
.payment-cash-stat .payment-stat-note { margin-block-start: 4px; }
.payment-activity { grid-template-columns: repeat(5, minmax(0, 1fr)); border-block-start: 1px solid var(--ikun-line); }
.payment-activity-stat { padding-block: 9px 11px; }
.payment-activity-value { color: var(--ikun-text); font-size: var(--payment-overview-body, var(--ikun-text-xs)); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
@container (max-width: 650px) {
  .payment-activity { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@container (max-width: 450px) {
  .payment-cashflow, .payment-activity { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .payment-cash-stat, .payment-activity-stat { padding-inline: 12px; }
  .payment-cash-stat.is-net { grid-column: 1 / -1; grid-row: 1; border-inline-start: 0; border-block-end: 1px solid var(--ikun-line); border-start-start-radius: var(--ikun-radius); }
  .payment-activity-stat.is-average { grid-column: 1 / -1; }
}
</style>
