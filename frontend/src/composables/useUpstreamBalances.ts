import { computed, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { upstreamBalancesAPI, type UpstreamBalance, type UpstreamBalanceDraft, type BalanceDefaults, type BalanceMonitoring } from '@/api/upstreamBalances'
import { getPersistedPageSize } from './usePersistedPageSize'
import { useAppStore } from '@/stores/app'
import { useUpstreamBalanceDisplay } from './useUpstreamBalanceDisplay'
import { balanceIssue, mergeUpstreamOrder, orderUpstreamBalances, upstreamHasError } from '@/utils/upstreamBalanceList'

export function useUpstreamBalances() {
  const app = useAppStore()
  const presentation = useUpstreamBalanceDisplay()
  const { display, initializeDisplay } = presentation
  const items = shallowRef<UpstreamBalance[]>([])
  const monitoring = shallowRef<BalanceMonitoring>({ monitor_enabled: true, interval_minutes: 30, threshold: 10, recipients: [] })
  const defaults = shallowRef<BalanceDefaults>({ ...monitoring.value, monitor_enabled: false, first_check: false })
  const submitted = shallowRef<string[]>([])
  const loading = shallowRef(true)
  const error = shallowRef('')
  const search = shallowRef('')
  const filter = shallowRef('all')
  const visibility = shallowRef('visible')
  const page = shallowRef(1)
  const pageSize = shallowRef(getPersistedPageSize())
  const selectedIDs = shallowRef<string[]>([])
  const refreshing = shallowRef<string | null>(null)
  const saving = shallowRef(false)
  const dragging = shallowRef(false)
  let stopped = false
  let active: AbortController | null = null
  let timer: ReturnType<typeof setTimeout> | undefined
  const ordered = computed(() => orderUpstreamBalances(items.value, display.value))
  const hiddenSet = computed(() => new Set(display.value.hidden))
  const hiddenCount = computed(() => items.value.filter(item => hiddenSet.value.has(item.id)).length)
  const matching = computed(() => {
    const query = search.value.trim().toLowerCase()
    return ordered.value.filter(row => {
      if (visibility.value !== 'all' && hiddenSet.value.has(row.id) !== (visibility.value === 'hidden')) return false
      return !query || [row.name, row.url, ...row.accounts.map(a => `#${a.id} ${a.name}`)]
        .some(value => value.toLowerCase().includes(query))
    })
  })
  const filters = {
    all: () => true,
    low: (row: UpstreamBalance) => row.alert.low,
    attention: (row: UpstreamBalance) => row.alert.low || !!balanceIssue(row),
    error: (row: UpstreamBalance) => !!balanceIssue(row),
    unchecked: (row: UpstreamBalance) => !row.last_checked_at,
    monitored: (row: UpstreamBalance) => row.config.monitor_enabled,
    unmonitored: (row: UpstreamBalance) => !row.config.monitor_enabled,
  }
  const counts = computed(() => Object.fromEntries(Object.entries(filters).map(([key, match]) =>
    [key, matching.value.filter(match).length])))
  const filtered = computed(() => matching.value.filter(filters[filter.value as keyof typeof filters] || filters.all))
  const targetIDs = computed(() => selectedIDs.value.length ? selectedIDs.value : filtered.value.map(row => row.id))
  const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value))
  const retryIDs = computed(() => filtered.value.filter(upstreamHasError).map(row => row.id))
  const uncheckedIDs = computed(() => filtered.value.filter(row => !row.last_checked_at && !row.queued && !row.checking).map(row => row.id))
  const progress = computed(() => {
    const ids = new Set(submitted.value)
    const waiting = items.value.filter(row => ids.has(row.id) && (row.checking || row.queued)).length
    return waiting ? `${ids.size - waiting} / ${ids.size}` : ''
  })
  const busy = computed(() => items.value.some(row => row.checking || row.queued))
  watch([search, filter, visibility, pageSize], () => { page.value = 1; selectedIDs.value = [] })
  watch(() => filtered.value.length, length => { page.value = Math.min(page.value, Math.max(1, Math.ceil(length / pageSize.value))) })
  // 轮询可能让行离开当前筛选范围，批量操作不得继续包含已不可见的选项。
  watch(filtered, rows => {
    if (!selectedIDs.value.length) return
    const ids = new Set(rows.map(row => row.id))
    selectedIDs.value = selectedIDs.value.filter(id => ids.has(id))
  })
  const toggling = shallowRef(new Set<string>())
  async function setMonitorEnabled(row: UpstreamBalance, enabled: boolean) {
    if (toggling.value.has(row.id) || enabled === row.config.monitor_enabled) return
    toggling.value = new Set(toggling.value).add(row.id)
    try {
      await upstreamBalancesAPI.setMonitorEnabled(row.id, enabled)
      await load(false)
      app.showSuccess(`${row.name} 已${enabled ? '开启' : '关闭'}余额监控`)
    } catch {
      app.showError('未能切换余额监控，请刷新列表后重试。')
    } finally {
      const next = new Set(toggling.value)
      next.delete(row.id)
      toggling.value = next
    }
  }
  function schedule() {
    clearTimeout(timer)
    if (!stopped) timer = setTimeout(() => { if (document.visibilityState !== 'hidden' && !dragging.value) void load(false); else schedule() }, busy.value ? 3000 : 30000)
  }
  function setDragging(value: boolean) { dragging.value = value; if (value) active?.abort() }
  function reorder(ids: string[]) {
    presentation.updateDisplay({ order: mergeUpstreamOrder(ordered.value.map(row => row.id), ids), sort_by: 'manual' })
  }
  function move(id: string, direction: number) {
    const ids = visible.value.map(row => row.id), index = ids.indexOf(id), next = index + direction
    if (index < 0 || next < 0 || next >= ids.length) return
    ;[ids[index], ids[next]] = [ids[next], ids[index]]
    reorder(ids)
  }
  function setHidden(ids: string[], hidden: boolean) {
    presentation.setHidden(ids, hidden)
    selectedIDs.value = selectedIDs.value.filter(id => !ids.includes(id))
  }
  function resetFilters() { search.value = ''; filter.value = 'all'; visibility.value = 'visible' }
  async function load(showLoading = true) {
    if (stopped) return
    active?.abort()
    const controller = new AbortController()
    active = controller
    if (showLoading) loading.value = true
    try {
      const data = await upstreamBalancesAPI.list(controller.signal)
      if (stopped || controller.signal.aborted) return
      initializeDisplay(data.display)
      items.value = data.items
      if (data.defaults) defaults.value = data.defaults
      if (data.monitoring) monitoring.value = data.monitoring
      error.value = ''
    } catch {
      if (!controller.signal.aborted) error.value = '上游列表加载失败，请重试。'
    } finally {
      if (active === controller) { loading.value = false; schedule() }
    }
  }
  async function refresh(id?: string, ids?: string[]) {
    if (refreshing.value !== null || ids?.length === 0) return
    refreshing.value = id || 'all'
    try {
      const result = await upstreamBalancesAPI.refresh(id, ids)
      if (result.queued) submitted.value = result.ids ?? (id ? [id] : [...(ids || [])])
      app.showSuccess(result.queued ? `已提交 ${result.queued} 个上游查询` : '正在查询或刚刚查询过，请稍候')
      await load(false)
    } catch { app.showError('无法发起余额查询，请重试。') }
    finally { refreshing.value = null }
  }
  async function save(id: string, draft: UpstreamBalanceDraft) {
    if (saving.value) return false
    saving.value = true
    try {
      await upstreamBalancesAPI.save(id, draft)
      app.showSuccess('上游设置已保存')
      await load(false)
      return true
    } catch (e) {
      app.showError((e as { message?: string }).message || '保存失败，请检查配置后重试。')
      return false
    } finally { saving.value = false }
  }
  onMounted(() => { void load() })
  onUnmounted(() => { stopped = true; clearTimeout(timer); active?.abort() })
  return { ...presentation, items, monitoring, defaults, retryIDs, uncheckedIDs, progress, targetIDs, toggling, setMonitorEnabled, loading, error, search, filter, visibility, page, pageSize, selectedIDs, refreshing, saving, filtered, visible, busy, hiddenCount, counts, load, refresh, save, setHidden, reorder, move, setDragging, resetFilters }
}
