<script setup lang="ts">
import { computed, defineComponent, h, nextTick, onMounted, shallowRef, useSlots, useTemplateRef, watch, type PropType } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useVirtualizer, observeElementRect } from '@tanstack/vue-virtual'
import { useI18n } from 'vue-i18n'
import AntCard from 'ant-design-vue/es/card'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import AntTable from 'ant-design-vue/es/table'
import type { ColumnType, SorterResult } from 'ant-design-vue/es/table/interface'
import type { Column } from './types'

interface Props {
  columns: Column[]
  data: readonly any[]
  loading?: boolean
  stickyFirstColumn?: boolean
  stickyActionsColumn?: boolean
  expandableActions?: boolean
  actionsCount?: number
  rowKey?: string | ((row: any) => string | number)
  defaultSortKey?: string
  defaultSortOrder?: 'asc' | 'desc'
  sortDirections?: ('ascend' | 'descend')[]
  sortStorageKey?: string
  serverSideSort?: boolean
  clickableRows?: boolean
  estimateRowHeight?: number
  overscan?: number
  virtualizeThreshold?: number
  selectable?: boolean
  selectedKeys?: Array<string | number>
  selectionLabel?: string | ((row: any) => string)
  fluid?: boolean
  fixedWidth?: number
}

type SortState = { key: string; order: 'asc' | 'desc' }
type TableRow = { index: number; key: string | number; row: any }

const props = withDefaults(defineProps<Props>(), {
  stickyFirstColumn: true,
  stickyActionsColumn: true,
  defaultSortOrder: 'asc',
  sortDirections: () => ['ascend', 'descend', 'ascend'],
  estimateRowHeight: 56,
  overscan: 5,
  virtualizeThreshold: 100,
  selectedKeys: () => [],
})

const emit = defineEmits<{
  sort: [key: string, order: 'asc' | 'desc']
  rowClick: [row: any]
  'update:selectedKeys': [keys: Array<string | number>]
  selectionChange: [keys: Array<string | number>]
}>()

const { t } = useI18n()
const slots = useSlots()
const renderSlots = slots as unknown as Record<string, ((props: any) => any) | undefined>
const RenderTableCell = defineComponent({
  props: {
    name: { type: String, required: true },
    row: { type: Object as PropType<any>, required: true },
    value: { required: false },
    column: { type: Object as PropType<Column>, required: true },
  },
  setup(cellProps) {
    return () => renderSlots[cellProps.name]?.({
      row: cellProps.row, value: cellProps.value, expanded: false, column: cellProps.column
    }) ?? (cellProps.column.formatter
      ? cellProps.column.formatter(cellProps.value, cellProps.row)
      : cellProps.value)
  },
})
defineSlots<{
  [key: `header-${string}`]: (props: { column: Column; sortKey: string; sortOrder: 'asc' | 'desc' }) => any
  [key: `cell-${string}`]: (props: { row: any; value: any; expanded: boolean; column?: Column }) => any
  empty?: () => any
  'mobile-row'?: (props: { row: any }) => any
}>()
const desktopQuery = useMediaQuery('(min-width: 768px)')
const desktop = computed(() => typeof window.matchMedia !== 'function' || desktopQuery.value)
const wrapper = useTemplateRef<HTMLElement>('wrapper')
const viewport = shallowRef<HTMLElement | null>(null)
const sort = shallowRef<SortState>()
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
const sortedData = computed(() => {
  const state = sort.value
  if (props.serverSideSort || !state) return props.data
  return props.data
    .map((row, index) => ({ row, index }))
    .sort((a, b) => {
      const cmp = compareValues(a.row?.[state.key], b.row?.[state.key])
      return cmp ? (state.order === 'asc' ? cmp : -cmp) : a.index - b.index
    })
    .map(item => item.row)
})

