<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntEmpty from 'ant-design-vue/es/empty'
import { Chart } from 'vue-chartjs'
import {
  Chart as ChartJS, BarController, BarElement, CategoryScale, Legend, LinearScale,
  LineController, LineElement, PointElement, Tooltip, type ChartData, type ChartOptions,
} from '@/utils/siteChart'
import type { BusinessReportTrendPoint } from '@/api/admin/businessReport'

const props = defineProps<{ points: BusinessReportTrendPoint[] }>()
const { t, locale } = useI18n()
type TrendChart = 'bar' | 'line'
ChartJS.register(BarController, BarElement, CategoryScale, Legend, LinearScale, LineController, LineElement, PointElement, Tooltip)

const root = document.documentElement
const dark = shallowRef(root.classList.contains('dark'))
useMutationObserver(root, () => { dark.value = root.classList.contains('dark') }, {
  attributes: true, attributeFilter: ['class'],
})
const amount = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 6 }))
const hasValues = computed(() => props.points.some(p => p.revenue !== 0 || p.cost !== 0 || p.profit !== 0))
const colors = computed(() => dark.value
  ? { revenue: '#7ea7d7', cost: '#d59b5e', profit: '#78d1a9', label: '#c4cbd3', grid: '#32363b', zero: '#555e67' }
  : { revenue: '#517fae', cost: '#b67c39', profit: '#197557', label: '#505962', grid: '#e7ebef', zero: '#b9c3ce' })
const labels = (key: string) => t(`admin.businessReport.${key}`)
const data = computed<ChartData<TrendChart, number[], string>>(() => ({
  labels: props.points.map(p => p.date.slice(5)),
  datasets: [
    ...(['revenue', 'cost'] as const).map(key => ({
      type: 'bar' as const,
      label: labels(key === 'cost' ? 'totalCost' : 'revenue'),
      data: props.points.map(point => point[key]),
      backgroundColor: colors.value[key],
      borderRadius: 2,
      maxBarThickness: 15,
      order: 1,
    })),
    {
      type: 'line',
      label: labels('profit'),
      data: props.points.map(point => point.profit),
      borderColor: colors.value.profit,
      backgroundColor: colors.value.profit,
      pointRadius: props.points.length === 1 ? 3 : 0,
      pointHoverRadius: 4,
      borderWidth: 2,
      order: 0,
    },
  ],
}))
const options = computed<ChartOptions<TrendChart>>(() => ({
  responsive: true,
  maintainAspectRatio: false,
  animation: false,
  interaction: { intersect: false, mode: 'index' },
  plugins: {
    legend: { align: 'start', labels: {
      sort: (a, b) => (a.datasetIndex ?? 0) - (b.datasetIndex ?? 0),
      color: colors.value.label, boxWidth: 11, boxHeight: 7, padding: 12, font: { size: 12 },
    } },
    tooltip: {
      itemSort: (a, b) => a.datasetIndex - b.datasetIndex,
      callbacks: {
        title: items => props.points[items[0]?.dataIndex]?.date ?? '',
        label: item => `${item.dataset.label}: ${amount.value.format(item.parsed.y ?? 0)} ${labels('unit')}`,
      },
    },
  },
  scales: {
    x: { offset: true, border: { display: false }, grid: { display: false }, ticks: {
      color: colors.value.label, font: { size: 11 }, maxTicksLimit: 8, maxRotation: 0,
    } },
    y: { beginAtZero: true, border: { display: false }, grid: { color: context => context.tick.value === 0 ? colors.value.zero : colors.value.grid }, ticks: {
      color: colors.value.label, font: { size: 11 }, maxTicksLimit: 6, callback: value => amount.value.format(Number(value)),
    } },
  },
}))
</script>

<template>
  <div class="business-trend">
    <Chart v-if="hasValues" type="bar" :data="data" :options="options" role="img" :aria-label="labels('trend')" />
    <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="labels('empty')" />
  </div>
</template>

<style scoped>
.business-trend { position: relative; display: grid; align-items: center; min-width: 0; min-height: 0; }
</style>
