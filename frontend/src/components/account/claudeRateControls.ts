import type { Account } from '@/types'

export const claude429Fields = [
  { key: 'claude_429_window_minutes', label: 'window', initial: 5, max: 60 },
  { key: 'claude_429_threshold', label: 'threshold', initial: 2, max: 10 },
  { key: 'claude_429_cooldown_minutes', label: 'cooldown', initial: 5, max: 120 }
] as const

type LimitKey = typeof claude429Fields[number]['key']
export type ClaudeRateControls = Record<LimitKey, number | null> & {
  oauth: boolean
  enabled: boolean
  base: number | null
  strategy: 'tiered' | 'sticky_exempt'
  buffer: number | null
}

function bounded(value: unknown, initial: number, max: number) {
  const n = Number(value)
  return Number.isInteger(n) && n > 0 && n <= max ? n : initial
}

export function readClaudeRateControls(oauth: boolean, account?: Account): ClaudeRateControls {
  const enabled = account ? (account.base_rpm ?? 0) > 0 : oauth
  const limits = {} as Record<LimitKey, number>
  for (const { key, initial, max } of claude429Fields) {
    limits[key] = bounded(account?.extra?.[key], initial, max)
  }
  return {
    ...limits,
    oauth,
    enabled,
    base: enabled && account ? account.base_rpm! : oauth ? 10 : null,
    strategy: account?.rpm_strategy === 'sticky_exempt' ? 'sticky_exempt' : 'tiered',
    // 旧账号未指定缓冲时继续由服务端动态计算，不能把当前计算值固化。
    buffer: enabled && account
      ? (oauth ? Number(account.extra?.rpm_sticky_buffer) || null : account.rpm_sticky_buffer ?? null)
      : oauth ? 1 : null
  }
}

export function writeClaudeRateControls(extra: Record<string, unknown>, controls: ClaudeRateControls) {
  if (controls.oauth) {
    for (const { key, initial, max } of claude429Fields) {
      extra[key] = bounded(controls[key], initial, max)
    }
  }
  if (controls.enabled) {
    extra.base_rpm = controls.base && controls.base > 0 ? controls.base : controls.oauth ? 10 : 15
    extra.rpm_strategy = controls.strategy
  } else {
    delete extra.base_rpm
    delete extra.rpm_strategy
  }
  if (controls.enabled && controls.buffer && controls.buffer > 0) {
    extra.rpm_sticky_buffer = controls.buffer
  } else {
    delete extra.rpm_sticky_buffer
  }
}
