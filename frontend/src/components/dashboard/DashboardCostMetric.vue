<script setup lang="ts">
import { computed } from 'vue'
import { DollarOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import { formatCostFixed } from '@/utils/format'

interface Amounts {
  actual: number
  standard: number
  account?: number
}

const props = withDefaults(defineProps<{
  label: string
  today: Amounts
  total: Amounts
  todayHref?: string
  showAccountCost?: boolean
  formatAmount?: (value: number) => string
}>(), { formatAmount: formatCostFixed })
const { t } = useI18n()
const rows = computed(() => (['today', 'total'] as const).map(period => {
  const row = props[period]
  const profit = row.account != null && Number.isFinite(row.account) && Number.isFinite(row.actual)
    ? row.actual - row.account
    : null
  return { ...row, period, profit }
}))

function formatProfit(value: number, full = false): string {
  const amount = full
    ? Math.abs(value).toLocaleString('en-US', { maximumFractionDigits: 8 })
    : props.formatAmount(Math.abs(value))
  return `${value < 0 ? '−' : ''}$${amount}`
}
</script>

<template>
  <div class="dash-metric dash-metric--costs ikun-metric-card">
    <dt class="ikun-metric-heading">
      <span>{{ label }}</span>
      <span class="ikun-metric-icon" aria-hidden="true"><DollarOutlined /></span>
    </dt>
    <dd class="dash-cost-lines" :class="{ 'dash-cost-lines--pair': !showAccountCost }">
      <div v-for="row in rows" :key="row.period" class="dash-cost-row">
        <span class="dash-cost-period">{{ t(`dashboard.costPeriod.${row.period}`) }}</span>
        <a v-if="todayHref && row.period === 'today'" :href="todayHref" class="dash-cost-amount dash-cost-actual hover:underline" :title="t('nav.usage')">${{ formatAmount(row.actual) }}</a>
        <span v-else class="dash-cost-amount dash-cost-actual" :title="`$${row.actual}`">${{ formatAmount(row.actual) }}</span>
        <template v-if="showAccountCost">
          <span class="dash-cost-divider" aria-hidden="true">/</span>
          <span class="dash-cost-amount dash-cost-account" :title="row.account == null ? undefined : `$${row.account}`">
            {{ row.account == null ? '—' : `$${formatAmount(row.account)}` }}
          </span>
        </template>
        <span class="dash-cost-divider" aria-hidden="true">/</span>
        <span class="dash-cost-amount dash-cost-standard" :title="`$${row.standard}`">${{ formatAmount(row.standard) }}</span>
        <template v-if="showAccountCost">
          <span class="dash-cost-divider" aria-hidden="true">/</span>
          <span class="dash-cost-amount dash-cost-profit" :class="{ 'is-negative': row.profit != null && row.profit < 0 }"
            :title="row.profit == null ? undefined : formatProfit(row.profit, true)">
            {{ row.profit == null ? '—' : formatProfit(row.profit) }}
          </span>
        </template>
      </div>
    </dd>
  </div>
</template>
