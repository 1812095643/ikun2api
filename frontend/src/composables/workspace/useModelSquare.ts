import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { BillingMode } from '@/constants/channel'
import { useNavigationStore } from '@/stores/navigation'
import {
  getWorkspaceModels,
  type ModelPlazaGroup,
  type ModelPlazaResponse,
  type PlazaModel
} from '@/api/modelPlaza'
import { workspaceError } from '@/api/workspace'
import { matchesPlazaMetadata } from '@/utils/modelPlazaMetadata'
import { formatScaled } from '@/utils/pricing'
import { modelPlazaOriginalPricing, modelPlazaReferencePricing, modelPlazaPaidPrice, modelPlazaUnitLevels, modelPlazaOutputPrice, modelPlazaUnitLevelKey, type ModelPlazaUnitLevel, type ModelPlazaCurrency, type ModelPlazaTokenPriceKey } from '@/utils/modelPlazaPricing'

export type ModelBillingFilter = 'all' | 'usage' | 'per_request'

export function matchesModelBilling(model: PlazaModel, filter: ModelBillingFilter) {
  const mode = model.pricing?.billing_mode
  // 按次只统计每请求定价；按张、按秒和 Token 都保留在按量视图，并显示原计费单位。
  return filter === 'all' || (filter === 'per_request' ? mode === 'per_request' : mode != null && mode !== 'per_request')
}

export interface ModelEntry {
  name: string
  platform: string
  offers: { group: ModelPlazaGroup; model: PlazaModel }[]
  billingMode?: BillingMode
}

function originalTokenPricing(entry: ModelEntry): PlazaModel['official_pricing'] {
  for (const { model } of entry.offers) {
    const pricing = modelPlazaOriginalPricing({ ...model, name: entry.name })
    if (pricing) return pricing
  }
  return null
}

export function modelPrice(
  entry: ModelEntry,
  key: ModelPlazaTokenPriceKey,
  currency: ModelPlazaCurrency = 'usd',
  creditsPerCny = 0
): string {
  const prices = entry.offers.flatMap(({ group, model }) => {
    if ((model.pricing?.billing_mode || 'token') !== 'token') return []
    const value = key === 'output_price'
      ? modelPlazaOutputPrice(model.pricing?.output_price, model.image_token_pricing?.output_price)
      : model.pricing?.[key]
    return value == null || !Number.isFinite(value) || value < 0 ? [] : [value * (group.user_rate_multiplier ?? group.rate_multiplier)]
  })
  return prices.length ? modelPlazaPaidPrice(Math.min(...prices), 1000000, currency, creditsPerCny) : '—'
}

export function modelOfficialPrice(entry: ModelEntry, key: ModelPlazaTokenPriceKey): string {
  const original = originalTokenPricing(entry)
  const prices = entry.offers.flatMap(({ model }) => {
    if ((model.pricing?.billing_mode || 'token') !== 'token') return []
    const reference = original ?? modelPlazaReferencePricing({ ...model, name: entry.name })
    const value = key === 'output_price'
      ? modelPlazaOutputPrice(reference?.output_price, reference?.image_token_pricing?.output_price)
      : reference?.[key]
    return value != null && Number.isFinite(value) && value >= 0 ? [value] : []
  })
  return prices.length ? formatScaled(Math.min(...prices), 1000000, 2) : '—'
}
type MediaBillingMode = Exclude<BillingMode, 'token'>

const mediaBillingModes: MediaBillingMode[] = ['image', 'video', 'per_request']

export function mediaPrice(
  entry: ModelEntry,
  currency: ModelPlazaCurrency = 'usd',
  creditsPerCny = 0,
  billingMode?: MediaBillingMode,
  tier?: ModelPlazaUnitLevel
): string {
  const modes = mediaBillingModes.filter(mode => entry.offers.some(offer => offer.model.pricing?.billing_mode === mode))
  // A dollar per second cannot be compared with a dollar per request.
  if (!billingMode && modes.length > 1) return '按分组查看'
  const selectedMode = billingMode ?? modes[0]
  const prices = entry.offers.flatMap(({ group, model }) => {
    const pricing = model.pricing
    if (!pricing || pricing.billing_mode !== selectedMode) return []
    const levels = modelPlazaUnitLevels(model).filter(level =>
      !tier || modelPlazaUnitLevelKey(level) === modelPlazaUnitLevelKey(tier)
    )
    const rate = selectedMode === 'image' && group.image_rate_independent
      ? group.image_rate_multiplier
      : selectedMode === 'video' && group.video_rate_independent
        ? group.video_rate_multiplier
        : (group.user_rate_multiplier ?? group.rate_multiplier)
    if (!Number.isFinite(rate)) return []
    return levels.flatMap(({ value }) => value != null && Number.isFinite(value) && value >= 0
      ? [value * Math.max(0, rate)] : [])
  })
  return prices.length ? modelPlazaPaidPrice(Math.min(...prices), 1, currency, creditsPerCny) : '按档位查看'
}

