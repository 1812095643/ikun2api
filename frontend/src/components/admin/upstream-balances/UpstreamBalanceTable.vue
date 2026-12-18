<script setup lang="ts">
import { computed, nextTick, onMounted, useTemplateRef, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useDraggable } from 'vue-draggable-plus'
import {
  CopyOutlined, UnorderedListOutlined, EllipsisOutlined, ExportOutlined, EyeInvisibleOutlined, EyeOutlined,
  HolderOutlined, SettingOutlined, SyncOutlined,
} from '@ant-design/icons-vue'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntEmpty from 'ant-design-vue/es/empty'
import AntMenu, { MenuItem } from 'ant-design-vue/es/menu'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { Column } from '@/components/common/types'
import {
  balanceColumns, balanceKindLabel, balanceScopeLabel, formatBalanceTime,
  formatUpstreamBalance, type BalanceColumn, type UpstreamBalance,
} from '@/api/upstreamBalances'
import { balanceIssue, balanceThreshold, groupBalanceReadings, upstreamHasError } from '@/utils/upstreamBalanceList'

const props = withDefaults(defineProps<{
  items: UpstreamBalance[]; loading: boolean; refreshing: string | null
  hiddenIds?: string[]; hiddenColumns?: BalanceColumn[]; selectedIds?: string[]; toggling?: Set<string>
  compact?: boolean; canReorder?: boolean; failed?: boolean; emptyKind?: 'source' | 'filter' | 'hidden' | 'all-hidden'
}>(), { hiddenIds: () => [], hiddenColumns: () => [], selectedIds: () => [], toggling: () => new Set(), compact: true, canReorder: true, emptyKind: 'source' })
const emit = defineEmits<{
  edit: [item: UpstreamBalance]; details: [item: UpstreamBalance]; refresh: [id: string]
  visibility: [id: string, hidden: boolean]; reorder: [ids: string[]]; move: [id: string, direction: number]
  dragging: [value: boolean]; select: [ids: string[]]; clearFilters: []; showHidden: []; copy: [url: string]
  toggleMonitor: [item: UpstreamBalance, enabled: boolean]
}>()
const root = useTemplateRef<HTMLElement>('root')
const desktop = useMediaQuery('(min-width: 768px)')
const reduceMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
const hidden = computed(() => new Set(props.hiddenIds))
const widths: Record<BalanceColumn, number> = { comparison: 111, monitor: 130, last_checked_at: 137 }
const columns = computed<Column[]>(() => [
  { key: 'supplier', label: '供应商', class: 'balance-col-supplier' },
  { key: 'balance', label: '可用余额', width: 146 },
  ...balanceColumns.filter(column => !props.hiddenColumns.includes(column.key)).map(column => ({ ...column, width: widths[column.key] })),
  { key: 'actions', label: '操作', width: 178, align: 'center' },
])
const minTableWidth = computed(() => 44 + 213 + columns.value.reduce((sum, column) => sum + Number(column.width ?? 0), 0))
const rows = computed({ get: () => props.items, set: value => emit('reorder', value.map(row => row.id)) })
const draggable = useDraggable<UpstreamBalance>(null, rows, {
  immediate: false, handle: '.upstream-drag-handle', draggable: 'tr[data-row-id]', forceFallback: true, fallbackOnBody: true,
  delayOnTouchOnly: true, delay: 120, ghostClass: 'upstream-drag-ghost',
  onStart: () => emit('dragging', true), onEnd: () => emit('dragging', false),
})
async function updateDrag() {
  await nextTick()
  draggable.destroy()
  const tbody = props.canReorder && !props.loading && root.value?.querySelector<HTMLElement>('.ant-table-tbody')
  if (tbody) {
    draggable.start(tbody)
    draggable.option('animation', reduceMotion.value ? 0 : 160)
  }
}
onMounted(updateDrag)
watch([desktop, reduceMotion, () => props.canReorder, () => props.loading], updateDrag, { flush: 'post' })

