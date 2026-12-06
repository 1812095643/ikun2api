import { apiClient } from '../client'

export interface AccountAutomationConfig {
  rate_guard: 'off' | 'selling_price' | 'custom' | 'both'
  max_rate: number
  auto_resume: boolean
  model_sync: boolean
  interval_hours: number
}

export interface AccountAutomationState {
  rate_paused: boolean
  reason?: 'custom' | 'selling_price' | 'manual_resume'
  rate?: number
  threshold?: number
  last_status?: 'ok' | 'failed'
  last_sync?: number
  next_sync?: number
}

export interface AccountModelSyncSettings { enabled: boolean; interval_hours: number }

const path = '/admin/accounts'
export async function getModelSyncSettings() {
  return (await apiClient.get<AccountModelSyncSettings>(`${path}/model-auto-sync/settings`)).data
}
export async function saveModelSyncSettings(value: AccountModelSyncSettings) {
  return (await apiClient.put<AccountModelSyncSettings>(`${path}/model-auto-sync/settings`, value)).data
}
export async function saveAccountAutomation(id: number, value: AccountAutomationConfig) {
  return (await apiClient.put<AccountAutomationState>(`${path}/${id}/automation`, value)).data
}
export async function syncAccountModelsNow(id: number) {
  return (await apiClient.post<AccountAutomationState>(`${path}/${id}/automation/sync-models`)).data
}
