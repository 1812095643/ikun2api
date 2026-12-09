import { computed, reactive, shallowRef, watch, onScopeDispose } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI, usageAPI } from '@/api'
import type { BatchApiKeyUsageStats } from '@/api/usage'
import type { Column } from '@/components/common/types'
import type { ApiKey } from '@/types'
import { useAppStore } from '@/stores/app'
import { getPersistedPageSize, setPersistedPageSize } from '@/composables/usePersistedPageSize'

const HIDDEN_COLUMNS_KEY = 'api-key-hidden-columns'
const COLUMN_VERSION_KEY = 'api-key-column-settings-version'
const COLUMN_VERSION = 3
const DEFAULT_HIDDEN_COLUMNS = ['id', 'rate_limit', 'last_used_at', 'last_used_ip']
const ALWAYS_VISIBLE_COLUMNS = new Set(['name', 'actions'])

export function useKeyList() {
  const { t } = useI18n()
  const appStore = useAppStore()
  const allColumns = computed<Column[]>(() => [
    { key: 'name', label: t('common.name'), sortable: true, width: 140 },
    { key: 'id', label: t('keys.id'), sortable: true, width: 64 },
    { key: 'key', label: t('keys.apiKey'), width: 122 },
    { key: 'group', label: t('keys.group'), sortable: true, width: 140 },
    { key: 'current_concurrency', label: t('keys.currentConcurrency'), sortable: true, width: 116 },
    { key: 'usage', label: t('keys.usage'), width: 138 },
    { key: 'rate_limit', label: t('keys.rateLimitColumn'), width: 158 },
    { key: 'expires_at', label: t('keys.expiresAt'), sortable: true, width: 128 },
    { key: 'status', label: t('common.status'), sortable: true, width: 95 },
    { key: 'last_used_at', label: t('keys.lastUsedAt'), sortable: true, width: 132 },
    { key: 'last_used_ip', label: t('keys.lastUsedIP'), width: 146 },
    { key: 'created_at', label: t('keys.created'), sortable: true, width: 128 },
    { key: 'actions', label: t('common.actions'), width: 165 },
  ])
  const toggleableColumns = computed(() => allColumns.value.filter(column => !ALWAYS_VISIBLE_COLUMNS.has(column.key)))
  const hiddenColumns = shallowRef(readHiddenColumns())
  const columns = computed(() => allColumns.value.filter(column => !hiddenColumns.value.has(column.key)))
  const rows = shallowRef<ApiKey[]>([])
  const selectedIds = shallowRef<number[]>([])
  const selectedKeys = computed(() => rows.value.filter(key => selectedIds.value.includes(key.id)))
  const loading = shallowRef(true)
  const failed = shallowRef(false)
  const usageLoading = shallowRef(false)
  const usage = shallowRef<Record<string, BatchApiKeyUsageStats>>({})
  const paging = reactive({ page: 1, size: getPersistedPageSize(), total: 0 })
  const sort = reactive({ key: 'created_at', order: 'desc' as 'asc' | 'desc' })
  const search = shallowRef('')
  const group = shallowRef<number | string>('')
  const status = shallowRef('')
  const filtered = computed(() => Boolean(search.value.trim() || group.value !== '' || status.value))
  let controller: AbortController | undefined

  function saveHiddenColumns(values: Set<string>) {
    try {
      localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...values]))
      localStorage.setItem(COLUMN_VERSION_KEY, String(COLUMN_VERSION))
    } catch {
      // 浏览器禁用存储时，列设置在本次页面访问中仍然有效。
    }
  }

  function readHiddenColumns() {
    try {
      const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
      const parsed: unknown = saved ? JSON.parse(saved) : DEFAULT_HIDDEN_COLUMNS
      const validKeys = new Set(toggleableColumns.value.map(column => column.key))
      const hidden = new Set(Array.isArray(parsed) ? parsed.filter((key: unknown): key is string => typeof key === 'string' && validKeys.has(key)) : DEFAULT_HIDDEN_COLUMNS)
      const version = Number(localStorage.getItem(COLUMN_VERSION_KEY) ?? '1')
      if (version < 2) hidden.add('last_used_ip')
      if (version < 3) hidden.add('id')
      if (version !== COLUMN_VERSION) saveHiddenColumns(hidden)
      return hidden
    } catch {
      return new Set(DEFAULT_HIDDEN_COLUMNS)
    }
  }

  function toggleColumn(key: string) {
    if (!toggleableColumns.value.some(column => column.key === key)) return
    const next = new Set(hiddenColumns.value)
    if (next.has(key)) next.delete(key)
    else next.add(key)
    hiddenColumns.value = next
    saveHiddenColumns(next)
  }

  function select(ids: (number | string)[]) {
    const visibleIds = new Set(rows.value.map(key => key.id))
    selectedIds.value = [...new Set(ids.map(Number))].filter(id => visibleIds.has(id))
  }

  async function load() {
    controller?.abort()
    const request = new AbortController()
    controller = request
    loading.value = true
    failed.value = false
    usageLoading.value = false
    usage.value = {}
    const { signal } = request
    const query = search.value.trim()
    try {
      const response = await keysAPI.list(paging.page, paging.size, {
        ...(query ? { search: query } : {}),
        ...(status.value ? { status: status.value } : {}),
        ...(group.value !== '' ? { group_id: group.value } : {}),
        sort_by: sort.key,
        sort_order: sort.order,
      }, { signal })
      if (signal.aborted) return
      if (!response.items.length && paging.page > Math.max(1, response.pages)) {
        paging.page = Math.max(1, response.pages)
        return load()
      }
      rows.value = response.items
      paging.total = response.total
      select(selectedIds.value)
      if (response.items.length) void loadUsage(response.items.map(key => key.id), signal)
    } catch {
      if (signal.aborted) return
      failed.value = true
      appStore.showError(t('keys.failedToLoad'))
    } finally {
      if (controller === request) loading.value = false
    }
  }

  async function loadUsage(ids: number[], signal: AbortSignal) {
    // 用量独立加载，统计暂不可用时保留密钥操作。
    usageLoading.value = true
    try {
      const result = await usageAPI.getDashboardApiKeysUsage(ids, { signal })
      if (!signal.aborted) usage.value = result.stats
    } catch {
      // 空缺以破折号区分实际的零用量。
    } finally {
      if (!signal.aborted) usageLoading.value = false
    }
  }

  function filterChanged() {
    paging.page = 1
    select([])
    void load()
  }

  function clearFilters() {
    const searchWillChange = Boolean(search.value)
    search.value = ''
    group.value = ''
    status.value = ''
    // 有搜索文本时由防抖监听刷新，其他情况直接刷新。
    if (!searchWillChange) filterChanged()
  }

  function changeGroup(value: number | string) {
    group.value = value
    filterChanged()
  }

  function changeStatus(value: string) {
    status.value = value
    filterChanged()
  }

  function changePage(page: number, size: number) {
    select([])
    if (paging.size !== size) {
      paging.size = size
      paging.page = 1
      setPersistedPageSize(size)
    } else {
      paging.page = page
    }
    void load()
  }

  function changeSort(key: string, order: 'asc' | 'desc') {
    sort.key = key
    sort.order = order
    filterChanged()
  }

  function bulkUpdated(succeededIds: number[]) {
    select(selectedIds.value.filter(id => !succeededIds.includes(id)))
    void load()
  }

  function replaceKey(key: ApiKey) {
    rows.value = rows.value.map(item => item.id === key.id ? key : item)
  }

  watch(columns, current => {
    // 当前排序列被隐藏时，恢复列表和表头一致的默认排序。
    if (sort.key !== 'created_at' && !current.some(column => column.key === sort.key)) changeSort('created_at', 'desc')
  })
  onScopeDispose(() => controller?.abort())

  return { columns, toggleableColumns, hiddenColumns, toggleColumn, rows, selectedIds, selectedKeys,
    select, loading, failed, usageLoading, usage, paging, search, group, status, filtered,
    load, filterChanged, changeGroup, changeStatus, clearFilters, changePage, changeSort, bulkUpdated, replaceKey }
}
