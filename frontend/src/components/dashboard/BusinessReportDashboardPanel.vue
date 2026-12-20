<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRightOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import dayjs from 'dayjs'
import BusinessReportTrend from '@/components/admin/finance/BusinessReportTrend.vue'
import { businessReportAPI, type BusinessReportOverview } from '@/api/admin/businessReport'

const { t, locale } = useI18n()
const report = shallowRef<BusinessReportOverview>()
const loading = shallowRef(true)
const failed = shallowRef(false)
const openDetail = computed(() => ({ name: 'AdminBusinessReport', query: report.value ? {
  start_date: report.value.start_date, end_date: report.value.end_date,
} : {} }))
const format = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 4 }))
const metrics = computed(() => {
  const data = report.value
  return data ? [
    { label: 'revenue', value: data.revenue },
    { label: 'totalCost', value: data.total_cost },
    { label: 'profit', value: data.profit },
    { label: 'selfUseCost', value: data.self_use_cost },
  ] : []
})
let controller: AbortController | undefined

async function load() {
  controller?.abort()
  const current = new AbortController()
  controller = current
  const today = dayjs()
  loading.value = true
  failed.value = false
  try {
    const data = await businessReportAPI.getOverview({
      start_date: today.subtract(29, 'day').format('YYYY-MM-DD'),
      end_date: today.format('YYYY-MM-DD'),
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC',
    }, current.signal)
    if (!current.signal.aborted) report.value = data
  } catch {
    if (!current.signal.aborted) failed.value = true
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}
onMounted(() => void load())
onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <div class="dash-panel business-report-dashboard" :aria-busy="loading">
    <header class="dash-panel-head business-report-dashboard__head">
      <h3 id="business-report-dashboard-title">{{ t('admin.businessReport.dashboardTitle') }}</h3>
      <span>{{ t('dates.last30Days') }}</span>
      <RouterLink v-slot="{ href, navigate }" :to="openDetail" custom>
        <AntButton type="link" :href="href" @click="navigate">
          {{ t('nav.businessReport') }} <ArrowRightOutlined />
        </AntButton>
      </RouterLink>
    </header>
    <div v-if="loading" class="business-report-dashboard__state" role="status">{{ t('common.loading') }}</div>
    <div v-else-if="failed || !report" class="business-report-dashboard__state" role="status">
      <span>{{ t('admin.businessReport.loadFailed') }}</span>
      <AntButton size="small" @click="load">{{ t('common.tryAgain') }}</AntButton>
    </div>
    <template v-else>
      <dl class="business-report-dashboard__metrics">
        <div v-for="item in metrics" :key="item.label" class="business-report-dashboard__metric">
          <dt>{{ t('admin.businessReport.' + item.label) }}</dt>
          <dd :class="{ 'is-negative': item.label === 'profit' && item.value < 0 }">
            {{ format.format(item.value) }} <small>{{ t('admin.businessReport.unit') }}</small>
          </dd>
        </div>
      </dl>
      <BusinessReportTrend class="business-report-dashboard__chart" :points="report.trend" />
    </template>
  </div>
</template>

<style scoped>
.business-report-dashboard { min-width: 0; }
.business-report-dashboard__head { display: flex; align-items: center; justify-content: flex-start; gap: 12px; flex-wrap: wrap; }
.business-report-dashboard__head span { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.business-report-dashboard__head .ant-btn { margin-inline-start: auto; }
.business-report-dashboard__metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); margin: 0 0 14px; border-block: 1px solid var(--ikun-line); }
.business-report-dashboard__metric { display: grid; min-width: 0; gap: 3px; padding: 10px 12px; }
.business-report-dashboard__metric + .business-report-dashboard__metric { border-inline-start: 1px solid var(--ikun-line); }
.business-report-dashboard__metric dt, .business-report-dashboard__metric small { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.business-report-dashboard__metric dd { margin: 0; font-size: 17px; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.business-report-dashboard__metric dd.is-negative { color: var(--ant-color-error, #c14b42); }
.business-report-dashboard__chart { height: 220px; }
.business-report-dashboard__state { display: flex; min-height: 115px; align-items: center; justify-content: center; gap: 12px; color: var(--ikun-muted); }
@media (max-width: 660px) {
  .business-report-dashboard__metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .business-report-dashboard__metric:nth-child(odd) { border-inline-start: 0; }
  .business-report-dashboard__metric:nth-child(n+3) { border-block-start: 1px solid var(--ikun-line); }
  .business-report-dashboard__chart { height: 190px; }
}
</style>
