import type { UsageLog } from '@/types'

type UsagePromptTokens = Pick<UsageLog, 'input_tokens' | 'cache_read_tokens' | 'cache_creation_tokens'>

// 日志中的普通输入、缓存读取和缓存写入分别计数，三者合计才是请求的输入总量。
export function getUsageCacheHitRate(usage: UsagePromptTokens): number | null {
  const cacheRead = usage.cache_read_tokens ?? 0
  const totalInput = (usage.input_tokens ?? 0) + cacheRead + (usage.cache_creation_tokens ?? 0)
  return totalInput > 0 ? cacheRead / totalInput * 100 : null
}

/**
 * 格式化缓存 token 数量（1K/1M 缩写）
 */
export function formatCacheTokens(tokens: number): string {
  if (tokens >= 1000000) return `${(tokens / 1000000).toFixed(1)}M`
  if (tokens >= 1000) return `${(tokens / 1000).toFixed(1)}K`
  return tokens.toLocaleString()
}

/**
 * 自适应精度格式化倍率：保留至多 4 位小数并去掉末尾多余的 0，
 * 但至少保留 2 位小数（0.035 -> "0.035"，0.3 -> "0.30"，1 -> "1.00"）
 */
export function formatMultiplier(val: number): string {
  if (val < 0.0001) return val.toPrecision(2)
  return val.toFixed(4).replace(/(\.\d{2}\d*?)0+$/, '$1')
}
