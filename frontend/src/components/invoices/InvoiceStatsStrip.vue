<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { InvoiceStats } from '@/types/invoices'
const props = defineProps<{ stats?: InvoiceStats }>()
const { t, locale } = useI18n()
const counters = [
  { key: 'today', icon: 'calendar', tint: 'text-sky-500' },
  { key: 'pending', icon: 'clock', tint: 'text-amber-500' },
  { key: 'payment', icon: 'creditCard', tint: 'text-violet-500' },
  { key: 'issue', icon: 'document', tint: 'text-cyan-500' },
  { key: 'completed', icon: 'checkCircle', tint: 'text-emerald-500' },
] as const
const totals = computed(() => Object.entries(props.stats?.issued_amounts ?? {}).sort(([a], [b]) => a.localeCompare(b)))
function money(value: string, currency: string) {
  return new Intl.NumberFormat(locale.value, { style: 'currency', currency, currencyDisplay: 'code' }).format(Number(value))
}
</script>
<template>
  <section :aria-label="t('invoices.statistics')" class="grid grid-cols-2 gap-2 md:grid-cols-3 xl:grid-cols-6">
    <div v-for="card in counters" :key="card.key" class="card min-w-0 px-3.5 py-3">
      <div class="flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400"><span>{{ t('invoices.stat.' + card.key) }}</span><Icon :name="card.icon" size="sm" :class="card.tint" /></div>
      <div class="mt-1.5 text-xl font-semibold leading-tight tabular-nums">{{ stats ? stats[card.key].toLocaleString(locale) : '—' }}</div>
    </div>
    <div class="card min-w-0 px-3.5 py-3"><div class="flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400"><span>{{ t('invoices.stat.amount') }}</span><Icon name="dollar" size="sm" class="text-emerald-500" /></div>
      <div class="mt-1.5 space-y-1 font-semibold leading-tight tabular-nums"><div v-for="[currency, value] in totals" :key="currency" class="break-words text-sm">{{ money(value, currency) }}</div><span v-if="!totals.length" class="text-xl">{{ stats ? '0' : '—' }}</span></div>
    </div>
  </section>
</template>
