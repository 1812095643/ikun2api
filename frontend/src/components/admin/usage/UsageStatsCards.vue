<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiOutlined, ClockCircleOutlined, DatabaseOutlined, DollarOutlined, InfoCircleOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntPopover from 'ant-design-vue/es/popover'
import AntStatistic from 'ant-design-vue/es/statistic'
import type { AdminUsageStatsResponse } from '@/api/admin/usage'
import type { UsageStatsResponse } from '@/types'
import { formatCompactNumber } from '@/utils/format'
import { getUsageCacheHitRate } from '@/utils/formatters'

const props = withDefaults(defineProps<{
  stats: AdminUsageStatsResponse | UsageStatsResponse | null
  loading?: boolean
  showAccountCost?: boolean
  strikeStandardCost?: boolean
}>(), { showAccountCost: true })
const { t } = useI18n()
const totalAccountCost = computed(() => (props.stats as AdminUsageStatsResponse | null)?.total_account_cost ?? null)
const formatTokens = (value: number) => formatCompactNumber(value, { fractionDigits: 2 })
const averageCacheRate = computed(() => {
  if (!props.stats) return null
  return getUsageCacheHitRate({
    input_tokens: props.stats.total_input_tokens,
    cache_creation_tokens: props.stats.total_cache_creation_tokens,
    cache_read_tokens: props.stats.total_cache_read_tokens,
  })
})

const metrics = computed(() => {
  const data = props.stats
  const duration = data?.average_duration_ms ?? 0
  return [
    { key: 'requests', title: t('usage.totalRequests'), icon: ApiOutlined, value: data?.total_requests?.toLocaleString() },
    { key: 'tokens', title: t('usage.totalTokens'), icon: DatabaseOutlined,
      value: data && formatTokens(data.total_tokens), exact: data?.total_tokens?.toLocaleString() },
    { key: 'cost', title: t('usage.totalCost'), icon: DollarOutlined, value: data && (data.total_actual_cost ?? 0).toFixed(4), unit: '$' },
    { key: 'duration', title: t('usage.avgDuration'), icon: ClockCircleOutlined,
      value: data && (duration < 1000 ? duration.toFixed(0) : (duration / 1000).toFixed(2)), unit: duration < 1000 ? 'ms' : 's' },
  ]
})
</script>

