<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RouteLocationRaw } from 'vue-router'
import AntSelect from 'ant-design-vue/es/select'
import AntTable from 'ant-design-vue/es/table'
import type { TopUserPaymentStats } from '@/types/payment'
import { formatPaymentAmountValue } from '@/components/payment/currency'

const props = defineProps<{
  users: Record<string, TopUserPaymentStats[]>
  orderLink: (userId: number) => RouteLocationRaw
}>()
const { t, locale } = useI18n()
const chosenCurrency = shallowRef('')
const choices = computed(() => Object.keys(props.users).filter(code => props.users[code].length)
  .sort().map(value => ({ value, label: value })))
const currency = computed(() => choices.value.some(item => item.value === chosenCurrency.value)
  ? chosenCurrency.value : choices.value[0]?.value)
const rows = computed(() => currency.value ? props.users[currency.value] ?? [] : [])
const columns = computed(() => [
  { title: '#', key: 'rank', width: 44 },
  { title: t('payment.admin.payingUsers'), key: 'user' },
  { title: t('payment.admin.periodRevenue'), key: 'amount', align: 'right' as const },
])
function money(amount: number) {
  return currency.value ? formatPaymentAmountValue(amount, currency.value, locale.value) : '—'
}
</script>

<template>
  <div class="payment-rank">
    <div v-if="choices.length > 1" class="payment-rank-controls">
      <AntSelect :value="currency" :options="choices" :aria-label="t('payment.admin.currencyLabel')"
        @change="chosenCurrency = String($event)" />
    </div>
    <AntTable :columns="columns" :data-source="rows" row-key="user_id" size="small"
      :pagination="false" :locale="{ emptyText: t('payment.admin.noData') }">
      <template #bodyCell="{ column, record, index }">
        <span v-if="column.key === 'rank'" class="payment-rank-number">{{ index + 1 }}</span>
        <RouterLink v-else-if="column.key === 'user'" :to="orderLink(record.user_id)" class="payment-rank-link"
          :title="t('payment.admin.userOrdersAllCurrencies')">{{ record.email || '#' + record.user_id }}</RouterLink>
        <span v-else-if="column.key === 'amount'" class="payment-rank-amount">
          {{ money(record.amount) }} <span v-if="currency" class="payment-amount-unit">{{ currency }}</span>
        </span>
      </template>
    </AntTable>
  </div>
</template>

<style scoped>
.payment-rank-controls { display: flex; justify-content: flex-end; margin-block: 8px; }
.payment-rank-controls .ant-select { width: 84px; }
.payment-rank-number { color: var(--ikun-muted); font-variant-numeric: tabular-nums; }
.payment-rank-amount { font-variant-numeric: tabular-nums; }
.payment-rank-link { color: var(--ikun-accent); overflow-wrap: anywhere; }
.payment-rank-link:hover { text-decoration: underline; text-underline-offset: 3px; }
</style>
