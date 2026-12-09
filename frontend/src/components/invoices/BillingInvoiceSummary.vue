<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { CloseOutlined, FileTextOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import type { InvoiceFundingSelection, InvoicePolicy } from '@/types/invoices'
import { INVOICE_CURRENCY } from '@/types/invoices'
import { formatPaymentAmount } from '@/components/payment/currency'
import { compareInvoiceAmounts, fundingKey, fundingNumber, sumInvoiceFunding } from './invoiceFunding'

const props = defineProps<{ items: readonly InvoiceFundingSelection[]; policy?: InvoicePolicy; loading?: boolean }>()
const emit = defineEmits<{ apply: []; clear: []; remove: [key: string] }>()
const { t, locale } = useI18n()
const total = computed(() => sumInvoiceFunding(props.items))
const money = (amount: string) => formatPaymentAmount(Number(amount), INVOICE_CURRENCY, locale.value)
const minimumReached = computed(() => !total.value || !props.policy || compareInvoiceAmounts(total.value, props.policy.minimum) >= 0)
const minimumHint = computed(() => !minimumReached.value && props.policy
  ? t('invoices.selectionMinimum', { amount: money(props.policy.minimum) }) : '')
</script>

<template>
  <aside class="billing-invoice-summary" :class="{ 'has-selection': items.length }" :aria-label="t('invoices.selectionTitle')">
    <header class="billing-summary-head">
      <FileTextOutlined aria-hidden="true" />
      <h2>{{ t('invoices.selectionTitle') }}</h2>
      <AntButton v-if="items.length" type="text" size="small" @click="emit('clear')">{{ t('invoices.clearSelection') }}</AntButton>
    </header>
    <p v-if="!items.length" class="billing-selection-empty">{{ t('invoices.selectionHint') }}</p>
    <template v-else>
      <ul class="billing-selected-orders">
        <li v-for="item in items" :key="fundingKey(item)">
          <span>{{ t('invoices.sources.' + item.source) }} <small>{{ fundingNumber(item) }}</small></span>
          <span class="billing-selected-amount">{{ money(item.available) }}</span>
          <AntButton type="text" size="small" :aria-label="t('invoices.removeOrder', { id: fundingNumber(item) })" @click="emit('remove', fundingKey(item))">
            <template #icon><CloseOutlined /></template>
          </AntButton>
        </li>
      </ul>
      <div class="billing-selection-total" aria-live="polite">
        <span>{{ t('invoices.selectedOrders', { count: items.length }) }}</span>
        <strong>{{ money(total) }}</strong>
      </div>
      <p v-if="minimumHint" class="billing-selection-rule">{{ minimumHint }}</p>
      <AntButton class="billing-selection-apply" type="primary" block :loading="loading" :disabled="!minimumReached" @click="emit('apply')">{{ t(items.length > 1 ? 'invoices.mergeOrders' : 'invoices.apply') }}</AntButton>
    </template>
  </aside>
</template>

<style scoped>
.billing-invoice-summary { align-self: start; display: grid; gap: 12px; min-width: 0; padding: 14px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.billing-summary-head, .billing-selection-total { display: flex; align-items: center; gap: 8px; }
.billing-summary-head > .anticon { color: var(--ikun-accent); }
.billing-summary-head h2 { flex: 1; margin: 0; font-size: 15px; font-weight: 500; }
.billing-selection-empty, .billing-selection-rule { margin: 0; color: var(--ikun-muted); font-size: 12px; line-height: 1.6; }
.billing-selected-orders { max-height: 186px; overflow: auto; margin: 0; padding: 0; list-style: none; }
.billing-selected-orders li { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: 6px; min-height: 34px; padding-block: 3px; border-block-end: 1px solid var(--ikun-line); font-size: 12px; }
.billing-selected-orders small { color: var(--ikun-muted); white-space: nowrap; }
.billing-selected-amount, .billing-selection-total strong { font-variant-numeric: tabular-nums; }
.billing-selection-total { justify-content: space-between; flex-wrap: wrap; color: var(--ikun-muted); font-size: 12px; }
.billing-selection-total strong { color: var(--ikun-text); font-size: 16px; font-weight: 500; }
@container (min-width: 790px) {
  .billing-invoice-summary { position: sticky; inset-block-start: 70px; }
}
@container (width < 790px) {
  .billing-invoice-summary:not(.has-selection) { display: none; }
  .billing-invoice-summary.has-selection { position: sticky; inset-block-end: 8px; z-index: 2; gap: 8px; padding: 10px 12px; }
  .billing-selected-orders { max-height: 75px; }
}
@container (max-width: 550px) {
  .billing-invoice-summary.has-selection { grid-template-columns: minmax(0, 1fr) auto; }
  .billing-summary-head, .billing-selected-orders, .billing-selection-rule { grid-column: 1 / -1; }
  .billing-selection-total { justify-content: flex-start; gap: 4px 8px; }
  .billing-selection-total strong { font-size: 14px; }
}
</style>
