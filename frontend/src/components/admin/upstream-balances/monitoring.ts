import type { BalanceMonitoring } from '@/api/upstreamBalances'

export function parseRecipients(input: string, required = false) {
  const emails = [...new Set(input.toLowerCase().split(/[\s,;，；]+/).filter(Boolean))]
  if ((required && !emails.length) || emails.length > 10 ||
    emails.some(value => value.length > 254 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value))) return null
  return emails
}

export function monitoringError(config: BalanceMonitoring) {
  if (!Number.isInteger(config.interval_minutes) || config.interval_minutes < 5 || config.interval_minutes > 1440) {
    return '检查间隔请填写 5 至 1440 之间的整数。'
  }
  if (!Number.isFinite(config.threshold) || config.threshold < 0 || config.threshold > 1e12) {
    return '低余额阈值请填写 0 至 1000000000000 之间的数字。'
  }
  return ''
}
