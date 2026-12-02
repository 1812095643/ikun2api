import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import type { UserPricingInterval } from '@/api/channels'
import type { ModelEntry } from '@/composables/workspace/useModelSquare'
import { modelPlazaOriginalPricing, modelPlazaPaidPrice, modelPlazaReferencePricing, type ModelPlazaCurrency } from '@/utils/modelPlazaPricing'
import { formatScaled, resolveIntervalPrices } from '@/utils/pricing'

export type ModelOffer = ModelEntry['offers'][number]
export const modelTokenFields = [
  { key: 'input_price', label: 'table.input' },
  { key: 'output_price', label: 'table.output' },
  { key: 'cache_read_price', label: 'workspace.cacheRead' },
  { key: 'cache_write_price', label: 'workspace.cacheWrite5m' },
  { key: 'cache_write_1h_price', label: 'workspace.cacheWrite1h' },
  { key: 'cache_write_12h_price', label: 'workspace.cacheWrite12h' },
] as const
export type ModelTokenField = typeof modelTokenFields[number]['key']
type TokenTerms = Partial<Record<ModelTokenField, number | null>>
export interface TokenLevel { tier?: UserPricingInterval; terms: TokenTerms }

const sortIntervals = (intervals: readonly UserPricingInterval[] = []) =>
  [...intervals].sort((a, b) => a.min_tokens - b.min_tokens)
const hasCachePricing = (terms: TokenTerms) => modelTokenFields.slice(2).some(({ key }) => terms[key] != null)

export function modelOfferRate({ group, model }: ModelOffer) {
  if (model.pricing?.billing_mode === 'image' && group.image_rate_independent) return Math.max(0, group.image_rate_multiplier ?? 1)
  if (model.pricing?.billing_mode === 'video' && group.video_rate_independent) return Math.max(0, group.video_rate_multiplier ?? 1)
  return group.user_rate_multiplier ?? group.rate_multiplier
}

export function modelOfferTokenLevels(model: PlazaModel, reference = false): TokenLevel[] {
  const pricing = reference ? modelPlazaReferencePricing(model) : model.pricing
  if (!pricing) return []
  const intervals = sortIntervals(pricing.intervals)
  if (!intervals.length) return [{ terms: pricing }]
  const resolved = intervals.map(tier => reference ? tier : resolveIntervalPrices(tier, pricing))
  const levelCache = resolved.some(hasCachePricing)
  return intervals.map((tier, index) => {
    const terms = resolved[index]
    return {
      tier,
      terms: levelCache ? terms : {
        ...terms,
        cache_read_price: pricing.cache_read_price,
        cache_write_price: pricing.cache_write_price,
        cache_write_1h_price: pricing.cache_write_1h_price,
        cache_write_12h_price: pricing.cache_write_12h_price,
      },
    }
  })
}

export function offerPaidPrice(offer: ModelOffer, value: number | null | undefined, scale: number,
  currency?: ModelPlazaCurrency, creditsPerCny?: number, periodMultiplier?: number) {
  if (value == null) return '—'
  const rate = modelOfferRate(offer)
  const effective = periodMultiplier == null ? rate : Math.round(rate * periodMultiplier * 1000) / 1000
  return modelPlazaPaidPrice(value * effective, scale, currency, creditsPerCny)
}

export function offerReferencePrice(value: number | null | undefined) {
  return value != null && Number.isFinite(value) && value >= 0 ? formatScaled(value, 1_000_000, 2) : '—'
}

export function modelOfferReferenceSummary(model: PlazaModel) {
  const base = modelOfferTokenLevels(model, true)[0]?.terms
  const source = base && !modelPlazaOriginalPricing(model) ? 'channelBaseShort' : 'original'
  return {
    source,
    input: offerReferencePrice(base?.input_price),
    output: offerReferencePrice(base?.output_price),
    cacheRead: offerReferencePrice(base?.cache_read_price),
    cacheWrite: offerReferencePrice(base?.cache_write_price),
  }
}

export function unitPriceLevels(model: PlazaModel) {
  const pricing = model.pricing
  const tiers = (pricing?.intervals ?? []).filter(interval => interval.per_request_price != null)
  return tiers.length ? tiers.map(tier => ({ tier, value: tier.per_request_price })) : [{ tier: undefined, value: pricing?.per_request_price }]
}

export function modelOfferSummary(group: ModelPlazaGroup, model: PlazaModel, currency?: ModelPlazaCurrency, creditsPerCny?: number) {
  const offer = { group, model }
  if ((model.pricing?.billing_mode || 'token') === 'token') {
    const levels = modelOfferTokenLevels(model)
    const base = levels[0]?.terms
    const price = (key: ModelTokenField) => offerPaidPrice(offer, base?.[key], 1_000_000, currency, creditsPerCny)
    return {
      mode: 'token' as const, input: price('input_price'), output: price('output_price'),
      cacheRead: price('cache_read_price'), cacheWrite: price('cache_write_price'), hasLevels: levels.length > 1,
    }
  }
  const levels = unitPriceLevels(model)
  const amounts = levels.flatMap(level => level.value != null && Number.isFinite(level.value) && level.value >= 0 ? [level.value] : [])
  return {
    mode: model.pricing!.billing_mode, unit: offerPaidPrice(offer, amounts.length ? Math.min(...amounts) : null, 1, currency, creditsPerCny),
    hasLevels: levels.length > 1,
  }
}
