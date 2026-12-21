import { apiClient } from '@/api/client'
import { getCurrentUser } from '@/api/auth'
import { normalizeCcSwitchBaseUrl } from '@/utils/ccswitchImport'

export type Client = 'ccswitch' | 'magpie'
export interface Profile {
  enabled: true
  origin: string
  gateway: string
  site_name: string
  revision: string
  general_group_id: number
  preferred_group_id: number
  image_group_id: number
  image_rate: number
  text_model: string
  prompt: string
}
export class SetupError extends Error {}

export async function loadProfile() {
  const { data } = await apiClient.get<Profile | { enabled: false }>('/setup-assistant')
  if (!data.enabled) return null
  if (data.origin !== window.location.origin || !data.origin.startsWith('https://') ||
      !data.gateway.startsWith('https://') || normalizeCcSwitchBaseUrl(data.gateway) !== data.gateway ||
      !data.site_name || !data.revision || data.prompt.split('{{IMAGE_KEY}}').length !== 2 ||
      !data.prompt.includes(data.gateway + '/v1/images/generations')) throw new SetupError('site')
  return data
}

export async function identity() {
  const { data } = await getCurrentUser()
  if (!Number.isSafeInteger(data.id) || data.id <= 0) throw new SetupError('account')
  return { id: data.id, name: data.email || data.username || String(data.id) }
}

export interface Session {
  profile: Profile
  user: Awaited<ReturnType<typeof identity>>
  current: () => boolean
}

export async function verify(session: Session) {
  const [user, profile] = await Promise.all([identity(), loadProfile()])
  if (user.id !== session.user.id || !session.current()) throw new SetupError('account')
  if (profile?.revision !== session.profile.revision) throw new SetupError('changed')
}

export async function downloadPackage(session: Session) {
  const { data } = await apiClient.get<Blob>('/setup-assistant/skill.zip', {
    params: { revision: session.profile.revision }, responseType: 'blob'
  })
  if (!session.current()) return
  if (!data.size || data.type !== 'application/zip') throw new SetupError('download')
  const url = URL.createObjectURL(data)
  const link = document.createElement('a')
  link.href = url
  link.download = 'setup-assistant.zip'
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 30000)
}
