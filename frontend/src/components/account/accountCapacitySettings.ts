import type { Account } from '@/types'

export function readCapacitySettings(account?: Account) {
  const extra = account?.extra
  const enabled = extra?.stream_timeout_enabled
  const sessions = account ? account.max_sessions ?? 0 : 5
  return {
    sessionLimit: sessions > 0,
    sessions: sessions > 0 ? sessions : 5,
    idle: account?.session_idle_timeout_minutes || 10,
    timeout: typeof enabled === 'boolean' ? (enabled ? 'custom' : 'off') : 'inherit',
    seconds: typeof extra?.stream_timeout_seconds === 'number' ? extra.stream_timeout_seconds : 180,
  }
}

export type CapacitySettings = ReturnType<typeof readCapacitySettings>

export function writeCapacitySettings(extra: Record<string, unknown>, settings: CapacitySettings, openAI: boolean) {
  if (openAI) {
    extra.max_sessions = settings.sessionLimit ? settings.sessions || 5 : 0
    if (settings.sessionLimit) extra.session_idle_timeout_minutes = settings.idle || 10
    else delete extra.session_idle_timeout_minutes
  }
  if (settings.timeout === 'inherit') {
    delete extra.stream_timeout_enabled
    delete extra.stream_timeout_seconds
  } else {
    extra.stream_timeout_enabled = settings.timeout === 'custom'
    extra.stream_timeout_seconds = settings.seconds || 180
  }
}
