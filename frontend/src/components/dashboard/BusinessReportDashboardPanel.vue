<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { ArrowRightOutlined, CalendarOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import dayjs from 'dayjs'
import BusinessReportTrend from '@/components/admin/finance/BusinessReportTrend.vue'
import { businessReportAPI, type BusinessReportOverview } from '@/api/admin/businessReport'

const { t, locale } = useI18n()
const report = shallowRef<BusinessReportOverview>()
const loading = shallowRef(true)
const failed = shallowRef(false)
const labels = (key: string) => t(`admin.businessReport.${key}`)
const openDetail = computed(() => ({ name: 'AdminBusinessReport', query: report.value ? {
  start_date: report.value.start_date, end_date: report.value.end_date,
} : {} }))
const format = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 4 }))
const exactFormat = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 6 }))
const margin = computed(() => report.value?.profit_margin == null ? null : new Intl.NumberFormat(locale.value, {
  style: 'percent', maximumFractionDigits: 2,
}).format(report.value.profit_margin / 100))
const metrics = computed(() => {
  const data = report.value
  return data ? [
    { label: 'profit', value: data.profit },
    { label: 'revenue', value: data.revenue },
    { label: 'totalCost', value: data.total_cost },
    { label: 'selfUseCost', value: data.self_use_cost },
  ] : []
})
const costParts = computed(() => {
  const data = report.value
  if (!data) return []
  const parts = [
    { label: 'usageCost', value: data.usage_cost, tone: 'usage' },
    { label: 'accountPurchaseCost', value: data.account_purchase_cost, tone: 'accounts' },
    { label: 'proxyPurchaseCost', value: data.proxy_purchase_cost, tone: 'proxies' },
    { label: 'operatingCost', value: data.operating_cost, tone: 'expenses' },
  ]
  const total = parts.reduce((sum, item) => sum + Math.max(0, item.value), 0)
  return parts.map(item => ({ ...item, share: total ? Math.max(0, item.value) / total : 0 }))
})
const activeParts = computed(() => costParts.value.filter(item => item.share > 0))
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
  <section class="dash-section business-report-dashboard" aria-labelledby="business-report-dashboard-title" :aria-busy="loading">
    <header class="dash-section-head">
      <div class="business-report-dashboard__heading">
        <h2 id="business-report-dashboard-title">{{ labels('dashboardTitle') }}</h2>
        <span class="business-report-dashboard__period" :title="report ? `${report.start_date} – ${report.end_date}` : undefined">
          <CalendarOutlined aria-hidden="true" />{{ t('dates.last30Days') }}
        </span>
      </div>
      <RouterLink class="business-report-dashboard__link" :to="openDetail">
        {{ t('nav.businessReport') }}<ArrowRightOutlined aria-hidden="true" />
      </RouterLink>
    </header>
    <div class="dash-panel business-report-dashboard__panel">
      <div v-if="loading" class="business-report-dashboard__state" role="status">{{ t('common.loading') }}</div>
      <div v-else-if="failed || !report" class="business-report-dashboard__state" role="status">
        <span>{{ labels('loadFailed') }}</span>
        <AntButton size="small" @click="load">{{ t('common.tryAgain') }}</AntButton>
      </div>
      <template v-else>
        <dl class="business-report-dashboard__metrics">
          <div v-for="item in metrics" :key="item.label" class="business-report-dashboard__metric"
            :class="{ 'is-profit': item.label === 'profit', 'is-positive': item.label === 'profit' && item.value > 0, 'is-negative': item.label === 'profit' && item.value < 0 }">
            <dt>
              {{ labels(item.label) }}
              <span v-if="item.label === 'profit' && margin !== null" class="business-report-dashboard__margin">{{ labels('margin') }} {{ margin }}</span>
            </dt>
            <dd :title="exactFormat.format(item.value)">
              <span>{{ format.format(item.value) }}</span><small>{{ labels('unit') }}</small>
            </dd>
          </div>
        </dl>

        <div class="business-report-dashboard__analysis">
          <div class="business-report-dashboard__plot">
            <h3>{{ labels('trend') }}</h3>
            <BusinessReportTrend class="business-report-dashboard__chart" :points="report.trend" />
          </div>
          <div class="business-report-dashboard__costs">
            <h3>{{ labels('costBreakdown') }}</h3>
            <div class="business-report-dashboard__bar" aria-hidden="true">
              <span v-for="item in activeParts" :key="item.label" :data-tone="item.tone" :style="{ flexGrow: item.share }" />
            </div>
            <dl class="business-report-dashboard__cost-list">
              <div v-for="item in costParts" :key="item.label">
                <dt><span class="business-report-dashboard__cost-dot" :data-tone="item.tone" aria-hidden="true" />{{ labels(item.label) }}</dt>
                <dd :title="exactFormat.format(item.value) + ' ' + labels('unit')">{{ format.format(item.value) }}</dd>
              </div>
            </dl>
          </div>
        </div>
      </template>
    </div>
  </section>
</template>

