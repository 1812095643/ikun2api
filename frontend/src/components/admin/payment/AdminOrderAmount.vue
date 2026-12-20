<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'

const props = defineProps<{ amount: number; currency?: string }>()
const { locale } = useI18n()
const code = computed(() => normalizePaymentCurrency(props.currency))
const displayAmount = computed(() => formatPaymentAmount(props.amount, code.value, locale?.value))
</script>

<template>
  <span class="order-money"><span>{{ displayAmount }}</span><small>{{ code }}</small></span>
</template>

<style scoped>
.order-money { display: inline-flex; align-items: baseline; gap: .35em; white-space: nowrap; font-variant-numeric: tabular-nums; }
.order-money small { font-size: .78em; font-weight: 400; color: var(--ikun-muted); }
</style>
