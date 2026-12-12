<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntCard from 'ant-design-vue/es/card'
import AntSegmented from 'ant-design-vue/es/segmented'
import { BarChartOutlined, FileTextOutlined, WarningOutlined } from '@ant-design/icons-vue'
import type { UsageDateRangeValue } from '@/utils/usageDateRange'
import UsageDateRange from './UsageDateRange.vue'

type RecordTab = 'usage' | 'errors' | 'ranking'
const props = defineProps<{
  active: RecordTab
  options: { value: RecordTab; label: string }[]
  startDate: string
  endDate: string
}>()
const emit = defineEmits<{
  select: [tab: RecordTab]
  rangeChange: [range: UsageDateRangeValue]
}>()
const { t } = useI18n()
const icons = { usage: FileTextOutlined, errors: WarningOutlined, ranking: BarChartOutlined }

function select(value: unknown) {
  const option = props.options.find(item => item.value === value)
  if (option) emit('select', option.value)
}
</script>

<template>
  <AntCard size="small" class="usage-surface usage-records" :body-style="{ padding: 0 }">
    <header class="usage-records-head" data-tour="usage-records-head">
      <AntSegmented v-if="options.length > 1" class="ikun-page-switcher" :value="active"
        :options="options.map(({ value, label }) => ({ value, title: label }))"
        role="group" :aria-label="t('usage.title')" @update:value="select">
        <template #label="{ value, title }">
          <span class="usage-record-tab" data-testid="usage-detail-tab" :data-tab="value">
            <component :is="icons[value as RecordTab]" aria-hidden="true" />{{ title }}
          </span>
        </template>
      </AntSegmented>
      <h2 v-else class="usage-heading">{{ t('usage.tabs.usage') }}</h2>
      <div class="usage-record-actions">
        <UsageDateRange class="usage-date-range" :start-date="startDate" :end-date="endDate" @change="emit('rangeChange', $event)" />
        <slot name="actions" />
      </div>
    </header>
    <slot />
  </AntCard>
</template>

<style scoped>
.usage-records-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  min-height: 53px;
  gap: 8px 12px;
  padding: 10px 14px;
  border-block-end: 1px solid var(--ikun-line, #e8e8e8);
}
.usage-record-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; max-width: 100%; margin-inline-start: auto; }
.usage-date-range { max-width: 100%; }
.usage-record-tab > :deep(.anticon) { display: flex; flex: none; }
.usage-record-tab > :deep(.anticon > svg) { display: block; }
.usage-record-tab { display: inline-flex; align-items: center; gap: 5px; }
@container (max-width: 550px) {
  .usage-record-actions { margin-inline-start: 0; }
}
</style>