<style scoped>
.business-report-dashboard {
  --report-usage-tone: #b67835;
  --report-accounts-tone: #557fa4;
  --report-proxies-tone: #7f74a4;
  --report-expenses-tone: #647f73;
}
:global(html.dark .business-report-dashboard) {
  --report-usage-tone: #d99a57;
  --report-accounts-tone: #8ab1d9;
  --report-proxies-tone: #a99bcc;
  --report-expenses-tone: #88aa9a;
}
.business-report-dashboard__heading, .business-report-dashboard__period, .business-report-dashboard__link {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}
.business-report-dashboard__heading { gap: 10px; }
.business-report-dashboard__period {
  padding: 3px 8px;
  border-radius: 6px;
  background: var(--dash-fill);
  color: var(--dash-muted);
  font-size: var(--ikun-text-xs, 13px);
  white-space: nowrap;
}
.business-report-dashboard__link { min-height: 32px; padding-inline: 8px; border-radius: 6px; color: var(--dash-accent); }
.business-report-dashboard__link:hover { background: var(--dash-accent-fill); }
.business-report-dashboard__link:focus-visible { outline: 2px solid var(--dash-accent); outline-offset: 2px; }
.business-report-dashboard__panel { padding: clamp(13px, 2cqw, 21px); }
.business-report-dashboard__metrics {
  display: grid;
  grid-template-columns: minmax(0, 1.22fr) repeat(3, minmax(0, 1fr));
  align-items: stretch;
  margin: 0;
  gap: 5px;
}
.business-report-dashboard__metric { display: grid; align-content: center; min-width: 0; gap: 5px; padding: 11px 12px; }
.business-report-dashboard__metric.is-profit {
  --profit-color: var(--dash-text);
  border-radius: 7px;
  background: var(--dash-fill);
}
.business-report-dashboard__metric.is-positive { --profit-color: var(--dash-positive); }
.business-report-dashboard__metric.is-negative { --profit-color: var(--dash-critical); }
.business-report-dashboard__metric:is(.is-positive, .is-negative) {
  background: color-mix(in srgb, var(--profit-color) 9%, var(--dash-panel));
}
.business-report-dashboard__metric dt, .business-report-dashboard__metric dd { display: flex; flex-wrap: wrap; align-items: baseline; gap: 3px 7px; }
.business-report-dashboard__metric dt, .business-report-dashboard__margin, .business-report-dashboard__metric small {
  color: var(--dash-muted);
  font-size: var(--ikun-text-xs, 13px);
}
.business-report-dashboard__metric dd {
  margin: 0;
  color: var(--profit-color, var(--dash-text));
  font-size: clamp(18px, 2.24cqw, 25px);
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
  overflow-wrap: anywhere;
}
.business-report-dashboard__margin { font-size: 12px; }
.business-report-dashboard__metric small { font-size: 11px; }
.business-report-dashboard__analysis {
  display: grid;
  grid-template-columns: minmax(0, 2.45fr) minmax(218px, 1fr);
  gap: clamp(14px, 2.1cqw, 23px);
  margin-block-start: 16px;
  padding-block-start: 15px;
  border-block-start: 1px solid var(--dash-border);
}
.business-report-dashboard__analysis h3 { margin: 0 0 8px; font-size: 14px; font-weight: 550; line-height: 22px; }
.business-report-dashboard__plot { min-width: 0; }
.business-report-dashboard__chart { height: clamp(222px, 26cqw, 278px); }
.business-report-dashboard__costs { min-width: 0; padding-inline-start: clamp(14px, 2.1cqw, 23px); border-inline-start: 1px solid var(--dash-border); }
.business-report-dashboard__bar { display: flex; overflow: hidden; height: 8px; gap: 2px; margin: 17px 0 10px; border-radius: 99px; background: var(--dash-fill); }
.business-report-dashboard__bar > span { min-width: 0; flex-basis: 0; background: var(--cost-tone); }
.business-report-dashboard__cost-dot { height: 8px; width: 8px; flex-shrink: 0; border-radius: 50%; background: var(--cost-tone); }
[data-tone='usage'] { --cost-tone: var(--report-usage-tone); }
[data-tone='accounts'] { --cost-tone: var(--report-accounts-tone); }
[data-tone='proxies'] { --cost-tone: var(--report-proxies-tone); }
[data-tone='expenses'] { --cost-tone: var(--report-expenses-tone); }
.business-report-dashboard__cost-list { margin: 0; font-size: var(--ikun-text-xs, 13px); }
.business-report-dashboard__cost-list > div { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; padding-block: 9px; }
.business-report-dashboard__cost-list > div + div { border-block-start: 1px solid var(--dash-border); }
.business-report-dashboard__cost-list dt { display: flex; align-items: center; gap: 7px; color: var(--dash-muted); }
.business-report-dashboard__cost-list dd { min-width: 0; margin: 0; text-align: end; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.business-report-dashboard__state { display: flex; min-height: 130px; align-items: center; justify-content: center; gap: 12px; color: var(--dash-muted); }
@container (max-width: 690px) {
  .business-report-dashboard__analysis { grid-template-columns: minmax(0, 1fr); }
  .business-report-dashboard__costs { padding-block-start: 14px; padding-inline-start: 0; border-block-start: 1px solid var(--dash-border); border-inline-start: 0; }
}
@container (max-width: 640px) {
  .business-report-dashboard__metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
