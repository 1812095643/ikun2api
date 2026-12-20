<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntEmpty from 'ant-design-vue/es/empty'
import { Line } from 'vue-chartjs'
import { Chart as ChartJS, CategoryScale, Legend, LinearScale, LineElement, PointElement, Tooltip, type ChartOptions } from '@/utils/siteChart'
import type { BusinessReportTrendPoint } from '@/api/admin/businessReport'

const props = defineProps<{ points: BusinessReportTrendPoint[] }>()
const { t, locale } = useI18n()
ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend)

const root = document.documentElement
const dark = shallowRef(root.classList.contains('dark'))
useMutationObserver(root, () => { dark.value = root.classList.contains('dark') }, {
  attributes: true, attributeFilter: ['class'],
})
const amount = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 6 }))
const hasValues = computed(() => props.points.some(p => p.revenue !== 0 || p.cost !== 0))
const series = [
  { key: 'revenue', label: 'revenue', light: '#3264a9', dark: '#7baaff' },
  { key: 'cost', label: 'totalCost', light: '#a06835', dark: '#e7ac6f' },
  { key: 'profit', label: 'profit', light: '#278064', dark: '#63c8a1' },
] as const
const data = computed(() => ({
  labels: props.points.map(p => p.date.slice(5)),
  datasets: series.map(item => ({
    label: t(`admin.businessReport.${item.label}`),
    data: props.points.map(p => p[item.key]),
    borderColor: dark.value ? item.dark : item.light,
    backgroundColor: dark.value ? item.dark : item.light,
    pointRadius: props.points.length === 1 ? 3 : 0,
    borderWidth: 2,
    borderDash: item.key === 'cost' ? [5, 3] : [],
    tension: 0.22,
  })),
}))
const options = computed<ChartOptions<'line'>>(() => ({
  responsive: true,
  maintainAspectRatio: false,
  animation: false,
  interaction: { intersect: false, mode: 'index' },
  plugins: {
    legend: { align: 'end', labels: { color: dark.value ? '#b9c0ca' : '#59636e', usePointStyle: true, boxWidth: 8, boxHeight: 8, padding: 14, font: { size: 13 } } },
    tooltip: { callbacks: { label: item => `${item.dataset.label}: ${amount.value.format(item.parsed.y ?? 0)}` } },
  },
  scales: {
    x: { grid: { display: false }, ticks: { color: dark.value ? '#9da7b3' : '#66717c', maxTicksLimit: 12, maxRotation: 0 } },
    y: { beginAtZero: true, grid: { color: dark.value ? '#35404a' : '#e8ebee' }, ticks: {
      color: dark.value ? '#9da7b3' : '#66717c', callback: value => amount.value.format(Number(value)),
    } },
  },
}))
</script>

<template>
  <div class="business-trend">
    <Line v-if="hasValues" :data="data" :options="options" role="img" :aria-label="t('admin.businessReport.trend')" />
    <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.businessReport.empty')" />
  </div>
</template>

<style scoped>
.business-trend { position: relative; display: grid; align-items: center; min-width: 0; min-height: 0; }
</style>