const dataColumns = computed(() => props.columns.filter(column => column.key !== 'actions'))
const hasActions = computed(() => props.columns.some(column => column.key === 'actions'))
const columnCount = computed(() => props.columns.length + Number(!!props.selectable))
const sortKeys = computed(() => props.columns.filter(column => column.sortable).map(column => column.key).join('\u0000'))
const rows = computed<TableRow[]>(() => sortedData.value.map((row, index) => ({ row, index, key: resolveRowKey(row, index) })))
const selected = computed(() => new Set(props.selectedKeys))
const allSelected = computed(() => rows.value.length > 0 && rows.value.every(row => selected.value.has(row.key)))
const selectionMixed = computed(() => !allSelected.value && rows.value.some(row => selected.value.has(row.key)))
const shouldVirtualize = computed(() => desktop.value && !props.loading && rows.value.length > props.virtualizeThreshold)

function resolveStableKey(row: any): string | number | undefined {
  if (typeof props.rowKey === 'function') return props.rowKey(row) ?? undefined
  return row?.[props.rowKey || 'id'] ?? undefined
}

function resolveRowKey(row: any, index: number) {
  return resolveStableKey(row) ?? index
}

function compareValues(a: any, b: any) {
  const empty = (value: any) => value == null || value === ''
  if (empty(a)) return empty(b) ? 0 : 1
  if (empty(b)) return -1
  const toNumber = (value: any) => typeof value === 'number' || typeof value === 'boolean' ||
    (typeof value === 'string' && value.trim()) ? Number(value) : NaN
  const an = toNumber(a)
  const bn = toNumber(b)
  if (Number.isFinite(an) && Number.isFinite(bn)) return an - bn
  const toText = (value: any): string => {
    if (typeof value === 'object') {
      try { return value instanceof Date ? value.toISOString() : JSON.stringify(value) }
      catch { return String(value) }
    }
    return String(value)
  }
  return collator.compare(toText(a), toText(b))
}

function validSort(key: unknown): key is string {
  return typeof key === 'string' && props.columns.some(column => column.key === key && column.sortable)
}

function initialSort(): SortState | undefined {
  try {
    const saved = props.sortStorageKey ? localStorage.getItem(props.sortStorageKey) : null
    if (saved) {
      const state = JSON.parse(saved) as Partial<SortState> | null
      if (validSort(state?.key)) return { key: state.key, order: state.order === 'desc' ? 'desc' : 'asc' }
    }
  } catch {
    // 浏览器限制存储时仍然可以按默认设置排序。
  }
  if (validSort(props.defaultSortKey)) return { key: props.defaultSortKey, order: props.defaultSortOrder }
}

function handleSort(_pagination: unknown, _filters: unknown, sorter: SorterResult<TableRow> | SorterResult<TableRow>[]) {
  const state = Array.isArray(sorter) ? sorter[0] : sorter
  const key = state?.columnKey
  if (!validSort(key)) return
  if (!state.order) {
    sort.value = undefined
    if (props.sortStorageKey) {
      try { localStorage.removeItem(props.sortStorageKey) }
      catch { /* 浏览器限制存储时仍然可以继续操作表格。 */ }
    }
    return
  }
  const order = state.order === 'descend' ? 'desc' : 'asc'
  sort.value = { key, order }
  if (props.sortStorageKey) {
    try { localStorage.setItem(props.sortStorageKey, JSON.stringify(sort.value)) }
    catch { /* 浏览器限制存储时保留当前排序。 */ }
  }
  if (props.serverSideSort) emit('sort', key, order)
}

function changeSelection(keys: (string | number)[], checked: boolean) {
  const next = new Set(props.selectedKeys)
  for (const key of keys) {
    if (checked) next.add(key)
    else next.delete(key)
  }
  const value = Array.from(next)
  emit('update:selectedKeys', value)
  emit('selectionChange', value)
}

function toggleAll(checked: boolean) {
  changeSelection(rows.value.map(row => row.key), checked)
}

function rowSelectionLabel(row: TableRow) {
  return typeof props.selectionLabel === 'function'
    ? props.selectionLabel(row.row)
    : props.selectionLabel || t('common.selectOption') + ' ' + row.key
}

