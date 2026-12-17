<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useStorage } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntMenu, { MenuItem } from 'ant-design-vue/es/menu'
import AntAlert from 'ant-design-vue/es/alert'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import {
  CopyOutlined, DeleteOutlined, DownOutlined, DownloadOutlined, EditOutlined,
  EyeInvisibleOutlined, EyeOutlined, PlusOutlined, PlayCircleOutlined, ReloadOutlined,
  SafetyCertificateOutlined, SearchOutlined, UploadOutlined, UndoOutlined
} from '@ant-design/icons-vue'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { Proxy, ProxyQualityCheckResult } from '@/types'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import UsageSettingsMenu from '@/components/usage/UsageSettingsMenu.vue'
import ImportDataModal from '@/components/admin/proxy/ImportDataModal.vue'
import ProxyEditorDrawer from '@/components/admin/proxy/ProxyEditorDrawer.vue'
import ProxyQualityDrawer from '@/components/admin/proxy/ProxyQualityDrawer.vue'
import CodexTicketProxyPool from '@/components/admin/proxy/CodexTicketProxyPool.vue'
import { CODEX_TICKET_ENABLED } from '@/utils/featureFlags'
import ProxyAccountsDialog from '@/components/admin/proxy/ProxyAccountsDialog.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useSwipeSelect } from '@/composables/useSwipeSelect'
import { useTableSelection } from '@/composables/useTableSelection'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { formatDateOnly, formatDateTime } from '@/utils/format'
import { proxyExpiryLabelKey, daysUntil, EXPIRY_WARN_DAYS, EXPIRY_DANGER_DAYS } from '@/utils/proxyExpiry'
import { proxyHostPort } from '@/utils/proxyUrl'

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const allColumns = computed<Column[]>(() => [
  { key: 'name', label: t('admin.proxies.columns.name'), sortable: true },
  { key: 'protocol', label: t('admin.proxies.columns.protocol'), sortable: true },
  { key: 'address', label: t('admin.proxies.columns.address') },
  { key: 'auth', label: t('admin.proxies.columns.auth') },
  { key: 'location', label: t('admin.proxies.columns.location') },
  { key: 'account_count', label: t('admin.proxies.columns.accounts'), sortable: true, align: 'center' },
  { key: 'latency', label: t('admin.proxies.columns.latency') },
  { key: 'expiry', label: t('admin.proxies.columns.expiry'), sortable: true },
  { key: 'created_at', label: t('admin.proxies.columns.createdAt'), sortable: true },
  { key: 'status', label: t('admin.proxies.columns.status'), sortable: true },
  { key: 'actions', label: t('admin.proxies.columns.actions'), align: 'center' }
])
const hiddenColumns = useStorage<string[]>('admin-proxies-hidden-columns', ['protocol', 'auth', 'created_at'])
const columnSettings = computed(() => allColumns.value.filter(col => !['name', 'actions'].includes(col.key))
  .map(({ key, label }) => ({ key, label, checked: !hiddenColumns.value.includes(key) })))
const columns = computed(() => allColumns.value.filter(col => !hiddenColumns.value.includes(col.key)))
function toggleColumn(key: string) {
  if (hiddenColumns.value.includes(key)) {
    hiddenColumns.value = hiddenColumns.value.filter(col => col !== key)
  } else {
    hiddenColumns.value.push(key)
    if (key === 'auth') clearPasswords()
    if (sortState.sort_by === key) handleSort('id', 'desc')
  }
}

const protocolOptions = computed(() => [
  { value: '', label: t('admin.proxies.allProtocols') },
  { value: 'http', label: 'HTTP' },
  { value: 'https', label: 'HTTPS' },
  { value: 'socks5', label: 'SOCKS5' },
  { value: 'socks5h', label: 'SOCKS5H' }
])

const statusOptions = computed(() => [
  { value: '', label: t('admin.proxies.allStatus') },
  { value: 'active', label: t('admin.accounts.status.active') },
  { value: 'inactive', label: t('admin.accounts.status.inactive') },
  { value: 'expired', label: t('admin.proxies.expired') }
])

const proxies = ref<Proxy[]>([])
const visiblePasswords = reactive(new Map<number, string>())
let credentialsController = new AbortController()
const listFailed = ref(false)
const searchPending = ref(false)
const loading = ref(false)
const searchQuery = ref('')
const filters = reactive({
  protocol: '',
  status: ''
})
const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0
})
const sortState = reactive({
  sort_by: 'id',
  sort_order: 'desc' as 'asc' | 'desc'
})

const showEditor = ref(false)
const showImportData = ref(false)
const showBatchDeleteDialog = ref(false)
const showExportDataDialog = ref(false)
const deleting = ref(false)
const exportingData = ref(false)
const testingProxyIds = ref<Set<number>>(new Set())
const qualityCheckingProxyIds = ref<Set<number>>(new Set())
const batchTesting = ref(false)
const batchQualityChecking = ref(false)
const proxyTableRef = ref<HTMLElement | null>(null)
const {
  selectedIds, setSelectedIds,
  selectedCount,
  isSelected,
  select,
  deselect,
  clear: clearSelectedProxies,
  removeMany: removeSelectedProxies,
  batchUpdate
} = useTableSelection<Proxy>({
  rows: proxies,
  getId: (proxy) => proxy.id
})
useSwipeSelect(proxyTableRef, {
  isSelected,
  select,
  deselect,
  batchUpdate
})
const accountsProxy = ref<Proxy | null>(null)
const editingProxy = ref<Proxy | null>(null)
const deletingProxy = ref<Proxy | null>(null)
const qualityReport = ref<{ proxy: Proxy; result: ProxyQualityCheckResult } | null>(null)
const hasFilters = computed(() => Boolean(searchQuery.value.trim() || filters.protocol || filters.status))
const batchBusy = computed(() => batchTesting.value || batchQualityChecking.value)
const canProcess = computed(() => !loading.value && !searchPending.value && !listFailed.value && (selectedCount.value > 0 || pagination.total > 0))
const batchScope = computed(() => selectedCount.value
  ? t('admin.proxies.selectedProxies', { count: selectedCount.value })
  : t(hasFilters.value ? 'admin.proxies.matchedProxies' : 'admin.proxies.allProxies', { count: pagination.total }))