function platforms(row: UpstreamBalance) { return [...new Set(row.accounts.map(account => account.platform))].slice(0, 3) }
function rowKind(row: UpstreamBalance) {
  const kinds = [...new Set(row.snapshot.readings.filter(reading => !reading.error).map(reading => reading.kind))]
  return balanceKindLabel(kinds.length === 1 ? kinds[0] : row.config.kind)
}
function statusTone(row: UpstreamBalance) {
  if (!row.last_checked_at) return 'default'
  if (balanceIssue(row)) return 'warning'
  return row.alert.low ? 'error' : 'success'
}
function checkLabel(row: UpstreamBalance) {
  return balanceIssue(row) || (row.alert.low ? '低余额' : row.last_checked_at ? '正常' : '未查询')
}
function balanceNote(row: UpstreamBalance) {
  if (row.snapshot.last_valid) return '上次有效余额'
  const wallets = groupBalanceReadings(row).filter(r => r.scope === 'wallet' && !r.error)
  if (wallets.length > 1) {
    if (row.config.preferred_account_id) return '指定监控来源'
    return `${wallets.length} 个${wallets.every(r => r.owner) ? '钱包' : '读数'}${row.snapshot.balance == null ? '' : ' · 最低'}`
  }
  if (row.snapshot.scope) return balanceScopeLabel(row.snapshot.scope)
  return row.last_checked_at ? '暂无读数' : '尚未查询'
}
function displayAmount(row: UpstreamBalance) {
  const value = row.snapshot.last_valid || row.snapshot
  return formatUpstreamBalance(value.balance, value.unit, value.unlimited)
}
function refreshLabel(row: UpstreamBalance) { return row.checking ? '查询中' : row.queued ? '排队中' : '查询' }
const emptyLabels = { source: '暂无 API Key 上游', hidden: '没有隐藏的上游', 'all-hidden': '上游已全部隐藏', filter: '没有匹配的上游' }
</script>

