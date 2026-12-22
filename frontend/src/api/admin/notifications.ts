import { apiClient } from '../client'

export type ChannelKind = 'email' | 'feishu_webhook' | 'feishu_app' | 'lark_webhook' | 'lark_app' | 'telegram' | 'wecom' | 'wecom_bot' | 'dingtalk' | 'qq' | 'webhook'
export interface NotificationChannel { id: string; kind: ChannelKind; name: string; enabled: boolean; settings: Record<string, string>; secret_configured: string[]; revision: number; updated_at?: string; last_state?: string; last_error?: string; last_accepted?: string }
export interface NotificationTarget { id: string; channel_id: string; name: string; address: string; enabled: boolean; settings: Record<string, string>; channel_kind?: ChannelKind }
export interface NotificationChannelInput extends NotificationChannel { secrets: Record<string, string>; clear_secrets: string[]; targets: NotificationTarget[] }
export interface ChannelList { usage?: Record<string, string[]>; channels: NotificationChannel[]; targets: NotificationTarget[]; kinds: ChannelKind[] }

export const notificationsAPI = {
  channels: async () => (await apiClient.get<ChannelList>('/admin/settings/notifications/channels')).data,
  saveChannel: async (input: NotificationChannelInput) => (await apiClient.put<ChannelList>(`/admin/settings/notifications/channels/${encodeURIComponent(input.id)}`, input)).data,
  remove: (channel: NotificationChannel) => apiClient.delete('/admin/settings/notifications/channels/' + encodeURIComponent(channel.id), { params: { revision: channel.revision } }),
  testChannel: async (channel: string, target: string) => (await apiClient.post<{ state: string; error_class?: string; message?: string }>(`/admin/settings/notifications/channels/${encodeURIComponent(channel)}/test`, { target_id: target })).data,

}
