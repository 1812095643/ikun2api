<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntCard from 'ant-design-vue/es/card'
import AntEmpty from 'ant-design-vue/es/empty'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Filler, Legend } from '@/utils/siteChart'
import { Line } from 'vue-chartjs'
import type { ChartOptions } from 'chart.js'
import { usePaymentChartTheme } from '@/components/admin/payment/usePaymentChartTheme'
import { affiliatesAPI as api, type AffiliateRecordsScope, type AffiliateTrends as AffiliateTrendSet } from '@/api/admin/affiliates'
import { extractApiErrorMessage } from '@/utils/apiError'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Filler, Legend)

const props = defineProps<{ scope: AffiliateRecordsScope; revision: number }>()
const { t, locale } = useI18n()
const theme = usePaymentChartTheme()
const trends = shallowRef<AffiliateTrendSet>()
const loading = shallowRef(true)
const error = shallowRef('')

const invitationsData = computed(() => {
  const data = trends.value
  if (!data?.points.length || !data.points.some(point => point.invitations || point.first_recharge)) return null
  return {
    labels: data.points.map(point => point.date),
    datasets: [
      {
        label: t('admin.affiliates.trends.invitations'),
        data: data.points.map(point => point.invitations),
        borderColor: theme.value.line, backgroundColor: theme.value.fill,
        fill: true, tension: 0.25, pointRadius: data.points.length <= 24 ? 2 : 0, pointHoverRadius: 4,
      },
      {
        label: t('admin.affiliates.trends.firstRecharge'),
        data: data.points.map(point => point.first_recharge),
        borderColor: '#d58a35', backgroundColor: 'rgba(213,138,53,0.08)',
        fill: false, tension: 0.2, pointRadius: data.points.length <= 24 ? 2 : 0, pointHoverRadius: 4,
      },
    ],
  }
})

const fundsData = computed(() => {
  const data = trends.value
  if (!data?.points.length || !data.points.some(point => point.net_rebate || point.transfer || point.withdraw)) return null
  return {
    labels: data.points.map(point => point.date),
    datasets: [
      {
        label: t('admin.affiliates.trends.netRebate'),
        data: data.points.map(point => point.net_rebate),
        borderColor: theme.value.line, backgroundColor: theme.value.fill,
        fill: true, tension: 0.25, pointRadius: data.points.length <= 24 ? 2 : 0, pointHoverRadius: 4,
      },
      {
        label: t('admin.affiliates.trends.transfer'),
        data: data.points.map(point => point.transfer),
        borderColor: '#477eb8', backgroundColor: 'rgba(71,126,184,0.06)',
        fill: false, tension: 0.2, pointRadius: data.points.length <= 24 ? 2 : 0, pointHoverRadius: 4,
      },
      {
        label: t('admin.affiliates.trends.withdraw'),
        data: data.points.map(point => point.withdraw),
        borderColor: '#b87844', backgroundColor: 'transparent',
        fill: false, tension: 0.2, pointRadius: data.points.length <= 24 ? 2 : 0, pointHoverRadius: 4,
      },
    ],
  }
})

const usd = computed(() => new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD' }))
function axisDate(index: number) {
  const current = trends.value
  if (!current) return ''
  const date = current.points[index]?.date
  if (!date) return ''
  return current.bucket === 'year' ? date.slice(0, 4) : current.bucket === 'month' ? date.slice(0, 7) : date.slice(5)
}
function makeChartOptions(isCurrency: boolean): ChartOptions<'line'> {
  return {
  responsive: true, maintainAspectRatio: false, interaction: { mode: 'index', intersect: false },
  scales: {
    x: {
      grid: { display: false },
      ticks: {
        maxTicksLimit: 8, maxRotation: 0, color: theme.value.text, font: theme.value.labelFont,
        callback: value => axisDate(Number(value)),
      },
    },
    y: {
      beginAtZero: true, grid: { color: theme.value.grid },
      ticks: { color: theme.value.text, font: theme.value.labelFont, ...(isCurrency ? {} : { precision: 0 }) },
    },
  },
  plugins: {
    legend: { display: true, position: 'bottom', labels: { boxWidth: 10, boxHeight: 10, color: theme.value.text, font: theme.value.labelFont, usePointStyle: true } },
    tooltip: {
      titleFont: theme.value.labelFont, bodyFont: theme.value.labelFont,
      callbacks: {
        label: ({ parsed, dataset }) => {
          const value = parsed.y ?? 0
          const label = isCurrency ? usd.value.format(value) : t('admin.affiliates.trends.count', { count: value.toLocaleString(locale.value) })
          return dataset.label + ' · ' + label
        },
      },
    },
  },
  }
}
const countOptions = computed(() => makeChartOptions(false))
const fundsOptions = computed(() => makeChartOptions(true))

watch(
  [() => props.scope.start_at, () => props.scope.end_at, () => props.scope.timezone, () => props.scope.user_id, () => props.revision],
  async (_, __, onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    loading.value = true
    trends.value = undefined
    error.value = ''
    try {
      const result = await api.getTrends(props.scope, controller.signal)
      if (!controller.signal.aborted) trends.value = result
    } catch (cause) {
      if (!controller.signal.aborted) {
        trends.value = undefined
        error.value = extractApiErrorMessage(cause, t('admin.affiliates.trends.loadRetry'))
      }
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)
</script>

<template>
  <div class="affiliate-trends" :aria-busy="loading">
    <AntAlert v-if="error" type="warning" show-icon :message="error" />
    <div v-else class="affiliate-trend-grid">
      <AntCard size="small" class="affiliate-trend-card">
        <template #title><h3>{{ t('admin.affiliates.trends.growth') }}</h3></template>
        <div class="affiliate-trend-plot">
          <Line v-if="invitationsData" :data="invitationsData" :options="countOptions" :aria-label="t('admin.affiliates.trends.growth')" />
          <AntEmpty v-else-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.affiliates.trends.noActivity')" />
        </div>
      </AntCard>
      <AntCard size="small" class="affiliate-trend-card">
        <template #title><h3>{{ t('admin.affiliates.trends.cashflow') }}</h3></template>
        <div class="affiliate-trend-plot">
          <Line v-if="fundsData" :data="fundsData" :options="fundsOptions" :aria-label="t('admin.affiliates.trends.cashflow')" />
          <AntEmpty v-else-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.affiliates.trends.noActivity')" />
        </div>
      </AntCard>
    </div>
    <p v-if="trends?.default_range" class="affiliate-trends-hint">{{ t('admin.affiliates.trends.defaultRange') }}</p>
  </div>
</template>

<style scoped>
.affiliate-trend-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.affiliate-trend-card { min-width: 0; }
.affiliate-trend-card :deep(.ant-card-head) { min-height: 38px; padding-inline: 12px; }
.affiliate-trend-card :deep(.ant-card-head-title) { padding-block: 8px; }
.affiliate-trend-card h3 { margin: 0; color: var(--ikun-text); font-size: 14px; font-weight: 500; }
.affiliate-trend-card :deep(.ant-card-body) { padding: 8px 12px 10px; }
.affiliate-trend-plot { position: relative; height: 212px; min-width: 0; align-content: center; }
.affiliate-trend-plot :deep(canvas) { max-width: 100%; }
.affiliate-trends-hint { margin: 6px 0 0; color: var(--ikun-muted); font-size: 13px; }
@media (max-width: 860px) { .affiliate-trend-grid { grid-template-columns: minmax(0, 1fr); } }
</style>
