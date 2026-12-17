import { apiClient } from './client'

export interface VaultSecret {
 login: string; mfa_secret: string; access_token: string; refresh_token: string; id_token: string
 client_id: string; client_secret: string; extra: string
 email: string; password: string; auxiliary_email: string; auxiliary_password: string
 session_key: string; api_key: string; mail_url: string; auxiliary_url: string; notes: string
}
export interface VaultEntry extends VaultSecret {
 platform: string; title: string; tags: string; status: string; account_id: number | null
 existing_id?: string; expected_version?: number; action?: 'insert' | 'skip' | 'fill' | 'replace'
}
export interface VaultRecord {
 id: string; platform: string; title: string; tags: string; status: string
 login?: string; email: string; auxiliary_email: string; account_id: number | null; fields: Record<string, boolean>
 version: number; updated_at: string
 oauth_account?: { id: number; name: string; platform: string; status: string } | null
 oauth_match?: 'matched' | 'none' | 'ambiguous'
}
export interface VaultParseRow { line: number; entry: VaultEntry; error?: string; unmapped?: boolean; unknown_column?: number }
export const vaultFields = [
 ['email', '邮箱'], ['login', '登录名'], ['password', '密码'], ['mfa_secret', '2FA 密钥'],
 ['access_token', 'Access Token'], ['refresh_token', 'Refresh Token'], ['id_token', 'ID Token'],
 ['client_id', 'Client ID'], ['client_secret', 'Client Secret'], ['auxiliary_email', '辅助邮箱'],
 ['auxiliary_password', '辅助密码'], ['session_key', 'SessionKey'], ['api_key', 'API Key'],
 ['mail_url', '邮箱网址'], ['auxiliary_url', '辅邮网址'], ['extra', '附加资料'], ['notes', '备注']
] as const
export type VaultField = typeof vaultFields[number][0]
export const vaultStates = [
 { value: 'unused', label: '未使用' }, { value: 'active', label: '使用中' }, { value: 'archived', label: '已归档' }
]
export function emptyVaultEntry(): VaultEntry {
 return { login: '', mfa_secret: '', access_token: '', refresh_token: '', id_token: '', client_id: '', client_secret: '', extra: '', platform: '', title: '', tags: '', status: 'unused', account_id: null,
  email: '', password: '', auxiliary_email: '', auxiliary_password: '', session_key: '', api_key: '', mail_url: '', auxiliary_url: '', notes: '' }
}
const base = '/admin/workspace/account-vault'
export const accountVaultAPI = {
 security: async () => (await apiClient.get<{ two_factor_enabled: boolean }>(base + '/security')).data,
 saveSecurity: async (two_factor_enabled: boolean) => (await apiClient.put<{ two_factor_enabled: boolean }>(base + '/security', { two_factor_enabled })).data,
 list: async (params: { page: number; page_size: number; query: string; platform: string; status: string }) => (await apiClient.get<{ items: VaultRecord[]; total: number; platforms?: string[] }>(base, { params })).data,
 preview: async (raw: string, platform = '', platforms: Record<number, string> = {}, fields: Record<number, string> = {}) => (await apiClient.post<{ rows: VaultParseRow[] }>(base + '/preview', { raw, platform, platforms, fields })).data,
 import: async (batch_id: string, items: VaultEntry[]) => (await apiClient.post<Record<string, number>>(base + '/import', { batch_id, items })).data,
 reveal: async (id: string, field: string) => (await apiClient.post<{ value?: string; secret?: VaultSecret; version?: number }>(base + '/' + id + '/reveal', { field })).data,
 update: async (id: string, entry: VaultEntry) => (await apiClient.put(base + '/' + id, entry)).data,
 delete: async (ids: string[]) => (await apiClient.post<{ deleted: number }>(base + '/delete', { ids, confirm: true })).data,
}
