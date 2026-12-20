<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntEmpty from 'ant-design-vue/es/empty'
import { Chart as ChartJS, CategoryScale, LinearScale, BarElement, Tooltip } from '@/utils/siteChart'
import { Bar } from 'vue-chartjs'
import type { ChartOptions } from 'chart.js'
import { usePaymentChartTheme } from './usePaymentChartTheme'

ChartJS.register(CategoryScale, LinearScale, BarElement, Tooltip)
const props = defineProps<{ data: { hour: number; count: number }[]; timezone: string }>()
const { t } = useI18n()
const theme = usePaymentChartTheme()
const chartData = computed(() => ({
  labels: props.data.map(item => String(item.hour).padStart(2, '0') + ':00'),
  datasets: [{ label: t('payment.admin.paidOrders'), data: props.data.map(item => item.count),
    backgroundColor: theme.value.line, borderRadius: 3, maxBarThickness: 20 }],
}))
const options = computed<ChartOptions<'bar'>>(() => ({
  responsive: true, maintainAspectRatio: false,
  scales: {
    x: { grid: { display: false }, ticks: { maxTicksLimit: 8, maxRotation: 0, color: theme.value.text, font: theme.value.labelFont } },
    y: { beginAtZero: true, grid: { color: theme.value.grid }, ticks: { precision: 0, color: theme.value.text, font: theme.value.labelFont } },
  },
  plugins: { legend: { display: false }, tooltip: { titleFont: theme.value.labelFont, bodyFont: theme.value.labelFont } },
}))
</script>

<template>
  <div class="payment-hourly">
    <div v-if="data.some(item => item.count > 0)">
      <p class="payment-hourly-timezone">{{ t('payment.admin.timezoneLabel', { timezone }) }}</p>
      <div class="payment-hourly-plot"><Bar :data="chartData" :options="options" :aria-label="t('payment.admin.hourlyPayments')" /></div>
    </div>
    <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('payment.admin.noData')" />
  </div>
</template>

<style scoped>
.payment-hourly { padding: 4px; }
.payment-hourly-timezone { text-align: end; color: var(--ikun-muted); font-size: var(--ikun-text-caption); }
.payment-hourly-plot { position: relative; height: 202px; }
</style>
