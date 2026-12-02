import { apiClient } from './client'

export interface SupportContact {
  name: string
  text: string
  support_qrs: string[]
  group_qrs: string[]
}

export async function getSupportContacts(signal?: AbortSignal): Promise<SupportContact[]> {
  const { data } = await apiClient.get<SupportContact[]>('/support-contacts', { signal })
  return data
}

export async function updateSupportContacts(contacts: SupportContact[]): Promise<SupportContact[]> {
  const { data } = await apiClient.put<SupportContact[]>('/admin/settings/support-contacts', { contacts })
  return data
}
