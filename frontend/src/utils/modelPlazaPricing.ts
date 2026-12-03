import type { PlazaImagePriceTier, PlazaModel } from '@/api/modelPlaza'
import type { UserPricingInterval } from '@/api/channels'
import type { BillingMode } from '@/constants/channel'
import { formatScaled, resolveIntervalPrices } from '@/utils/pricing'

/** Billing units are shared by cards and detailed tables. Video prices are per second. */
const billingUnits: Record<BillingMode, { label: string; suffix: string }> = {
  token: { label: 'perUnitToken', suffix: 'perUnitToken' },
  per_request: { label: 'perRequest', suffix: 'perUnitRequest' },
  image: { label: 'perImage', suffix: 'perUnitImage' },
  video: { label: 'perSecond', suffix: 'perUnitSecond' }
}

export function modelPlazaBillingUnit(mode: BillingMode) {
  return billingUnits[mode] ?? billingUnits.token
}

export interface ModelPlazaUnitLevel {
  value?: number | null
  tier?: UserPricingInterval
  resolution?: string
  quality?: PlazaImagePriceTier['quality']
}

export function modelPlazaUnitLevels(model: PlazaModel): ModelPlazaUnitLevel[] {
  const pricing = model.pricing
  const image = pricing?.billing_mode === 'image'
  if (image && model.image_price_tiers?.length) {
    return model.image_price_tiers.map(({ resolution, quality, unit_price }) => ({ resolution, quality, value: unit_price }))
  }
  const tiers = (pricing?.intervals ?? []).filter(interval => interval.per_request_price != null)
  return tiers.length
    ? tiers.map(tier => ({ tier, resolution: image ? tier.tier_label : undefined, value: tier.per_request_price }))
    : [{ value: pricing?.per_request_price }]
}

export function modelPlazaUnitLevelKey(level: ModelPlazaUnitLevel): string {
  return [level.resolution, level.quality, level.tier?.tier_label].join('|')
}

export function modelPlazaImageLevelLabel(level: ModelPlazaUnitLevel, t: (key: string) => string): string {
  return [level.resolution, level.quality ? t('modelPlaza.workspace.imageQualityLevels.' + level.quality) : undefined]
    .filter(Boolean).join(' · ')
}

export function modelPlazaOutputPrice(text: number | null | undefined, image: number | null | undefined) {
  return text === 0 || text == null ? image ?? text : text
}

export type ModelPlazaTokenPriceKey =
  | 'input_price'
  | 'output_price'
  | 'cache_read_price'
  | 'cache_write_price'
  | 'cache_write_1h_price'

/** 已识别的 Claude/GPT 原价只用于官方参考列。 */
export function modelPlazaOriginalPricing(model: PlazaModel): PlazaModel['official_pricing'] {
  if ((model.pricing?.billing_mode || 'token') !== 'token') return null
  const name = model.name.trim().toLowerCase().split('/').at(-1) || ''
  const isClaude = /^(?:anthropic[.:])?claude(?:[-._]|\d|$)/.test(name)
  const isGPT = /^(?:openai[.:])?(?:gpt(?:[-._]|$)|chatgpt-|o[134](?:-|$)|codex(?:-|$))/.test(name)
  if (!isClaude && !isGPT) return null
  const pricing = model.official_pricing
  return pricing && [pricing.input_price, pricing.output_price].some(
    value => value != null && Number.isFinite(value) && value >= 0
  ) ? pricing : null
}

/** Other token models use configured channel/group prices, before any rate. */
export function modelPlazaReferencePricing(model: PlazaModel): PlazaModel['official_pricing'] {
  if ((model.pricing?.billing_mode || 'token') !== 'token') return null
  const original = modelPlazaOriginalPricing(model)
  if (original) return original
  const pricing = model.pricing
  if (!pricing) return null
  return {
    input_price: pricing.input_price,
    output_price: pricing.output_price,
    image_token_pricing: model.image_token_pricing,
    cache_read_price: pricing.cache_read_price,
    cache_write_price: pricing.cache_write_price,
    cache_write_1h_price: pricing.cache_write_1h_price,
    intervals: pricing.intervals?.map(interval => resolveIntervalPrices(interval, pricing))
  }
}

/** 统一参考价来源，保留实际收费单价与阶梯。 */
export function modelPlazaDisplayModel(model: PlazaModel, _longContext = true): PlazaModel {
  if ((model.pricing?.billing_mode || 'token') !== 'token') return model
  const original = modelPlazaOriginalPricing(model)
  if (!original) return { ...model, official_pricing: modelPlazaReferencePricing(model) }
  return {
    ...model,
    official_pricing: original
  }
}

export type ModelPlazaCurrency = 'usd' | 'cny'

export function validModelPlazaRechargeRatio(value: number | undefined): boolean {
  return value != null && Number.isFinite(value) && value > 0
}

/** CNY is a balance-credit conversion, never an exchange-rate conversion. */
export function modelPlazaPaidPrice(
  value: number,
  scale: number,
  currency: ModelPlazaCurrency = 'usd',
  creditsPerCny = 0
): string {
  if (!Number.isFinite(value) || value < 0) return '—'
  if (currency === 'cny') {
    if (!validModelPlazaRechargeRatio(creditsPerCny)) return '—'
    return formatScaled(value / creditsPerCny, scale, 2).replace('$', '¥')
  }
  return formatScaled(value, scale, 2)
}
