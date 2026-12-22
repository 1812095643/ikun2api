import { apiClient } from '../client'
import type { PlazaModel } from '../modelPlaza'

export type PlazaMetadata = NonNullable<PlazaModel['metadata']>

export interface ModelMetadataItem {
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
