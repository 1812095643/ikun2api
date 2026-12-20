import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import type { TableProps } from 'ant-design-vue/es/table'
import type { SortOrder } from 'ant-design-vue/es/table/interface'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import type { BasePaginationResponse } from '@/types'

export type CodeSort = { sort_by: string; sort_order: 'asc' | 'desc' }

export function useCodeList<T>(
  defaultSort: string,
  fetchPage: (page: number, size: number, query: CodeSort & { search?: string }, signal: AbortSignal) => Promise<BasePaginationResponse<T>>,
  clearSelection?: () => void
) {
  const rows = shallowRef<T[]>([])
  const loading = ref(true)
  const failed = ref(false)
  const search = ref('')
  const page = ref(1)
  const size = ref(getPersistedPageSize())
  const total = ref(0)
  const sort = ref<CodeSort>({ sort_by: defaultSort, sort_order: 'desc' })
  const searchTerm = computed(() => search.value.trim() || undefined)
  let activeRequest: AbortController | undefined
  let searchTimer: ReturnType<typeof setTimeout> | undefined

  async function load() {
    clearTimeout(searchTimer)
    activeRequest?.abort()
    const request = new AbortController()
    activeRequest = request
    loading.value = true
    failed.value = false
    try {
      const result = await fetchPage(page.value, size.value, { ...sort.value, search: searchTerm.value }, request.signal)
      if (request.signal.aborted) return
      const lastPage = Math.max(1, Math.ceil(result.total / result.page_size))
      if (page.value > lastPage) {
        page.value = lastPage
        return load()
      }
      rows.value = result.items ?? []
      total.value = result.total
      size.value = result.page_size
    } catch {
      if (!request.signal.aborted) failed.value = true
    } finally {
      if (activeRequest === request) {
        activeRequest = undefined
        loading.value = false
      }
    }
  }

  function changePage(next: number) {
    page.value = next
    void load()
  }

  function changeSize(next: number) {
    size.value = next
    changePage(1)
  }

  function applyFilters() {
    clearSelection?.()
    changePage(1)
  }

  function updateSearch(value: string) {
    const previous = searchTerm.value
    search.value = value
    if (searchTerm.value === previous) return
    activeRequest?.abort()
    activeRequest = undefined
    clearSelection?.()
    page.value = 1
    if (!searchTerm.value) applyFilters()
    else {
      clearTimeout(searchTimer)
      loading.value = true
      searchTimer = setTimeout(load, 260)
    }
  }

  function sortable(key: string) {
    return {
      key,
      sorter: true as const,
      sortDirections: ['ascend', 'descend', 'ascend'] as SortOrder[],
      sortOrder: sort.value.sort_by === key ? (sort.value.sort_order === 'asc' ? 'ascend' as const : 'descend' as const) : null,
    }
  }

  const changeSort: NonNullable<TableProps<T>['onChange']> = (_, __, sorter, extra) => {
    if (extra.action !== 'sort' || Array.isArray(sorter) || typeof sorter.columnKey !== 'string') return
    sort.value = { sort_by: sorter.columnKey, sort_order: sorter.order === 'ascend' ? 'asc' : 'desc' }
    changePage(1)
  }

  onMounted(load)
  onUnmounted(() => {
    clearTimeout(searchTimer)
    activeRequest?.abort()
  })

  return { rows, loading, failed, search, searchTerm, sort, page, size, total, load, changePage, changeSize, applyFilters, updateSearch, sortable, changeSort }
}
