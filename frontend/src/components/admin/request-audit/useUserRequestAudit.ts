import { computed, onMounted, onUnmounted, reactive, ref, shallowRef, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI, type UserRequestAudit, type UserRequestAuditGroupStat, type UserRequestAuditModelFacet, type UserRequestAuditQuery, type UserRequestAuditExportFormat, type UserRequestAuditStatus } from '@/api/admin'
import type { UserRequestAuditConfig, UserRequestAuditConversation, UserRequestAuditExportJob } from '@/api/admin/userRequestAudit'
import type { AdminGroup } from '@/types'
import { useAppStore } from '@/stores'

import { extractApiErrorMessage } from '@/utils/apiError'

export function useUserRequestAudit(active: Readonly<Ref<boolean>>) {
  const { t } = useI18n()
  const appStore = useAppStore()
  const loading = ref(false)
  const items = ref<UserRequestAudit[]>([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(20)
  const retention = ref<number | null>(null)
  const cleanupInterval = ref<number | null>(null)
  const selectedGroupIDs = ref<number[]>([])
  const groups = ref<AdminGroup[]>([])
  const groupsLoading = ref(false)
  const groupsLoadFailed = ref(false)
  const savedConfig = shallowRef<UserRequestAuditConfig | null>(null)
  const configLoading = ref(false)
  const configError = ref('')
  const queryError = ref('')
  const listError = ref('')
  const statsError = ref('')
  const statusError = ref('')
  const storageOpen = ref(false)
  const exportsOpen = ref(false)
  let listRevision = 0
  let statsRevision = 0
  const configSaving = ref(false)
  const detailVisible = ref(false)
  const detailLoading = ref(false)
  const detail = ref<UserRequestAudit | null>(null)
  const expandedConversationID = ref<number | null>(null)
  const conversation = ref<UserRequestAuditConversation | null>(null)
  const conversationLoading = ref(false)
  const conversationError = ref('')
  const conversationMoreLoading = ref(false)
  // 分段读取会话，避免一次性载入整段请求与响应。
  const conversationWindow = 20
  let conversationRequest = 0
  let conversationController: AbortController | undefined
  const exporting = ref(false)
  const exportFormat = ref<UserRequestAuditExportFormat>('jsonl')
  const selectedConversationIDs = ref<number[]>([])
  const exportJobs = ref<UserRequestAuditExportJob[]>([])
  const jobsLoading = ref(false)
  const jobsError = ref('')
  const downloadingJobIDs = ref<string[]>([])
  const clearConfirmVisible = ref(false)
  const clearing = ref(false)
  let jobsTimer: ReturnType<typeof setTimeout> | undefined
  let jobsController: AbortController | undefined
  let unmounted = false
  const section = ref<'records' | 'groups'>('records')
  const groupLoading = ref(false)
  const groupStats = ref<UserRequestAuditGroupStat[]>([])
  const status = shallowRef<UserRequestAuditStatus | null>(null)
  const statusLoading = ref(false)
  const cleanupLoading = ref(false)
  let detailRequest = 0

  const filters = reactive<Record<string, string>>({ user_id: '', group_id: '', group_name: '', q: '', requested_model: '', response_id: '', client_request_id: '', status: '', protocol: '', start_time: '', end_time: '' })
  const appliedFilters = shallowRef<UserRequestAuditQuery>({})

  const modelFacets = ref<UserRequestAuditModelFacet[]>([])
  const modelsLoading = ref(false)
  let modelsController: AbortController | undefined
  const protocols = [ { value: 'anthropic_messages', label: 'Anthropic' }, { value: 'openai_responses', label: 'OpenAI Responses' }, { value: 'openai_chat_completions', label: 'OpenAI Chat' }, { value: 'openai_responses_ws', label: 'Responses WS' }, { value: 'typesafe_systemone', label: 'TypeSafe System One' }]
  const exportOptions = [{ value: 'jsonl', label: 'JSONL' }, { value: 'json', label: 'JSON' }]
  const protocolOptions = computed(() => [{ value: '', label: t('admin.userRequestAudit.allProtocols') }, ...protocols])
  const modelOptions = computed(() => {
    const counts = new Map<string, number>()
    for (const facet of modelFacets.value) {
      counts.set(facet.requested_model, (counts.get(facet.requested_model) ?? 0) + facet.requests)
    }
    return Array.from(counts, ([value, count]) => ({ value, label: value + ' · ' + t('admin.userRequestAudit.modelRequests', { count }) }))
  })
  const configDirty = computed(() => {
    const saved = savedConfig.value
    return !!saved && (saved.retention_days !== retention.value || saved.cleanup_interval_hours !== cleanupInterval.value ||
      saved.group_ids.length !== selectedGroupIDs.value.length || saved.group_ids.some(id => !selectedGroupIDs.value.includes(id)))
  })

  const detailKeys = ['id', 'created_at', 'updated_at', 'expires_at', 'user_id', 'api_key_id', 'group_id', 'group_name', 'protocol', 'endpoint', 'requested_model', 'upstream_model', 'client_request_id', 'response_id', 'previous_response_id', 'fallback_hash', 'status', 'input_usage', 'output_usage', 'cache_usage', 'conversation_key', 'last_error'] as const

  function protocolLabel(protocol: string) {
    return protocols.find(option => option.value === protocol)?.label || protocol || '—'
  }

  function closeConversation(): void {
    conversationRequest++
    conversationController?.abort()
    conversationController = undefined
    expandedConversationID.value = null
    conversation.value = null
    conversationLoading.value = false
    conversationMoreLoading.value = false
    conversationError.value = ''
  }



  async function loadConversation(id: number): Promise<void> {
    closeDetail()
    const token = ++conversationRequest
    conversationController?.abort()
    const controller = new AbortController()
    conversationController = controller
    expandedConversationID.value = id
    conversation.value = null
    conversationError.value = ''
    conversationMoreLoading.value = false
    conversationLoading.value = true
    try {
      const value = await adminAPI.userRequestAudit.getConversationWindow(id, 0, conversationWindow, controller.signal)
      if (token === conversationRequest && !controller.signal.aborted && !unmounted) conversation.value = value
    } catch (e: any) {
      if (token === conversationRequest && !controller.signal.aborted && !unmounted) conversationError.value = e?.message || t('admin.userRequestAudit.conversationLoadFailed')
    } finally {
      if (token === conversationRequest && !controller.signal.aborted && !unmounted) conversationLoading.value = false
    }
  }

  // 翻页只保留一个请求窗口，仍可回到前一段。
  function loadMoreConversation(): Promise<void> {
    return loadConversationPage(false)
  }

  function loadPreviousConversation(): Promise<void> {
    return loadConversationPage(true)
  }

  async function loadConversationPage(previous: boolean): Promise<void> {
    const base = conversation.value
    const id = expandedConversationID.value
    if (!base || !id || conversationMoreLoading.value) return
    if (previous ? base.request_start <= 1 : base.request_end >= base.request_count) return
    const offset = previous ? Math.max(0, base.request_start - 1 - conversationWindow) : base.request_end
    const token = ++conversationRequest
    const controller = new AbortController()
    conversationController = controller
    conversationMoreLoading.value = true
    try {
      const next = await adminAPI.userRequestAudit.getConversationWindow(id, offset, conversationWindow, controller.signal)
      if (token !== conversationRequest || controller.signal.aborted || unmounted) return
      if (next.request_start !== offset + 1) {
        // 归档变化导致位置不一致时重新读取首段。
        await loadConversation(id)
        return
      }
      conversation.value = next
    } catch (e: any) {
      if (token === conversationRequest && !controller.signal.aborted && !unmounted) appStore.showError(e?.message || t('admin.userRequestAudit.conversationLoadFailed'))
    } finally {
      if (token === conversationRequest && !controller.signal.aborted && !unmounted) conversationMoreLoading.value = false
    }
  }

  function query(): UserRequestAuditQuery {
    const result: UserRequestAuditQuery = {}
    for (const key of ['user_id', 'group_id'] as const) {
      const value = filters[key]?.trim()
      if (!value) continue
      const id = Number(value)
      if (!/^\d+$/.test(value) || !Number.isSafeInteger(id) || id <= 0) {
        throw new Error(t('admin.userRequestAudit.invalidID', { field: t(`admin.userRequestAudit.filters.${key}`) }))
      }
      result[key] = id
    }
    for (const key of ['group_name', 'q', 'requested_model', 'response_id', 'client_request_id', 'status', 'protocol'] as const) {
      const value = filters[key]?.trim()
      if (value) result[key] = value
    }
    for (const key of ['start_time', 'end_time'] as const) {
      const value = filters[key]?.trim()
      if (!value) continue
      const date = new Date(value)
      if (!Number.isFinite(date.getTime())) {
        throw new Error(t('admin.userRequestAudit.invalidTime', { field: t(`admin.userRequestAudit.filters.${key}`) }))
      }
      result[key] = date.toISOString()
    }
    return result
  }

  async function fetchItems() {
    const revision = ++listRevision
    listError.value = ''
    loading.value = true
    try {
      const res = await adminAPI.userRequestAudit.list({ ...appliedFilters.value, page: page.value, page_size: pageSize.value })
      if (revision !== listRevision || unmounted) return
      items.value = res.items ?? []
      total.value = res.total
    } catch (error: unknown) {
      if (revision === listRevision && !unmounted) listError.value = extractApiErrorMessage(error, t('admin.userRequestAudit.loadFailed'))
    } finally {
      if (revision === listRevision) loading.value = false
    }
  }

  async function fetchGroupStats() {
    const revision = ++statsRevision
    statsError.value = ''
    groupLoading.value = true
    try {
      const result = await adminAPI.userRequestAudit.getGroupStats(appliedFilters.value)
      if (revision === statsRevision && !unmounted) groupStats.value = result ?? []
    } catch (error: unknown) {
      if (revision === statsRevision && !unmounted) statsError.value = extractApiErrorMessage(error, t('admin.userRequestAudit.loadFailed'))
    } finally {
      if (revision === statsRevision) groupLoading.value = false
    }
  }

  async function fetchModelFacets() {
    modelsController?.abort()
    const controller = new AbortController()
    modelsController = controller
    modelsLoading.value = true
    try {
      // 候选模型不受当前所选模型限制。
      const params = { ...appliedFilters.value }
      delete params.requested_model
      const facets = await adminAPI.userRequestAudit.getModels(params, controller.signal)
      if (controller.signal.aborted || unmounted) return
      modelFacets.value = facets ?? []
    } catch (e: any) {
      if (controller.signal.aborted || unmounted) return
      appStore.showError(e?.message || t('admin.userRequestAudit.loadFailed'))
    } finally {
      if (!controller.signal.aborted && !unmounted) modelsLoading.value = false
    }
  }

  function refreshSection() {
    if (section.value === 'groups') void fetchGroupStats()
    else void fetchItems()
  }

  function applyFilters(): 'changed' | 'same' | 'invalid' {
    let next: UserRequestAuditQuery
    try {
      next = query()
      if (next.start_time && next.end_time && next.start_time > next.end_time) throw new Error(t('admin.userRequestAudit.timeOrder'))
      queryError.value = ''
    } catch (error: unknown) {
      queryError.value = extractApiErrorMessage(error, t('admin.userRequestAudit.loadFailed'))
      return 'invalid'
    }
    if (JSON.stringify(next) !== JSON.stringify(appliedFilters.value)) {
      selectedConversationIDs.value = []
      closeConversation()
      closeDetail()
      page.value = 1
      appliedFilters.value = next
      void fetchModelFacets()
      return 'changed'
    }
    return 'same'
  }

  function search(force = true) {
    const result = applyFilters()
    if (result === 'changed' || (force && result === 'same')) refreshSection()
  }

  function resetFilters() {
    Object.keys(filters).forEach(key => { filters[key] = '' })
    search()
  }

  function setSection(value: string | number) {
    if ((value !== 'records' && value !== 'groups') || section.value === value) return
    section.value = value
    search()
  }

  function changePage(value: number, size: number) {
    closeConversation()
    closeDetail()
    page.value = size === pageSize.value ? value : 1
    pageSize.value = size
    void fetchItems()
  }

  async function queueExport() {
    if (exporting.value || clearing.value || queryError.value || !exportsOpen.value || !active.value) return
    exporting.value = true
    try {
      const job = await adminAPI.userRequestAudit.export(appliedFilters.value, exportFormat.value, selectedConversationIDs.value)
      exportJobs.value = [job, ...exportJobs.value.filter(existing => existing.id !== job.id)]
      appStore.showSuccess(t('admin.userRequestAudit.exportQueued'))
      await refreshJobs()
    } catch (error: unknown) {
      appStore.showError(extractApiErrorMessage(error, t('admin.userRequestAudit.exportFailed')))
    } finally {
      exporting.value = false
    }
  }

  async function refreshJobs() {
    if (unmounted || clearing.value) return
    clearTimeout(jobsTimer)
    jobsController?.abort()
    const controller = new AbortController()
    jobsController = controller
    jobsLoading.value = true
    try {
      const jobs = await adminAPI.userRequestAudit.getExports(controller.signal)
      if (controller.signal.aborted || unmounted) return
      exportJobs.value = jobs ?? []
      jobsError.value = ''
    } catch (e: any) {
      if (controller.signal.aborted || unmounted) return
      jobsError.value = e?.message || t('admin.userRequestAudit.loadFailed')
    } finally {
      if (!controller.signal.aborted && !unmounted) {
        jobsLoading.value = false
        if (exportsOpen.value && active.value && exportJobs.value.some(job => job.status === 'queued' || job.status === 'running')) {
          jobsTimer = setTimeout(refreshJobs, 3000)
        }
      }
    }
  }

  async function downloadExport(job: UserRequestAuditExportJob) {
    downloadingJobIDs.value.push(job.id)
    try {
      const result = await adminAPI.userRequestAudit.downloadExport(job)
      if (unmounted) return
      const url = URL.createObjectURL(result.blob)
      const link = document.createElement('a')
      link.href = url
      link.download = result.filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    } catch (e: any) {
      appStore.showError(e?.message || t('admin.userRequestAudit.exportFailed'))
    } finally {
      downloadingJobIDs.value = downloadingJobIDs.value.filter(id => id !== job.id)
    }
  }

  async function clearArchives() {
    if (clearing.value || exporting.value || downloadingJobIDs.value.length || cleanupLoading.value || !clearConfirmVisible.value || !active.value) return
    clearing.value = true
    clearTimeout(jobsTimer)
    jobsController?.abort()
    try {
      const result = await adminAPI.userRequestAudit.clear()
      selectedConversationIDs.value = []
      closeConversation()
      closeDetail()
      clearConfirmVisible.value = false
      exportJobs.value = []
      page.value = 1
      appStore.showSuccess(result?.message || t('admin.userRequestAudit.clearSuccess'))
      refreshSection()
      await Promise.all([refreshStatus(), fetchModelFacets()])
    } catch (e: any) {
      appStore.showError(e?.message || t('admin.userRequestAudit.clearFailed'))
    } finally {
      clearing.value = false
      if (exportsOpen.value) await refreshJobs()
    }
  }

  function closeDetail() {
    detailRequest++
    detailVisible.value = false
    detailLoading.value = false
    detail.value = null
  }

  async function openDetail(id: number) {
    closeConversation()
    const token = ++detailRequest
    detailVisible.value = true
    detailLoading.value = true
    detail.value = null
    try {
      const value = await adminAPI.userRequestAudit.get(id)
      if (token === detailRequest) detail.value = value
    } catch (e: any) {
      if (token === detailRequest) {
        detailVisible.value = false
        appStore.showError(e?.message || t('admin.userRequestAudit.loadFailed'))
      }
    } finally {
      if (token === detailRequest) detailLoading.value = false
    }
  }

  function applyConfig(config: UserRequestAuditConfig) {
    if (!Array.isArray(config.group_ids) || config.group_ids.some(id => !Number.isInteger(id) || id <= 0)) {
      throw new Error(t('admin.userRequestAudit.configInvalid'))
    }
    savedConfig.value = { ...config, group_ids: [...config.group_ids] }
    resetConfig()
  }

  function resetConfig() {
    if (!savedConfig.value) return
    retention.value = savedConfig.value.retention_days
    cleanupInterval.value = savedConfig.value.cleanup_interval_hours
    selectedGroupIDs.value = [...savedConfig.value.group_ids]
  }

  function openStorage() {
    storageOpen.value = true
    if (!savedConfig.value && !configLoading.value) void loadConfig()
    else resetConfig()
    if ((!groups.value.length || groupsLoadFailed.value) && !groupsLoading.value) void loadGroups()
    void refreshStatus()
  }

  function closeStorage() {
    if (configSaving.value || clearing.value || cleanupLoading.value) return
    resetConfig()
    storageOpen.value = false
  }

  async function saveConfig() {
    const days = retention.value
    const hours = cleanupInterval.value
    if (configSaving.value || !configDirty.value || !savedConfig.value || groupsLoadFailed.value || groupsLoading.value) return
    if (days == null || hours == null || !Number.isInteger(days) || !Number.isInteger(hours) || days < 1 || days > 365 || hours < 1) {
      appStore.showError(t('admin.userRequestAudit.retentionInvalid'))
      return
    }
    configSaving.value = true
    try {
      applyConfig(await adminAPI.userRequestAudit.updateConfig({ retention_days: days, cleanup_interval_hours: hours, group_ids: [...selectedGroupIDs.value] }))
      appStore.showSuccess(t('admin.userRequestAudit.configSaved'))
    } catch (error: unknown) {
      appStore.showError(extractApiErrorMessage(error, t('admin.userRequestAudit.configFailed')))
    } finally {
      configSaving.value = false
    }
  }

  async function refreshStatus() {
    if (statusLoading.value) return
    statusLoading.value = true
    statusError.value = ''
    try {
      status.value = await adminAPI.userRequestAudit.getStatus()
    } catch (error: unknown) {
      statusError.value = extractApiErrorMessage(error, t('admin.userRequestAudit.loadFailed'))
    } finally {
      statusLoading.value = false
    }
  }

  async function runCleanup() {
    if (cleanupLoading.value || clearing.value) return
    cleanupLoading.value = true
    try {
      await adminAPI.userRequestAudit.cleanup()
      closeConversation()
      closeDetail()
      selectedConversationIDs.value = []
      page.value = 1
      refreshSection()
      await Promise.all([refreshStatus(), fetchModelFacets()])
      appStore.showSuccess(t('admin.userRequestAudit.cleanupSuccess'))
    } catch (error: unknown) {
      appStore.showError(extractApiErrorMessage(error, t('admin.userRequestAudit.cleanupFailed')))
    } finally {
      cleanupLoading.value = false
    }
  }

  async function loadConfig() {
    configLoading.value = true
    configError.value = ''
    try {
      applyConfig(await adminAPI.userRequestAudit.getConfig())
    } catch (error: unknown) {
      configError.value = extractApiErrorMessage(error, t('admin.userRequestAudit.configFailed'))
    } finally {
      configLoading.value = false
    }
  }

  async function loadGroups() {
    groupsLoading.value = true
    try {
      groups.value = await adminAPI.groups.getAllIncludingInactive()
      groupsLoadFailed.value = false
    } catch (e: any) {
      groupsLoadFailed.value = true
      appStore.showError(e?.message || t('admin.userRequestAudit.groupsLoadFailed'))
    } finally {
      groupsLoading.value = false
    }
  }

  function openExports() {
    const result = applyFilters()
    if (result === 'invalid') return
    if (result === 'changed') refreshSection()
    exportsOpen.value = true
    void refreshJobs()
  }

  function closeExports() {
    exportsOpen.value = false
    clearTimeout(jobsTimer)
  }

  watch(active, visible => {
    if (visible) return
    closeConversation()
    closeDetail()
    if (!clearing.value) clearConfirmVisible.value = false
    closeStorage()
    closeExports()
  })

  onMounted(() => {
    void fetchItems()
    void fetchModelFacets()
    void refreshStatus()
    void loadConfig()
  })

  onUnmounted(() => {
    unmounted = true
    detailRequest++
    listRevision++
    statsRevision++
    clearTimeout(jobsTimer)
    jobsController?.abort()
    conversationRequest++
    conversationController?.abort()
    modelsController?.abort()
  })

  return {
    loading, items, total, page, pageSize, retention, cleanupInterval, selectedGroupIDs, groups, groupsLoading, groupsLoadFailed,
    savedConfig, configLoading, configSaving, configError, configDirty, statusError, storageOpen, exportsOpen, queryError, listError, statsError,
    detailVisible, detailLoading, detail, detailKeys, expandedConversationID, conversation, conversationLoading, conversationError,
    conversationMoreLoading, conversationWindow, exporting, exportFormat, exportOptions, selectedConversationIDs, exportJobs, jobsLoading,
    jobsError, downloadingJobIDs, clearConfirmVisible, clearing, section, groupLoading, groupStats, status, statusLoading, cleanupLoading,
    filters, appliedFilters, modelsLoading, protocolOptions, modelOptions, protocolLabel,
    search, resetFilters, setSection, changePage, queueExport, refreshJobs, downloadExport, clearArchives,
    openDetail, closeDetail, loadConversation, loadMoreConversation, loadPreviousConversation, closeConversation,
    saveConfig, resetConfig, openStorage, closeStorage, refreshStatus, runCleanup, loadConfig, loadGroups, openExports, closeExports,
  }
}
