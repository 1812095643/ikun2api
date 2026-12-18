<script setup lang="ts">
import { computed } from 'vue'
import { BellOutlined, DownOutlined, SettingOutlined, SearchOutlined, SyncOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu, { MenuItem, MenuDivider } from 'ant-design-vue/es/menu'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntTabs, { TabPane } from 'ant-design-vue/es/tabs'
import UpstreamBalanceDisplayMenu from './UpstreamBalanceDisplayMenu.vue'
import type { BalanceColumn, BalanceSort, UpstreamBalanceDisplay } from '@/api/upstreamBalances'

const search = defineModel<string>('search', { required: true })
const filter = defineModel<string>('filter', { required: true })
const visibility = defineModel<string>('visibility', { required: true })
const props = defineProps<{
  display: UpstreamBalanceDisplay; total: number; hiddenCount: number; selectedCount: number; resultCount: number
  counts: Record<string, number>; loading: boolean; busy: boolean; querying: boolean
  progress: string; retryCount: number; uncheckedCount: number
  displaySaving: boolean; ready: boolean; switching: boolean
}>()
const emit = defineEmits<{
  sort: [value: BalanceSort]; toggleColumn: [key: BalanceColumn]; compact: []; resetDisplay: []
  defaults: []; queryResults: []; queryAll: []; retry: []; unchecked: []; reload: []; refresh: []; monitoring: []; selectAll: []; hideSelected: []; showSelected: []; clearSelection: []; reset: []
}>()
const visibilityOptions = computed(() => [
  { value: 'visible', label: `显示中 ${props.total - props.hiddenCount}` },
  { value: 'hidden', label: `已隐藏 ${props.hiddenCount}` },
  { value: 'all', label: `全部上游 ${props.total}` },
])
const filters = [
  { key: 'all', label: '全部' }, { key: 'attention', label: '待处理' }, { key: 'low', label: '低余额' }, { key: 'error', label: '异常' },
  { key: 'unchecked', label: '未查询' },
  { key: 'monitored', label: '监控中' }, { key: 'unmonitored', label: '未监控' },
]
const sorts = [
  { value: 'manual', label: '手动排序' }, { value: 'name', label: '名称 A–Z' },
  { value: 'balance_asc', label: '余额升序' }, { value: 'balance_desc', label: '余额降序' }, { value: 'recent', label: '最近查询' },
]
const count = computed(() => props.selectedCount || props.resultCount)
const scope = computed(() => `${props.selectedCount ? '已选' : '当前结果'} ${count.value} 个上游`)
const hasFilters = computed(() => search.value || filter.value !== 'all' || visibility.value !== 'visible')
</script>

<template>
  <header class="balance-toolbar">
    <div class="balance-tools">
      <AntInput v-model:value="search" allow-clear placeholder="搜索名称、地址或账号" aria-label="搜索名称、地址或账号">
        <template #prefix><SearchOutlined /></template>
      </AntInput>
      <AntSelect v-model:value="visibility" :options="visibilityOptions" aria-label="上游可见性" />
      <AntSelect :value="display.sort_by" :options="sorts" :disabled="!ready" aria-label="上游排序" @update:value="emit('sort', $event as BalanceSort)" />
      <UpstreamBalanceDisplayMenu :display="display" :disabled="!ready" @toggle="emit('toggleColumn', $event)" @compact="emit('compact')" @reset="emit('resetDisplay')" />
      <AntButton class="default-button" :disabled="loading || !ready" title="新上游默认规则" aria-label="新上游默认规则" @click="emit('defaults')">
        <template #icon><SettingOutlined /></template><span class="tool-label">默认规则</span>
      </AntButton>
      <AntButton class="batch-button" :disabled="loading || switching || !count" :title="`为${scope}设置告警`" @click="emit('monitoring')">
        <template #icon><BellOutlined /></template>批量告警
      </AntButton>
      <div class="query-group">
        <AntButton type="primary" :loading="querying" :disabled="loading || !count" :title="`查询${scope}的余额`" @click="emit('refresh')">
          <template #icon><SyncOutlined /></template>{{ selectedCount ? '查询所选' : '查询余额' }} {{ count || '' }}
        </AntButton>
        <AntDropdown placement="bottomRight" :trigger="['click']">
          <AntButton type="primary" aria-label="选择查询范围" :disabled="loading || querying"><template #icon><DownOutlined /></template></AntButton>
          <template #overlay>
            <AntMenu>
              <MenuItem key="results" :disabled="!resultCount" @click="emit('queryResults')">查询当前结果（{{ resultCount }}）</MenuItem>
              <MenuItem key="retry" :disabled="!retryCount" @click="emit('retry')">重试查询异常（{{ retryCount }}）</MenuItem>
              <MenuItem key="unchecked" :disabled="!uncheckedCount" @click="emit('unchecked')">查询未检查项（{{ uncheckedCount }}）</MenuItem>
              <MenuItem key="all" :disabled="!total" @click="emit('queryAll')">全部上游，含隐藏（{{ total }}）</MenuItem>
              <MenuDivider />
              <MenuItem key="reload" @click="emit('reload')">刷新本地记录</MenuItem>
            </AntMenu>
          </template>
        </AntDropdown>
      </div>
    </div>
    <div class="balance-filters">
      <AntTabs v-model:active-key="filter" :tab-bar-gutter="20" :animated="false" size="small">
        <TabPane v-for="entry in filters" :key="entry.key">
          <template #tab>{{ entry.label }}<span class="filter-number" :class="counts[entry.key] ? entry.key : undefined">{{ counts[entry.key] }}</span></template>
        </TabPane>
      </AntTabs>
      <AntButton v-if="hasFilters" type="link" size="small" @click="emit('reset')">清除筛选</AntButton>
      <span v-if="displaySaving || busy" class="progress" role="status"><SyncOutlined spin />{{ displaySaving ? '保存中' : progress ? `已完成 ${progress}` : '查询中' }}</span>
    </div>
    <div v-if="selectedCount" class="selection" role="region" aria-label="批量操作">
      <span>已选 {{ selectedCount }} 项</span>
      <AntButton v-if="selectedCount < resultCount" type="link" size="small" @click="emit('selectAll')">全选 {{ resultCount }} 项</AntButton>
      <AntButton v-if="visibility !== 'hidden'" type="link" size="small" @click="emit('hideSelected')">隐藏所选</AntButton>
      <AntButton v-if="visibility !== 'visible'" type="link" size="small" @click="emit('showSelected')">恢复显示</AntButton>
      <AntButton type="text" size="small" @click="emit('clearSelection')">取消选择</AntButton>
    </div>
  </header>
</template>

<style scoped>
.balance-toolbar { flex: none; border-bottom: 1px solid var(--ikun-line); }
.balance-tools { display: grid; align-items: center; grid-template-columns: minmax(0, 1fr) 128px 119px repeat(4, auto); gap: 8px; padding: 12px 16px 4px; }
.balance-tools .ant-select, .balance-tools .ant-input-affix-wrapper { min-width: 0; }
.balance-tools :deep(.ant-btn:not(.ant-btn-icon-only)) { padding-inline: 12px; }
.balance-tools :deep(.ant-input-prefix) { color: var(--ikun-muted); margin-inline-end: 7px; }
.query-group { display: inline-flex; align-items: center; }
.query-group .ant-btn:first-child { border-start-end-radius: 0; border-end-end-radius: 0; }
.query-group .ant-btn:last-child { border-start-start-radius: 0; border-end-start-radius: 0; border-inline-start: 1px solid #ffffff55; font-size: 12px; }
.query-group .ant-btn:first-child { flex: 1; }
.balance-filters, .selection, .progress { display: flex; align-items: center; gap: 8px; }
.balance-filters { padding-inline: 16px; }
.balance-filters .ant-tabs { min-width: 0; flex: 1; }
.balance-filters :deep(.ant-tabs-nav) { margin: 0; }
.balance-filters :deep(.ant-tabs-nav::before) { border: 0; }
.balance-filters :deep(.ant-tabs-tab) { font-size: var(--ikun-text-sm); padding-block: 9px; }
.balance-filters :deep(.ant-tabs-tab-btn) { display: inline-flex; align-items: baseline; gap: 6px; }
.filter-number, .progress { font-variant-numeric: tabular-nums; color: var(--ikun-muted); font-size: var(--ikun-text-xs); }
.filter-number.low { color: var(--ikun-notice-text); }
.filter-number.error { color: var(--ikun-vendor-warning); }
.balance-filters :deep(.ant-tabs-tab-active .filter-number) { color: var(--ikun-accent); }
.progress, .selection .ant-btn-text { margin-inline-start: auto; flex: none; }
.selection { flex-wrap: wrap; background: color-mix(in srgb, var(--ikun-accent) 6%, transparent); padding: 7px 16px; color: var(--ikun-accent); font-size: var(--ikun-text-sm); }
@container (max-width: 940px) {
  .balance-tools { grid-template-columns: minmax(0, 1fr) 116px 110px repeat(4, auto); gap: 6px; padding-inline: 12px; }
  .balance-tools :deep(.ant-btn:not(.ant-btn-icon-only)) { padding-inline: 9px; }
  .balance-tools :deep(.tool-label) { display: none; }
}
@container (max-width: 760px) {
  .balance-tools { grid-template-columns: minmax(0, 1fr) 122px 112px auto auto; }
  .balance-tools .batch-button { grid-column: 2; }
  .balance-tools .query-group { grid-column: 3 / -1; }
  .progress { font-size: 12px; }
}
@container (max-width: 570px) {
  .balance-tools { display: flex; flex-wrap: wrap; padding: 10px 10px 3px; }
  .balance-tools > :first-child { flex: 1 1 calc(100% - 92px); min-width: 120px; order: -2; }
  .balance-tools > :nth-child(4), .balance-tools .default-button { order: -1; }
  .balance-tools .ant-select { flex: 1 1 42%; }
  .balance-tools .batch-button, .query-group { flex: 1 1 auto; }
  .balance-tools :deep(.ant-btn:not(.ant-btn-icon-only)) { padding-inline: 6px; font-size: 13px; gap: 4px; }
  .balance-filters { padding-inline: 10px; }
  .selection { padding-inline: 8px; gap: 4px; font-size: 13px; }
}
</style>
