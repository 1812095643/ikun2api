import { computed, ref, shallowRef, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI } from '@/api'
import { useAppStore } from '@/stores/app'
import type { ApiKey, Group, UpdateApiKeyRequest } from '@/types'
import type { ForcedOpenAIServiceTier } from '@/utils/openaiServiceTiers'
import { KEY_RATE_WINDOWS } from '@/utils/keyRateWindows'

function formatLocalDateTime(value: string | Date) {
  const date = new Date(value)
  const pad = (part: number) => String(part).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function keyDraft(key: ApiKey | null) {
  const groupIds = key?.group_ids ?? []
  return {
    name: key?.name ?? '',
    funding_source: key?.funding_source ?? 'balance' as NonNullable<ApiKey['funding_source']>,
    forced_service_tier: key?.forced_service_tier ?? '' as ForcedOpenAIServiceTier,
    group_id: key?.group_id ?? groupIds.at(0) ?? null,
    smart_routing: groupIds.length > 1,
    // 单组切换到智能路由时以当前选择为首选，不沿用编辑前的旧组。
    group_ids: groupIds.length > 1 ? [...groupIds] : [],
    status: key && key.status !== 'active' ? 'inactive' as const : 'active' as const,
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: Boolean(key?.ip_whitelist?.length || key?.ip_blacklist?.length),
    ip_whitelist: key?.ip_whitelist?.join('\n') ?? '',
    ip_blacklist: key?.ip_blacklist?.join('\n') ?? '',
    quota: key?.quota || null,
    enable_concurrency: (key?.concurrency_limit ?? 0) > 0,
    concurrency_limit: key?.concurrency_limit || 1,
    enable_rate_limit: KEY_RATE_WINDOWS.some(({ limit }) => (key?.[limit] ?? 0) > 0),
    rate_limit_5h: key?.rate_limit_5h || null,
    rate_limit_1d: key?.rate_limit_1d || null,
    rate_limit_7d: key?.rate_limit_7d || null,
    enable_expiration: Boolean(key?.expires_at),
    expiration_preset: key ? 'custom' : '30',
    expiration_date: key?.expires_at ? formatLocalDateTime(key.expires_at) : '',
  }
}

const parseIPList = (text: string) => text.split('\n').map(ip => ip.trim()).filter(Boolean)
const amount = (value: number | null) => value != null && value > 0 ? value : 0

export function useKeyEditor(options: {
  open: MaybeRefOrGetter<boolean>
  apiKey: MaybeRefOrGetter<ApiKey | null>
  groups: MaybeRefOrGetter<Group[]>
  initialGroupId?: number
  initialName?: string
  onSaved: (createdKey?: ApiKey) => void
}) {
  const { t } = useI18n()
  const appStore = useAppStore()
  const editing = computed(() => toValue(options.apiKey) !== null)
  const draft = ref(keyDraft(null))
  const submitting = shallowRef(false)
  const groups = computed(() => toValue(options.groups))
  const supportsOpenAITier = computed(() => {
    const ids = draft.value.smart_routing ? draft.value.group_ids : [draft.value.group_id]
    return toValue(options.groups).some(group => ids.includes(group.id) &&
      (group.platform === 'openai' || group.platform === 'composite'))
  })
  const customKeyError = computed(() => {
    const { use_custom_key: enabled, custom_key: key } = draft.value
    if (!enabled || !key) return ''
    if (key.length < 16) return t('keys.customKeyTooShort')
    return /^[a-zA-Z0-9_-]+$/.test(key) ? '' : t('keys.customKeyInvalidChars')
  })

  watch([() => toValue(options.open), () => toValue(options.apiKey)?.id], ([open]) => {
    if (!open) return
    draft.value = keyDraft(toValue(options.apiKey))
    if (!editing.value) {
      draft.value.name = options.initialName ?? ''
      draft.value.group_id = groups.value.find(group => group.id === options.initialGroupId)?.id ??
        (groups.value.length === 1 ? groups.value[0].id : null)
    }
  }, { immediate: true })

  watch(groups, available => {
    if (!toValue(options.open) || editing.value) return
    const allowed = new Set(available.map(group => group.id))
    const data = draft.value
    data.group_ids = data.group_ids.filter(id => allowed.has(id))
    if (data.group_id == null || !allowed.has(data.group_id)) {
      data.group_id = available.length === 1 ? available[0].id : null
    }
  })

  function setGroup(id: number | null) {
    if (id != null && !groups.value.some(group => group.id === id)) return
    const data = draft.value
    if (data.smart_routing) {
      if (id != null && !data.group_ids.includes(id)) data.group_ids.push(id)
    } else {
      data.group_id = id
    }
  }

  function setSmartRouting(enabled: boolean) {
    const data = draft.value
    data.smart_routing = enabled
    if (enabled) {
      if (!data.group_ids.length && data.group_id != null) data.group_ids = [data.group_id]
      return
    }
    data.group_id = data.group_ids[0] ?? null
    data.group_ids = []
  }

  function setExpirationPreset(value: string) {
    draft.value.expiration_preset = value
    if (value === 'custom') return
    const date = new Date()
    date.setDate(date.getDate() + Number(value))
    draft.value.expiration_date = formatLocalDateTime(date)
  }

  async function submit() {
    if (submitting.value) return
    const data = draft.value
    const key = toValue(options.apiKey)
    const groupId = data.smart_routing ? data.group_ids[0] ?? null : data.group_id
    const name = data.name.trim()
    if (!name) return appStore.showError(t('keys.nameRequired'))
    if (groupId == null) return appStore.showError(t('keys.groupRequired'))
    if (!key && (data.smart_routing ? data.group_ids : [groupId]).some(id => !groups.value.some(group => group.id === id))) {
      return appStore.showError(t('keys.groupRequired'))
    }
    if (!key && data.use_custom_key && (!data.custom_key || customKeyError.value)) {
      return appStore.showError(customKeyError.value || t('keys.customKeyRequired'))
    }

    const ipWhitelist = data.enable_ip_restriction ? parseIPList(data.ip_whitelist) : []
    const ipBlacklist = data.enable_ip_restriction ? parseIPList(data.ip_blacklist) : []
    const expires = data.enable_expiration && data.expiration_date ? new Date(data.expiration_date) : null
    if (data.enable_concurrency && (!Number.isInteger(data.concurrency_limit) || data.concurrency_limit < 1 || data.concurrency_limit > 2147483647)) {
      return appStore.showError(t('keys.concurrencyInvalid'))
    }
    const limits = {
      concurrency_limit: data.enable_concurrency ? data.concurrency_limit : 0,
      rate_limit_5h: data.enable_rate_limit ? amount(data.rate_limit_5h) : 0,
      rate_limit_1d: data.enable_rate_limit ? amount(data.rate_limit_1d) : 0,
      rate_limit_7d: data.enable_rate_limit ? amount(data.rate_limit_7d) : 0,
    }
    if (expires && !Number.isFinite(expires.getTime())) return appStore.showError(t('keys.bulkEdit.invalidExpiration'))

    submitting.value = true
    try {
      if (key) {
        const updates: UpdateApiKeyRequest = {
          name,
          funding_source: data.funding_source,
          forced_service_tier: data.forced_service_tier,
          group_id: groupId,
          group_ids: data.smart_routing ? [...data.group_ids] : [groupId],
          ip_whitelist: ipWhitelist,
          ip_blacklist: ipBlacklist,
          quota: amount(data.quota),
          expires_at: expires?.toISOString() ?? '',
          ...limits,
        }
        if ((key.status !== 'quota_exhausted' && key.status !== 'expired') || data.status === 'active') {
          updates.status = data.status
        }
        await keysAPI.update(key.id, updates)
        appStore.showSuccess(t('keys.keyUpdatedSuccess'))
        options.onSaved()
      } else {
        const days = expires ? Math.max(1, Math.ceil((expires.getTime() - Date.now()) / 86_400_000)) : undefined
        const created = await keysAPI.create(name, groupId, data.use_custom_key ? data.custom_key : undefined,
          ipWhitelist, ipBlacklist, amount(data.quota), days, limits, data.funding_source,
          data.smart_routing ? [...data.group_ids] : undefined, supportsOpenAITier.value ? data.forced_service_tier : '')
        appStore.showSuccess(t('keys.keyCreatedSuccess'))
        options.onSaved(created)
      }
    } catch (error) {
      appStore.showError(getSaveError(error, t('keys.failedToSave')))
    } finally {
      submitting.value = false
    }
  }

  return { draft, editing, supportsOpenAITier, customKeyError, submitting,
    setGroup, setSmartRouting, setExpirationPreset, submit }
}

function getSaveError(error: unknown, fallback: string) {
  if (!error || typeof error !== 'object') return fallback
  const { message, response } = error as { message?: unknown; response?: { data?: { detail?: unknown } } }
  const detail = response?.data?.detail ?? message
  return typeof detail === 'string' && detail ? detail : fallback
}
