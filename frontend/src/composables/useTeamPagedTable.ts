import { shallowRef, watch } from 'vue'
import type { PaginatedResponse } from '@/types'
import { normalizeTablePageSize } from '@/utils/tablePreferences'

export function useTeamPagedTable<T>(
  load: (page: number, size: number, signal: AbortSignal) => Promise<PaginatedResponse<T>>,
  dependencies: () => unknown,
  enabled = () => true,
) {
  const page = shallowRef(1)
  const pageSize = shallowRef(normalizeTablePageSize(undefined))
  const total = shallowRef(0)
  const rows = shallowRef<T[]>([])
  const pending = shallowRef(false)
  const error = shallowRef<unknown>()
  const revision = shallowRef(0)

  watch([page, pageSize, dependencies, revision, enabled], async ([current, size, , , active], _, onCleanup) => {
    const controller = new AbortController()
    const { signal } = controller
    onCleanup(() => controller.abort())
    error.value = undefined
    if (!active) {
      rows.value = []
      total.value = 0
      pending.value = false
      return
    }
    pending.value = true
    try {
      const result = await load(current, size, signal)
      if (signal.aborted) return
      if (current > Math.max(1, result.pages)) {
        page.value = Math.max(1, result.pages)
        return
      }
      rows.value = result.items
      total.value = result.total
    } catch (e) {
      if (!signal.aborted) {
        error.value = e
        rows.value = []
        total.value = 0
      }
    } finally {
      if (!signal.aborted) pending.value = false
    }
  }, { immediate: true })

  function setPageSize(size: number) {
    pageSize.value = size
    page.value = 1
  }

  return { page, pageSize, total, rows, pending, error, setPageSize, refresh: () => { revision.value++ } }
}
