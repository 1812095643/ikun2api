<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RouteLocationRaw } from 'vue-router'
import AntTable from 'ant-design-vue/es/table'
import AntProgress from 'ant-design-vue/es/progress'
import type { CurrencyAmounts, PaymentMethodStats } from '@/types/payment'
import { formatPaymentAmountValue } from '@/components/payment/currency'

const props = withDefaults(defineProps<{
  methods: PaymentMethodStats[]
  kind?: 'method' | 'order'
  orderLink?: (type: string) => RouteLocationRaw
}>(), { kind: 'method' })
const { t, locale } = useI18n()
const columns = computed(() => [
  { title: t(props.kind === 'order' ? 'payment.admin.orderTypeDistribution' : 'payment.orders.paymentMethod'), key: 'type' },
  { title: t('payment.admin.paidOrders'), key: 'count', align: 'right' as const },
  { title: t('payment.admin.periodRevenue') + ' · ' + t('payment.admin.currencyShare'), key: 'receipts' },
])
const rows = computed(() => [...props.methods].sort((a, b) => b.count - a.count || a.type.localeCompare(b.type)))
const totalAmounts = computed<CurrencyAmounts>(() => {
  const totals: CurrencyAmounts = {}
  for (const method of props.methods) {
    for (const [currency, amount] of Object.entries(method.amount)) totals[currency] = (totals[currency] || 0) + amount
  }
  return totals
})
const orderLabels: Record<string, string> = {
  balance: 'payment.admin.balanceOrder', subscription: 'payment.admin.subscriptionOrder', invoice_fee: 'invoices.payment',
}
const colors: Record<string, string> = {
  alipay: '#1677ff', alipay_direct: '#1677ff', wxpay: '#27965e', wxpay_direct: '#27965e',
  stripe: '#7357c4', airwallex: '#9238d5', subscription: '#b05711',
}
function label(type: string) {
  if (props.kind === 'order') return orderLabels[type] ? t(orderLabels[type]) : type
  return type ? t('payment.methods.' + type, type) : '—'
}
function sortedAmounts(amounts: CurrencyAmounts): [string, number][] {
  return Object.entries(amounts).sort(([a], [b]) => a.localeCompare(b))
}
function share(currency: string, amount: number) {
  return Math.max(0, Math.min((amount / (totalAmounts.value[currency] || 1)) * 100, 100))
}
function money(currency: string, amount: number) {
  return formatPaymentAmountValue(amount, currency, locale.value)
}
</script>

<template>
  <AntTable class="payment-method-table" :columns="columns" :data-source="rows" row-key="type" size="small" table-layout="fixed"
    :pagination="false" :locale="{ emptyText: t('payment.admin.noData') }">
    <template #bodyCell="{ column, record }">
      <template v-if="column.key === 'type'">
        <RouterLink v-if="orderLink && record.type" :to="orderLink(record.type)" class="payment-method-link">{{ label(record.type) }}</RouterLink>
        <span v-else>{{ label(record.type) }}</span>
      </template>
      <span v-else-if="column.key === 'count'" class="payment-method-number">{{ record.count.toLocaleString(locale) }}</span>
      <div v-else-if="column.key === 'receipts'" class="payment-method-receipts">
        <div v-for="[currency, amount] in sortedAmounts(record.amount)" :key="currency" class="payment-method-receipt">
          <span class="payment-method-money">{{ money(currency, amount) }} <span class="payment-amount-unit">{{ currency }}</span></span>
          <span class="payment-method-share">
            <AntProgress :percent="share(currency, amount)" :show-info="false" size="small"
              :stroke-color="colors[record.type] ?? 'var(--ikun-accent)'" trail-color="var(--ikun-line)" aria-hidden="true" />
            <span>{{ share(currency, amount).toFixed(1) }}%</span>
          </span>
        </div>
      </div>
    </template>
  </AntTable>
</template>

<style scoped>
.payment-method-table :deep(.ant-table-thead th:nth-child(2)) { width: 18%; }
.payment-method-table :deep(.ant-table-thead th:nth-child(3)) { width: 60%; }
.payment-method-link { color: var(--ikun-accent); overflow-wrap: anywhere; }
.payment-method-link:hover { text-decoration: underline; text-underline-offset: 3px; }
.payment-method-receipts { display: grid; gap: 4px; }
.payment-method-receipt { display: grid; grid-template-columns: minmax(min-content, 1fr) minmax(0, 1.1fr); align-items: center; gap: 10px; }
.payment-method-share { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 8px; color: var(--ikun-muted); font-size: var(--ikun-text-caption); }
.payment-method-share .ant-progress { margin: 0; line-height: 1; }
.payment-method-number, .payment-method-money, .payment-method-share > span { font-variant-numeric: tabular-nums; }
@container (max-width: 420px) {
  .payment-method-table :deep(.ant-table-thead th:nth-child(3)) { width: 53%; }
  .payment-method-receipt { grid-template-columns: minmax(0, 1fr); gap: 2px; }
}
</style>
