<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import AntTabs from 'ant-design-vue/es/tabs'
import AntCard from 'ant-design-vue/es/card'
import AntSegmented from 'ant-design-vue/es/segmented'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import type { TrendDataPoint } from '@/types'

type DistributionTab = 'models' | 'groups' | 'endpoints'
type DistributionMetric = 'tokens' | 'actual_cost'

defineProps<{ trend: TrendDataPoint[]; loading: boolean; granularity: 'day' | 'hour' }>()
const emit = defineEmits<{ granularityChange: [value: 'day' | 'hour'] }>()
const { t } = useI18n()
const active = ref<DistributionTab>('models')
const metrics = reactive<Record<DistributionTab, DistributionMetric>>({
  models: 'tokens',
  groups: 'tokens',
  endpoints: 'tokens',
})
const metricOptions = computed(() => [
  { value: 'tokens', label: t('admin.dashboard.metricTokens') },
  { value: 'actual_cost', label: t('admin.dashboard.metricActualCost') },
])

function selectTab(key: string | number) {
  if (key === 'models' || key === 'groups' || key === 'endpoints') active.value = key
}

function setMetric(value: unknown) {
  if (value === 'tokens' || value === 'actual_cost') metrics[active.value] = value
}
</script>

<template>
  <section class="usage-analysis" :aria-label="t('dashboard.analysis')">
    <TokenUsageTrend :trend-data="trend" :loading="loading" :granularity="granularity"
      @granularity-change="emit('granularityChange', $event)" />
    <AntCard size="small" class="usage-surface usage-distributions" :body-style="{ padding: 0 }">
      <AntTabs :active-key="active" :tab-bar-gutter="14" size="small" class="usage-distribution-tabs"
        :aria-label="t('dashboard.usageDistribution')" @update:active-key="selectTab">
        <template #rightExtra>
          <AntSegmented size="small" class="ikun-page-switcher usage-chart-switch" role="group"
            :aria-label="t('usage.distributionMetric')" :value="metrics[active]" :options="metricOptions" @update:value="setMetric" />
        </template>
        <AntTabPane key="models" :tab="t('usage.modelDistributionTab')"><slot name="models" :metric="metrics.models" /></AntTabPane>
        <AntTabPane key="groups" :tab="t('usage.groupDistributionTab')"><slot name="groups" :metric="metrics.groups" /></AntTabPane>
        <AntTabPane key="endpoints" :tab="t('usage.endpointDistributionTab')"><slot name="endpoints" :metric="metrics.endpoints" /></AntTabPane>
      </AntTabs>
    </AntCard>
  </section>
</template>

<style scoped>
.usage-analysis {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: stretch;
  gap: 12px;
  min-width: 0;
}
.usage-distributions { display: flex; flex-direction: column; container-type: inline-size; }
.usage-distributions :deep(.ant-card-body),
.usage-distribution-tabs,
.usage-distribution-tabs :deep(.ant-tabs-content-holder),
.usage-distribution-tabs :deep(.ant-tabs-content),
.usage-distribution-tabs :deep(.ant-tabs-tabpane-active) {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.usage-distribution-tabs :deep(.ant-tabs-nav) { margin: 0; padding-inline: 14px; gap: 8px; }
.usage-distribution-tabs :deep(.ant-tabs-tab) { padding-block: 12px; }
.usage-distribution-tabs :deep(.ant-tabs-extra-content) { display: flex; align-items: center; }
@container (max-width: 365px) {
  .usage-distribution-tabs :deep(.ant-tabs-nav) { flex-wrap: wrap; gap: 0; }
  .usage-distribution-tabs :deep(.ant-tabs-nav-wrap) { flex: 1 0 100%; }
  .usage-distribution-tabs :deep(.ant-tabs-extra-content) { margin-inline-start: auto; padding-block: 4px; }
  .usage-distribution-tabs :deep(.ant-tabs-tab) { padding-block: 8px; }
}
@container (min-width: 1040px) {
  .usage-analysis { grid-template-columns: minmax(0, 1.08fr) minmax(0, 1fr); }
}
@container (max-width: 800px) {
  .usage-analysis { grid-template-columns: minmax(0, 1fr); }
}
</style>