<template>
  <div ref="root" class="balance-table" :class="{ compact }" :style="{ '--balance-table-min': `${minTableWidth}px` }"
    role="region" aria-label="上游余额列表">
    <DataTable :columns="columns" :data="items" :loading="loading" :virtualize-threshold="canReorder ? Infinity : 80"
      :selected-keys="selectedIds" :selection-label="(row: UpstreamBalance) => `选择 ${row.name}`"
      :sticky-first-column="false" :sticky-actions-column="true" :expandable-actions="false" selectable fluid
      @update:selected-keys="emit('select', $event.map(String))">
      <template #cell-supplier="{ row }">
        <div class="supplier">
          <AntButton v-if="canReorder" class="upstream-drag-handle" type="text" size="small" title="拖拽排序，或按 ↑ / ↓ 移动"
            :aria-label="`调整 ${row.name} 的顺序`" @keydown.up.prevent="emit('move', row.id, -1)" @keydown.down.prevent="emit('move', row.id, 1)">
            <template #icon><HolderOutlined /></template>
          </AntButton>
          <div class="supplier-info">
            <div class="name-line">
              <button type="button" class="plain-link supplier-name" :title="row.name" @click="emit('details', row)">{{ row.name }}</button>
              <AntTag v-if="hidden.has(row.id)">已隐藏</AntTag>
            </div>
            <div class="address-line meta">
              <a :href="row.url" target="_blank" rel="noopener noreferrer" :title="row.url" :aria-label="`打开 ${row.name} 的上游网站`">
                <span>{{ row.url.replace(/^https?:\/\//, '').replace(/\/$/, '') }}</span><ExportOutlined />
              </a>
            </div>
            <div class="source-line meta">
              <span class="provider-icons"><PlatformBrandIcon v-for="platform in platforms(row)" :key="platform" :platform="platform" :size="17" /></span>
              <span :title="rowKind(row)">{{ row.accounts.length }} 账号 · {{ row.key_count }} Key</span>
            </div>
          </div>
        </div>
      </template>
      <template #cell-balance="{ row }">
        <button type="button" class="plain-link balance-value" :class="{ low: row.alert.low, stale: row.snapshot.last_valid }"
          :aria-label="`查看 ${row.name} 的余额明细`" :title="displayAmount(row)" @click="emit('details', row)">
          {{ displayAmount(row) }}
        </button>
        <div class="balance-meta">
          <span v-if="row.snapshot.last_valid" class="warning last-valid" :title="`上次有效余额 ${formatBalanceTime(row.snapshot.last_valid.at)}`">上次有效 <time>{{ formatBalanceTime(row.snapshot.last_valid.at) }}</time></span>
          <span v-else class="meta">{{ balanceNote(row) }}</span>
        </div>
      </template>
      <template #cell-comparison="{ row }">
        <AntBadge v-if="row.checking || row.queued" status="processing" :text="refreshLabel(row)" />
        <button v-else type="button" class="plain-link status-button" :aria-label="`查看 ${row.name} 的 Key 校验`" @click="emit('details', row)">
          <AntBadge :status="statusTone(row)" :text="checkLabel(row)" />
        </button>
        <div v-if="upstreamHasError(row) && row.snapshot.total > 1" class="meta nowrap">{{ row.snapshot.successful }} / {{ row.snapshot.total }} 成功</div>
      </template>
      <template #cell-monitor="{ row }">
        <div class="monitor-line">
          <AntSwitch size="small" :checked="row.config.monitor_enabled" :loading="toggling.has(row.id)"
            :aria-label="`${row.name} 的余额监控`" @change="emit('toggleMonitor', row, $event === true)" />
          <button class="plain-link meta" type="button" :title="`设置 ${row.name} 的余额告警`" @click="emit('edit', row)">
            {{ row.config.monitor_enabled ? `${row.config.interval_minutes} 分钟` : '未开启' }}
          </button>
        </div>
        <div v-if="row.alert.error" class="meta warning" :title="row.alert.error">{{ row.alert.error.includes('邮件') ? '提醒发送异常' : '监控异常' }}</div>
        <div v-else-if="row.config.monitor_enabled" class="meta monitor-threshold" :title="`低于 ${balanceThreshold(row)} ${row.snapshot.unit || ''}`">阈值 {{ balanceThreshold(row) }} {{ row.snapshot.unit }}</div>
      </template>
      <template #cell-last_checked_at="{ row }">
        <time class="nowrap" :datetime="row.last_checked_at || undefined" :title="row.last_checked_at || undefined">{{ formatBalanceTime(row.last_checked_at) }}</time>
        <div v-if="row.config.monitor_enabled && row.next_check_at" class="meta next-check nowrap" :title="row.next_check_at">下次 {{ formatBalanceTime(row.next_check_at) }}</div>
      </template>
      <template #cell-actions="{ row }">
        <div class="balance-row-actions">
          <AntButton class="query-action" type="text" :loading="refreshing === row.id || row.checking"
            :disabled="!!refreshing || row.checking || row.queued" :title="`查询 ${row.name} 的余额`" @click="emit('refresh', row.id)">
            <template #icon><SyncOutlined /></template>{{ refreshLabel(row) }}
          </AntButton>
          <AntButton type="text" :title="`查看 ${row.name} 的明细`" @click="emit('details', row)"><template #icon><UnorderedListOutlined /></template>明细</AntButton>
          <AntButton type="text" :disabled="toggling.has(row.id)" :title="`设置 ${row.name}`" @click="emit('edit', row)"><template #icon><SettingOutlined /></template>设置</AntButton>
          <AntDropdown :trigger="['click']" placement="bottomRight">
            <AntButton type="text" :aria-label="`${row.name} 的更多操作`"><template #icon><EllipsisOutlined /></template>更多</AntButton>
            <template #overlay>
              <AntMenu>
                <MenuItem v-if="!desktop && canReorder" key="up" :disabled="items[0] === row" @click="emit('move', row.id, -1)">上移</MenuItem>
                <MenuItem v-if="!desktop && canReorder" key="down" :disabled="items[items.length - 1] === row" @click="emit('move', row.id, 1)">下移</MenuItem>
                <MenuItem key="copy" @click="emit('copy', row.url)"><template #icon><CopyOutlined /></template>复制上游地址</MenuItem>
                <MenuItem key="visible" @click="emit('visibility', row.id, !hidden.has(row.id))">
                  <template #icon><EyeOutlined v-if="hidden.has(row.id)" /><EyeInvisibleOutlined v-else /></template>
                  {{ hidden.has(row.id) ? '恢复显示' : '从列表隐藏' }}
                </MenuItem>
              </AntMenu>
            </template>
          </AntDropdown>
        </div>
      </template>
      <template #empty>
        <AntEmpty v-if="!loading && !failed" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="emptyLabels[emptyKind]" class="empty-state">
          <RouterLink v-if="emptyKind === 'source'" to="/admin/accounts"><AntButton>前往账号管理</AntButton></RouterLink>
          <AntButton v-else-if="emptyKind === 'all-hidden'" @click="emit('showHidden')">查看已隐藏</AntButton>
          <AntButton v-else-if="emptyKind === 'filter'" @click="emit('clearFilters')">清除筛选</AntButton>
        </AntEmpty>
        <span v-else />
      </template>
    </DataTable>
  </div>
</template>

<style scoped>
.balance-table { flex: 1; min-height: 0; min-width: 0; display: flex; flex-direction: column; }
.balance-table :deep(.ant-table-content > table) { min-width: max(100%, var(--balance-table-min)) !important; }
.balance-table :deep(.ant-table-thead > tr > th), .balance-table :deep(.ant-table-tbody > tr > td) { padding: 13px 8px; }
.balance-table.compact :deep(.ant-table-tbody > tr > td) { padding-block: 8px; }
.balance-table :deep(.ant-table-tbody > tr.upstream-drag-ghost > td) { background: color-mix(in srgb, var(--ikun-accent) 9%, var(--ikun-panel)); }
.supplier { display: flex; align-items: center; gap: 5px; min-width: 0; }
.supplier-info { min-width: 0; flex: 1; }
.name-line, .address-line, .source-line, .monitor-line { display: flex; gap: 6px; align-items: center; min-width: 0; }
.supplier-name { font-weight: 500; overflow-wrap: anywhere; }
.name-line .ant-tag { margin: 0; flex: none; }
.address-line a { display: inline-flex; align-items: center; min-width: 0; gap: 5px; color: inherit; }
.address-line a span:first-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.address-line a:hover, .plain-link:hover { color: var(--ikun-accent); }
.source-line { flex-wrap: wrap; margin-top: 2px; }
.provider-icons { display: inline-flex; align-items: center; gap: 4px; }
.last-valid time { white-space: nowrap; }
.meta { color: var(--ikun-muted); font-size: var(--ikun-text-xs); line-height: 1.45; }
.upstream-drag-handle.ant-btn { width: 22px; flex: none; color: var(--ikun-muted); cursor: grab; touch-action: none; }
.upstream-drag-handle.ant-btn:active { cursor: grabbing; }
.plain-link { display: inline; border: 0; background: transparent; padding: 0; text-align: inherit; }
.plain-link:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; border-radius: 2px; }
.balance-value { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; color: var(--ikun-text); font-size: var(--ikun-text-md, 16px); font-weight: 500; font-variant-numeric: tabular-nums; }
.balance-value.stale { color: var(--ikun-muted); }
.balance-value.low { color: var(--ikun-notice-text); }
.balance-meta { min-width: 0; }
.balance-meta .ant-tag { margin: 0; }
.nowrap, .balance-value, .monitor-line { white-space: nowrap; }
.monitor-threshold { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.warning { color: var(--ikun-vendor-warning); font-size: var(--ikun-text-xs); }
.next-check { line-height: 1.5; }
.balance-row-actions { display: flex; justify-content: center; gap: 0; }
.balance-row-actions .ant-btn.ant-btn-text { padding: 4px 3px; min-width: 36px; height: auto; flex-direction: column; gap: 4px; line-height: 1.15; font-size: var(--ikun-text-xs); }
.balance-row-actions :deep(.anticon) { font-size: 16px; }
.balance-row-actions .ant-btn:not(:hover, :disabled) { color: var(--ikun-muted); }
.balance-row-actions .query-action.ant-btn:not(:disabled) { color: var(--ikun-accent); }
.empty-state { padding: 25px 10px; }
@media (max-width: 767px) {
  .balance-table { padding: 10px; }
  .balance-table :deep(.data-table-mobile-actions) { justify-content: space-around; }
  .balance-table .balance-row-actions { justify-content: space-around; width: 100%; }
  .balance-table .balance-value { margin-inline-start: auto; }
  .balance-table :deep(.data-table-mobile-row .ant-card-body) { position: relative; }
  .balance-table :deep(.data-table-mobile-row .ant-card-body > .ant-checkbox-wrapper) { position: absolute; top: 13px; right: 12px; }
  .balance-table :deep([data-field=supplier]) { padding-inline-end: 30px; }
  .balance-table .upstream-drag-handle { display: none; }
  .balance-table :deep([data-field='supplier'] > span) { display: none; }
  .balance-table :deep([data-field='supplier'] > div) { flex: 1; text-align: start; }
  .balance-table .balance-row-actions .ant-btn { min-width: 46px; min-height: 42px; }
}
</style>
