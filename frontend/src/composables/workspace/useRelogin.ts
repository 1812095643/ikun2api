import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  reloginAPI,
  type ImportedPage,
  type LoginRun,
  type ReloginAccount,
  type ReloginOptions,
  type ReloginState
} from '@/api/relogin'
import { workspaceError } from '@/api/workspace'

export function useRelogin(initialTab = 'accounts') {
  const tab = ref(initialTab),
    accounts = ref<ReloginAccount[]>([]),
    imported = ref<ImportedPage | null>(null),
    history = ref<LoginRun[]>([]),
    settings = ref<ReloginState | null>(null),
    options = ref<ReloginOptions>({ groups: [], proxies: [] })
  const loading = ref(false),
    usageRefreshToken = ref(0),
    busy = ref(false),
    error = ref(''),
    notice = ref(''),
    search = ref(''),
    status = ref(''),
    importedQuery = ref(''),
    importedPage = ref(1)
  let alive = true,
    timer: ReturnType<typeof setInterval> | undefined,
    debounce: ReturnType<typeof setTimeout> | undefined
  const activeRuns = computed(() =>
    history.value.filter((run) => run.status === 'running' || run.status === 'challenge')
  )
  const visibleAccounts = computed(() =>
    accounts.value.filter(
      (account) =>
        (!status.value || account.status === status.value) &&
        (!search.value ||
          `${account.name} ${account.email}`.toLowerCase().includes(search.value.toLowerCase()))
    )
  )
  let importRequest = 0
  let refreshRequest = 0
  async function loadImported() {
    const request = ++importRequest
    try {
      const value = await reloginAPI.imported({
        page: importedPage.value,
        query: importedQuery.value
      })
      if (!alive || request !== importRequest) return
      imported.value = value?.items ? value : null
      if (!value?.items?.length && importedPage.value > 1) importedPage.value--
    } catch (e) {
      if (alive && request === importRequest) error.value = workspaceError(e)
    }
  }
  async function refresh(quiet = false, preserveError = false) {
    const request = ++refreshRequest
    const current = () => alive && request === refreshRequest
    if (!quiet) loading.value = true
    if (!quiet && !preserveError) error.value = ''
    try {
      const tasks: Promise<unknown>[] = []
      if (tab.value === 'accounts' || tab.value === 'history') {
        tasks.push(reloginAPI.history().then(items => { if (current()) history.value = items || [] }))
      }
      if (tab.value === 'accounts') {
        if (!quiet) usageRefreshToken.value++
        tasks.push(reloginAPI.accounts().then(items => { if (current()) accounts.value = items || [] }))
        if (!quiet) tasks.push(reloginAPI.settings().then(value => { if (current()) settings.value = value?.settings ? value : null }))
      }
      if (tab.value === 'imported' && !quiet) tasks.push(loadImported())
      await Promise.all(tasks)
    } catch (e) {
      if (current()) error.value = workspaceError(e)
    } finally {
      if (current()) loading.value = false
    }
  }
  async function act(action: () => Promise<unknown>, message: string) {
    if (busy.value) return false
    busy.value = true
    error.value = ''
    notice.value = ''
    try {
      await action()
      notice.value = message
      await refresh()
      return true
    } catch (e) {
      error.value = workspaceError(e)
      return false
    } finally {
      busy.value = false
    }
  }
  async function loadOptions() {
    if (busy.value) return false
    busy.value = true
    error.value = ''
    try { options.value = await reloginAPI.options(); return true }
    catch (e) { error.value = workspaceError(e); return false }
    finally { busy.value = false }
  }
  watch(tab, () => { clearTimeout(debounce); importRequest++; void refresh(false, true) })
  watch(importedPage, loadImported)
  watch(importedQuery, () => {
    clearTimeout(debounce)
    debounce = setTimeout(() => {
      if (importedPage.value === 1) void loadImported()
      else importedPage.value = 1
    }, 250)
  })
  onMounted(() => {
    void refresh()
    timer = setInterval(() => {
      if (
        document.visibilityState === 'visible' &&
        ['accounts', 'history'].includes(tab.value) &&
        activeRuns.value.some((run) => run.status === 'running') &&
        !busy.value && !loading.value
      )
        void refresh(true)
    }, 4000)
  })
  onBeforeUnmount(() => {
    alive = false
    clearInterval(timer)
    clearTimeout(debounce)
  })
  return {
    tab,
    accounts,
    imported,
    history,
    settings,
    options,
    loading,
    usageRefreshToken,
    busy,
    error,
    notice,
    search,
    status,
    importedQuery,
    importedPage,
    activeRuns,
    visibleAccounts,
    loadImported,
    loadOptions,
    refresh,
    act
  }
}
