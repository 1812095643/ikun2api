<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import DashboardSegmented from './DashboardSegmented.vue'

const startDate = defineModel<string>('startDate', { required: true })
const endDate = defineModel<string>('endDate', { required: true })
const granularity = defineModel<'day' | 'hour'>('granularity', { required: true })
defineProps<{ loading: boolean }>()
const emit = defineEmits<{
  rangeChange: [range: { startDate: string; endDate: string; preset: string | null }]
  granularityChange: []
  refresh: []
}>()
const { t } = useI18n()
const granularityOptions = computed(() => (['hour', 'day'] as const).map(value => ({
  value, label: t(`dashboard.${value}`),
})))

function setGranularity(value: 'day' | 'hour') {
  if (granularity.value === value) return
  granularity.value = value
  emit('granularityChange')
}
</script>

<template>
  <div class="dash-toolbar">
    <DashboardSegmented
      class="dash-granularity" :label="t('dashboard.granularity')"
      :options="granularityOptions" :model-value="granularity" @update:model-value="setGranularity"
    />
    <DateRangePicker v-model:start-date="startDate" v-model:end-date="endDate"
      class="dash-range" @change="emit('rangeChange', $event)" />
    <button type="button" class="dash-button dash-refresh" :disabled="loading" @click="emit('refresh')">
      <ReloadOutlined aria-hidden="true" :spin="loading" /> {{ t('common.refresh') }}
    </button>
  </div>
</template>