function selectionControl(row?: TableRow) {
  return h(AntCheckbox, {
    'data-test': row ? 'select-row' : 'select-all',
    'aria-label': row ? rowSelectionLabel(row) : t('common.selectAll'),
    checked: row ? selected.value.has(row.key) : allSelected.value,
    indeterminate: !row && selectionMixed.value,
    onClick: (event: MouseEvent) => event.stopPropagation(),
    'onUpdate:checked': (checked: boolean) => row ? changeSelection([row.key], checked) : toggleAll(checked),
  })
}

const columns = computed<ColumnType<TableRow>[]>(() => {
  const firstIsSelect = props.columns[0]?.key === 'select'
  const mapped: ColumnType<TableRow>[] = props.columns.map((column, index) => ({
    key: column.key,
    className: column.class,
    title: () => renderSlots['header-' + column.key]?.({ column: props.columns[index], sortKey: sort.value?.key ?? '', sortOrder: sort.value?.order ?? 'asc' }) ?? column.label,
    align: column.align ?? (column.class?.includes('text-center') ? 'center' : column.class?.includes('text-right') ? 'right' : 'left'),
    width: column.width,
    fixed: props.stickyFirstColumn && (index === 0 || (firstIsSelect && index === 1)) ? 'left'
      : props.stickyActionsColumn && column.key === 'actions' ? 'right' : undefined,
    ...(column.sortable ? { sorter: true, sortOrder: sort.value?.key === column.key ? (sort.value.order === 'asc' ? 'ascend' : 'descend') : null } : {}),
    customRender: ({ record }) => {
      const value = record.row?.[column.key]
      return renderSlots['cell-' + column.key]?.({ row: record.row, value, expanded: false })
        ?? (column.formatter ? column.formatter(value, record.row) : value)
    },
  }))
  if (props.selectable) mapped.unshift({
    key: '__row_selection',
    align: 'center',
    width: 44,
    fixed: props.stickyFirstColumn ? 'left' : undefined,
    title: () => selectionControl(),
    customRender: ({ record }) => selectionControl(record),
  })
  return mapped
})

function activateRow(item: TableRow, event: Event) {
  if (!props.clickableRows) return
  if (event.target instanceof Element && event.target.closest('button, a, input, select, textarea, label, [role="button"], [role="menuitem"]')) return
  emit('rowClick', item.row)
}

function rowAttributes(item: TableRow) {
  return {
    'data-row-id': item.key,
    'data-index': item.index,
    tabindex: props.clickableRows ? 0 : undefined,
    class: {
      'data-table-clickable': props.clickableRows,
      'ant-table-row-selected': props.selectable && selected.value.has(item.key),
    },
    onClick: (event: MouseEvent) => activateRow(item, event),
    onKeydown: (event: KeyboardEvent) => {
      if (event.key === 'Enter' && event.target === event.currentTarget) activateRow(item, event)
    },
  }
}

const virtualizer = useVirtualizer<HTMLElement, Element>(computed(() => ({
  count: shouldVirtualize.value ? rows.value.length : 0,
  getScrollElement: () => viewport.value,
  getItemKey: (index: number) => rows.value[index]?.key ?? index,
  estimateSize: () => props.estimateRowHeight,
  overscan: props.overscan,
  // 切换筛选或布局时读取到的瞬时零高度不能覆盖有效窗口。
  initialRect: { width: 0, height: typeof window === 'undefined' ? 600 : Math.max(window.innerHeight - 320, 400) },
  observeElementRect: (instance, emitRect) => observeElementRect(instance, rect => {
    if (rect.height > 0) emitRect(rect)
  }),
  useAnimationFrameWithResizeObserver: true,
})))
const windowRows = computed(() => virtualizer.value.getVirtualItems())
const visibleRows = computed(() => shouldVirtualize.value
  ? windowRows.value.map(item => rows.value[item.index]).filter((item): item is TableRow => !!item)
  : rows.value)
const topPadding = computed(() => shouldVirtualize.value ? windowRows.value[0]?.start ?? 0 : 0)
const bottomPadding = computed(() => {
  if (!shouldVirtualize.value) return 0
  const last = windowRows.value.at(-1)
  return last ? virtualizer.value.getTotalSize() - last.end : 0
})

