<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { currencySymbol } from '@/components/payment/currency'

const props = defineProps<{ amount: string; currency: string }>()
const { locale } = useI18n()
const formatter = computed(() => new Intl.NumberFormat(locale.value))
// 票面金额来自十进制字符串，仅对整数分组，避免金额显示被浮点舍入。
const display = computed(() => {
  const match = /^(-?)(\d+)(?:\.(\d+))?$/.exec(props.amount)
  if (!match) return props.amount || '—'
  const [, sign, whole, fraction] = match
  const decimal = formatter.value.formatToParts(1.1).find(part => part.type === 'decimal')?.value ?? '.'
  const symbol = currencySymbol(props.currency)
  return sign + (symbol === props.currency ? '' : symbol) + formatter.value.format(BigInt(whole)) + (fraction ? decimal + fraction : '')
})
</script>

<template>
  <span class="invoice-display-amount"><span>{{ display }}</span><small>{{ currency }}</small></span>
</template>

<style scoped>
.invoice-display-amount { display: inline-flex; align-items: baseline; gap: .35em; white-space: nowrap; font-variant-numeric: tabular-nums; }
.invoice-display-amount small { color: var(--ikun-muted); font-size: .78em; font-weight: 400; }
</style>
