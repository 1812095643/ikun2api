import { shallowRef } from 'vue'
import type { Account } from '@/types'

const DEFAULT_MAX_SESSIONS = 3
const DEFAULT_IDLE_MINUTES = 5

export function useClaudeSessionLimit() {
  const sessionLimitEnabled = shallowRef(false)
  const maxSessions = shallowRef<number | null>(DEFAULT_MAX_SESSIONS)
  const sessionIdleTimeout = shallowRef<number | null>(DEFAULT_IDLE_MINUTES)

  function resetSessionLimit(account?: Pick<Account, 'max_sessions' | 'session_idle_timeout_minutes'>) {
    const limit = account?.max_sessions ?? 0
    const idle = account?.session_idle_timeout_minutes ?? 0
    sessionLimitEnabled.value = limit > 0
    maxSessions.value = limit > 0 ? limit : DEFAULT_MAX_SESSIONS
    sessionIdleTimeout.value = limit > 0 && idle > 0 ? idle : DEFAULT_IDLE_MINUTES
  }

  function fillSessionDefaults() {
    maxSessions.value ??= DEFAULT_MAX_SESSIONS
    sessionIdleTimeout.value ??= DEFAULT_IDLE_MINUTES
  }

  function applySessionLimit(extra: Record<string, unknown>) {
    // 后端以 max_sessions 是否为正数判断开关，清空输入框不等于关闭限制。
    if (!sessionLimitEnabled.value) {
      delete extra.max_sessions
      delete extra.session_idle_timeout_minutes
      return
    }
    fillSessionDefaults()
    extra.max_sessions = maxSessions.value
    extra.session_idle_timeout_minutes = sessionIdleTimeout.value
  }

  return { sessionLimitEnabled, maxSessions, sessionIdleTimeout, resetSessionLimit, fillSessionDefaults, applySessionLimit }
}
