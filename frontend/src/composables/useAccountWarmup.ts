import { onBeforeUnmount, onMounted, ref, shallowRef, watch, type Ref } from 'vue'
import { accountWarmupAPI, type WarmupRule, type WarmupRun, type WarmupState } from '@/api/accountWarmup'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

export function useAccountWarmup(accountId: Ref<number | null>, tab: Ref<string>) {
  const app = useAppStore()
  const state = ref<WarmupState>({ settings: { enabled: false }, rules: [], accounts: [], timezone: 'Asia/Shanghai', models: [], groups: [] })
  const runs = ref<WarmupRun[]>([])
  const selected = ref<Array<string | number>>([])
  const page = shallowRef(1)
  const pageSize = shallowRef(20)
  const total = shallowRef(0)
  const loading = shallowRef(false)
  const busy = shallowRef(false)
  const error = shallowRef('')
  const loadingRuns = shallowRef(false)
  const runsError = shallowRef('')
  let recordsVersion = 0
  let version = 0
  async function loadRuns() {
    const current = ++recordsVersion
    loadingRuns.value = true
    runsError.value = ''
    try {
      const records = await accountWarmupAPI.runs(page.value, pageSize.value, accountId.value ?? undefined)
      if (current !== recordsVersion) return
      runs.value = records.items
      total.value = records.total
    } catch {
      if (current === recordsVersion) {
        runs.value = []
        total.value = 0
        runsError.value = '无法读取执行记录，请刷新重试。'
      }
    } finally {
      if (current === recordsVersion) loadingRuns.value = false
    }
  }
  async function load() {
    loading.value = true
    error.value = ''
    const current = ++version
    try {
      const data = await accountWarmupAPI.get()
      if (current !== version) return
      state.value = data
      const ids = new Set(data.accounts.map(account => account.id))
      selected.value = selected.value.filter(id => ids.has(Number(id)))
    } catch {
      if (current === version) error.value = '无法读取热身配置，请刷新重试。'
    } finally {
      if (current === version) loading.value = false
    }
  }
  async function action(fn: () => Promise<unknown>, text = '已保存', refresh = true) {
    if (busy.value || loading.value) return false
    busy.value = true
    try {
      await fn()
      if (text) app.showSuccess(text)
      if (refresh) await load()
      return true
    } catch (err) {
      app.showError(extractApiErrorMessage(err, '操作未完成，请检查配置或刷新重试。'))
      return false
    } finally {
      busy.value = false
    }
  }
  const save = (rule: WarmupRule) => action(() => accountWarmupAPI.save(rule))
  watch(pageSize, () => { page.value = 1 })
  watch(accountId, () => {
    recordsVersion++
    page.value = 1
    runs.value = []
    total.value = 0
  })
  watch([tab, page, pageSize], () => { if (tab.value === 'runs') void loadRuns() })
  onMounted(load)
  onBeforeUnmount(() => { version++; recordsVersion++ })
  return { state, runs, selected, page, pageSize, total, loading, loadingRuns, busy, error, runsError, load, loadRuns, action, save }
}
