<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { InvoiceStats } from '@/types/invoices'
import InvoiceDisplayAmount from './InvoiceDisplayAmount.vue'

const props = defineProps<{ stats?: InvoiceStats }>()
const { t, locale } = useI18n()
const counters = ['today', 'pending', 'payment', 'issue', 'completed'] as const
const totals = computed(() => Object.entries(props.stats?.issued_amounts ?? {}).sort(([a], [b]) => a.localeCompare(b)))
</script>

<template>
  <dl class="invoice-stat-strip" :aria-label="t('invoices.statistics')">
    <div v-for="key in counters" :key="key" class="invoice-stat">
      <dt>{{ t('invoices.stat.' + key) }}</dt>
      <dd :class="{ 'invoice-stat-attention': stats?.[key] && (key === 'pending' || key === 'issue') }">
        {{ stats ? stats[key].toLocaleString(locale) : '—' }}
      </dd>
    </div>
    <div class="invoice-stat invoice-stat-money">
      <dt>{{ t('invoices.stat.amount') }}</dt>
      <dd>
        <InvoiceDisplayAmount v-for="[currency, amount] in totals" :key="currency" :amount="amount" :currency="currency" />
        <span v-if="!totals.length">{{ stats ? '0' : '—' }}</span>
      </dd>
    </div>
  </dl>
</template>

<style scoped>
.invoice-stat-strip {
  display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)) minmax(8.75rem, 1.55fr);
  margin: 0; padding: 11px 6px; border-bottom: 1px solid var(--ikun-line);
}
.invoice-stat { min-width: 0; padding: 2px 11px; border-inline-end: 1px solid var(--ikun-line); }
.invoice-stat:last-child { border-inline-end: 0; }
.invoice-stat dt { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); line-height: 1.4; }
.invoice-stat dd { margin: 3px 0 0; font-size: var(--ikun-nav-font-size, 15px); font-variant-numeric: tabular-nums; }
.invoice-stat .invoice-stat-attention { color: var(--ikun-vendor-warning); }
.invoice-stat-money dd { display: flex; flex-wrap: wrap; column-gap: 10px; }
@media (max-width: 700px) {
  .invoice-stat-strip { grid-template-columns: repeat(3, minmax(0, 1fr)); row-gap: 10px; }
  .invoice-stat:nth-child(3) { border-inline-end: 0; }
  .invoice-stat { padding-inline: 8px; }
}
</style>
