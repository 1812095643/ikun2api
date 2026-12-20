import type { PromoCode, RedeemCode } from '@/types'
import { formatCurrency } from '@/utils/format'

export function errorMessage(error: unknown, fallback: string): string {
  if (error && typeof error === 'object' && 'message' in error &&
    typeof error.message === 'string' && error.message.trim()) return error.message
  return fallback
}

export function redeemValue(code: RedeemCode): string {
  if (code.type === 'balance' || String(code.type) === 'admin_balance') return formatCurrency(code.value)
  return code.type === 'invitation' ? '—' : String(code.value)
}

export function promoStatus(code: PromoCode) {
  if (code.status === 'disabled') return { label: 'statusDisabled', color: undefined }
  if (code.expires_at && Date.parse(code.expires_at) <= Date.now()) return { label: 'statusExpired', color: 'volcano' }
  if (code.max_uses > 0 && code.used_count >= code.max_uses) return { label: 'statusMaxUsed', color: 'gold' }
  return { label: 'statusActive', color: 'green' }
}

export function promoUsage(code: PromoCode): string {
  return `${code.used_count} / ${code.max_uses || '∞'}`
}

export function promoRegisterLink(code: PromoCode): string {
  return `${location.origin}/register?promo=${encodeURIComponent(code.code)}`
}
