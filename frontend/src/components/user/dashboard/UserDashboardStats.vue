<script setup lang="ts">
import { computed } from 'vue'
import { ApiOutlined, ClockCircleOutlined, DatabaseOutlined, WalletOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import type { UserDashboardStats as UserStatsType } from '@/api/usage'
import DashboardMetricStrip from '@/components/dashboard/DashboardMetricStrip.vue'
import DashboardCostMetric from '@/components/dashboard/DashboardCostMetric.vue'
import { formatCompactNumber, formatNumberLocaleString as formatNumber } from '@/utils/format'

const props = defineProps<{ stats: UserStatsType; balance: number; isSimple: boolean }>()
const { t } = useI18n()
const balanceFormat = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const overview = computed(() => {
  const data = props.stats
  const ms = data.average_duration_ms
  const responseTime = ms >= 1000 ? (ms / 1000).toFixed(2) : String(Math.round(ms))
  const total = (value: string) => t('dashboard.countTotal', { value })
  return [
    ...(!props.isSimple ? [{
      label: t('common.availableBalance'),
      value: balanceFormat.format(props.balance),
      icon: WalletOutlined,
      prefix: '$',
      tone: 'balance' as const,
    }] : []),
    {
      label: t('dashboard.todayRequests'), value: formatCompactNumber(data.today_requests),
      detail: total(formatNumber(data.total_requests)), fullValue: formatNumber(data.today_requests), icon: ApiOutlined,
      tone: props.isSimple ? 'accent' as const : undefined,
    },
    {
      label: t('dashboard.todayTokens'), value: formatCompactNumber(data.today_tokens),
      detail: total(formatCompactNumber(data.total_tokens)), fullValue: formatNumber(data.today_tokens), icon: DatabaseOutlined,
    },
    {
      label: t('dashboard.avgResponse'), value: data.total_requests > 0 ? responseTime : '—', icon: ClockCircleOutlined,
      suffix: data.total_requests > 0 ? (ms >= 1000 ? 's' : 'ms') : undefined,
    },
  ]
})
</script>

<template>
  <DashboardMetricStrip class="dash-metrics--with-costs" :class="{ 'dash-metrics--simple': isSimple }"
    :label="t('dashboard.accountOverview')" :items="overview">
    <template #append>
      <DashboardCostMetric today-href="/usage?period=today" :label="t('dashboard.costBreakdown')"
        :today="{ actual: stats.today_actual_cost, standard: stats.today_cost }"
        :total="{ actual: stats.total_actual_cost, standard: stats.total_cost }" />
    </template>
  </DashboardMetricStrip>
  <dl v-if="stats.rpm || stats.tpm" class="dash-overview-detail">
    <dt>{{ t('dashboard.throughput') }}</dt>
    <dd>{{ formatCompactNumber(stats.rpm) }} RPM · {{ formatCompactNumber(stats.tpm) }} TPM</dd>
  </dl>
</template>