export function mediaPriceRows(entry: ModelEntry, currency: ModelPlazaCurrency = 'usd', creditsPerCny = 0) {
  const videoUnits = new Set(entry.offers.filter(o=>o.model.pricing?.billing_mode==='video').map(o=>o.model.video_unit || 'second'))
  return mediaBillingModes
    .filter(mode => entry.offers.some(offer => offer.model.pricing?.billing_mode === mode))
    .flatMap<{ mode: MediaBillingMode; unit: string; price: string; tiers: { level: ModelPlazaUnitLevel; price: string }[]; from: boolean }>(mode => {
      if(mode==='video')return [...videoUnits].map(unit=>{
        const offers=entry.offers.filter(o=>o.model.pricing?.billing_mode==='video' && (o.model.video_unit || 'second')===unit)
        return {mode, unit, price:mediaPrice({...entry,offers},currency,creditsPerCny,mode),tiers:[] as {level:ModelPlazaUnitLevel;price:string}[],from:offers.some(o=>!!o.model.pricing?.intervals?.length)}
      })
      const levels = mode === 'image' ? entry.offers.flatMap(({ model }) =>
        model.pricing?.billing_mode === 'image' ? modelPlazaUnitLevels(model) : []
      ) : []
      const tiers = [...new Map(levels.filter(level => level.resolution || level.quality)
        .map(level => [modelPlazaUnitLevelKey(level), level])).values()]
      return {
        mode, unit: '' as string,
        price: mediaPrice(entry, currency, creditsPerCny, mode),
        tiers: tiers.length <= 6 ? tiers.map(level => ({ level, price: mediaPrice(entry, currency, creditsPerCny, mode, level) })) : [],
        from: tiers.length > 6
      }
    })
}

export function useModelSquare() {
  const data = ref<ModelPlazaResponse | null>(null),
    loading = ref(false),
    error = ref(''),
    search = ref(''),
    platform = ref(''),
    group = ref(''),
    mode = ref('cards'),
    billing = ref<ModelBillingFilter>('all'),
    selected = ref<ModelEntry | null>(null)
  let request: AbortController | null = null
  const platforms = computed(() => [
    ...new Set((data.value?.groups || []).map((group) => group.platform))
  ])
  const platformCounts = computed(() => Object.fromEntries(platforms.value.map(value => [value,
    new Set((data.value?.groups || []).filter(item => item.platform === value).flatMap(item => item.models.map(model => model.name))).size
  ])))
  const totalModels = computed(() => new Set((data.value?.groups || []).flatMap(item =>
    item.models.map(model => `${model.platform || item.platform}:${model.name}`))).size)
  const groups = computed(() =>
    (data.value?.groups || []).filter(
      (group) => !platform.value || group.platform === platform.value
    )
  )
  const selectedGroups = computed(() => groups.value.filter(item => !group.value || String(item.id) === group.value))
  const filteredGroups = computed(() => {
    const query = search.value.trim().toLowerCase()
    return selectedGroups.value
      .map(item => ({
        ...item,
        models: item.models.filter(model => matchesModelBilling(model, billing.value)
          && matchesPlazaMetadata(model.name, model.metadata, query)),
      }))
      .filter(item => item.models.length)
  })
  const entries = computed<ModelEntry[]>(() => {
    const map = new Map<string, ModelEntry>()
    for (const current of filteredGroups.value) {
      for (const model of current.models) {
        const billingMode = model.pricing?.billing_mode || 'token'
        const modelPlatform = model.platform || current.platform
        const key = modelPlatform + ':' + model.name + ':' + billingMode
        const entry = map.get(key) || { name: model.name, platform: modelPlatform, billingMode, offers: [] }
        entry.offers.push({ group: current, model })
        map.set(key, entry)
      }
    }
    return [...map.values()].sort((a, b) => a.platform.localeCompare(b.platform) || a.name.localeCompare(b.name))
  })
  async function load() {
    request?.abort()
    const current = new AbortController()
    request = current
    loading.value = true
    try {
      data.value = await getWorkspaceModels({ signal: current.signal })
      if (current.signal.aborted) return
      void useNavigationStore().viewed('/model-square', [...new Set(data.value.groups.flatMap(item => item.models.map(model => `${model.platform || item.platform}:${model.name}`)))])
      error.value = ''
    } catch (e) {
      if (!current.signal.aborted) error.value = workspaceError(e)
    } finally {
      if (!current.signal.aborted) loading.value = false
    }
  }
  onMounted(load)
  onBeforeUnmount(() => request?.abort())
  return {
    data,
    loading,
    error,
    search,
    platform,
    group,
    mode,
    billing,
    selected,
    platforms,
    platformCounts,
    totalModels,
    groups,
    selectedGroups,
    entries,
    filteredGroups,
    load
  }
}
