import { computed, inject, onMounted, onUnmounted, provide, reactive, ref, shallowRef, toRaw, watch, type InjectionKey, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type {
  ContentModerationAPIKeyLoad,
  ContentModerationAPIKeyStatus,
  ContentModerationConfig,
  ContentModerationCustomCategory,
  ContentModerationExcludedAccount,
  ContentModerationLog,
  ContentModerationModelFilter,
  ContentModerationModelFilterType,
  ContentModerationRuntimeStatus,
  ContentModerationTestAuditResult,
  KeywordBlockingMode,
  ModerationMode,
  ModerationEngine,
  UpdateModerationEngineConfig,
  UpdateContentModerationConfig,
} from '@/api/admin/riskControl'
import type { AdminGroup, Proxy } from '@/types'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime as formatDateTimeValue } from '@/utils/format'

type SettingsTab = 'basic' | 'scope' | 'runtime' | 'response' | 'riskThresholds' | 'retention' | 'keywords'

function useRiskControl(active: Readonly<Ref<boolean>>, recordsVisible: Readonly<Ref<boolean>>) {
  type WorkerSlotState = 'active' | 'idle' | 'disabled'
  type APIKeysWriteMode = 'append' | 'replace'
  type ModerationScoreRow = {
    category: string
    score: number
    threshold: number
    hit: boolean
  }
  type RiskThresholdRow = {
    category: string
    value: number
    defaultValue: number
  }

  const maxModerationTestImages = 1
  const maxModerationTestImageSize = 8 * 1024 * 1024
  const maxVisibleApiKeyRows: number = 3
  const blockedKeywordMax = 10000
  const riskThresholdDefaults: Record<string, number> = {
    harassment: 98,
    'harassment/threatening': 90,
    hate: 65,
    'hate/threatening': 65,
    illicit: 95,
    'illicit/violent': 95,
    'self-harm': 65,
    'self-harm/intent': 85,
    'self-harm/instructions': 65,
    sexual: 65,
    'sexual/minors': 65,
    violence: 95,
    'violence/graphic': 95,
    probe: 90,
  }
  const riskThresholdCategories = Object.keys(riskThresholdDefaults)

  function riskThresholdCategoriesForEngine(engine: string): string[] {
    return riskThresholdCategories.filter(category => category !== 'probe' || engine === 'typesafe' || engine === 'cloudflare')
  }

  const { t } = useI18n()
  const appStore = useAppStore()
  const defaultBlockMessage = () => t('admin.riskControl.defaultBlockMessage')

  const loading = ref(true)
  const savedConfig = shallowRef<ContentModerationConfig | null>(null)
  const configError = ref('')
  const logsError = ref('')
  const statusError = ref('')
  const groupsError = ref('')
  const clearHashesOpen = ref(false)
  let logsRevision = 0
  let logsRequested = false
  const saving = ref(false)
  const logsLoading = ref(false)
  const statusLoading = ref(false)
  const apiKeyTestTarget = shallowRef<'input' | 'saved' | null>(null)
  const apiKeyTesting = computed(() => apiKeyTestTarget.value !== null)
  const hashActionLoading = ref(false)
  const unbanningUserID = ref<number | null>(null)
  const settingsOpen = ref(false)
  const activeSettingsTab = ref<SettingsTab>('basic')
  const flaggedHashInput = ref('')
  const groups = ref<AdminGroup[]>([])
  const proxies = ref<Proxy[]>([])
  const logs = ref<ContentModerationLog[]>([])
  const status = shallowRef<ContentModerationRuntimeStatus | null>(null)
  const testedApiKeyStatuses = ref<ContentModerationAPIKeyStatus[]>([])
  const pendingDeleteApiKeyHashes = ref<string[]>([])
  const apiKeyRowsExpanded = ref<boolean>(false)
  const moderationTestPrompt = ref('')
  const moderationTestImages = ref<string[]>([])
  const moderationTestResult = ref<ContentModerationTestAuditResult | null>(null)
  const moderationImageReading = shallowRef(false)
  let imageReadRevision = 0
  const inputDetailRow = ref<ContentModerationLog | null>(null)
  const savedEngine = ref<ModerationEngine>('openai')
  const activeEngineDraft = ref<ModerationEngine>('openai')
  const engineOptions: { value: ModerationEngine; label: string }[] = [{ value: 'openai', label: 'OpenAI' }, { value: 'typesafe', label: 'TypeSafe AI' }, { value: 'cloudflare', label: 'Cloudflare Workers AI' }]
  const engineLabel = (engine: ModerationEngine) => engineOptions.find(option => option.value === engine)?.label ?? engine
  const engineDefaults: Record<ModerationEngine, { base_url: string; model: string }> = {
    openai: { base_url: 'https://api.openai.com', model: 'omni-moderation-latest' },
    typesafe: { base_url: 'https://api.typesafe.ai', model: 'jev-latest' },
    cloudflare: { base_url: 'https://api.cloudflare.com/client/v4', model: 'clef-flash' },
  }
  let statusTimer: number | null = null

  const configForm = reactive({
    engine: 'openai' as ModerationEngine,
    enabled: false,
    mode: 'pre_block' as ModerationMode,
    base_url: 'https://api.openai.com',
    model: 'omni-moderation-latest',
    cloudflare_account_id: '',
    cloudflare_gateway_id: '',
    proxy_id: null as number | null,
    api_keys_text: '',
    api_key_configured: false,
    api_key_masked: '',
    api_key_count: 0,
    api_key_masks: [] as string[],
    api_key_statuses: [] as ContentModerationAPIKeyStatus[],
    api_keys_mode: 'append' as APIKeysWriteMode,
    clear_api_key: false,
    timeout_ms: 3000,
    retry_count: 2,
    sample_rate: 100,
    all_groups: true,
    group_ids: [] as number[],
    exempt_account_ids: [] as number[],
    excluded_accounts: [] as ContentModerationExcludedAccount[],
    record_non_hits: false,
    worker_count: 4,
    queue_size: 32768,
    block_status: 403,
    block_message: defaultBlockMessage(),
    email_on_hit: true,
    auto_ban_enabled: true,
    cyber_policy_exclude_from_ban_count: false,
    ban_threshold: 10,
    violation_window_hours: 720,
    hit_retention_days: 180,
    non_hit_retention_days: 3,
    pre_hash_check_enabled: false,
    thresholds: riskThresholdsFromConfig(undefined, 'openai'),
    custom_categories: [] as ContentModerationCustomCategory[],
    blocked_keywords_text: '',
    keyword_blocking_mode: 'keyword_and_api' as KeywordBlockingMode,
    model_filter_type: 'all' as ContentModerationModelFilterType,
    model_filter_models: [] as string[],
  })

  const engineFields = ['base_url', 'model', 'cloudflare_account_id', 'cloudflare_gateway_id', 'proxy_id', 'api_keys_text', 'api_key_configured', 'api_key_masked', 'api_key_count', 'api_key_masks', 'api_key_statuses', 'api_keys_mode', 'clear_api_key', 'timeout_ms', 'retry_count', 'thresholds', 'custom_categories'] as const
  type EngineDraft = Pick<typeof configForm, typeof engineFields[number]> & { pendingDeletes: string[] }
  const engineDrafts = ref<Partial<Record<ModerationEngine, EngineDraft>>>({})

  function captureEngineDraft(): EngineDraft {
    return structuredClone({ ...Object.fromEntries(engineFields.map(key => [key, toRaw(configForm)[key]])), pendingDeletes: [...pendingDeleteApiKeyHashes.value] }) as EngineDraft
  }

  function switchEngine(value: unknown) {
    if ((value !== 'openai' && value !== 'typesafe' && value !== 'cloudflare') || apiKeyTesting.value || saving.value || moderationImageReading.value) return
    engineDrafts.value[configForm.engine] = captureEngineDraft()
    configForm.engine = value
    const draft = engineDrafts.value[value] ?? engineDraftFromConfig(undefined, value)
    const { pendingDeletes, ...fields } = structuredClone(toRaw(draft))
    Object.assign(configForm, fields)
    pendingDeleteApiKeyHashes.value = pendingDeletes
    testedApiKeyStatuses.value = []
    moderationTestResult.value = null
  }

  function engineDraftFromConfig(config: ContentModerationConfig | undefined, engine: ModerationEngine): EngineDraft {
    return {
      base_url: config?.base_url || engineDefaults[engine].base_url,
      model: config?.model || engineDefaults[engine].model,
      cloudflare_account_id: config?.cloudflare_account_id ?? '',
      cloudflare_gateway_id: config?.cloudflare_gateway_id ?? '',
      proxy_id: config?.proxy_id ?? null, api_keys_text: '', api_key_configured: config?.api_key_configured ?? false,
      api_key_masked: config?.api_key_masked ?? '', api_key_count: config?.api_key_count ?? 0,
      api_key_masks: [...(config?.api_key_masks ?? [])], api_key_statuses: [...(config?.api_key_statuses ?? [])],
      api_keys_mode: 'append', clear_api_key: false, pendingDeletes: [],
      timeout_ms: config?.timeout_ms ?? 3000, retry_count: config?.retry_count ?? 2,
      thresholds: riskThresholdsFromConfig(config?.thresholds, engine),
      custom_categories: engine === 'openai' ? [] : (config?.custom_categories ?? []).map(category => ({ ...category })),
    }
  }

  function engineDraftPayload(draft: EngineDraft, engine: string): UpdateModerationEngineConfig {
    const keys = parseApiKeys(draft.api_keys_text)
    if (!draft.clear_api_key && draft.api_keys_mode === 'replace' && keys.length === 0) {
      throw new Error(t('admin.riskControl.apiKeysReplaceNoInput'))
    }
    return {
      base_url: draft.base_url, model: draft.model, proxy_id: draft.proxy_id ?? 0,
      cloudflare_account_id: engine === 'cloudflare' ? draft.cloudflare_account_id : undefined,
      cloudflare_gateway_id: engine === 'cloudflare' ? draft.cloudflare_gateway_id : undefined,
      timeout_ms: Number(draft.timeout_ms) || 3000, retry_count: Number(draft.retry_count) || 0,
      thresholds: Object.fromEntries(riskThresholdCategoriesForEngine(engine).map(k => [k, clampPercent(draft.thresholds[k]) / 100])),
      custom_categories: customCategoryPayload(draft.custom_categories, engine),
      clear_api_key: draft.clear_api_key && !keys.length, api_keys: keys.length ? keys : undefined,
      api_keys_mode: draft.api_keys_mode, delete_api_key_hashes: draft.pendingDeletes,
    }
  }

  function addCustomCategory() {
    const id = globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(36).slice(2)}`
    configForm.custom_categories.push({ id: `custom_${id}`, name: '', instructions: '', threshold: 0.9 })
  }

  function customCategoryPayload(categories: ContentModerationCustomCategory[], engine: string): ContentModerationCustomCategory[] {
    if (engine === 'openai') return []
    return categories.map(category => {
      const name = category.name.trim()
      const instructions = category.instructions.trim()
      if (!name || !instructions || !Number.isFinite(category.threshold) || category.threshold < 0 || category.threshold > 1) {
        throw new Error(t('admin.riskControl.customCategoryInvalid'))
      }
      return { ...category, name, instructions }
    })
  }

  const pagination = reactive({
    page: 1,
    page_size: 20,
    total: 0,
    pages: 1,
  })

  const filters = reactive({
    result: '',
    group_id: 0,
    endpoint: '',
    search: '',
    from: '',
    to: '',
  })

  const settingsTabs = computed<Array<{ id: SettingsTab; label: string }>>(() => [
    { id: 'basic', label: t('admin.riskControl.tabs.basic') },
    { id: 'scope', label: t('admin.riskControl.tabs.scope') },
    { id: 'riskThresholds', label: t('admin.riskControl.tabs.riskThresholds') },
    { id: 'response', label: t('admin.riskControl.tabs.response') },
    { id: 'keywords', label: t('admin.riskControl.tabs.keywords') },
    { id: 'runtime', label: t('admin.riskControl.tabs.runtime') },
    { id: 'retention', label: t('admin.riskControl.tabs.retention') },
  ])

  const modeOptions = computed<{ value: ModerationMode; label: string }[]>(() => [
    { value: 'pre_block', label: t('admin.riskControl.modePreBlock') },
    { value: 'observe', label: t('admin.riskControl.modeObserve') },
    { value: 'off', label: t('admin.riskControl.modeOff') },
  ])

  const keywordBlockingModeOptions = computed<Array<{ value: KeywordBlockingMode; label: string; description: string }>>(() => [
    {
      value: 'keyword_and_api',
      label: t('admin.riskControl.keywordModeKeywordAndApi'),
      description: t('admin.riskControl.keywordModeKeywordAndApiDesc'),
    },
    {
      value: 'keyword_only',
      label: t('admin.riskControl.keywordModeKeywordOnly'),
      description: t('admin.riskControl.keywordModeKeywordOnlyDesc'),
    },
    {
      value: 'api_only',
      label: t('admin.riskControl.keywordModeApiOnly'),
      description: t('admin.riskControl.keywordModeApiOnlyDesc'),
    },
  ])

  const modelFilterOptions = computed<Array<{ value: ContentModerationModelFilterType; label: string; description: string }>>(() => [
    {
      value: 'all',
      label: t('admin.riskControl.modelFilterAll'),
      description: t('admin.riskControl.modelFilterAllDesc'),
    },
    {
      value: 'include',
      label: t('admin.riskControl.modelFilterInclude'),
      description: t('admin.riskControl.modelFilterIncludeDesc'),
    },
    {
      value: 'exclude',
      label: t('admin.riskControl.modelFilterExclude'),
      description: t('admin.riskControl.modelFilterExcludeDesc'),
    },
  ])

  type KeywordNoticeView = {
    type: 'info' | 'warning'
    title: string
    description: string
  }

  const keywordNotice = computed<KeywordNoticeView>(() => {
    const strategy = configForm.keyword_blocking_mode
    if (strategy === 'api_only') {
      return {
        type: 'info',
        title: t('admin.riskControl.keywordModeApiOnlyNotice'),
        description: t('admin.riskControl.keywordModeApiOnlyDesc'),
      }
    }
    if (configForm.mode !== 'pre_block') {
      return {
        type: 'warning',
        title: t('admin.riskControl.blockedKeywordsModeWarning', { mode: modeLabel(configForm.mode) }),
        description: t('admin.riskControl.blockedKeywordsDescription'),
      }
    }
    if (strategy === 'keyword_only') {
      return {
        type: 'info',
        title: t('admin.riskControl.keywordModeKeywordOnlyNotice'),
        description: t('admin.riskControl.keywordModeKeywordOnlyDesc'),
      }
    }
    return {
      type: 'info',
      title: t('admin.riskControl.blockedKeywordsPreBlockHint'),
      description: t('admin.riskControl.blockedKeywordsDescription'),
    }
  })

  const resultOptions = computed(() => [
    { value: '', label: t('admin.riskControl.result.all') },
    { value: 'hit', label: t('admin.riskControl.result.hit') },
    { value: 'blocked', label: t('admin.riskControl.result.blocked') },
    { value: 'pass', label: t('admin.riskControl.result.pass') },
    { value: 'error', label: t('admin.riskControl.result.error') },
  ])

  const endpointOptions = computed(() => [
    { value: '', label: t('admin.riskControl.filters.allEndpoints') },
    { value: '/v1/messages', label: '/v1/messages' },
    { value: '/v1/responses', label: '/v1/responses' },
    { value: '/v1/chat/completions', label: '/v1/chat/completions' },
    { value: '/v1beta/models', label: '/v1beta/models' },
    { value: '/v1/images/generations', label: '/v1/images/generations' },
    { value: '/v1/images/edits', label: '/v1/images/edits' },
  ])

  const groupFilterOptions = computed(() => [
    { value: 0, label: t('admin.riskControl.filters.allGroups') },
    ...groups.value.map((group) => ({
      value: group.id,
      label: `${group.name} (${group.platform})`,
    })),
  ])

  const scopeGroupOptions = computed(() => {
    const options = groups.value.map(group => ({ value: group.id, label: group.name + ' · ' + group.platform }))
    const ids = new Set(options.map(option => option.value))
    return [...options, ...configForm.group_ids.filter(id => !ids.has(id)).map(id => ({ value: id, label: '#' + id }))]
  })
  const proxyOptions = computed(() => {
    const options = [{ value: 0, label: t('common.none') }, ...proxies.value.map(proxy => ({ value: proxy.id, label: proxy.name + ' · ' + proxy.host + ':' + proxy.port }))]
    if (configForm.proxy_id && !options.some(option => option.value === configForm.proxy_id)) {
      options.push({ value: configForm.proxy_id, label: '#' + configForm.proxy_id })
    }
    return options
  })

  const modelFilterModelCount = computed(() => configForm.model_filter_models.length)

  const modelFilterSummary = computed(() => {
    if (configForm.model_filter_type === 'include') {
      return t('admin.riskControl.modelFilterIncludeSummary', { count: modelFilterModelCount.value })
    }
    if (configForm.model_filter_type === 'exclude') {
      return t('admin.riskControl.modelFilterExcludeSummary', { count: modelFilterModelCount.value })
    }
    return t('admin.riskControl.modelFilterAllSummary')
  })







  const inputApiKeyCount = computed(() => parseApiKeys(configForm.api_keys_text).length)

  const blockedKeywordList = computed(() => parseBlockedKeywords(configForm.blocked_keywords_text))

  const blockedKeywordCount = computed(() => blockedKeywordList.value.length)

  const pendingDeletedApiKeyCount = computed(() => pendingDeleteApiKeyHashes.value.length)

  const effectiveStoredApiKeyCount = computed(() => Math.max(0, configForm.api_key_count - pendingDeletedApiKeyCount.value))

  const hasModerationAuditInput = computed(() => {
    return moderationTestPrompt.value.trim() !== '' || moderationTestImages.value.length > 0
  })

  const isFlaggedHashInputValid = computed(() => /^[a-fA-F0-9]{64}$/.test(flaggedHashInput.value.trim()))

  const storedApiKeyTestButtonText = computed(() => {
    if (hasModerationAuditInput.value) return t('admin.riskControl.testContentWithStoredApiKey')
    return t('admin.riskControl.testStoredApiKeys')
  })

  const savedApiKeyRows = computed<ContentModerationAPIKeyStatus[]>(() => {
    const rows = (status.value?.engine ?? 'openai') === configForm.engine && status.value?.api_key_statuses?.length
      ? status.value.api_key_statuses
      : configForm.api_key_statuses
    return Array.isArray(rows) ? rows : []
  })

  const apiKeyRows = computed<ContentModerationAPIKeyStatus[]>(() => [
    ...savedApiKeyRows.value,
    ...testedApiKeyStatuses.value,
  ])

  const visibleApiKeyRows = computed<ContentModerationAPIKeyStatus[]>(() => {
    if (apiKeyRowsExpanded.value) return apiKeyRows.value
    return apiKeyRows.value.slice(0, maxVisibleApiKeyRows)
  })

  const hiddenApiKeyRowCount = computed<number>(() => Math.max(0, apiKeyRows.value.length - visibleApiKeyRows.value.length))

  const canToggleApiKeyRows = computed<boolean>(() => apiKeyRows.value.length > maxVisibleApiKeyRows)

  const moderationScoreRows = computed<ModerationScoreRow[]>(() => {
    const result = moderationTestResult.value
    if (!result) return []
    return Object.entries(result.category_scores || {})
      .map(([category, score]) => {
        const threshold = result.thresholds?.[category] ?? 1
        return {
          category,
          score,
          threshold,
          hit: score >= threshold,
        }
      })
      .sort((a, b) => b.score - a.score)
  })

  const riskThresholdRows = computed<RiskThresholdRow[]>(() => (
    riskThresholdCategoriesForEngine(configForm.engine).map((category) => ({
      category,
      value: configForm.thresholds[category] ?? riskThresholdDefaults[category],
      defaultValue: riskThresholdDefaults[category],
    }))
  ))

  const queueUsagePercent = computed(() => `${Math.min(100, Math.max(0, status.value?.queue_usage_percent ?? 0)).toFixed(1)}%`)

  const queueUsageStyle = computed(() => ({
    width: queueUsagePercent.value,
  }))

  const runtimeMode = computed<ModerationMode>(() => status.value?.mode ?? savedConfig.value?.mode ?? 'off')

  const showPreBlockRuntimeCard = computed(() => runtimeMode.value === 'pre_block')

  const showWorkerRuntimeCard = computed(() => runtimeMode.value === 'observe')

  const preBlockMetricItems = computed(() => [
    {
      key: 'active',
      label: t('admin.riskControl.preBlockActive'),
      value: formatNumber(status.value?.pre_block_active ?? 0),
      meta: t('admin.riskControl.preBlockActiveHint'),
      class: 'bg-sky-50 dark:bg-sky-900/10',
      valueClass: 'text-sky-700 dark:text-sky-300',
    },
    {
      key: 'checked',
      label: t('admin.riskControl.preBlockChecked'),
      value: formatNumber(status.value?.pre_block_checked ?? 0),
      meta: t('admin.riskControl.preBlockCheckedHint'),
      class: 'bg-gray-50 dark:bg-dark-700/50',
      valueClass: 'text-gray-900 dark:text-white',
    },
    {
      key: 'allowed',
      label: t('admin.riskControl.preBlockAllowed'),
      value: formatNumber(status.value?.pre_block_allowed ?? 0),
      meta: t('admin.riskControl.preBlockAllowedHint'),
      class: 'bg-emerald-50 dark:bg-emerald-900/10',
      valueClass: 'text-emerald-700 dark:text-emerald-300',
    },
    {
      key: 'blocked',
      label: t('admin.riskControl.preBlockBlocked'),
      value: formatNumber(status.value?.pre_block_blocked ?? 0),
      meta: t('admin.riskControl.preBlockBlockedHint'),
      class: 'bg-rose-50 dark:bg-rose-900/10',
      valueClass: 'text-rose-700 dark:text-rose-300',
    },
    {
      key: 'errors',
      label: t('admin.riskControl.preBlockErrors'),
      value: formatNumber(status.value?.pre_block_errors ?? 0),
      meta: t('admin.riskControl.preBlockErrorsHint'),
      class: 'bg-amber-50 dark:bg-amber-900/10',
      valueClass: 'text-amber-700 dark:text-amber-300',
    },
    {
      key: 'latency',
      label: t('admin.riskControl.preBlockAvgLatency'),
      value: `${formatNumber(status.value?.pre_block_avg_latency_ms ?? 0)} ms`,
      meta: t('admin.riskControl.preBlockAvgLatencyHint'),
      class: 'bg-violet-50 dark:bg-violet-900/10',
      valueClass: 'text-violet-700 dark:text-violet-300',
    },
  ])

  const preBlockAPIKeyLoads = computed<ContentModerationAPIKeyLoad[]>(() => (
    [...(status.value?.pre_block_api_key_loads ?? [])].sort((a, b) => a.index - b.index)
  ))

  const preBlockAPIKeyMaxTotal = computed(() => Math.max(1, ...preBlockAPIKeyLoads.value.map((item) => item.total || 0)))

  const preBlockAPIKeyLoadSummaryText = computed(() => t('admin.riskControl.preBlockAPIKeyLoadSummary', {
    active: formatNumber(status.value?.pre_block_api_key_active ?? 0),
    available: formatNumber(status.value?.pre_block_api_key_available_count ?? 0),
    total: formatNumber(status.value?.pre_block_api_key_total_calls ?? 0),
    workerActive: formatNumber(status.value?.active_workers ?? 0),
    workerTotal: formatNumber(status.value?.worker_count ?? configForm.worker_count),
  }))

  function preBlockAPIKeyLoadWidth(total: number): string {
    return `${Math.min(100, Math.max(0, (total / preBlockAPIKeyMaxTotal.value) * 100)).toFixed(1)}%`
  }

  const workerSlots = computed(() => {
    const total = Math.max(0, status.value?.worker_count ?? configForm.worker_count)
    const active = Math.max(0, status.value?.active_workers ?? 0)
    const enabled = Boolean(status.value?.risk_control_enabled && status.value?.enabled && status.value?.mode !== 'off')
    return Array.from({ length: total }, (_, index) => ({
      id: index + 1,
      state: (!enabled ? 'disabled' : index < active ? 'active' : 'idle') as WorkerSlotState,
      label: !enabled
        ? t('admin.riskControl.workerDisabled')
        : index < active
          ? t('admin.riskControl.workerActive')
          : t('admin.riskControl.workerIdle'),
    }))
  })

  function applyConfig(config: ContentModerationConfig) {
    savedConfig.value = config
    savedEngine.value = config.engine ?? 'openai'
    activeEngineDraft.value = savedEngine.value
    configForm.engine = savedEngine.value
    configForm.enabled = config.enabled
    configForm.mode = config.mode
    configForm.base_url = config.base_url || 'https://api.openai.com'
    configForm.model = config.model || 'omni-moderation-latest'
    configForm.proxy_id = config.proxy_id || null
    configForm.api_keys_text = ''
    configForm.api_key_configured = config.api_key_configured
    configForm.api_key_masked = config.api_key_masked || ''
    configForm.api_key_count = config.api_key_count || 0
    configForm.api_key_masks = Array.isArray(config.api_key_masks) ? [...config.api_key_masks] : []
    configForm.api_key_statuses = Array.isArray(config.api_key_statuses) ? [...config.api_key_statuses] : []
    configForm.api_keys_mode = 'append'
    configForm.clear_api_key = false
    pendingDeleteApiKeyHashes.value = []
    testedApiKeyStatuses.value = []
    apiKeyRowsExpanded.value = false
    configForm.timeout_ms = config.timeout_ms || 3000
    configForm.retry_count = config.retry_count ?? 2
    configForm.sample_rate = config.sample_rate ?? 100
    configForm.all_groups = config.all_groups
    configForm.group_ids = Array.isArray(config.group_ids) ? [...config.group_ids] : []
    configForm.exempt_account_ids = [...(config.exempt_account_ids ?? [])]
    configForm.excluded_accounts = (config.excluded_accounts ?? []).map((item) => ({ ...item }))
    configForm.record_non_hits = config.record_non_hits
    configForm.worker_count = config.worker_count || 4
    configForm.queue_size = config.queue_size || 32768
    configForm.block_status = config.block_status || 403
    configForm.block_message = config.block_message || defaultBlockMessage()
    configForm.email_on_hit = config.email_on_hit ?? true
    configForm.auto_ban_enabled = config.auto_ban_enabled ?? true
    configForm.cyber_policy_exclude_from_ban_count = config.cyber_policy_exclude_from_ban_count ?? false
    configForm.ban_threshold = config.ban_threshold || 10
    configForm.violation_window_hours = config.violation_window_hours || 720
    configForm.hit_retention_days = config.hit_retention_days || 180
    configForm.non_hit_retention_days = Math.min(Math.max(config.non_hit_retention_days || 3, 1), 3)
    configForm.pre_hash_check_enabled = config.pre_hash_check_enabled ?? false
    configForm.thresholds = riskThresholdsFromConfig(config.thresholds, configForm.engine)
    configForm.blocked_keywords_text = Array.isArray(config.blocked_keywords) ? config.blocked_keywords.join('\n') : ''
    configForm.keyword_blocking_mode = normalizeKeywordBlockingMode(config.keyword_blocking_mode)
    const modelFilter = normalizeModelFilter(config.model_filter)
    configForm.model_filter_type = modelFilter.type
    configForm.model_filter_models = modelFilter.models
    engineDrafts.value = {
      openai: engineDraftFromConfig(config.engine_configs?.openai ?? (savedEngine.value === 'openai' ? config : undefined), 'openai'),
      typesafe: engineDraftFromConfig(config.engine_configs?.typesafe ?? (savedEngine.value === 'typesafe' ? config : undefined), 'typesafe'),
      cloudflare: engineDraftFromConfig(config.engine_configs?.cloudflare ?? (savedEngine.value === 'cloudflare' ? config : undefined), 'cloudflare'),
    }
    const { pendingDeletes, ...fields } = structuredClone(toRaw(engineDrafts.value[configForm.engine]!))
    Object.assign(configForm, fields)
    pendingDeleteApiKeyHashes.value = [...pendingDeletes]
  }

  async function loadAll() {
    if (savedConfig.value) return
    configError.value = ''
    groupsError.value = ''
    loading.value = true
    await Promise.allSettled([
      loadStatus(false),
      adminAPI.riskControl.getConfig().then((config) => {
        applyConfig(config)
        syncKeyHealth()
      }).catch((error: unknown) => {
        configError.value = extractApiErrorMessage(error, t('admin.riskControl.loadFailed'))
      }),
      adminAPI.groups.getAll().then((items) => { groups.value = items }).catch((error: unknown) => {
        groupsError.value = extractApiErrorMessage(error, t('admin.riskControl.loadFailed'))
      }),
      adminAPI.proxies.getAll().then((items) => { proxies.value = items }).catch(() => { proxies.value = [] }),
    ])
    loading.value = false
  }

  function syncKeyHealth() {
    const current = status.value
    if (!current || (current.engine ?? 'openai') !== configForm.engine || !Array.isArray(current.api_key_statuses)) return
    configForm.api_key_statuses = current.api_key_statuses.map(key => ({ ...key }))
    prunePendingDeleteAPIKeyHashes()
  }

  async function loadStatus(silent = true) {
    if (statusLoading.value) return
    statusLoading.value = true
    try {
      const runtimeStatus = await adminAPI.riskControl.getStatus()
      status.value = runtimeStatus
      statusError.value = ''
      syncKeyHealth()
    } catch (err: unknown) {
      if (!silent || !status.value) statusError.value = extractApiErrorMessage(err, t('admin.riskControl.statusFailed'))
    } finally {
      statusLoading.value = false
    }
  }

  async function saveConfig() {
    if (saving.value || apiKeyTesting.value || moderationImageReading.value || hashActionLoading.value || !savedConfig.value) return
    saving.value = true
    try {
      const modelFilterPayload = buildModelFilterPayload()
      if (modelFilterPayload.type !== 'all' && modelFilterPayload.models.length === 0) {
        appStore.showError(t('admin.riskControl.modelFilterModelsRequired'))
        return
      }
      engineDrafts.value[configForm.engine] = captureEngineDraft()
      const liveEngine = activeEngineDraft.value
      const profiles = Object.fromEntries(Object.entries(engineDrafts.value).map(([engine, draft]) => [engine, engineDraftPayload(draft, engine)]))
      // 平铺字段只传当前执行引擎；密钥仅经各自的模型配置写入一次。
      const { api_keys: _keys, api_keys_mode: _keysMode, delete_api_key_hashes: _deletes, clear_api_key: _clear, ...liveProfile } = profiles[liveEngine]
      const payload: UpdateContentModerationConfig = {
        ...liveProfile,
        engine: liveEngine,
        engine_configs: profiles,
        enabled: configForm.enabled,
        mode: configForm.mode,
        sample_rate: Number(configForm.sample_rate) || 0,
        all_groups: configForm.all_groups,
        group_ids: configForm.all_groups ? [] : [...configForm.group_ids],
        exempt_account_ids: [...configForm.exempt_account_ids],
        excluded_account_ids: configForm.excluded_accounts.map((item) => item.id),
        record_non_hits: configForm.record_non_hits,
        worker_count: Number(configForm.worker_count) || 4,
        queue_size: Number(configForm.queue_size) || 32768,
        block_status: Number(configForm.block_status) || 403,
        block_message: configForm.block_message || defaultBlockMessage(),
        email_on_hit: configForm.email_on_hit,
        auto_ban_enabled: configForm.auto_ban_enabled,
        cyber_policy_exclude_from_ban_count: configForm.cyber_policy_exclude_from_ban_count,
        ban_threshold: Number(configForm.ban_threshold) || 10,
        violation_window_hours: Number(configForm.violation_window_hours) || 720,
        hit_retention_days: Number(configForm.hit_retention_days) || 180,
        non_hit_retention_days: Math.min(Math.max(Number(configForm.non_hit_retention_days) || 3, 1), 3),
        pre_hash_check_enabled: configForm.pre_hash_check_enabled,
        blocked_keywords: blockedKeywordList.value,
        keyword_blocking_mode: configForm.keyword_blocking_mode,
        model_filter: modelFilterPayload,
      }
      const updated = await adminAPI.riskControl.updateConfig(payload)
      applyConfig(updated)
      closeSettings()
      appStore.showSuccess(t('admin.riskControl.saved'))
      await Promise.all([loadStatus(true), recordsVisible.value ? loadLogs() : Promise.resolve()])
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.saveFailed')))
    } finally {
      saving.value = false
    }
  }

  async function loadLogs() {
    logsRequested = true
    const revision = ++logsRevision
    logsError.value = ''
    logsLoading.value = true
    try {
      const params = {
        page: pagination.page,
        page_size: pagination.page_size,
        result: filters.result || undefined,
        group_id: filters.group_id || undefined,
        endpoint: filters.endpoint || undefined,
        search: filters.search || undefined,
        from: normalizeDateTimeLocal(filters.from),
        to: normalizeDateTimeLocal(filters.to),
      }
      const result = await adminAPI.riskControl.listLogs(params)
      if (revision !== logsRevision) return
      logs.value = result.items ?? []
      pagination.total = result.total
      pagination.page = result.page
      pagination.page_size = result.page_size
      pagination.pages = result.pages
    } catch (err: unknown) {
      if (revision === logsRevision) logsError.value = extractApiErrorMessage(err, t('admin.riskControl.logsFailed'))
    } finally {
      if (revision === logsRevision) logsLoading.value = false
    }
  }

  function canUnbanRow(row: ContentModerationLog): boolean {
    return Boolean(row.auto_banned && row.user_id && row.user_status === 'disabled')
  }

  function moderationCategoryLabel(category: string, names?: Record<string, string>): string {
    return names?.[category] || (category === 'probe' ? t('admin.riskControl.probeDetection') : category || '-')
  }

  function inputSummaryText(row: ContentModerationLog): string {
    return row.input_excerpt || row.error || '-'
  }

  function openInputDetail(row: ContentModerationLog) {
    inputDetailRow.value = row
  }

  function closeInputDetail() {
    inputDetailRow.value = null
  }

  async function unbanUser(row: ContentModerationLog) {
    if (!row.user_id || unbanningUserID.value !== null) return
    unbanningUserID.value = row.user_id
    try {
      const result = await adminAPI.riskControl.unbanUser(row.user_id)
      logs.value = logs.value.map((item) => {
        if (item.user_id !== row.user_id) return item
        return { ...item, user_status: result.status }
      })
      appStore.showSuccess(t('admin.riskControl.unbanSuccess'))
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.unbanFailed')))
    } finally {
      unbanningUserID.value = null
    }
  }

  async function deleteFlaggedHash() {
    if (!isFlaggedHashInputValid.value || hashActionLoading.value) return
    hashActionLoading.value = true
    try {
      const result = await adminAPI.riskControl.deleteFlaggedHash(flaggedHashInput.value)
      flaggedHashInput.value = ''
      await loadStatus(true)
      appStore.showSuccess(result.deleted ? t('admin.riskControl.flaggedHashDeleted') : t('admin.riskControl.flaggedHashNotFound'))
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.flaggedHashDeleteFailed')))
    } finally {
      hashActionLoading.value = false
    }
  }

  async function clearFlaggedHashes() {
    if (hashActionLoading.value) return
    if (!clearHashesOpen.value) return
    hashActionLoading.value = true
    try {
      const result = await adminAPI.riskControl.clearFlaggedHashes()
      clearHashesOpen.value = false
      await loadStatus(true)
      appStore.showSuccess(t('admin.riskControl.flaggedHashesCleared', { count: result.deleted }))
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.flaggedHashesClearFailed')))
    } finally {
      hashActionLoading.value = false
    }
  }

  function openSettings(tab: SettingsTab = 'basic', engine?: ModerationEngine) {
    if (!savedConfig.value) return
    applyConfig(savedConfig.value)
    syncKeyHealth()
    if (engine) switchEngine(engine)
    activeSettingsTab.value = tab
    settingsOpen.value = true
  }

  function closeSettings() {
    settingsOpen.value = false
    clearHashesOpen.value = false
    if (savedConfig.value) applyConfig(savedConfig.value)
    syncKeyHealth()
    clearModerationTestInput()
    flaggedHashInput.value = ''
  }

  function reloadLogsFromFirstPage() {
    pagination.page = 1
    void loadLogs()
  }

  function onPageChange(page: number) {
    pagination.page = page
    void loadLogs()
  }

  function onPageSizeChange(pageSize: number) {
    pagination.page = 1
    pagination.page_size = pageSize
    void loadLogs()
  }

  function toggleClearApiKey() {
    configForm.clear_api_key = !configForm.clear_api_key
    if (configForm.clear_api_key) {
      configForm.api_keys_text = ''
      configForm.api_keys_mode = 'append'
      testedApiKeyStatuses.value = []
      pendingDeleteApiKeyHashes.value = []
    }
  }

  function setAPIKeysMode(mode: APIKeysWriteMode) {
    configForm.api_keys_mode = mode
    if (mode === 'replace') {
      pendingDeleteApiKeyHashes.value = []
    }
  }

  function setModelFilterType(type: ContentModerationModelFilterType) {
    configForm.model_filter_type = type
    if (type === 'all') {
      configForm.model_filter_models = []
    }
  }

  async function testApiKeys(useInputKeys: boolean) {
    if (apiKeyTesting.value || saving.value || moderationImageReading.value || configForm.clear_api_key) return
    if (!useInputKeys && (!effectiveStoredApiKeyCount.value || pendingDeletedApiKeyCount.value || configForm.api_keys_mode === 'replace')) return
    const keys = useInputKeys ? parseApiKeys(configForm.api_keys_text) : []
    if (useInputKeys && keys.length === 0) {
      appStore.showError(t('admin.riskControl.apiKeyTestNoInput'))
      return
    }
    apiKeyTestTarget.value = useInputKeys ? 'input' : 'saved'
    moderationTestResult.value = null
    try {
      const result = await adminAPI.riskControl.testAPIKeys({
        engine: configForm.engine,
        thresholds: buildRiskThresholdPayload(),
        custom_categories: customCategoryPayload(configForm.custom_categories, configForm.engine),
        api_keys: keys,
        base_url: configForm.base_url,
        model: configForm.model,
        cloudflare_account_id: configForm.engine === 'cloudflare' ? configForm.cloudflare_account_id : undefined,
        cloudflare_gateway_id: configForm.engine === 'cloudflare' ? configForm.cloudflare_gateway_id : undefined,
        timeout_ms: Number(configForm.timeout_ms) || 3000,
        // 与保存语义一致：0 强制直连，>0 指定代理，确保测试与实际审计走同一条链路
        proxy_id: configForm.proxy_id ?? 0,
        prompt: moderationTestPrompt.value,
        images: moderationTestImages.value,
      })
      moderationTestResult.value = result.audit_result ?? null
      if (useInputKeys) {
        testedApiKeyStatuses.value = result.items.map((item) => ({ ...item, configured: false }))
      } else {
        mergeConfiguredAPIKeyStatuses(result.items)
        testedApiKeyStatuses.value = []
        await loadStatus(true)
      }
      if (result.items.length === 0 || result.items.some(item => item.status === 'error' || item.status === 'frozen')) {
        appStore.showError(t('admin.riskControl.apiKeyTestFailed'))
      } else {
        appStore.showSuccess(t('admin.riskControl.apiKeyTestDone', { count: result.items.length }))
      }
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.apiKeyTestFailed')))
    } finally {
      apiKeyTestTarget.value = null
    }
  }

  function mergeConfiguredAPIKeyStatuses(items: ContentModerationAPIKeyStatus[]) {
    if (!hasModerationAuditInput.value || configForm.api_key_statuses.length === 0) {
      configForm.api_key_statuses = items
      return
    }
    const updates = new Map(items.map((item) => [item.key_hash, item]))
    configForm.api_key_statuses = configForm.api_key_statuses.map((item) => updates.get(item.key_hash) ?? item)
  }

  function toggleDeleteStoredApiKey(row: ContentModerationAPIKeyStatus) {
    if (!row.configured || !row.key_hash) return
    const index = pendingDeleteApiKeyHashes.value.indexOf(row.key_hash)
    if (index >= 0) {
      pendingDeleteApiKeyHashes.value.splice(index, 1)
      return
    }
    pendingDeleteApiKeyHashes.value.push(row.key_hash)
  }

  function isStoredApiKeyPendingDelete(row: ContentModerationAPIKeyStatus): boolean {
    return row.configured && row.key_hash !== '' && pendingDeleteApiKeyHashes.value.includes(row.key_hash)
  }

  function prunePendingDeleteAPIKeyHashes() {
    const currentHashes = new Set(savedApiKeyRows.value.map((row) => row.key_hash).filter(Boolean))
    pendingDeleteApiKeyHashes.value = pendingDeleteApiKeyHashes.value.filter((hash) => currentHashes.has(hash))
  }

  function clearModerationTestInput() {
    imageReadRevision++
    moderationImageReading.value = false
    moderationTestPrompt.value = ''
    moderationTestImages.value = []
    moderationTestResult.value = null
  }

  function removeModerationTestImage(index: number) {
    moderationTestImages.value.splice(index, 1)
  }

  async function handleModerationImagePaste(event: ClipboardEvent) {
    const files = Array.from(event.clipboardData?.files ?? []).filter((file) => file.type.startsWith('image/'))
    if (files.length === 0) return
    event.preventDefault()
    await addModerationTestFiles(files)
  }

  async function addModerationTestFiles(files: File[]) {
    if (moderationImageReading.value || apiKeyTesting.value || saving.value) return
    const imageFiles = files.filter(file => file.type.startsWith('image/'))
    if (!imageFiles.length) return
    const revision = ++imageReadRevision
    const isCloudflare = configForm.engine === 'cloudflare'
    const imageLimit = isCloudflare ? 4 : maxModerationTestImages
    const imageSizeLimit = isCloudflare ? 4 * 1024 * 1024 : maxModerationTestImageSize
    moderationImageReading.value = true
    try {
      for (const file of imageFiles) {
        if (moderationTestImages.value.length >= imageLimit) {
          appStore.showError(t('admin.riskControl.auditTestImageLimit', { count: imageLimit }))
          return
        }
        if (file.size > imageSizeLimit) {
          appStore.showError(t(isCloudflare ? 'admin.riskControl.cloudflareImageTooLarge' : 'admin.riskControl.auditTestImageTooLarge'))
          continue
        }
        try {
          const image = await fileToDataURL(file)
          // 清空试跑或关掉抽屉后，不能把迟到的图片写回草稿。
          if (revision !== imageReadRevision) return
          moderationTestImages.value.push(image)
        } catch {
          if (revision !== imageReadRevision) return
          appStore.showError(t('admin.riskControl.auditTestImageReadFailed'))
        }
      }
    } finally {
      if (revision === imageReadRevision) moderationImageReading.value = false
    }
  }

  function fileToDataURL(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(String(reader.result || ''))
      reader.onerror = () => reject(reader.error)
      reader.readAsDataURL(file)
    })
  }

  function modeLabel(mode: ModerationMode): string {
    const found = modeOptions.value.find((option) => option.value === mode)
    return found?.label ?? mode
  }

  function modeDescription(mode: ModerationMode): string {
    const descriptions: Record<ModerationMode, string> = {
      pre_block: t('admin.riskControl.modePreBlockDesc'),
      observe: t('admin.riskControl.modeObserveDesc'),
      off: t('admin.riskControl.modeOffDesc'),
    }
    return descriptions[mode] ?? ''
  }

  function resultLabel(row: ContentModerationLog): string {
    if (row.action === 'cyber_policy') return t('admin.riskControl.action.cyberPolicy')
    if (row.action === 'claude_safeguard') return t('admin.riskControl.action.claudeSafeguard')
    if (row.action === 'openai_safety') return t('admin.riskControl.action.openaiSafety')
    if (row.action === 'image_safety') return t('admin.riskControl.action.imageSafety')
    if (row.action === 'keyword_block') return t('admin.riskControl.action.keywordBlock')
    if (row.action === 'hash_block') return t('admin.riskControl.result.blocked')
    if (row.action === 'block') return t('admin.riskControl.action.block')
    if (row.action === 'error' || row.error) return t('admin.riskControl.action.error')
    if (row.flagged) return t('admin.riskControl.result.hit')
    return t('admin.riskControl.result.pass')
  }

  function resultColor(row: ContentModerationLog): string {
    if (['block', 'keyword_block', 'hash_block'].includes(row.action)) return 'error'
    // 上游图片安全拒绝仅记录命中，不算审核出错。
    if (row.action === 'image_safety') return 'warning'
    if (['cyber_policy', 'claude_safeguard', 'openai_safety'].includes(row.action)) {
      return row.mode === 'risk_control_log_only' || row.mode === 'cyber_log_only' ? 'warning' : 'error'
    }
    if (row.action === 'error' || row.error) return 'warning'
    return row.flagged ? 'warning' : 'success'
  }

  function workerSlotClass(state: WorkerSlotState): string {
    if (state === 'active') {
      return 'border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-900/60 dark:bg-sky-900/20 dark:text-sky-300'
    }
    if (state === 'idle') {
      return 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-900/60 dark:bg-emerald-900/20 dark:text-emerald-300'
    }
    return 'border-gray-100 bg-white text-gray-400 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-500'
  }

  function workerDotClass(state: WorkerSlotState): string {
    if (state === 'active') return 'bg-sky-500'
    if (state === 'idle') return 'bg-emerald-500'
    return 'bg-gray-300 dark:bg-dark-500'
  }

  function percent(value: number): string {
    if (!Number.isFinite(value)) return '-'
    return `${(value * 100).toFixed(1)}%`
  }

  function latencyText(value: number | null): string {
    if (value === null || value === undefined) return '-'
    return `${value} ms`
  }

  function apiKeyRowKey(row: ContentModerationAPIKeyStatus, index: number): string {
    return `${row.configured ? 'saved' : 'test'}-${row.key_hash || index}`
  }

  function apiKeyStatusLabel(statusValue: ContentModerationAPIKeyStatus['status']): string {
    const labels: Record<ContentModerationAPIKeyStatus['status'], string> = {
      ok: t('admin.riskControl.apiKeyStatusOk'),
      error: t('admin.riskControl.apiKeyStatusError'),
      frozen: t('admin.riskControl.apiKeyStatusFrozen'),
      unknown: t('admin.riskControl.apiKeyStatusUnknown'),
    }
    return labels[statusValue] ?? labels.unknown
  }

  function apiKeyStatusDotClass(statusValue: ContentModerationAPIKeyStatus['status']): string {
    const classes: Record<ContentModerationAPIKeyStatus['status'], string> = {
      ok: 'bg-emerald-500',
      error: 'bg-amber-500',
      frozen: 'bg-red-500',
      unknown: 'bg-gray-400',
    }
    return classes[statusValue] ?? classes.unknown
  }

  function apiKeyStatusMeta(row: ContentModerationAPIKeyStatus): string {
    const parts: string[] = []
    parts.push(t('admin.riskControl.apiKeyFailureCount', { count: row.failure_count || 0 }))
    if (row.last_latency_ms > 0) {
      parts.push(t('admin.riskControl.apiKeyLatency', { ms: row.last_latency_ms }))
    }
    if (row.last_http_status > 0) {
      parts.push(t('admin.riskControl.apiKeyHTTPStatus', { status: row.last_http_status }))
    }
    if (row.frozen_until) {
      parts.push(t('admin.riskControl.apiKeyFrozenUntil', { time: formatDateTime(row.frozen_until) }))
    } else if (row.last_checked_at) {
      parts.push(t('admin.riskControl.apiKeyLastChecked', { time: formatDateTime(row.last_checked_at) }))
    } else {
      parts.push(t('admin.riskControl.apiKeyNotTested'))
    }
    return parts.join(' / ')
  }

  function parseApiKeys(value: string): string[] {
    return value
      .split(/\r?\n/)
      .map((item) => item.trim())
      .filter((item, index, arr) => item && arr.indexOf(item) === index)
  }

  function normalizeKeywordBlockingMode(value: unknown): KeywordBlockingMode {
    if (value === 'keyword_only' || value === 'api_only' || value === 'keyword_and_api') {
      return value
    }
    return 'keyword_and_api'
  }

  function normalizeModelFilter(value: unknown): ContentModerationModelFilter {
    if (!value || typeof value !== 'object') {
      return { type: 'all', models: [] }
    }
    const raw = value as Partial<ContentModerationModelFilter>
    const type = normalizeModelFilterType(raw.type)
    const models = type === 'all' ? [] : normalizeModelNames(raw.models)
    return { type, models }
  }

  function normalizeModelFilterType(value: unknown): ContentModerationModelFilterType {
    if (value === 'include' || value === 'exclude' || value === 'all') {
      return value
    }
    return 'all'
  }

  function normalizeModelNames(models: unknown): string[] {
    if (!Array.isArray(models)) return []
    const seen = new Set<string>()
    const out: string[] = []
    for (const item of models) {
      const model = String(item ?? '').trim()
      if (!model) continue
      const key = model.toLowerCase()
      if (seen.has(key)) continue
      seen.add(key)
      out.push(model)
    }
    return out
  }

  function buildModelFilterPayload(): ContentModerationModelFilter {
    const type = normalizeModelFilterType(configForm.model_filter_type)
    if (type === 'all') {
      return { type: 'all', models: [] }
    }
    return {
      type,
      models: normalizeModelNames(configForm.model_filter_models),
    }
  }

  function riskThresholdsFromConfig(thresholds: Record<string, number> | null | undefined, engine: string): Record<string, number> {
    const out: Record<string, number> = {}
    for (const category of riskThresholdCategoriesForEngine(engine)) {
      out[category] = riskThresholdDefaults[category]
      const value = thresholds?.[category]
      if (Number.isFinite(value)) {
        out[category] = clampPercent(Number(value) * 100)
      }
    }
    return out
  }

  function buildRiskThresholdPayload(): Record<string, number> {
    const payload: Record<string, number> = {}
    for (const category of riskThresholdCategoriesForEngine(configForm.engine)) {
      payload[category] = Number((clampPercent(configForm.thresholds[category]) / 100).toFixed(4))
    }
    return payload
  }

  function resetRiskThresholds() {
    configForm.thresholds = riskThresholdsFromConfig(undefined, configForm.engine)
  }

  function clampPercent(value: unknown): number {
    const numeric = Number(value)
    if (!Number.isFinite(numeric)) {
      return 0
    }
    return Math.min(100, Math.max(0, numeric))
  }

  function formatThresholdPercent(value: number): string {
    return `${clampPercent(value).toFixed(1)}%`
  }

  function parseBlockedKeywords(value: string): string[] {
    const seen = new Set<string>()
    const out: string[] = []
    for (const line of value.split(/\r?\n/)) {
      const kw = line.trim()
      if (!kw) continue
      const key = kw.toLowerCase()
      if (seen.has(key)) continue
      seen.add(key)
      out.push(kw)
    }
    return out
  }

  function violationCountText(row: ContentModerationLog): string {
    if (!row.flagged) return '-'
    if (row.violation_count === 0) return t('admin.riskControl.violationNotCounted')
    return t('admin.riskControl.violationCount', { count: row.violation_count || 1 })
  }

  function normalizeDateTimeLocal(value: string): string | undefined {
    if (!value) return undefined
    const date = new Date(value)
    if (Number.isNaN(date.getTime())) return undefined
    return date.toISOString()
  }

  function formatDateTime(value: string): string {
    return formatDateTimeValue(value) || '-'
  }

  function formatNumber(value: number): string {
    return new Intl.NumberFormat().format(value)
  }

  onMounted(() => {
    void loadAll()
    statusTimer = window.setInterval(() => {
      if (active.value) void loadStatus(true)
    }, 15000)
  })
  watch(recordsVisible, visible => {
    if (visible && !logsRequested) void loadLogs()
  }, { immediate: true })

  onUnmounted(() => {
    logsRevision++
    if (statusTimer !== null) {
      window.clearInterval(statusTimer)
      statusTimer = null
    }
  })

  return {
    activeEngineDraft, activeSettingsTab, addCustomCategory, addModerationTestFiles, apiKeyRowKey, apiKeyRows, apiKeyRowsExpanded, apiKeyStatusDotClass,
    apiKeyStatusLabel, apiKeyStatusMeta, apiKeyTesting, apiKeyTestTarget, blockedKeywordCount, blockedKeywordMax,
    canToggleApiKeyRows, canUnbanRow, clearFlaggedHashes, clearHashesOpen, clearModerationTestInput, closeInputDetail, closeSettings,
    configError, configForm, deleteFlaggedHash, effectiveStoredApiKeyCount, endpointOptions, engineDefaults, engineLabel,
    engineOptions, filters, flaggedHashInput, formatDateTime, formatNumber, formatThresholdPercent, groupFilterOptions,
    groups, groupsError, handleModerationImagePaste, hashActionLoading, hiddenApiKeyRowCount,
    inputApiKeyCount, inputDetailRow, inputSummaryText, isFlaggedHashInputValid, isStoredApiKeyPendingDelete, keywordBlockingModeOptions, keywordNotice,
    latencyText, loadAll, loadLogs, loadStatus, loading, logs, logsError,
    logsLoading, modeDescription, modeLabel, modeOptions, modelFilterOptions, modelFilterSummary,
    moderationCategoryLabel, moderationImageReading, moderationScoreRows, moderationTestImages, moderationTestPrompt, moderationTestResult, onPageChange, onPageSizeChange,
    openInputDetail, openSettings, pagination, pendingDeletedApiKeyCount, percent, preBlockAPIKeyLoadSummaryText,
    preBlockAPIKeyLoadWidth, preBlockAPIKeyLoads, preBlockMetricItems, proxyOptions, queueUsagePercent, queueUsageStyle, reloadLogsFromFirstPage,
    removeModerationTestImage, resetRiskThresholds, resultColor, resultLabel, resultOptions, riskThresholdRows, runtimeMode,
    saveConfig, savedConfig, saving, scopeGroupOptions, setAPIKeysMode, setModelFilterType, settingsOpen,
    savedEngine, settingsTabs, showPreBlockRuntimeCard, showWorkerRuntimeCard, status, statusError, statusLoading, storedApiKeyTestButtonText,
    switchEngine, testApiKeys, toggleClearApiKey, toggleDeleteStoredApiKey, unbanUser, unbanningUserID, violationCountText,
    visibleApiKeyRows, workerDotClass, workerSlotClass, workerSlots,
  }
}

const riskControlKey: InjectionKey<ReturnType<typeof useRiskControl>> = Symbol('risk-control')

export function provideRiskControlWorkspace(active: Readonly<Ref<boolean>>, recordsVisible: Readonly<Ref<boolean>>) {
  const workspace = useRiskControl(active, recordsVisible)
  provide(riskControlKey, workspace)
  return workspace
}

export function useRiskControlWorkspace() {
  const workspace = inject(riskControlKey)
  if (!workspace) throw new Error('Missing risk control workspace')
  return workspace
}