function openEditor(proxy: Proxy | null) {
  editingProxy.value = proxy
  showEditor.value = true
}
function closeEditor() {
  showEditor.value = false
  editingProxy.value = null
}
function clearPasswords() {
  credentialsController.abort()
  credentialsController = new AbortController()
  visiblePasswords.clear()
}
let abortController: AbortController | null = null

const isAbortError = (error: unknown) => {
  if (!error || typeof error !== 'object') return false
  const maybeError = error as { name?: string; code?: string }
  return maybeError.name === 'AbortError' || maybeError.code === 'ERR_CANCELED'
}

const buildProxyQueryFilters = () => ({
  protocol: filters.protocol || undefined,
  status: (filters.status || undefined) as 'active' | 'inactive' | 'expired' | undefined,
  search: searchQuery.value.trim() || undefined,
  sort_by: sortState.sort_by,
  sort_order: sortState.sort_order
})

const loadProxies = async () => {
  clearPasswords()
  clearTimeout(searchTimeout)
  listFailed.value = false
  searchPending.value = false
  if (abortController) {
    abortController.abort()
  }
  const currentAbortController = new AbortController()
  abortController = currentAbortController
  loading.value = true
  try {
    const response = await adminAPI.proxies.list(
      pagination.page,
      pagination.page_size,
      buildProxyQueryFilters(),
      { signal: currentAbortController.signal }
    )
    if (currentAbortController.signal.aborted || abortController !== currentAbortController) {
      return
    }
    if (pagination.page > Math.max(response.pages, 1)) {
      pagination.page = Math.max(response.pages, 1)
      void loadProxies()
      return
    }
    proxies.value = response.items
    pagination.total = response.total
  } catch (error) {
    if (currentAbortController.signal.aborted || isAbortError(error)) {
      return
    }
    proxies.value = []
    pagination.total = 0
    listFailed.value = true
  } finally {
    if (abortController === currentAbortController) {
      loading.value = false
      abortController = null
    }
  }
}

function resetFilters() {
  searchQuery.value = ''
  filters.protocol = ''
  filters.status = ''
  handleFilterChange()
}
const handleFilterChange = () => {
  clearSelectedProxies()
  pagination.page = 1
  loadProxies()
}

let searchTimeout: ReturnType<typeof setTimeout>
const handleSearch = (value: string) => {
  searchQuery.value = value
  clearTimeout(searchTimeout)
  clearSelectedProxies()
  pagination.page = 1
  searchPending.value = true
  searchTimeout = setTimeout(handleFilterChange, 300)
}

const handlePageChange = (page: number) => {
  pagination.page = page
  loadProxies()
}

const handlePageSizeChange = (pageSize: number) => {
  pagination.page_size = pageSize
  pagination.page = 1
  loadProxies()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  sortState.sort_by = key
  sortState.sort_order = order
  pagination.page = 1
  loadProxies()
}

const handleDataImported = () => {
  showImportData.value = false
  loadProxies()
}

const applyLatencyResult = (
  proxyId: number,
  result: {
    success: boolean
    latency_ms?: number
    message?: string
    ip_address?: string
    country?: string
    country_code?: string
    region?: string
    city?: string
  }
) => {
  const target = proxies.value.find((proxy) => proxy.id === proxyId)
  if (!target) return
  if (result.success) {
    target.latency_status = 'success'
    target.latency_ms = result.latency_ms
    target.ip_address = result.ip_address
    target.country = result.country
    target.country_code = result.country_code
    target.region = result.region
    target.city = result.city
  } else {
    target.latency_status = 'failed'
    target.latency_ms = undefined
    target.ip_address = undefined
    target.country = undefined
    target.country_code = undefined
    target.region = undefined
    target.city = undefined
  }
  target.latency_message = result.message
  target.latency_checked_at = new Date().toISOString()
}

// 质量检测也会覆盖延迟、出口和地理位置，与服务端快照保持一致。
const applyQualityLatencyResult = (proxyId: number, result: ProxyQualityCheckResult) => {
  const baseStep = result.items.find((item) => item.target === 'base_connectivity')
  applyLatencyResult(proxyId, {
    success: baseStep?.status === 'pass',
    latency_ms: result.base_latency_ms || undefined,
    message: result.summary,
    ip_address: result.exit_ip,
    country: result.country,
    country_code: result.country_code,
    region: result.region,
    city: result.city
  })
}

const summarizeQualityStatus = (result: ProxyQualityCheckResult): Proxy['quality_status'] => {
  if (result.challenge_count > 0) return 'challenge'
  if (result.failed_count > 0) return 'failed'
  if (result.warn_count > 0) return 'warn'
  return 'healthy'
}

