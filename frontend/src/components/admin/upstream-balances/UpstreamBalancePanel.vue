<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import UpstreamBalanceToolbar from './UpstreamBalanceToolbar.vue'
import UpstreamBalanceTable from './UpstreamBalanceTable.vue'
import UpstreamBalanceEditor from './UpstreamBalanceEditor.vue'
import UpstreamBalanceDetails from './UpstreamBalanceDetails.vue'
import UpstreamBalanceMonitoringDialog from './UpstreamBalanceMonitoringDialog.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useUpstreamBalances } from '@/composables/useUpstreamBalances'
import { defaultBalanceDisplay, type BalanceColumn, type UpstreamBalance, type UpstreamBalanceDraft } from '@/api/upstreamBalances'

const {
  items, monitoring, defaults, retryIDs, uncheckedIDs, progress, loading, error, search, filter, visibility, page, pageSize, selectedIDs, targetIDs,
  refreshing, saving, filtered, visible, busy, hiddenCount, counts, display, displaySaving, displayReady,
  displayError, updateDisplay, load, refresh, save, setHidden, reorder, move, setDragging, resetFilters,
  toggling, setMonitorEnabled,
} = useUpstreamBalances()
const editing = shallowRef<UpstreamBalance | null>(null)
const monitoringScope = shallowRef<{ ids: string[]; label: string; units: string[]; defaults: boolean }>()
const detailID = shallowRef('')
const details = computed(() => items.value.find(item => item.id === detailID.value) || null)
const { copyToClipboard } = useClipboard()
const emptyKind = computed(() => !items.value.length ? 'source' : visibility.value === 'hidden' && !hiddenCount.value ? 'hidden'
  : visibility.value === 'visible' && hiddenCount.value === items.value.length ? 'all-hidden' : 'filter')

function toggleColumn(key: BalanceColumn) {
  const columns = display.value.hidden_columns
  updateDisplay({ hidden_columns: columns.includes(key) ? columns.filter(column => column !== key) : [...columns, key] })
}
function openMonitoring(isDefault = false) {
  // 按打开时的目标保存，后续轮询不能放大批量范围。
  const ids = new Set(targetIDs.value)
  const units = items.value.filter(row => isDefault || ids.has(row.id))
    .flatMap(row => [row.snapshot.unit, row.snapshot.last_valid?.unit, ...row.snapshot.readings.map(reading => reading.unit)])
    .filter((unit): unit is string => !!unit)
  monitoringScope.value = {
    ids: [...ids], label: selectedIDs.value.length ? '勾选上游' : '当前结果', units: [...new Set(units)], defaults: isDefault,
  }
}
async function handleSave(id: string, draft: UpstreamBalanceDraft, query?: boolean) {
  if (!await save(id, draft)) return
  editing.value = null
  if (query) await refresh(id)
}
</script>

<template>
  <TablePageLayout class="upstream-page">
    <template #table>
      <UpstreamBalanceToolbar v-model:search="search" v-model:filter="filter" v-model:visibility="visibility"
        :display="display" :total="items.length" :hidden-count="hiddenCount" :selected-count="selectedIDs.length"
        :result-count="filtered.length" :counts="counts" :loading="loading" :busy="busy" :querying="!!refreshing"
        :progress="progress" :retry-count="retryIDs.length" :unchecked-count="uncheckedIDs.length" :display-saving="displaySaving" :ready="displayReady" :switching="!!toggling.size"
        @sort="updateDisplay({ sort_by: $event })" @toggle-column="toggleColumn" @compact="updateDisplay({ compact: !display.compact })"
        @reset-display="updateDisplay(defaultBalanceDisplay())" @reload="load()" @refresh="refresh(undefined, targetIDs)"
        @query-results="refresh(undefined, filtered.map(row => row.id))" @query-all="refresh(undefined, items.map(row => row.id))"
        @retry="refresh(undefined, retryIDs)" @unchecked="refresh(undefined, uncheckedIDs)"
        @monitoring="openMonitoring()" @defaults="openMonitoring(true)" @reset="resetFilters" @select-all="selectedIDs = filtered.map(row => row.id)"
        @hide-selected="setHidden(selectedIDs, true)" @show-selected="setHidden(selectedIDs, false)" @clear-selection="selectedIDs = []" />
      <AntAlert v-if="error || displayError" show-icon type="error" :message="error || displayError">
        <template v-if="error" #action><AntButton type="link" size="small" @click="load()">重试</AntButton></template>
      </AntAlert>
      <UpstreamBalanceTable :items="visible" :loading="loading" :refreshing="refreshing" :hidden-ids="display.hidden"
        :hidden-columns="display.hidden_columns" :selected-ids="selectedIDs" :compact="display.compact" :toggling="toggling"
        :can-reorder="displayReady && display.sort_by === 'manual'" :empty-kind="emptyKind" :failed="!!error"
        @edit="editing = $event" @details="detailID = $event.id" @refresh="refresh"
        @toggle-monitor="setMonitorEnabled" @visibility="(id, hidden) => setHidden([id], hidden)" @reorder="reorder"
        @move="move" @dragging="setDragging" @select="selectedIDs = $event" @clear-filters="resetFilters"
        @show-hidden="resetFilters(); visibility = 'hidden'" @copy="copyToClipboard($event, '上游地址已复制')" />
    </template>
    <template #pagination>
      <UsagePagination v-model:page="page" v-model:page-size="pageSize" :total="filtered.length" :loading="loading" />
    </template>
  </TablePageLayout>
  <UpstreamBalanceMonitoringDialog v-if="monitoringScope" :initial="monitoringScope.defaults ? defaults : { ...monitoring, first_check: false }" :scope="monitoringScope"
    @close="monitoringScope = undefined" @saved="load(false)" />
  <UpstreamBalanceEditor :item="editing" :saving="saving" @close="editing = null" @save="handleSave" />
  <UpstreamBalanceDetails :item="details" :refreshing="!!refreshing" @close="detailID = ''" @refresh="refresh"
    @edit="detailID = ''; editing = $event" />
</template>

<style scoped>
.upstream-page.table-page-layout {
  container-type: inline-size; height: auto; gap: 0; overflow: hidden;
  border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel);
}
.upstream-page :deep(.card.table-scroll-container) { height: auto; flex: 1; border: 0; border-radius: 0; background: transparent; }
@media (min-width: 1024px) and (min-height: 620px) {
  .upstream-page.table-page-layout { max-height: calc(100dvh - var(--ikun-header-height, 64px) - 2 * var(--ikun-space-y, 24px)); }
}
</style>
