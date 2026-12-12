<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import DashboardFilters from '@/components/dashboard/DashboardFilters.vue'
import DashboardTrendPanel from '@/components/dashboard/DashboardTrendPanel.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import type { TrendDataPoint, ModelStat } from '@/types'

const startDate = defineModel<string>('startDate', { required: true })
const endDate = defineModel<string>('endDate', { required: true })
const granularity = defineModel<'day' | 'hour'>('granularity', { required: true })
defineProps<{ loading: boolean; refreshing: boolean; failed: boolean; trend: TrendDataPoint[]; models: ModelStat[] }>()
const emit = defineEmits<{ rangeChange: []; granularityChange: []; refresh: [] }>()
const { t } = useI18n()
const router = useRouter()
function inspectModel(model: string) {
  void router.push({ path: '/usage', query: { model, start: startDate.value, end: endDate.value } })
}
</script>

<template>
  <section class="dash-section" aria-labelledby="personal-usage-heading">
    <div class="dash-section-head dash-analysis-head">
      <h2 id="personal-usage-heading">{{ t('dashboard.analysis') }}</h2>
      <DashboardFilters v-model:start-date="startDate" v-model:end-date="endDate" v-model:granularity="granularity"
        :loading="loading || refreshing" @range-change="emit('rangeChange')" @granularity-change="emit('granularityChange')"
        @refresh="emit('refresh')" />
    </div>
    <div class="dash-main-grid dash-personal-charts">
      <DashboardTrendPanel :points="trend" :loading="loading" :failed="failed" />
      <ModelDistributionChart class="dash-personal-models" dashboard="personal" :model-stats="models" :select-model="inspectModel" :loading="loading"
        :distribution-error="failed" :enable-breakdown="false" :show-account-cost="false" />
    </div>
  </section>
</template>
