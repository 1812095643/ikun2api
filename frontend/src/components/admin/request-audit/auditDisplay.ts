import type { UserRequestAudit } from '@/api/admin/userRequestAudit'

export function formatAuditTime(value?: string) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isFinite(date.getTime()) && date.getUTCFullYear() > 1 ? date.toLocaleString() : '—'
}

export function formatAuditBytes(value: number) {
  if (!Number.isFinite(value) || value < 0) return '—'
  if (value < 1024) return value + ' B'
  const units = ['KiB', 'MiB', 'GiB', 'TiB']
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)) - 1, units.length - 1)
  return (value / 1024 ** (index + 1)).toFixed(2) + ' ' + units[index]
}

export function requestStatus(status: string) {
  if (['completed', 'success', 'succeeded'].includes(status)) return { color: 'success', key: 'completed' }
  if (['failed', 'error'].includes(status)) return { color: 'error', key: 'failed' }
  if (status === 'received') return { color: 'processing', key: 'received' }
  return { color: 'default', key: '' }
}

export function conversationTitle(row: UserRequestAudit) {
  const key = row.conversation_key?.trim()
  if (key) return key.length > 96 ? key.slice(0, 93) + '…' : key
  return [row.requested_model, row.endpoint].filter(Boolean).join(' · ') || '#' + row.id
}
