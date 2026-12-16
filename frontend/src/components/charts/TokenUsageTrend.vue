<template>
  <AntCard size="small" class="usage-surface usage-chart-card" :body-style="{ padding: '12px 14px 14px' }">
    <template #title><h3 class="usage-chart-heading text-gray-900 dark:text-white">{{ t('dashboard.usageTrend') }}</h3></template>
    <template #extra>
      <div class="usage-trend-controls">
        <AntSegmented size="small" class="ikun-page-switcher usage-chart-switch" :value="metric" :options="metricOptions"
          role="group" :aria-label="t('dashboard.usageTrend')" @update:value="setMetric" />
        <AntSegmented v-if="granularity" size="small" class="ikun-page-switcher usage-chart-switch"
          :value="granularity" :options="granularityOptions" role="group" :aria-label="t('dashboard.granularity')"
          @update:value="setGranularity" />
      </div>
    </template>
    <AntSpin :spinning="Boolean(loading)">
      <div v-if="chartData" class="usage-trend-plot">
        <Line :data="chartData" :options="lineOptions" />
      </div>
      <div v-else class="usage-trend-plot usage-chart-empty">
        <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.dashboard.noDataAvailable')" />
      </div>
    </AntSpin>
  </AntCard>
</template>

<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntCard from 'ant-design-vue/es/card'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSpin from 'ant-design-vue/es/spin'
import AntEmpty from 'ant-design-vue/es/empty'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler
} from '@/utils/siteChart'
import type { TooltipItem } from '@/utils/siteChart'
import { Line } from 'vue-chartjs'
import type { TrendDataPoint } from '@/types'
import { getUsageCacheHitRate } from '@/utils/formatters'
import { getConsoleFontFamily } from '@/utils/consoleTypography'
import { formatTrendBucket } from '@/components/dashboard/formatTrendBucket'

ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler
)

const { t } = useI18n()

const props = defineProps<{
  trendData: TrendDataPoint[]
  loading?: boolean
  granularity?: 'day' | 'hour'
}>()
const emit = defineEmits<{ granularityChange: [value: 'day' | 'hour'] }>()

const root = document.documentElement
const isDarkMode = shallowRef(root.classList.contains('dark'))
useMutationObserver(root, () => { isDarkMode.value = root.classList.contains('dark') }, { attributes: true, attributeFilter: ['class'] })
const fontFamily = getConsoleFontFamily()

type Metric = 'tokens' | 'requests' | 'cost'
const metric = shallowRef<Metric>('tokens')
const metricOptions = computed(() => [
  { value: 'tokens', label: t('usage.tokens') },
  { value: 'requests', label: t('dashboard.requests') },
  { value: 'cost', label: t('usage.cost') },
])
const granularityOptions = computed(() => [
  { value: 'hour', label: t('dashboard.hour') },
  { value: 'day', label: t('dashboard.day') },
])
function setMetric(value: unknown) {
  if (value === 'tokens' || value === 'requests' || value === 'cost') metric.value = value
}

function setGranularity(value: unknown) {
  if (value === 'day' || value === 'hour') emit('granularityChange', value)
}

const chartColors = computed(() => ({
  text: isDarkMode.value ? '#e5e7eb' : '#374151',
  grid: isDarkMode.value ? '#374151' : '#e5e7eb',
  input: '#3b82f6',
  output: '#10b981',
  cacheCreation: '#f59e0b',
  cacheRead: '#06b6d4',
  cacheHitRate: '#8b5cf6'
}))

