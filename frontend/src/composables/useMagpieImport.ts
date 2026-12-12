import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import type { ApiKey } from '@/types'
import { fetchCcSwitchModels } from '@/api/ccswitch'
import { DEFAULT_SITE_NAME } from '@/utils/branding'
import {
  buildMagpieImportLinks, getMagpieFormats, magpieProviderName, resolveMagpieEndpoints,
  type MagpieFormatSelection,
} from '@/utils/magpieImport'

const MODEL_TIMEOUT_MS = 15_000
const LAUNCH_FALLBACK_MS = 2_000
const importErrors = ['unavailable', 'httpsRequired', 'invalidEndpoint', 'invalidName', 'invalidKey', 'invalidModel']

export function useMagpieImport(options: {
  apiKey: () => ApiKey | null
  baseUrl: () => string
  siteName: () => string
}) {
  const group = computed(() => options.apiKey()?.group ?? null)
  const formats = computed(() => getMagpieFormats(group.value))
  const format = shallowRef<MagpieFormatSelection>('auto')
  const providerName = shallowRef('')
  const selectedModels = shallowRef<string[]>([])
  const models = shallowRef<string[]>([])
  const modelsState = shallowRef<'idle' | 'loading' | 'ready' | 'error'>('idle')
  const launchState = shallowRef<'idle' | 'confirm' | 'fallback'>('idle')
  const configuration = computed(() => {
    try { return resolveMagpieEndpoints(options.baseUrl(), format.value, group.value) }
    catch { return null }
  })
  const canRefreshModels = computed(() => {
    const key = options.apiKey()
    return key?.status === 'active' && Boolean(key.key && configuration.value)
  })
  const importResult = computed(() => {
    const row = options.apiKey()
    if (!row) return { url: '', webUrl: '', error: 'unavailable' }
    try {
      return {
        ...buildMagpieImportLinks({
          baseUrl: options.baseUrl(),
          group: group.value,
          format: format.value,
          providerName: providerName.value,
          apiKey: row.key,
          keyId: row.id,
          models: selectedModels.value,
          siteOrigin: window.location.origin,
        }),
        error: '',
      }
    } catch (error) {
      const code = error instanceof Error ? error.message : ''
      return { url: '', webUrl: '', error: importErrors.includes(code) ? code : 'invalidEndpoint' }
    }
  })

  let modelRequest: AbortController | null = null
  let modelTimer: ReturnType<typeof setTimeout> | undefined
  function cancelModels() {
    const request = modelRequest
    modelRequest = null
    request?.abort()
    clearTimeout(modelTimer)
  }

  async function refreshModels() {
    cancelModels()
    const row = options.apiKey()
    const root = configuration.value?.gatewayRoot
    if (!canRefreshModels.value || !row || !root) return
    const request = new AbortController()
    modelRequest = request
    modelsState.value = 'loading'
    modelTimer = setTimeout(() => request.abort(), MODEL_TIMEOUT_MS)
    try {
      const platform = (row.group_ids?.length ?? 0) > 1 ? undefined : group.value?.platform
      const result = await fetchCcSwitchModels(root, row.key, platform, request.signal)
      if (modelRequest !== request) return
      if (request.signal.aborted) {
        modelsState.value = 'error'
        return
      }
      models.value = result
      modelsState.value = 'ready'
    } catch {
      if (modelRequest === request) modelsState.value = 'error'
    } finally {
      if (modelRequest === request) {
        clearTimeout(modelTimer)
        modelRequest = null
      }
    }
  }

  let launchTimer: ReturnType<typeof setTimeout> | undefined
  function stopWatchingLaunch() {
    clearTimeout(launchTimer)
    window.removeEventListener('blur', stopWatchingLaunch)
    document.removeEventListener('visibilitychange', onVisibilityChange)
  }
  function onVisibilityChange() {
    if (document.hidden) stopWatchingLaunch()
  }
  function launchImport() {
    const { url } = importResult.value
    if (!url) return
    stopWatchingLaunch()
    launchState.value = 'confirm'
    window.addEventListener('blur', stopWatchingLaunch, { once: true })
    document.addEventListener('visibilitychange', onVisibilityChange)
    // 页面仍在前台时显示备用入口；浏览器无法确认客户端是否完成导入。
    launchTimer = setTimeout(() => {
      stopWatchingLaunch()
      launchState.value = 'fallback'
    }, LAUNCH_FALLBACK_MS)
    try {
      window.open(url, '_self')
    } catch {
      stopWatchingLaunch()
      launchState.value = 'fallback'
    }
  }

  watch([options.apiKey, options.baseUrl, options.siteName], ([row, _, siteName]) => {
    cancelModels()
    models.value = []
    modelsState.value = 'idle'
    selectedModels.value = []
    format.value = 'auto'
    const name = [siteName.trim() || DEFAULT_SITE_NAME, row?.name].filter(Boolean).join(' · ')
    providerName.value = magpieProviderName(name) || DEFAULT_SITE_NAME
    if (row) void refreshModels()
  }, { immediate: true })
  watch(() => importResult.value.url, () => {
    stopWatchingLaunch()
    launchState.value = 'idle'
  })
  onScopeDispose(() => {
    cancelModels()
    stopWatchingLaunch()
  })

  return {
    group, formats, format, providerName, selectedModels, models, modelsState,
    launchState, configuration, importResult, canRefreshModels, refreshModels, launchImport,
  }
}
