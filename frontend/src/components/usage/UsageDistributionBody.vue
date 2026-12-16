<script lang="ts">
export interface DistributionRow {
  id: string | number
  name: string
  color: string
  requests: string
  tokens: string
  actual: string
  account: string
  standard: string
  select?: () => void
  expandable: boolean
}
</script>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import AntTable from 'ant-design-vue/es/table'
import type { ColumnsType } from 'ant-design-vue/es/table'
import type { ChartData, ChartOptions } from '@/utils/siteChart'
import { Doughnut } from 'vue-chartjs'

const props = defineProps<{
  rows: DistributionRow[]
  nameLabel: string
  chartData: ChartData<'doughnut', number[], string> | null
  chartOptions: ChartOptions<'doughnut'>
  loading?: boolean
  failed?: boolean
  showAccountCost?: boolean
  expandedId?: DistributionRow['id'] | null
}>()
const emit = defineEmits<{ expand: [id: DistributionRow['id']] }>()
const { t } = useI18n()
const hasValues = computed(() => props.chartData?.datasets.some(dataset => dataset.data.some(value => value > 0)))
const metricWidths = { requests: 51, tokens: 69, actual: 72, account: 72, standard: 72 }
const metricWidthStyles = Object.fromEntries(Object.entries(metricWidths).map(([key, width]) => [`--usage-metric-${key}`, `${width}px`]))
const columns = computed<ColumnsType<DistributionRow>>(() => [
  { key: 'name', title: props.nameLabel },
  ...Object.entries(metricWidths).filter(([key]) => key !== 'account' || props.showAccountCost).map(([key, width]) => ({
    key, width, title: t(`admin.dashboard.${key === 'account' ? 'accountCost' : key}`),
    align: 'right' as const, className: 'usage-distribution-number',
  })),
])
function isExpandable(row: DistributionRow) {
  return row.expandable
}

function getRowClass(row: DistributionRow) {
  return row.expandable ? 'usage-distribution-expandable' : ''
}
</script>

<template>
  <div class="usage-distribution">
    <div v-if="$slots.controls" class="usage-distribution-controls">
      <slot name="controls" />
    </div>
    <AntSpin :spinning="Boolean(loading)">
      <div v-if="rows.length && !failed" class="usage-distribution-body"
        :class="{ 'has-account-cost': showAccountCost, 'has-ring': hasValues }">
        <div v-if="hasValues && chartData" class="usage-distribution-ring">
          <Doughnut :data="chartData" :options="chartOptions" />
        </div>
        <div class="usage-distribution-data" :style="metricWidthStyles">
          <AntTable :columns="columns" :data-source="rows" row-key="id" table-layout="fixed"
            :pagination="false" :scroll="{ x: showAccountCost ? 478 : 406 }" size="small"
            :show-expand-column="false" :expanded-row-keys="expandedId == null ? [] : [expandedId]"
            :row-expandable="isExpandable" :row-class-name="getRowClass" expand-row-by-click
            @expand="(_, row) => emit('expand', row.id)">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'name'">
                <div class="usage-distribution-name">
                  <span v-if="hasValues" class="usage-distribution-dot" :style="{ backgroundColor: record.color }" aria-hidden="true" />
                  <button v-if="record.expandable" type="button" class="usage-distribution-link"
                    :title="record.name" :aria-expanded="expandedId === record.id" @click.stop="emit('expand', record.id)">{{ record.name }}</button>
                  <button v-else-if="record.select" type="button" class="usage-distribution-link" :title="record.name" @click.stop="record.select()">{{ record.name }}</button>
                  <span v-else :title="record.name">{{ record.name }}</span>
                </div>
              </template>
              <span v-else-if="column.key === 'requests'" class="text-gray-600 dark:text-gray-400">{{ record.requests }}</span>
              <span v-else-if="column.key === 'tokens'" class="text-gray-600 dark:text-gray-400">{{ record.tokens }}</span>
              <span v-else-if="column.key === 'actual'" class="text-green-600 dark:text-green-400">{{ record.actual }}</span>
              <span v-else-if="column.key === 'account'" class="text-orange-500 dark:text-orange-400">{{ record.account }}</span>
              <span v-else-if="column.key === 'standard'" class="text-gray-400 dark:text-gray-500">{{ record.standard }}</span>
            </template>
            <template #expandedRowRender><slot name="breakdown" /></template>
          </AntTable>
        </div>
      </div>
      <div v-else class="usage-chart-empty">
        <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
          :description="t(failed ? 'dashboard.dataUnavailable' : 'admin.dashboard.noDataAvailable')" />
      </div>
    </AntSpin>
  </div>
