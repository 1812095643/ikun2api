<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import {
  Chart as ChartJS, BarController, BarElement, LineController, CategoryScale, LinearScale,
  PointElement, LineElement, Tooltip, Legend, Filler,
  type ChartData, type ChartOptions, type Plugin, type ScriptableContext
} from 'chart.js'
import { Chart } from 'vue-chartjs'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import DashboardSegmented from './DashboardSegmented.vue'
import { formatTrendBucket } from './formatTrendBucket'
import type { TrendDataPoint } from '@/types'
import { formatCompactNumber, formatCostFixed, formatNumberLocaleString } from '@/utils/format'
import { getConsoleFontFamily } from '@/utils/consoleTypography'

ChartJS.register(BarController, BarElement, LineController, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler)

const METRICS = ['requests', 'total_tokens', 'actual_cost'] as const
type Metric = (typeof METRICS)[number]
type TrendChart = 'bar' | 'line'
const props = defineProps<{ points: TrendDataPoint[]; loading: boolean; failed?: boolean }>()
const { t } = useI18n()
const metric = shallowRef<Metric>('requests')
const root = document.documentElement
const dark = shallowRef(root.classList.contains('dark'))
useMutationObserver(root, () => { dark.value = root.classList.contains('dark') }, {
  attributes: true, attributeFilter: ['class'],
})

const labels: Record<Metric, string> = {
  requests: 'dashboard.requests',
  total_tokens: 'dashboard.tokens',
  actual_cost: 'dashboard.dashboardActual',
}
const metricOptions = computed(() => METRICS.map(value => ({ value, label: t(labels[value]) })))
const tokenFields = [
  { key: 'input_tokens', label: 'dashboard.input', color: '#1677d2', darkColor: '#69b1ff' },
  { key: 'output_tokens', label: 'dashboard.output', color: '#198860', darkColor: '#71c99d' },
  { key: 'cache_creation_tokens', label: 'dashboard.cacheWrite', color: '#c98418', darkColor: '#f4bd70' },
  { key: 'cache_read_tokens', label: 'dashboard.cacheRead', color: '#5470aa', darkColor: '#a3b7f0' },
] as const

const series = computed(() => {
  return props.points.some(point => point.requests > 0 || point.total_tokens > 0 || point.actual_cost !== 0)
    ? props.points
    : []
})

function cacheRate(point: TrendDataPoint): number | null {
  const promptTokens = point.input_tokens + point.cache_creation_tokens + point.cache_read_tokens
  return promptTokens > 0 ? point.cache_read_tokens / promptTokens * 100 : null
}

const values = computed(() => series.value.map(point => point[metric.value]))
const chartType = computed<TrendChart>(() => metric.value === 'requests' ? 'bar' : 'line')
const chartLabel = computed(() => {
  const label = `${t('dashboard.usageTrend')} · ${t(labels[metric.value])}`
  return metric.value === 'total_tokens' ? `${label} / ${t('usage.cacheHitRate')}` : label
})
const palette = computed(() => dark.value ? {
  blue: '#69afff', green: '#68d2a6', cacheRate: '#c4a8f7', text: '#e7edf5', muted: '#a3aab6',
  grid: '#3a3b3e', guide: '#687884', panel: '#1f1f1f', tooltip: '#24262a',
} : {
  blue: '#196bd4', green: '#137f66', cacheRate: '#754bc4', text: '#202936', muted: '#5d6876',
  grid: '#e4e9ef', guide: '#8598af', panel: '#ffffff', tooltip: '#ffffff',
})
const accent = computed(() => metric.value === 'actual_cost' ? palette.value.green : palette.value.blue)

function showValue(value: number | null, compact = false): string {
  if (value === null) return '—'
  if (metric.value === 'actual_cost') {
    if (!compact) return `$${formatCostFixed(value)}`
    return `$${Math.abs(value) >= 1000 ? formatCompactNumber(value) : Number(value.toPrecision(4))}`
  }
  return compact ? formatCompactNumber(value) : formatNumberLocaleString(value)
}

const chartData = computed<ChartData<TrendChart, (number | null)[], string>>(() => {
  const theme = palette.value
  const tone = accent.value
  const dates = series.value.map(point => point.date)
  if (metric.value === 'requests') {
    return { labels: dates, datasets: [{
      label: t(labels.requests),
      data: values.value,
      maxBarThickness: 26,
      barPercentage: .84,
      categoryPercentage: .8,
      borderSkipped: 'bottom',
      borderRadius: 4,
      backgroundColor: (context: ScriptableContext<'bar'>) => context.active ? tone : `${tone}${dark.value ? 'b8' : 'b3'}`,
    }] }
  }
  const isTokens = metric.value === 'total_tokens'
  const base = {
    borderWidth: 2,
    cubicInterpolationMode: 'monotone' as const,
    pointRadius: series.value.length < 10 ? (isTokens ? 2 : 3) : 0,
    pointBackgroundColor: theme.panel,
    pointBorderWidth: 2,
    pointHoverRadius: 5,
    pointHoverBackgroundColor: theme.panel,
    pointHitRadius: 12,
  }
  if (isTokens) {
    return {
      labels: dates,
      datasets: [
        ...tokenFields.map(field => {
          const lineColor = dark.value ? field.darkColor : field.color
          return {
            ...base,
            label: t(field.label),
            data: series.value.map(point => point[field.key]),
            borderColor: lineColor,
            backgroundColor: lineColor,
            fill: false,
          }
        }),
        {
          ...base,
          label: t('usage.cacheHitRate'),
          data: series.value.map(cacheRate),
          borderColor: theme.cacheRate,
          backgroundColor: theme.cacheRate,
          borderDash: [5, 4],
          fill: false,
          yAxisID: 'yPercent',
        },
      ],
    }
  }
  return { labels: dates, datasets: [{
    ...base,
    label: t(labels[metric.value]),
    data: values.value,
    borderColor: tone,
    backgroundColor: ({ chart }: ScriptableContext<'line'>) => {
      const area = chart.chartArea
      if (!area) return `${tone}16`
      const gradient = chart.ctx.createLinearGradient(0, area.top, 0, area.bottom)
      gradient.addColorStop(0, `${tone}32`)
      gradient.addColorStop(1, `${tone}02`)
      return gradient
    },
    fill: 'origin',
  }] }
})