const applyQualityResult = (proxyId: number, result: ProxyQualityCheckResult) => {
  const target = proxies.value.find((proxy) => proxy.id === proxyId)
  if (!target) return
  target.quality_status = summarizeQualityStatus(result)
  target.quality_score = result.score
  target.quality_grade = result.grade
  target.quality_summary = result.summary
  target.quality_checked = result.checked_at
}

function savedEditor() {
  closeEditor()
  void loadProxies()
}
const formatLocation = (proxy: Proxy) => {
  const parts = [proxy.country || proxy.country_code, proxy.city || proxy.region].filter(Boolean)
  return parts.join(' · ')
}

const startTestingProxy = (proxyId: number) => {
  testingProxyIds.value = new Set([...testingProxyIds.value, proxyId])
}

const stopTestingProxy = (proxyId: number) => {
  const next = new Set(testingProxyIds.value)
  next.delete(proxyId)
  testingProxyIds.value = next
}

const startQualityCheckingProxy = (proxyId: number) => {
  qualityCheckingProxyIds.value = new Set([...qualityCheckingProxyIds.value, proxyId])
}

const stopQualityCheckingProxy = (proxyId: number) => {
  const next = new Set(qualityCheckingProxyIds.value)
  next.delete(proxyId)
  qualityCheckingProxyIds.value = next
}

const runProxyTest = async (proxyId: number, notify: boolean) => {
  startTestingProxy(proxyId)
  try {
    const result = await adminAPI.proxies.testProxy(proxyId)
    applyLatencyResult(proxyId, result)
    if (notify) {
      if (result.success) {
        const message = result.latency_ms
          ? t('admin.proxies.proxyWorkingWithLatency', { latency: result.latency_ms })
          : t('admin.proxies.proxyWorking')
        appStore.showSuccess(message)
      } else {
        appStore.showError(result.message || t('admin.proxies.proxyTestFailed'))
      }
    }
    return result
  } catch (error: any) {
    const message = error.response?.data?.detail || t('admin.proxies.failedToTest')
    applyLatencyResult(proxyId, { success: false, message })
    if (notify) {
      appStore.showError(message)
    }
    console.error('Error testing proxy:', error)
    return null
  } finally {
    stopTestingProxy(proxyId)
  }
}

const handleTestConnection = async (proxy: Proxy) => {
  await runProxyTest(proxy.id, true)
}

const handleQualityCheck = async (proxy: Proxy) => {
  startQualityCheckingProxy(proxy.id)
  try {
    const result = await adminAPI.proxies.checkProxyQuality(proxy.id)
    qualityReport.value = { proxy, result }

    applyQualityLatencyResult(proxy.id, result)
    applyQualityResult(proxy.id, result)

    appStore.showSuccess(
      t('admin.proxies.qualityCheckDone', { score: result.score, grade: result.grade })
    )
  } catch (error: any) {
    const message = error.response?.data?.detail || t('admin.proxies.qualityCheckFailed')
    appStore.showError(message)
    console.error('Error checking proxy quality:', error)
  } finally {
    stopQualityCheckingProxy(proxy.id)
  }
}

const runBatchProxyQualityChecks = async (ids: number[]) => {
  if (ids.length === 0) return { total: 0, healthy: 0, warn: 0, challenge: 0, failed: 0 }

  const concurrency = 3
  let index = 0
  let healthy = 0
  let warn = 0
  let challenge = 0
  let failed = 0

  const worker = async () => {
    while (index < ids.length) {
      const current = ids[index]
      index++
      startQualityCheckingProxy(current)
      try {
        const result = await adminAPI.proxies.checkProxyQuality(current)
        applyQualityLatencyResult(current, result)
        applyQualityResult(current, result)
        if (result.challenge_count > 0) {
          challenge++
        } else if (result.failed_count > 0) {
          failed++
        } else if (result.warn_count > 0) {
          warn++
        } else {
          healthy++
        }
      } catch {
        failed++
      } finally {
        stopQualityCheckingProxy(current)
      }
    }
  }

  const workers = Array.from({ length: Math.min(concurrency, ids.length) }, () => worker())
  await Promise.all(workers)
  return {
    total: ids.length,
    healthy,
    warn,
    challenge,
    failed
  }
}

const expiryLabel = (row: Proxy): string => {
  const { key, params } = proxyExpiryLabelKey(row.expires_at, row.status)
  return params ? t(key, params) : t(key)
}

function expiryTone(row: Proxy) {
  const days = row.expires_at ? daysUntil(row.expires_at) : Infinity
  if (row.status === 'expired' || days <= EXPIRY_DANGER_DAYS) return 'danger'
  return days <= EXPIRY_WARN_DAYS ? 'warning' : ''
}

const qualityOverallLabel = (status?: string) => {
  if (status === 'healthy') return t('admin.proxies.qualityStatusHealthy')
  if (status === 'warn') return t('admin.proxies.qualityStatusWarn')
  if (status === 'challenge') return t('admin.proxies.qualityStatusChallenge')
  return t('admin.proxies.qualityStatusFail')
}

const fetchAllProxiesForBatch = async (): Promise<Proxy[]> => {
  const pageSize = 200
  const result: Proxy[] = []
  let page = 1
  let totalPages = 1

  const query = buildProxyQueryFilters()
  while (page <= totalPages) {
    const response = await adminAPI.proxies.list(page, pageSize, query)
    result.push(...response.items)
    totalPages = response.pages || 1
    page++
  }

  return result
}