const chartData = computed(() => {
  if (!props.trendData?.length) return null
  const labels = props.trendData.map(point => formatTrendBucket(point.date))
  if (metric.value !== 'tokens') {
    const showCost = metric.value === 'cost'
    return {
      labels,
      datasets: [{
        label: t(showCost ? 'dashboard.actual' : 'dashboard.requests'),
        data: props.trendData.map(point => showCost ? point.actual_cost : point.requests),
        borderColor: showCost ? chartColors.value.output : chartColors.value.input,
        backgroundColor: `${showCost ? chartColors.value.output : chartColors.value.input}20`,
        fill: true,
        tension: 0.3,
        yAxisID: 'y',
      }],
    }
  }

  return {
    labels,
    datasets: [
      {
        label: t('dashboard.input'),
        data: props.trendData.map((d) => d.input_tokens),
        borderColor: chartColors.value.input,
        backgroundColor: `${chartColors.value.input}20`,
        fill: true,
        tension: 0.3
      },
      {
        label: t('dashboard.output'),
        data: props.trendData.map((d) => d.output_tokens),
        borderColor: chartColors.value.output,
        backgroundColor: `${chartColors.value.output}20`,
        fill: true,
        tension: 0.3
      },
      {
        label: t('usage.cacheCreationTokensLabel'),
        data: props.trendData.map((d) => d.cache_creation_tokens),
        borderColor: chartColors.value.cacheCreation,
        backgroundColor: `${chartColors.value.cacheCreation}20`,
        fill: true,
        tension: 0.3
      },
      {
        label: t('usage.cacheReadTokensLabel'),
        data: props.trendData.map((d) => d.cache_read_tokens),
        borderColor: chartColors.value.cacheRead,
        backgroundColor: `${chartColors.value.cacheRead}20`,
        fill: true,
        tension: 0.3
      },
      {
        label: t('usage.cacheHitRate'),
        data: props.trendData.map(point => getUsageCacheHitRate(point) ?? 0),
        borderColor: chartColors.value.cacheHitRate,
        backgroundColor: `${chartColors.value.cacheHitRate}20`,
        borderDash: [5, 5],
        fill: false,
        tension: 0.3,
        yAxisID: 'yPercent'
      }
    ]
  }
})

const lineOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  interaction: {
    intersect: false,
    mode: 'index' as const
  },
  plugins: {
    legend: {
      display: metric.value === 'tokens',
      position: 'top' as const,
      labels: {
        color: chartColors.value.text,
        usePointStyle: true,
        pointStyle: 'line' as const,
        pointStyleWidth: 25,
        boxWidth: 25,
        boxHeight: 10,
        padding: 12,
        generateLabels: (chart: ChartJS) => ChartJS.defaults.plugins.legend.labels.generateLabels(chart).map((item) => {
          const dataset = item.datasetIndex == null ? undefined : chart.data.datasets[item.datasetIndex]
          const dash = dataset && 'borderDash' in dataset ? dataset.borderDash : undefined
          return {
            ...item,
            strokeStyle: typeof dataset?.borderColor === 'string' ? dataset.borderColor : item.strokeStyle,
            lineWidth: typeof dataset?.borderWidth === 'number' ? dataset.borderWidth : 2,
            lineDash: Array.isArray(dash) ? dash.filter((value): value is number => typeof value === 'number') : [],
          }
        }),
        font: {
          size: 13, family: fontFamily,
        }
      }
    },
    tooltip: {
      callbacks: {
        title: (items: TooltipItem<'line'>[]) => {
          const item = items[0]
          return item ? props.trendData[item.dataIndex]?.date ?? '' : ''
        },
        label: (context: any) => {
          if (context.dataset.yAxisID === 'yPercent') {
            return `${context.dataset.label}: ${context.raw.toFixed(1)}%`
          }
          const value = metric.value === 'cost' ? `$${formatCost(context.raw)}` : formatTokens(context.raw)
          return `${context.dataset.label}: ${value}`
        },
        footer: (tooltipItems: any) => {
          const dataIndex = tooltipItems[0]?.dataIndex
          if (dataIndex !== undefined && props.trendData[dataIndex]) {
            const data = props.trendData[dataIndex]
            return metric.value === 'cost'
              ? `${t('dashboard.standard')}: $${formatCost(data.cost)}`
              : `${t('dashboard.actual')}: $${formatCost(data.actual_cost)} | ${t('dashboard.standard')}: $${formatCost(data.cost)}`
          }
          return ''
        }
      }
    }
  },
  scales: {
    x: {
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        maxTicksLimit: 7,
        maxRotation: 0,
        font: { size: 13, family: fontFamily }
      }
    },
    y: {
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        font: { size: 13, family: fontFamily },
        callback: (value: string | number) => metric.value === 'cost' ? `$${formatCost(Number(value))}` : formatTokens(Number(value))
      }
    },
    yPercent: {
      display: metric.value === 'tokens',
      position: 'right' as const,
      min: 0,
      max: 100,
      grid: {
        drawOnChartArea: false
      },
      ticks: {
        color: chartColors.value.cacheHitRate,
        font: { size: 13, family: fontFamily },
        callback: (value: string | number) => `${value}%`
      }
    }
  }
}))

const formatTokens = (value: number): string => {
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const formatCost = (value: number): string => {
  if (value >= 1000) {
    return (value / 1000).toFixed(2) + 'K'
  } else if (value >= 1) {
    return value.toFixed(2)
  } else if (value >= 0.01) {
    return value.toFixed(3)
  }
  return value.toFixed(4)
}
</script>

<style scoped>
.usage-trend-controls { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.usage-trend-plot { height: clamp(218px, 24cqw, 260px); min-width: 0; }
</style>