const guide: Plugin<TrendChart> = {
  id: 'dashboard-trend-guide',
  beforeDatasetsDraw(chart) {
    const point = chart.getActiveElements()[0]?.element
    const area = chart.chartArea
    if (!point || !area || point.x < area.left || point.x > area.right) return
    const { ctx } = chart
    ctx.save()
    ctx.strokeStyle = palette.value.guide
    ctx.setLineDash([3, 3])
    ctx.beginPath()
    ctx.moveTo(point.x, area.top)
    ctx.lineTo(point.x, area.bottom)
    ctx.stroke()
    ctx.restore()
  },
}

const options = computed<ChartOptions<TrendChart>>(() => {
  const theme = palette.value
  const selected = metric.value
  const isTokens = selected === 'total_tokens'
  const oneDay = series.value.every(point => point.date.slice(0, 10) === series.value[0]?.date.slice(0, 10))
  return {
    responsive: true,
    maintainAspectRatio: false,
    font: { family: getConsoleFontFamily() },
    animation: false,
    layout: { padding: { top: 3, right: 7 } },
    interaction: { intersect: false, mode: 'index', axis: 'x' },
    plugins: {
      legend: {
        display: isTokens,
        position: 'bottom',
        align: 'start',
        labels: {
          color: theme.muted,
          usePointStyle: true,
          pointStyle: 'circle',
          // 不设 pointStyleWidth，让图表使用圆形路径而不是按宽高分别缩放。
          boxWidth: 11,
          boxHeight: 6,
          padding: 14,
          font: { size: 12 },
        },
      },
      tooltip: {
        backgroundColor: theme.tooltip,
        titleColor: theme.text,
        bodyColor: theme.text,
        footerColor: theme.muted,
        borderColor: theme.grid,
        borderWidth: 1,
        cornerRadius: 8,
        padding: 11,
        titleMarginBottom: 8,
        bodySpacing: 5,
        footerMarginTop: 7,
        usePointStyle: true,
        boxWidth: 8,
        boxHeight: 8,
        boxPadding: 4,
        callbacks: {
          title: items => formatTrendBucket(String(items[0]?.label ?? '')),
          labelPointStyle: () => ({ pointStyle: 'circle', rotation: 0 }),
          labelColor: ({ dataset }) => {
            const swatch = typeof dataset.borderColor === 'string' ? dataset.borderColor : accent.value
            return { borderColor: swatch, backgroundColor: swatch, borderWidth: 0 }
          },
          label: ({ dataset, parsed }) => {
            const value = dataset.yAxisID === 'yPercent' && parsed.y !== null
              ? `${parsed.y.toFixed(1)}%` : showValue(parsed.y)
            return `${dataset.label}  ${value}`
          },
          footer: items => {
            const point = series.value[items[0]?.dataIndex ?? -1]
            return isTokens && point ? `${t('common.total')}  ${showValue(point.total_tokens)}` : ''
          },
        },
      },
    },
    scales: {
      x: {
        offset: selected === 'requests',
        border: { color: theme.grid },
        grid: { display: false },
        ticks: {
          color: theme.muted, autoSkip: true, autoSkipPadding: 14, maxTicksLimit: 7, minRotation: 0, maxRotation: 0,
          padding: 6, callback: value => formatTrendBucket(series.value[Number(value)]?.date ?? '', oneDay),
        },
      },
      y: {
        beginAtZero: true,
        grace: '7%',
        border: { display: false },
        grid: { color: theme.grid, drawTicks: false },
        ticks: {
          color: theme.muted, maxTicksLimit: 5, padding: 8, precision: selected === 'requests' ? 0 : undefined,
          callback: value => showValue(Number(value), true),
        },
      },
      ...(isTokens ? { yPercent: {
        position: 'right' as const,
        min: 0,
        max: 100,
        border: { display: false },
        grid: { display: false },
        ticks: { color: theme.cacheRate, maxTicksLimit: 3, padding: 8, callback: (value: string | number) => `${value}%` },
      } } : {}),
    },
  }
})
</script>

<template>
  <section class="dash-panel dash-trend" :aria-busy="loading">
    <div class="dash-panel-head">
      <h3>{{ t('dashboard.usageTrend') }}</h3>
      <DashboardSegmented v-model="metric" :label="t('dashboard.usageTrend')" :options="metricOptions" />
    </div>
    <div v-if="loading" class="dash-empty"><LoadingSpinner /></div>
    <div v-else-if="failed || !series.length" class="dash-empty" role="status">
      {{ t(failed ? 'dashboard.dataUnavailable' : 'dashboard.noUsagePeriod') }}
    </div>
    <div v-else class="dash-chart" role="img" :aria-label="chartLabel">
      <Chart :key="metric" :type="chartType" :data="chartData" :options="options" :plugins="[guide]" />
    </div>
  </section>
</template>
