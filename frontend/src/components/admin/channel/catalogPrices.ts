import { priceFields, type CatalogPrices, type PriceField } from '@/api/admin/modelMetadata'
import { mTokToPerToken, perTokenToMTok } from './types'

export function priceUnit(field: PriceField) {
  if (field.endsWith('threshold')) return 'Token'
  if (field.endsWith('_multiplier')) return '×'
  if (field === 'image_price') return 'USD'
  if (field === 'cache_storage_price') return 'USD / 1M · h'
  return 'USD / 1M'
}

export function displayPrices(prices?: CatalogPrices) {
  const values: CatalogPrices = {}
  for (const field of priceFields) {
    const n = prices?.[field]
    if (n != null) values[field] = priceUnit(field).startsWith('USD /') ? perTokenToMTok(n)! : n
  }
  return values
}

export function storedPrices(values: CatalogPrices, original?: CatalogPrices) {
  const result: CatalogPrices = {}
  const initial = displayPrices(original)
  for (const field of priceFields) {
    const n = values[field]
    if (n == null) continue
    // 未修改的长小数直接保留原始单价，不能因其他字段调整而发生舍入。
    result[field] = n === initial[field] ? original![field] : priceUnit(field).startsWith('USD /') ? mTokToPerToken(n)! : n
  }
  return result
}