function measure(element: unknown) {
  if (element instanceof Element) virtualizer.value.measureElement(element)
}

function spacer(height: number, key: string) {
  return height > 0 ? h('tr', { key, 'aria-hidden': 'true', class: 'data-table-spacer' }, [
    h('td', { colspan: columnCount.value, style: { height: height + 'px', padding: 0, border: 0 } }),
  ]) : null
}

// Ant Table 负责列、表头和排序，表体扩展点接入已有的可变行高虚拟器。
const components = {
  body: {
    wrapper: defineComponent({
      inheritAttrs: false,
      setup(_, { attrs, slots }) {
        return () => h('tbody', attrs, [
          spacer(topPadding.value, 'top'), slots.default?.(), spacer(bottomPadding.value, 'bottom'),
        ])
      },
    }),
    row: defineComponent({
      inheritAttrs: false,
      setup(_, { attrs, slots }) {
        return () => h('tr', {
          ...attrs,
          ref: shouldVirtualize.value && attrs['data-index'] != null ? measure : undefined,
        }, slots.default?.())
      },
    }),
  },
}

const identities = computed(() => sortedData.value.map(row => resolveStableKey(row)
  ?? (row && typeof row === 'object' ? row as object : Symbol('row'))))
watch(identities, (next, previous) => {
  const keys = new Set(next)
  const previousKeys = new Set(previous)
  if (keys.size === next.length && previousKeys.size === previous.length &&
      next.length === previous.length && previous.every(key => keys.has(key))) return
  // 新页或新筛选结果不能沿用旧行的 DOM 与高度缓存。
  virtualizer.value.measureElement(null)
  virtualizer.value.measure()
}, { flush: 'post' })

function findViewport() {
  viewport.value = wrapper.value?.querySelector<HTMLElement>('.ant-table-content') ?? null
}

onMounted(() => {
  sort.value = initialSort()
  findViewport()
})
watch(desktop, async () => { await nextTick(); findViewport() })
watch(sortKeys, () => {
  if (!validSort(sort.value?.key)) sort.value = initialSort()
}, { flush: 'post' })

defineExpose({ virtualizer, shouldVirtualize, sortedData: computed(() => [...sortedData.value]), resolveRowKey, tableWrapperEl: viewport })
</script>

<template>
  <div
    ref="wrapper"
    class="ikun-data-table"
    :class="{ 'table-wrapper': desktop, 'data-table-fluid': fluid, 'data-table-fixed-width': fixedWidth != null }"
  >
    <AntTable
      v-if="desktop"
      :columns="columns"
      :data-source="visibleRows"
      :custom-row="rowAttributes"
      :components="components"
      :pagination="false"
      :loading="loading"
      :scroll="{ x: fixedWidth ?? (fluid ? '100%' : 'max-content'), scrollToFirstRowOnChange: false }"
      :table-layout="fluid || fixedWidth != null ? 'fixed' : 'auto'"
      :show-sorter-tooltip="false"
      :sort-directions="sortDirections"
      row-key="key"
      size="middle"
      @change="handleSort"
    >
      <template #emptyText>
        <slot name="empty"><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('empty.noData')" /></slot>
      </template>
    </AntTable>

    <AntSpin v-else :spinning="loading">
      <div v-if="rows.length" class="data-table-mobile">
        <AntCheckbox v-if="selectable" class="data-table-mobile-select" data-test="select-all-mobile"
          :checked="allSelected" :indeterminate="selectionMixed" @update:checked="toggleAll">
          {{ t('common.selectAll') }}
        </AntCheckbox>
        <AntCard v-for="item in rows" :key="item.key" size="small" class="data-table-mobile-row"
          :class="{ 'data-table-mobile-selected': selectable && selected.has(item.key) }" v-bind="rowAttributes(item)">
          <AntCheckbox v-if="selectable" data-test="select-row" :aria-label="rowSelectionLabel(item)"
            :checked="selected.has(item.key)" @click.stop @update:checked="changeSelection([item.key], $event)" />
          <slot name="mobile-row" :row="item.row">
            <div v-for="column in dataColumns" :key="column.key" :data-field="column.key" class="data-table-mobile-field min-w-0">
              <span>{{ column.label }}</span>
              <div class="min-w-0 max-w-full">
              <RenderTableCell :name="'cell-' + column.key" :row="item.row" :value="item.row?.[column.key]" :column="column" />
              </div>
            </div>
            <div v-if="hasActions" class="data-table-mobile-actions">
              <slot name="cell-actions" :row="item.row" :value="item.row?.actions" :expanded="false" />
            </div>
          </slot>
        </AntCard>
      </div>
      <slot v-else-if="!loading" name="empty">
        <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('empty.noData')" />
      </slot>
      <div v-else class="data-table-loading" />
    </AntSpin>
  </div>