const runBatchProxyTests = async (ids: number[]) => {
  if (ids.length === 0) return
  const concurrency = 5
  let index = 0

  const worker = async () => {
    while (index < ids.length) {
      const current = ids[index]
      index++
      await runProxyTest(current, false)
    }
  }

  const workers = Array.from({ length: Math.min(concurrency, ids.length) }, () => worker())
  await Promise.all(workers)
}

const handleBatchTest = async () => {
  if (batchBusy.value) return

  batchTesting.value = true
  try {
    let ids: number[] = []
    if (selectedCount.value > 0) {
      ids = [...selectedIds.value]
    } else {
      const allProxies = await fetchAllProxiesForBatch()
      ids = allProxies.map((proxy) => proxy.id)
    }

    if (ids.length === 0) {
      appStore.showInfo(t('admin.proxies.batchTestEmpty'))
      return
    }

    await runBatchProxyTests(ids)
    appStore.showSuccess(t('admin.proxies.batchTestDone', { count: ids.length }))
    loadProxies()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.proxies.batchTestFailed'))
    console.error('Error batch testing proxies:', error)
  } finally {
    batchTesting.value = false
  }
}

const handleBatchQualityCheck = async () => {
  if (batchBusy.value) return

  batchQualityChecking.value = true
  try {
    let ids: number[] = []
    if (selectedCount.value > 0) {
      ids = [...selectedIds.value]
    } else {
      const allProxies = await fetchAllProxiesForBatch()
      ids = allProxies.map((proxy) => proxy.id)
    }

    if (ids.length === 0) {
      appStore.showInfo(t('admin.proxies.batchQualityEmpty'))
      return
    }

    const summary = await runBatchProxyQualityChecks(ids)
    appStore.showSuccess(
      t('admin.proxies.batchQualityDone', {
        count: summary.total,
        healthy: summary.healthy,
        warn: summary.warn,
        challenge: summary.challenge,
        failed: summary.failed
      })
    )
    loadProxies()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.proxies.batchQualityFailed'))
    console.error('Error batch checking quality:', error)
  } finally {
    batchQualityChecking.value = false
  }
}

const formatExportTimestamp = () => {
  const now = new Date()
  const pad2 = (value: number) => String(value).padStart(2, '0')
  return `${now.getFullYear()}${pad2(now.getMonth() + 1)}${pad2(now.getDate())}${pad2(now.getHours())}${pad2(now.getMinutes())}${pad2(now.getSeconds())}`
}