</template>

<style scoped>
.usage-distribution {
  display: flex;
  flex: 1;
  flex-direction: column;
  container-type: inline-size;
  min-width: 0;
  padding: 12px 14px;
}
/* Ant Spin 的自定义类名落在加载指示器上，内容需要由外层容器撑满。 */
.usage-distribution > :deep(.ant-spin-nested-loading),
.usage-distribution :deep(.ant-spin-container) {
  display: flex;
  flex: 1;
  flex-direction: column;
  justify-content: center;
  min-width: 0;
}
.usage-distribution-controls { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 6px; margin-block-end: 8px; }
.usage-distribution-body { display: grid; gap: 12px; min-width: 0; }
.usage-distribution-ring {
  width: var(--usage-ring-size, 99px);
  height: var(--usage-ring-size, 99px);
  margin-inline: auto;
}
.usage-distribution-data { min-width: 0; max-height: 192px; overflow: auto; }
.usage-distribution-data :deep(.ant-table) { font-size: 12px; line-height: 17px; font-variant-numeric: tabular-nums; }
.usage-distribution-data :deep(.ant-table-thead > tr > th) {
  position: sticky;
  inset-block-start: 0;
  z-index: 1;
  @apply text-gray-500 dark:text-gray-400;
  background: color-mix(in srgb, var(--ikun-text) 4%, var(--ikun-panel));
  padding: 5px;
  font-weight: 500;
}
.usage-distribution-data :deep(.ant-table-tbody > tr > td) { padding: 5px; }
.usage-distribution-data :deep(.ant-table-tbody > .ant-table-expanded-row > td.ant-table-cell) {
  padding: 0;
  background: color-mix(in srgb, var(--ikun-accent) 5%, var(--ikun-panel));
}
.usage-distribution-data :deep(.usage-breakdown-table) { table-layout: fixed; }
.usage-distribution-data :deep(.usage-breakdown-table td) { padding-inline: 8px; }
.usage-distribution-data :deep(.ant-table-cell.usage-distribution-number) { white-space: nowrap; overflow-wrap: normal; }
.usage-distribution-data :deep(.usage-distribution-expandable) { cursor: pointer; }
.usage-distribution-name { display: flex; align-items: baseline; gap: 5px; overflow-wrap: anywhere; }
.usage-distribution-dot { flex: none; width: 6px; height: 6px; border-radius: 50%; }
.usage-distribution-link {
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--ikun-accent);
  text-align: start;
}
.usage-distribution-link:hover, .usage-distribution-link[aria-expanded=true] { text-decoration: underline; text-underline-offset: 2px; }
.usage-distribution-link:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
@container (min-width: 520px) {
  .usage-distribution-body.has-ring:not(.has-account-cost) {
    --usage-ring-size: clamp(100px, 20cqw, 126px);
    grid-template-columns: var(--usage-ring-size) minmax(0, 1fr);
    align-items: center;
  }
}
@container (min-width: 590px) {
  .usage-distribution-body.has-ring.has-account-cost {
    --usage-ring-size: clamp(100px, 17cqw, 126px);
    grid-template-columns: var(--usage-ring-size) minmax(0, 1fr);
    align-items: center;
  }
}
</style>
