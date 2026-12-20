import type { InjectionKey } from 'vue'
import type { ConnectionQuery } from '@/api/admin/connectionDiagnostics'
import { parseTimeRangeMinutes } from './opsFormatters'

export type RequestReference = { request_id: string; created_at: string; duration_ms?: number | null }
export const openConnectionKey: InjectionKey<(row: RequestReference) => void> = Symbol('openConnection')

export function monitoringRange(range: string, start?: string | null, end?: string | null) {
  if (range === 'custom' && start && end) return { start_time: start, end_time: end }
  const now = Date.now()
  return {
    start_time: new Date(now - parseTimeRangeMinutes(range) * 60000).toISOString(),
    end_time: new Date(now).toISOString()
  }
}

// 请求日志通常在结束时写入；向前覆盖请求时长，不按单次尝试的账号过滤。
export function requestScope(row: RequestReference): ConnectionQuery {
  const at = Date.parse(row.created_at) || Date.now()
  const lookback = Math.min(6 * 86400000, Math.max(3600000, row.duration_ms || 0))
  return {
    request_id: row.request_id,
    start_time: new Date(at - lookback - 60000).toISOString(),
    end_time: new Date(at + 60000).toISOString()
  }
}