const handleExportData = async () => {
  if (exportingData.value) return
  exportingData.value = true
  try {
    const dataPayload = await adminAPI.proxies.exportData(
      selectedCount.value > 0
        ? { ids: selectedIds.value }
        : {
            filters: buildProxyQueryFilters()
          }
    )
    const timestamp = formatExportTimestamp()
    const filename = `sub2api-proxy-${timestamp}.json`
    const blob = new Blob([JSON.stringify(dataPayload, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    link.click()
    URL.revokeObjectURL(url)
    appStore.showSuccess(t('admin.proxies.dataExported'))
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.proxies.dataExportFailed'))
  } finally {
    exportingData.value = false
    showExportDataDialog.value = false
  }
}

const handleDelete = (proxy: Proxy) => {
  if ((proxy.account_count || 0) > 0) {
    appStore.showError(t('admin.proxies.deleteBlockedInUse'))
    return
  }
  deletingProxy.value = proxy
}

const openBatchDelete = () => {
  if (selectedCount.value === 0) {
    return
  }
  showBatchDeleteDialog.value = true
}

function cancelDelete() {
  deletingProxy.value = null
  showBatchDeleteDialog.value = false
}

const confirmDelete = async () => {
  if (!deletingProxy.value || deleting.value) return
  deleting.value = true
  try {
    await adminAPI.proxies.delete(deletingProxy.value.id)
    appStore.showSuccess(t('admin.proxies.proxyDeleted'))
    removeSelectedProxies([deletingProxy.value.id])
    deletingProxy.value = null
    loadProxies()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.proxies.failedToDelete'))
  } finally {
    deleting.value = false
  }
}

const confirmBatchDelete = async () => {
  if (deleting.value) return
  const ids = [...selectedIds.value]
  if (ids.length === 0) {
    showBatchDeleteDialog.value = false
    return
  }

  deleting.value = true
  try {
    const result = await adminAPI.proxies.batchDelete(ids)
    const deleted = result.deleted_ids?.length || 0
    const skipped = result.skipped?.length || 0

    if (deleted > 0) {
      appStore.showSuccess(t('admin.proxies.batchDeleteDone', { deleted, skipped }))
    } else if (skipped > 0) {
      appStore.showInfo(t('admin.proxies.batchDeleteSkipped', { skipped }))
    }

    clearSelectedProxies()
    showBatchDeleteDialog.value = false
    loadProxies()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.proxies.batchDeleteFailed'))
  } finally {
    deleting.value = false
  }
}

type ProxyCopyFormat = 'full' | 'withoutScheme' | 'address'

function getCopyFormats(row: Proxy): { label: string; kind: ProxyCopyFormat }[] {
  const formats: { label: string; kind: ProxyCopyFormat }[] = [{ label: t('admin.proxies.fullUrl'), kind: 'full' }]
  if (row.username || row.has_password) formats.push({ label: t('admin.proxies.withoutProtocol'), kind: 'withoutScheme' })
  formats.push({ label: proxyHostPort(row.host, row.port), kind: 'address' })
  return formats
}

async function togglePassword(row: Proxy) {
  if (visiblePasswords.delete(row.id)) return
  const signal = credentialsController.signal
  try {
    const fresh = await adminAPI.proxies.getCredentials(row.id, signal)
    if (!signal.aborted && fresh.password) visiblePasswords.set(row.id, fresh.password)
  } catch {
    if (!signal.aborted) appStore.showError(t('admin.proxies.credentialReadFailed'))
  }
}

async function copyProxyUrl(row: Proxy, kind: ProxyCopyFormat = 'full') {
  const signal = credentialsController.signal
  try {
    const fresh = kind !== 'address' && row.has_password ? await adminAPI.proxies.getCredentials(row.id, signal) : row
    if (signal.aborted) return
    if (kind !== 'address' && fresh.has_password && !fresh.password) throw new Error('Missing credential')
    const host = proxyHostPort(fresh.host, fresh.port)
    const auth = fresh.username && fresh.password ? `${encodeURIComponent(fresh.username)}:${encodeURIComponent(fresh.password)}@` : ''
    const value = kind === 'address' ? host : kind === 'withoutScheme' ? auth + host : `${fresh.protocol}://${auth}${host}`
    await copyToClipboard(value, t('admin.proxies.urlCopied'))
  } catch {
    if (!signal.aborted) appStore.showError(t('admin.proxies.credentialReadFailed'))
  }
}

onMounted(loadProxies)
onUnmounted(() => {
  credentialsController.abort()
  visiblePasswords.clear()
  clearTimeout(searchTimeout)
  abortController?.abort()
})
</script>

<template>
  <AppLayout>
    <TablePageLayout class="proxy-page">
      <template #table>
        <CodexTicketProxyPool v-if="CODEX_TICKET_ENABLED" />
        <header class="proxy-toolbar">
          <div class="proxy-filters">
            <AntInput :value="searchQuery" allow-clear :placeholder="t('admin.proxies.searchProxies')"
              :aria-label="t('admin.proxies.searchProxies')" @update:value="handleSearch" @press-enter="handleFilterChange">
              <template #prefix><SearchOutlined /></template>
            </AntInput>
            <AntSelect v-model:value="filters.protocol" :options="protocolOptions" :dropdown-match-select-width="false"
              :placeholder="t('admin.proxies.allProtocols')" :aria-label="t('admin.proxies.protocol')" @change="handleFilterChange" />
            <AntSelect v-model:value="filters.status" :options="statusOptions" :dropdown-match-select-width="false"
              :placeholder="t('admin.proxies.allStatus')" :aria-label="t('admin.proxies.status')" @change="handleFilterChange" />
          </div>
          <div class="proxy-tools">
            <AntButton v-if="hasFilters" class="reset-filter" :aria-label="t('common.reset')" :title="t('common.reset')" @click="resetFilters">
              <template #icon><UndoOutlined /></template>
            </AntButton>
            <AntButton :loading="loading" :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="loadProxies">
              <template #icon><ReloadOutlined /></template>
            </AntButton>
            <UsageSettingsMenu kind="column" :label="t('admin.groups.columnSettings')" :options="columnSettings" @toggle="toggleColumn" />
            <AntDropdown :trigger="['click']" placement="bottomRight" :disabled="!canProcess || batchBusy">
              <AntButton class="checks-trigger" :loading="batchBusy" :disabled="!canProcess">{{ t('admin.proxies.batchChecks') }}<DownOutlined /></AntButton>
              <template #overlay>
                <AntMenu :selectable="false">
                  <MenuItem key="scope" disabled>{{ batchScope }}</MenuItem>
                  <MenuItem key="test" @click="handleBatchTest"><PlayCircleOutlined /> {{ t('admin.proxies.testConnection') }}</MenuItem>
                  <MenuItem key="quality" @click="handleBatchQualityCheck"><SafetyCertificateOutlined /> {{ t('admin.proxies.qualityCheck') }}</MenuItem>
                </AntMenu>
              </template>
            </AntDropdown>
            <AntDropdown :trigger="['click']" placement="bottomRight">
              <AntButton class="transfer-trigger">{{ t('admin.proxies.transfers') }}<DownOutlined /></AntButton>
              <template #overlay>
                <AntMenu :selectable="false">
                  <MenuItem key="import" @click="showImportData = true"><UploadOutlined /> {{ t('admin.proxies.dataImport') }}</MenuItem>
                  <MenuItem key="export" :disabled="!canProcess" @click="showExportDataDialog = true">
                    <DownloadOutlined /> {{ t(selectedCount ? 'admin.proxies.dataExportSelected' : 'admin.proxies.dataExport') }}
                  </MenuItem>
                </AntMenu>
              </template>
            </AntDropdown>
            <AntButton type="primary" @click="openEditor(null)"><template #icon><PlusOutlined /></template>{{ t('admin.proxies.createProxy') }}</AntButton>
          </div>
        </header>
        <div v-if="selectedCount" class="proxy-selection">
          <span>{{ batchScope }}</span>
          <AntButton type="link" size="small" :disabled="batchBusy || !canProcess" @click="handleBatchTest">{{ t('admin.proxies.testConnection') }}</AntButton>
          <AntButton type="link" size="small" :disabled="batchBusy || !canProcess" @click="handleBatchQualityCheck">{{ t('admin.proxies.qualityCheck') }}</AntButton>
          <AntButton type="link" size="small" :disabled="!canProcess" @click="showExportDataDialog = true">{{ t('admin.proxies.dataExport') }}</AntButton>
          <AntButton type="link" size="small" danger :disabled="batchBusy || !canProcess" @click="openBatchDelete">{{ t('common.delete') }}</AntButton>
          <AntButton type="text" size="small" class="clear-selection" @click="clearSelectedProxies">{{ t('admin.proxies.clearAccountSelection') }}</AntButton>
        </div>
        <div ref="proxyTableRef" class="proxy-list">
          <DataTable :columns="columns" :data="proxies" :loading="loading" row-key="id" selectable :selected-keys="selectedIds"
            :selection-label="(row: Proxy) => row.name" :estimate-row-height="64" server-side-sort
            default-sort-key="id" default-sort-order="desc" @sort="handleSort" @update:selected-keys="setSelectedIds($event.map(Number))">
            <template #cell-name="{ row }">
              <div class="proxy-name">{{ row.name }}</div>
              <span v-if="hiddenColumns.includes('protocol')" class="meta">{{ row.protocol?.toUpperCase() }}</span>
            </template>
            <template #cell-protocol="{ value }"><AntTag>{{ value?.toUpperCase() }}</AntTag></template>
            <template #cell-address="{ row }">
              <div class="inline-data">
                <span class="endpoint">{{ proxyHostPort(row.host, row.port) }}</span>
                <AntDropdown :trigger="['contextmenu']" placement="bottomRight">
                  <AntButton type="text" size="small" :title="t('admin.proxies.copyProxyUrl')" :aria-label="t('admin.proxies.copyProxyUrl')" @click="copyProxyUrl(row)">
                    <template #icon><CopyOutlined /></template>
                  </AntButton>
                  <template #overlay>
                    <AntMenu :selectable="false">
                      <MenuItem v-for="fmt in getCopyFormats(row)" :key="fmt.kind" @click="copyProxyUrl(row, fmt.kind)">{{ fmt.label }}</MenuItem>
                    </AntMenu>
                  </template>
                </AntDropdown>
              </div>
            </template>
            <template #cell-auth="{ row }">
              <div v-if="row.username || row.has_password" class="inline-data">
                <div class="credentials">
                  <div v-if="row.username">{{ row.username }}</div>
                  <div v-if="row.has_password" class="meta">{{ visiblePasswords.get(row.id) || '••••••' }}</div>
                </div>
                <AntButton v-if="row.has_password" type="text" size="small"
                  :aria-label="t(visiblePasswords.has(row.id) ? 'admin.proxies.hideCredential' : 'admin.proxies.showCredential')" @click="togglePassword(row)">
                  <template #icon><EyeInvisibleOutlined v-if="visiblePasswords.has(row.id)" /><EyeOutlined v-else /></template>
                </AntButton>
              </div>
              <span v-else class="meta">—</span>
            </template>
            <template #cell-location="{ row }">
              <div v-if="row.ip_address" class="endpoint">{{ row.ip_address }}</div>
              <div v-if="formatLocation(row)" class="location" :class="{ meta: row.ip_address }">
                <img v-if="/^[a-z]{2}$/i.test(row.country_code)" :src="`https://unpkg.com/flag-icons/flags/4x3/${row.country_code.toLowerCase()}.svg`"
                  loading="lazy" alt="" width="16" height="12" referrerpolicy="no-referrer" />{{ formatLocation(row) }}
              </div>
              <span v-else-if="!row.ip_address" class="meta">—</span>
            </template>
            <template #cell-account_count="{ row }">
              <AntButton type="link" size="small" class="account-count" :title="t('admin.proxies.accountsDrawer', { name: row.name })"
                @click="accountsProxy = row">{{ row.account_count || 0 }}</AntButton>
            </template>
            <template #cell-latency="{ row }">
              <div :title="row.latency_checked_at ? t('admin.proxies.lastCheckedAt', { time: formatDateTime(row.latency_checked_at) }) : undefined">
                <span v-if="row.latency_status === 'failed'" class="danger" :title="row.latency_message">{{ t('admin.proxies.latencyFailed') }}</span>
                <span v-else-if="row.latency_ms != null" :class="row.latency_ms < 200 ? 'success' : 'warning'">{{ row.latency_ms }} ms</span>
                <span v-else class="meta">—</span>
                <div v-if="row.quality_checked != null" class="meta" :title="row.quality_summary">
                  {{ row.quality_grade || '—' }} · {{ row.quality_score ?? '—' }}
                  <span :class="{ danger: ['failed', 'challenge'].includes(row.quality_status), warning: row.quality_status === 'warn' }">{{ qualityOverallLabel(row.quality_status) }}</span>
                </div>
              </div>
            </template>
            <template #cell-expiry="{ row }">
              <div v-if="row.expires_at" :title="formatDateTime(row.expires_at)">
                <div>{{ formatDateOnly(row.expires_at) }}</div>
                <div class="meta" :class="expiryTone(row)">{{ expiryLabel(row) }}</div>
              </div>
              <span v-else class="meta">{{ t('admin.proxies.neverExpires') }}</span>
            </template>
            <template #cell-created_at="{ row }">
              <div>{{ formatDateOnly(row.created_at) }}</div>
              <div class="meta">{{ formatDateTime(row.created_at, { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }) }}</div>
            </template>
            <template #cell-status="{ row }">
              <AntBadge :status="row.status === 'active' ? 'success' : row.status === 'expired' ? 'error' : 'default'"
                :text="row.status === 'expired' ? t('admin.proxies.expired') : t(`admin.accounts.status.${row.status}`)" />
            </template>
            <template #cell-actions="{ row }">
              <div class="proxy-actions">
                <AntButton type="text" @click="openEditor(row)"><template #icon><EditOutlined /></template>{{ t('common.edit') }}</AntButton>
                <AntButton type="text" :loading="testingProxyIds.has(row.id)" :disabled="batchBusy || qualityCheckingProxyIds.has(row.id)"
                  :title="t('admin.proxies.testConnection')" @click="handleTestConnection(row)">
                  <template #icon><PlayCircleOutlined /></template>{{ t('admin.proxies.connectionTest') }}
                </AntButton>
                <AntButton type="text" :loading="qualityCheckingProxyIds.has(row.id)" :disabled="batchBusy || testingProxyIds.has(row.id)"
                  :title="t('admin.proxies.qualityCheck')" @click="handleQualityCheck(row)">
                  <template #icon><SafetyCertificateOutlined /></template>{{ t('admin.proxies.qualityTest') }}
                </AntButton>
                <AntButton type="text" danger :title="row.account_count ? t('admin.proxies.deleteBlockedInUse') : t('common.delete')"
                  :disabled="!!row.account_count" @click="handleDelete(row)"><template #icon><DeleteOutlined /></template>{{ t('common.delete') }}</AntButton>
              </div>
            </template>
            <template #empty>
              <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" class="proxy-empty"
                :description="t(listFailed ? 'admin.proxies.failedToLoad' : hasFilters ? 'admin.proxies.noMatches' : 'admin.proxies.noProxiesYet')">
                <AntButton v-if="listFailed" @click="loadProxies">{{ t('common.tryAgain') }}</AntButton>
                <AntButton v-else-if="hasFilters" @click="resetFilters">{{ t('common.reset') }}</AntButton>
              </AntEmpty>
            </template>
          </DataTable>
        </div>
      </template>
      <template #pagination>
        <UsagePagination :page="pagination.page" :total="pagination.total" :page-size="pagination.page_size" :loading="loading"
          @update:page="handlePageChange" @update:page-size="handlePageSizeChange" />
      </template>
    </TablePageLayout>
    <ProxyEditorDrawer v-if="showEditor" :key="editingProxy?.id" :proxy="editingProxy" @close="closeEditor" @saved="savedEditor" />
    <ImportDataModal v-if="showImportData" :show="showImportData" @close="showImportData = false" @imported="handleDataImported" />
    <ProxyAccountsDialog v-if="accountsProxy" :key="accountsProxy.id" :proxy="accountsProxy" @updated="loadProxies" @close="accountsProxy = null" />
    <ProxyQualityDrawer v-if="qualityReport" :proxy="qualityReport.proxy" :result="qualityReport.result" @close="qualityReport = null" />
    <AccountDrawer v-if="deletingProxy || showBatchDeleteDialog" :show="true" :busy="deleting"
      :title="t(deletingProxy ? 'admin.proxies.deleteProxy' : 'admin.proxies.batchDelete')" @close="cancelDelete">
      <AntAlert type="warning" show-icon :message="deletingProxy ? t('admin.proxies.deleteConfirmMessage', { name: deletingProxy.name })
        : t('admin.proxies.batchDeleteConfirm', { count: selectedCount })" />
      <template #footer>
        <AntButton :disabled="deleting" @click="cancelDelete">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" danger :loading="deleting" @click="deletingProxy ? confirmDelete() : confirmBatchDelete()">
          <template #icon><DeleteOutlined /></template>{{ t('common.delete') }}
        </AntButton>
      </template>
    </AccountDrawer>
    <AccountDrawer v-if="showExportDataDialog" :show="true" :title="t('admin.proxies.dataExport')" :busy="exportingData" @close="showExportDataDialog = false">
      <AntAlert type="warning" show-icon :message="batchScope" :description="t('admin.proxies.dataExportConfirmMessage')" />
      <template #footer>
        <AntButton :disabled="exportingData" @click="showExportDataDialog = false">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :loading="exportingData" @click="handleExportData">
          <template #icon><DownloadOutlined /></template>{{ t('admin.proxies.dataExportConfirm') }}
        </AntButton>
      </template>
    </AccountDrawer>
  </AppLayout>
</template>

<style scoped>
.proxy-page.table-page-layout {
  container-type: inline-size;
  height: auto;
  gap: 0;
  overflow: hidden;
  border: 1px solid var(--ikun-line);
  border-radius: var(--ikun-radius);
  background: var(--ikun-panel);
}
.proxy-page :deep(.card.table-scroll-container) { height: auto; flex: 1; border: 0; border-radius: 0; background: transparent; }
@media (min-width: 1024px) and (min-height: 620px) {
  .proxy-page.table-page-layout { max-height: calc(100dvh - var(--ikun-header-height, 64px) - 2 * var(--ikun-space-y, 24px)); }
}
.proxy-toolbar, .proxy-filters, .proxy-tools, .proxy-selection, .inline-data, .proxy-actions { display: flex; align-items: center; gap: 8px; }
.proxy-toolbar, .proxy-selection { flex: none; flex-wrap: wrap; padding: 10px 16px; border-block-end: 1px solid var(--ikun-line); }
.proxy-filters { flex: 1 1 334px; min-width: 0; }
.proxy-filters .ant-input-affix-wrapper { flex: 1; min-width: 0; }
.proxy-filters :deep(.ant-input-prefix) { margin-inline-end: 8px; color: var(--ikun-muted); }
.proxy-filters .ant-select { flex: 0 0 114px; min-width: 0; }
.proxy-tools { margin-inline-start: auto; flex-wrap: wrap; }
.proxy-tools :deep(.ant-btn:not(.ant-btn-icon-only)) { padding-inline: 12px; }
.proxy-tools :deep(.anticon-down) { font-size: 11px; }
.proxy-selection { background: color-mix(in srgb, var(--ikun-accent) 6%, transparent); color: var(--ikun-accent); }
.clear-selection { margin-inline-start: auto; }
.proxy-list { display: flex; flex-direction: column; min-height: 0; min-width: 0; flex: 1; font-variant-numeric: tabular-nums; }
.proxy-list :deep(.ant-table-thead > tr > th), .proxy-list :deep(.ant-table-tbody > tr > td) { padding: 10px 8px; }
.proxy-name, .location, .endpoint, .credentials { max-width: 156px; white-space: normal; overflow-wrap: anywhere; }
.proxy-name { min-width: 82px; }
.inline-data { gap: 2px; }
.inline-data .ant-btn { flex: none; color: var(--ikun-muted); }
.endpoint { max-width: 195px; font-size: var(--ikun-text-xs, 13px); }
.location { max-width: 154px; }
.location img { display: inline; vertical-align: -1px; margin-inline-end: 5px; }
.credentials { max-width: 128px; }
.meta { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.success { color: var(--ikun-balance-text); }
.warning { color: var(--ikun-vendor-warning); }
.danger { color: var(--ikun-notice-text); }
.proxy-actions { justify-content: center; gap: 1px; }
.proxy-actions .ant-btn.ant-btn-text { flex-direction: column; gap: 3px; line-height: 1.2; height: auto; font-size: var(--ikun-text-xs, 13px); padding: 3px 5px; }
.proxy-actions .ant-btn.ant-btn-text:not(:hover, :disabled) { color: var(--ikun-muted); }
.proxy-actions .anticon { font-size: 16px; }
.ant-btn.account-count { min-width: 36px; color: var(--ikun-accent); }
.proxy-empty { padding: 32px 0; }
@container (max-width: 926px) {
  .proxy-toolbar { gap: 6px; padding-inline: 10px; }
  .proxy-tools, .proxy-filters { gap: 6px; }
  .proxy-filters { flex-basis: 310px; }
  .proxy-filters .ant-select { flex-basis: 100px; }
  .proxy-tools :deep(.ant-btn:not(.ant-btn-icon-only)) { padding-inline: 8px; }
}
@container (max-width: 1080px) {
  .proxy-list :deep(.ant-table-thead > tr > th), .proxy-list :deep(.ant-table-tbody > tr > td) { padding-inline: 6px; }
  .proxy-name { max-width: 120px; }
  .location { max-width: 116px; }
  .proxy-actions .ant-btn.ant-btn-text { padding-inline: 3px; }
}
@container (max-width: 842px) {
  .proxy-tools :deep(.usage-settings-trigger .ant-btn > span:not(.anticon)) { display: none; }
  .proxy-tools :deep(.usage-settings-trigger .ant-btn) { width: 32px; padding: 0; }
  .proxy-tools :deep(.ant-btn:not(.ant-btn-icon-only)) { padding-inline: 6px; }
  .proxy-filters { flex-basis: 292px; }
  .proxy-toolbar:has(.reset-filter) .proxy-tools :deep(.anticon-down) { display: none; }
}
@container (max-width: 706px) {
  .proxy-filters { flex-basis: 100%; }
  .proxy-tools { width: 100%; }
  .proxy-tools :deep(.ant-btn-primary) { margin-inline-start: auto; }
  .proxy-selection { gap: 4px; }
}
@container (max-width: 548px) {
  .proxy-toolbar { display: grid; grid-template-columns: minmax(0, 1fr) repeat(2, 32px); gap: 8px 6px; }
  .proxy-toolbar:has(.reset-filter) { grid-template-columns: minmax(0, 1fr) repeat(3, 32px); }
  .proxy-filters, .proxy-tools { display: contents; }
  .proxy-filters .ant-input-affix-wrapper { grid-area: 1 / 1; }
  .proxy-filters .ant-select { width: calc(50% - 3px); grid-area: 2 / 1 / 3 / -1; }
  .proxy-filters .ant-select:last-child { justify-self: end; }
  .proxy-tools > .ant-btn-icon-only, .proxy-tools :deep(.usage-settings-trigger) { grid-row: 1; }
  .proxy-tools > .ant-btn:not(.ant-btn-icon-only) { grid-area: 3 / 1 / 4 / -1; width: calc((100% - 12px) / 3); padding-inline: 2px; }
  .proxy-tools > .checks-trigger { justify-self: start; }
  .proxy-tools > .transfer-trigger { justify-self: center; }
  .proxy-tools > .ant-btn-primary { justify-self: end; margin: 0; }
  .proxy-toolbar :deep(.ant-dropdown-trigger .anticon-down) { display: none; }
  .proxy-tools > .ant-btn:not(.ant-btn-icon-only) :deep(span:not(.anticon)) { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .proxy-selection { gap: 4px; }
  .inline-data { justify-content: flex-end; }
  .proxy-name, .location, .endpoint, .credentials { max-width: 100%; }
  .proxy-actions { gap: 10px; }
}
</style>