</template>

<style scoped>
.ikun-data-table {
  min-width: 0;
  min-height: 0;
  font-family: var(--ikun-font-ui, inherit);
}
.ikun-data-table.table-wrapper {
  display: flex;
  flex: 1;
  flex-direction: column;
  overflow: hidden;
  isolation: isolate;
}
.table-wrapper :deep(.ant-table-wrapper),
.table-wrapper :deep(.ant-spin-nested-loading),
.table-wrapper :deep(.ant-spin-container),
.table-wrapper :deep(.ant-table),
.table-wrapper :deep(.ant-table-container),
.table-wrapper :deep(.ant-table-content) {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
.table-wrapper :deep(.ant-table-content) {
  overflow-y: auto !important;
  scrollbar-color: color-mix(in srgb, var(--ikun-muted, #666) 55%, transparent) transparent;
  scrollbar-width: thin;
}
.ikun-data-table :deep(.ant-table-content > table) { flex: none; }
.data-table-fluid :deep(.ant-table-content > table) { min-width: 100%; }
/* 覆盖 Ant 的内联最小宽度，避免宽屏或隐藏列后剩余列被拉伸。 */
.data-table-fixed-width :deep(.ant-table-content > table) { min-width: 0 !important; }
.ikun-data-table :deep(.ant-table-thead) { position: sticky; inset-block-start: 0; z-index: 4; }
.ikun-data-table :deep(.ant-table-thead > tr > th) {
  background: color-mix(in srgb, var(--ikun-panel, #fff) 95%, var(--ikun-text, #1f1f1f));
  color: var(--ikun-muted, #666);
  font-size: 13px;
  font-weight: 500;
}
.ikun-data-table :deep(.ant-table-tbody > tr > td) { border-color: var(--ikun-line, #e8e8e8); }
.ikun-data-table:not(.data-table-fluid, .data-table-fixed-width) :deep(th),
.ikun-data-table:not(.data-table-fluid, .data-table-fixed-width) :deep(td) { white-space: nowrap; }
.data-table-fluid :deep(.ant-table-tbody > tr > td) { overflow-wrap: anywhere; }
.data-table-fixed-width :deep(th),
.data-table-fixed-width :deep(td) { white-space: normal; overflow-wrap: anywhere; }
.ikun-data-table :deep(.data-table-clickable) { cursor: pointer; }
.ikun-data-table :deep(.data-table-clickable:focus-visible) { outline: 2px solid var(--ikun-accent, #0958d9); outline-offset: -2px; }
.data-table-mobile { display: grid; gap: 8px; }
.data-table-loading { min-height: 120px; }
.data-table-mobile-select { justify-self: end; }
.data-table-mobile-row { min-width: 0; border-color: var(--ikun-line); }
.data-table-mobile-row :deep(.ant-card-body) { display: grid; gap: 8px; }
.data-table-mobile-selected { border-color: var(--ikun-accent); }
.data-table-mobile-field { display: flex; justify-content: space-between; align-items: flex-start; gap: 10px; }
.data-table-mobile-field > span { flex-shrink: 0; color: var(--ikun-muted); font-size: 12px; }
.data-table-mobile-field > div { text-align: end; overflow-wrap: anywhere; }
.data-table-mobile-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; border-block-start: 1px solid var(--ikun-line); padding-block-start: 6px; }
</style>
