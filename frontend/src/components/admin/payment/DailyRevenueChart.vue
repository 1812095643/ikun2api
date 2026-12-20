<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntCard from 'ant-design-vue/es/card'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Filler } from '@/utils/siteChart'
import { Line } from 'vue-chartjs'
import type { ChartOptions } from 'chart.js'
import type { DailyPaymentStats } from '@/types/payment'
import { usePaymentChartTheme } from './usePaymentChartTheme'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Filler)
const props = defineProps<{ data: DailyPaymentStats[] }>()
const { t, locale } = useI18n()
const theme = usePaymentChartTheme()
const metric = shallowRef<'amount' | 'net' | 'refund' | 'count'>('amount')
const chosenCurrency = shallowRef('')
const metrics = computed(() => [
  { value: 'amount' as const, label: t('payment.admin.trendRevenue') },
  { value: 'net' as const, label: t('payment.admin.trendNet') },
  { value: 'refund' as const, label: t('payment.admin.trendRefund') },
  { value: 'count' as const, label: t('payment.admin.trendOrders') },
])
const currencyOptions = computed(() => {
  const selected = metric.value
  if (selected === 'count') return []
  const currencies = props.data.flatMap(day => Object.keys(day[selected] || {}))
  return [...new Set(currencies)].sort().map(value => ({ value, label: value }))
})
const currency = computed(() => currencyOptions.value.some(item => item.value === chosenCurrency.value)
  ? chosenCurrency.value : currencyOptions.value[0]?.value)
const chartData = computed(() => {
  const selected = metric.value
  const unit = currency.value
  const count = selected === 'count'
  const values = props.data.map(day => count ? day.count : unit ? day[selected]?.[unit] : undefined)
  if (count ? !values.some(Boolean) : !values.some(value => value !== undefined)) return null
  return {
    labels: props.data.map(day => day.date),
    datasets: [{
      label: count ? t('payment.admin.paidOrders') : unit,
      data: values.map(value => value ?? 0),
      borderColor: theme.value.line,
      backgroundColor: theme.value.fill,
      fill: true,
      pointRadius: props.data.length <= 14 ? 2 : 0,
      pointHoverRadius: 4,
      borderWidth: 2,
    }],
  }
})

const options = computed<ChartOptions<'line'>>(() => ({
  responsive: true, maintainAspectRatio: false,
  interaction: { mode: 'index', intersect: false },
  scales: {
    x: {
      grid: { display: false },
      ticks: {
        maxTicksLimit: 8, maxRotation: 0, color: theme.value.text, font: theme.value.labelFont,
        callback: value => props.data[Number(value)]?.date.slice(5),
      },
    },
    y: {
      beginAtZero: true, grid: { color: theme.value.grid },
      ticks: { color: theme.value.text, font: theme.value.labelFont, ...(metric.value === 'count' ? { precision: 0 } : {}) },
    },
  },
  plugins: {
    legend: { display: false },
    tooltip: {
      titleFont: theme.value.labelFont, bodyFont: theme.value.labelFont,
      callbacks: {
        label: context => {
          const value = context.parsed.y ?? 0
          if (metric.value === 'count' || !currency.value) {
            return t('payment.admin.paidOrdersCount', { count: value.toLocaleString(locale.value) })
          }
          return new Intl.NumberFormat(locale.value, { style: 'currency', currency: currency.value }).format(value)
        },
      },
    },
  },
}))

function selectMetric(value: string | number) {
  const option = metrics.value.find(item => item.value === value)
  if (option) metric.value = option.value
}
</script>

<template>
  <AntCard size="small" class="payment-trend">
    <div class="payment-trend-toolbar">
      <h2>{{ t('payment.admin.paymentTrend') }}</h2>
      <div class="payment-trend-controls">
        <AntSegmented :value="metric" :options="metrics" :aria-label="t('payment.admin.paymentTrend')" @change="selectMetric" />
        <AntSelect v-if="currencyOptions.length > 1" :value="currency" :options="currencyOptions"
          class="payment-trend-currency" :aria-label="t('payment.admin.currencyLabel')" @change="chosenCurrency = String($event)" />
        <span v-else-if="currency" class="payment-trend-single-currency">{{ currency }}</span>
      </div>
    </div>
    <div class="payment-trend-plot">
      <Line v-if="chartData" :data="chartData" :options="options" :aria-label="t('payment.admin.paymentTrend')" />
      <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('payment.admin.noData')" />
    </div>
  </AntCard>
</template>

<style scoped>
.payment-trend-toolbar, .payment-trend-controls { display: flex; min-width: 0; align-items: center; flex-wrap: wrap; gap: 8px; }
.payment-trend-toolbar { justify-content: space-between; margin-block-end: 10px; }
.payment-trend-toolbar h2 { margin: 0; color: var(--ikun-text); font-size: var(--payment-overview-heading); line-height: 32px; }
.payment-trend-controls .ant-segmented { max-width: 100%; }
.payment-trend-currency { width: 78px; }
.payment-trend-single-currency { padding-inline: 4px; color: var(--ikun-muted); }
.payment-trend-plot { position: relative; height: 216px; min-width: 0; align-content: center; }
.payment-trend-plot :deep(canvas) { max-width: 100%; }
</style>
