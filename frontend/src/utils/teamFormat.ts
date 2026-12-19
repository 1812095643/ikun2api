import { formatDateTime } from '@/utils/format'
import type { TeamMember } from '@/types/teams'

export type TeamBadgeColor = 'primary' | 'info' | 'success' | 'warning' | 'error' | 'neutral'

export function teamMemberName(member: TeamMember): string {
  return member.nickname || member.username || member.email || '#' + member.user_id
}

export function formatTeamUsd(value: number | null | undefined, digits = 2): string {
  const num = Number(value ?? 0)
  if (!Number.isFinite(num)) return `$${(0).toFixed(digits)}`
  const sign = num < 0 ? '-' : ''
  const abs = Math.abs(num)
  const resolvedDigits = abs > 0 && abs < 0.01 && digits < 4 ? 4 : digits
  return `${sign}$${abs.toFixed(resolvedDigits)}`
}

const adminUsd = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 8 })

export function formatAdminTeamUsd(value: number): string {
  return adminUsd.format(value)
}

export function formatTeamDateTime(value: string | null | undefined): string {
  if (!value) return '—'
  const formatted = formatDateTime(value)
  return formatted || '—'
}

export function extractTeamErrorMessage(err: unknown, fallback: string): string {
  if (!err || typeof err !== 'object') return fallback
  const e = err as { message?: unknown; detail?: unknown }
  if (typeof e.message === 'string' && e.message.trim()) return e.message.trim()
  if (typeof e.detail === 'string' && e.detail.trim()) return e.detail.trim()
  return fallback
}

export function teamStatusColor(status: string | null | undefined): TeamBadgeColor {
  if (status === 'active') return 'success'
  if (status === 'disabled') return 'error'
  return 'neutral'
}

export function teamRoleColor(role: string | null | undefined): TeamBadgeColor {
  if (role === 'owner') return 'primary'
  if (role === 'admin') return 'info'
  return 'neutral'
}

export function teamMemberStatusColor(status: string | null | undefined): TeamBadgeColor {
  if (status === 'active') return 'success'
  if (status === 'suspended') return 'warning'
  if (status === 'removed') return 'error'
  return 'neutral'
}

export function teamInviteStatusColor(status: string | null | undefined): TeamBadgeColor {
  if (status === 'pending') return 'primary'
  if (status === 'accepted') return 'success'
  if (status === 'declined' || status === 'revoked') return 'neutral'
  if (status === 'expired') return 'warning'
  return 'neutral'
}

export function teamLedgerActionColor(action: string | null | undefined): TeamBadgeColor {
  if (action === 'deposit') return 'success'
  if (action === 'withdraw') return 'warning'
  if (action === 'admin_adjust') return 'primary'
  return 'neutral'
}

export function teamKeyStatusColor(status: string | null | undefined): TeamBadgeColor {
  if (status === 'active') return 'success'
  if (status === 'inactive') return 'neutral'
  if (status === 'quota_exhausted' || status === 'expired') return 'warning'
  if (status === 'disabled') return 'error'
  return 'neutral'
}

export function teamErrorText(error: unknown, t: (key: string) => string): string {
  const detail = error as { reason?: string; code?: string | number; message?: string } | null
  const reason = detail?.reason || detail?.code
  if (reason === 'STEP_UP_TOTP_NOT_ENABLED') return t('stepUp.notEnabled')
  if (reason === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN') return t('stepUp.adminApiKeyForbidden')
  if (reason === 'TEAM_VERIFICATION_REQUIRED') return t('teams.ui.password') + ' / ' + t('teams.ui.authenticator')
  if (reason === 'TEAM_INVALID_MEMBER_NICKNAME') return t('teams.ui.invalidMemberNickname')
  if (reason === 'INVALID_IP_PATTERN') return t('teams.ui.invalidKeyAddress')
  if (reason === 'TEAM_INSUFFICIENT_BALANCE' || reason === 'USER_INSUFFICIENT_BALANCE') {
    return t('teams.ui.amountExceedsBalance')
  }
  if (reason === 'TEAM_FROZEN_BALANCE_NON_ZERO') return t('teams.ui.walletPending')
  return detail?.message || t('teams.states.loadFailed')
}