<template>
  <div class="usage-metrics">
    <AntCard v-for="metric in metrics" :key="metric.key" class="ikun-metric-card usage-metric"
      :class="{ 'ikun-metric-card--accent': metric.key === 'requests', 'ikun-metric-card--balance': metric.key === 'cost' }"
      size="small" :body-style="{ padding: '14px 16px' }">
      <AntStatistic :loading="Boolean(loading && !stats)" :value="metric.value ?? '—'">
        <template #title>
          <span class="ikun-metric-heading">
            <span class="text-gray-500">{{ metric.title }}</span>
            <span class="ikun-metric-icon" aria-hidden="true"><component :is="metric.icon" /></span>
          </span>
        </template>
        <template #formatter>
          <span class="usage-metric-figure">
            <span class="ikun-metric-number usage-metric-value" :class="{ 'is-actual-cost': metric.key === 'cost' && stats }" :title="metric.exact">
              <span v-if="metric.key === 'cost' && metric.value != null" class="ikun-metric-unit usage-metric-unit">{{ metric.unit }}</span>{{ metric.value ?? '—' }}<span v-if="metric.key === 'duration' && metric.value != null" class="ikun-metric-unit usage-metric-unit">{{ metric.unit }}</span>
            </span>
            <span v-if="metric.key === 'tokens' && stats" class="usage-cache-average">
              {{ t('usage.averageCacheHitRate') }} <strong>{{ averageCacheRate == null ? '—' : `${averageCacheRate.toFixed(1)}%` }}</strong>
            </span>
          </span>
        </template>
      </AntStatistic>
      <template v-if="stats">
        <div v-if="metric.key === 'requests'" class="usage-metric-detail text-gray-400">
          {{ t('usage.inSelectedRange') }}
        </div>
        <div v-else-if="metric.key === 'tokens'" class="usage-metric-detail text-gray-500">
          <span :title="stats.total_input_tokens?.toLocaleString()">{{ t('usage.in') }}: {{ formatTokens(stats.total_input_tokens) }}</span>
          <span :title="stats.total_output_tokens?.toLocaleString()">{{ t('usage.out') }}: {{ formatTokens(stats.total_output_tokens) }}</span>
          <AntPopover trigger="click" placement="bottom" :title="t('usage.cacheBreakdown')">
            <template #content>
              <dl class="usage-cache-breakdown">
                <dt>{{ t('usage.cacheCreationTokensLabel') }}</dt>
                <dd :title="stats.total_cache_creation_tokens?.toLocaleString()">{{ formatTokens(stats.total_cache_creation_tokens) }}</dd>
                <dt>{{ t('usage.cacheReadTokensLabel') }}</dt>
                <dd :title="stats.total_cache_read_tokens?.toLocaleString()">{{ formatTokens(stats.total_cache_read_tokens) }}</dd>
              </dl>
            </template>
            <AntButton type="text" size="small" class="usage-cache-trigger" :aria-label="t('usage.cacheBreakdown')"
              :title="stats.total_cache_tokens?.toLocaleString()">
              <span>{{ t('usage.cacheTotal') }}: {{ formatTokens(stats.total_cache_tokens) }}</span>
              <InfoCircleOutlined aria-hidden="true" />
            </AntButton>
          </AntPopover>
        </div>
        <div v-else-if="metric.key === 'cost'" class="usage-metric-detail text-gray-400">
          <span v-if="showAccountCost && totalAccountCost != null" class="text-orange-500">
            {{ t('usage.accountCost') }} ${{ totalAccountCost.toFixed(4) }}
          </span>
          <span>{{ t('usage.standardCost') }} <span :class="{ 'line-through': strikeStandardCost }">${{ (stats.total_cost ?? 0).toFixed(4) }}</span></span>
        </div>
      </template>
    </AntCard>
  </div>
</template>

<style scoped>
.usage-metrics { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.usage-metric { --ikun-metric-number-size: clamp(22px, 3.35cqw, 26px); }
.usage-metric.ikun-metric-card--accent { background: var(--ikun-metric-accent-surface); }
.usage-metric :deep(.ant-statistic-title) { margin-block-end: 4px; }
.usage-metric :deep(.ant-statistic-content) { color: inherit; }
.usage-metric-figure { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 9px; }
.usage-metric-value { color: inherit; }
.usage-metric-value.is-actual-cost { @apply text-green-600; }
.usage-metric-unit { margin-inline: 2px; color: inherit; }
.usage-metric-detail {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 8px;
  margin-block-start: 3px;
  font-size: 12px;
  line-height: 18px;
  font-variant-numeric: tabular-nums;
}
.usage-cache-average {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
  padding-inline: 6px;
  border-radius: 4px;
  background: var(--ikun-nav-hover);
  color: var(--ikun-muted);
  font-size: 11px;
  line-height: 19px;
  white-space: nowrap;
}
.usage-cache-average strong { color: var(--ikun-accent); font-weight: 550; font-variant-numeric: tabular-nums; }
.usage-cache-trigger.ant-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 18px;
  padding: 0;
  border: 0;
  color: inherit;
  font-size: inherit;
  line-height: inherit;
}
.usage-cache-trigger.ant-btn > :deep(.anticon) { display: flex; flex: none; margin: 0; font-size: 12px; }
.usage-cache-trigger.ant-btn > :deep(.anticon > svg) { display: block; }
.usage-cache-trigger.ant-btn:is(:hover, :focus-visible) { color: var(--ikun-accent); }
.usage-cache-breakdown { display: grid; grid-template-columns: 1fr auto; gap: 5px 18px; margin: 0; }
.usage-cache-breakdown dd { margin: 0; text-align: end; font-variant-numeric: tabular-nums; }
@container (min-width: 810px) {
  .usage-metrics { grid-template-columns: minmax(0, .85fr) minmax(0, 1.35fr) minmax(0, 1.2fr) minmax(0, .85fr); }
}
</style>
