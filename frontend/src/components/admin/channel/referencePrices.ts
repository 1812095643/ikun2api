import type { ReferencePrice, ReferencePriceField, ReferencePricesResult } from '@/api/admin/channels'
import { perTokenToMTok, type PricingFormEntry } from './types'
import { toRaw } from 'vue'

export const priceLabels = {
  input_price: 'inputPrice', output_price: 'outputPrice', cache_read_price: 'cacheReadPrice',
  cache_write_price: 'cacheWrite5mPrice', cache_write_1h_price: 'cacheWrite1hPrice',
  image_input_price: 'imageInputPrice', image_output_price: 'imageTokenPrice',
} satisfies Record<ReferencePriceField, string>
const fields = Object.keys(priceLabels) as ReferencePriceField[]

export function exactTokenModels(entries: PricingFormEntry[]): string[] {
  const models = new Set<string>()
  for (const entry of entries) {
    if (entry.billing_mode !== 'token' || entry.pricing_options?.currency === 'CNY') continue
    for (const model of entry.models) {
      const id = model.trim()
      if (id && !id.includes('*')) models.add(id)
    }
  }
  return [...models]
}

export async function lookupReferences(models: string[], signal: AbortSignal,
  lookup: (batch: string[], signal: AbortSignal) => Promise<ReferencePricesResult>) {
  const found = new Map<string, ReferencePrice>()
  const missing: string[] = []
  for (let i = 0; i < models.length; i += 512) {
    signal.throwIfAborted()
    const batch = models.slice(i, i + 512)
    const result = await lookup(batch, signal)
    const absent = new Set(result.missing)
    for (const model of batch) {
      if (absent.has(model) && !Object.prototype.hasOwnProperty.call(result.prices, model)) {
        missing.push(model)
        continue
      }
      const price = Object.prototype.hasOwnProperty.call(result.prices, model) && result.prices[model]
      if (!price || absent.has(model) || !price.matched_model || !['catalog', 'google'].includes(price.source) ||
          !fields.some(key => price[key] != null) || fields.some(key => key in price &&
            (typeof price[key] !== 'number' || !Number.isFinite(price[key]) || price[key]! < 0))) {
        throw new Error('Invalid reference price response')
      }
      found.set(model, price)
    }
  }
  return { found, missing }
}

export function unknownReferenceFields(price: ReferencePrice) {
  return fields.filter(key => price[key] == null)
}

// 同一条规则内有不同参考价时拆行。其他规则的顺序及已填写的价格保持原样。
export function fillReferencePrices(entries: PricingFormEntry[], found: Map<string, ReferencePrice>) {
  let filled = 0
  const updated = entries.flatMap(entry => {
    if (entry.billing_mode !== 'token' || entry.pricing_options?.currency === 'CNY' || !entry.models.length) return [entry]
    const groups = new Map<string, { models: string[]; patch: Partial<Record<ReferencePriceField, number>> }>()
    for (const model of entry.models) {
      const price = found.get(model.trim())
      const patch: Partial<Record<ReferencePriceField, number>> = {}
      if (price && !model.includes('*')) {
        for (const key of fields) {
          const value = price[key]
          if (value != null && (entry[key] == null || entry[key] === '')) {
            patch[key] = perTokenToMTok(value)!
            filled++
          }
        }
      }
      const signature = JSON.stringify(patch)
      const group = groups.get(signature)
      if (group) group.models.push(model)
      else groups.set(signature, { models: [model], patch })
    }
    if (groups.size === 1) {
      const only = groups.values().next().value!
      return [Object.keys(only.patch).length ? { ...entry, ...only.patch } : entry]
    }
    return [...groups.values()].map(({ models, patch }) => ({
      ...entry, models, ...patch, intervals: entry.intervals.map(iv => ({ ...iv })),
      pricing_options: entry.pricing_options && structuredClone(toRaw(entry.pricing_options)),
      reasoning_effort_multipliers: entry.reasoning_effort_multipliers && { ...entry.reasoning_effort_multipliers },
      time_pricing: { ...entry.time_pricing, periods: entry.time_pricing.periods.map(period => ({ ...period })) },
    }))
  })
  return { updated, filled }
}
