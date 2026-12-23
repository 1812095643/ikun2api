import { apiClient } from '../client'
import type { PlazaModel, PlazaTimePricing } from '../modelPlaza'

export type PlazaMetadata = NonNullable<PlazaModel['metadata']>

export const standardFields = ['input_price', 'output_price', 'cache_read_price', 'cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price'] as const
export const longFields = ['threshold', 'long_input_multiplier', 'long_output_multiplier', 'long_read_multiplier',
  'second_threshold', 'second_input_multiplier', 'second_output_multiplier',
  'short_output_threshold', 'short_input_multiplier', 'short_output_multiplier'] as const
export const priorityFields = ['fast_multiplier', 'priority_input_price', 'priority_output_price', 'priority_read_price', 'priority_write_price'] as const
export const imageFields = ['image_input_price', 'image_output_price', 'image_cache_read_price', 'image_price'] as const
export const priceFields = [...standardFields, ...longFields, ...priorityFields, ...imageFields, 'cache_storage_price', 'peak_multiplier'] as const
export type PriceField = typeof priceFields[number]
export type CatalogPrices = Partial<Record<PriceField, number>>

export interface CatalogPrice {
  peak_schedule?: PlazaTimePricing
  source: 'manual' | 'catalog' | 'missing'
  provider?: string
  mode?: string
  base: CatalogPrices
  prices: CatalogPrices
  base_hash?: string
  revision?: string
}

export interface ModelMetadataItem {
  pricing: CatalogPrice
  name: string
  metadata: PlazaModel['metadata']
  revision?: string
  groups: string[]
  source: 'builtin' | 'automatic' | 'custom' | 'missing'
  has_default: boolean
}

const path = '/admin/channels/model-metadata'

export async function listModelMetadata(signal?: AbortSignal) {
  return (await apiClient.get<ModelMetadataItem[]>(path, { signal })).data
}

export async function saveModelMetadata(name: string, metadata: Omit<PlazaMetadata, 'ultra_effort' | 'catalog_context'>, revision?: string) {
  await apiClient.put(path, { name, revision, metadata })
}

export async function resetModelMetadata(name: string, revision: string) {
  await apiClient.delete(path, { params: { name, revision } })
}

export async function saveCatalogPrice(change: {
  name: string
  provider: string
  mode: string
  prices?: CatalogPrices
  reset: boolean
  revision?: string
  base_hash?: string
  metadata?: Parameters<typeof saveModelMetadata>[1]
  metadata_revision?: string
}) {
  await apiClient.put('/admin/channels/model-catalog-price', { ...change, confirmed: true })
}
