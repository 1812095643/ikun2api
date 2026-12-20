import type { InvoiceStatus } from '@/types/invoices'

export type InvoiceAction = 'review' | 'upload' | 'reject' | 'delete'

export function canReviewInvoice(status: InvoiceStatus) {
  return status === 'pending_review' || status === 'needs_revision' || status === 'awaiting_confirmation'
}

export function invoiceNextAction(status: InvoiceStatus): InvoiceAction | undefined {
  if (status === 'pending_review' || status === 'needs_revision') return 'review'
  if (status === 'awaiting_issue' || status === 'delivery_failed') return 'upload'
}

export function invoiceStatusColor(status: InvoiceStatus) {
  if (status === 'completed') return 'success'
  if (status === 'delivery_failed') return 'error'
  if (status === 'rejected') return 'default'
  if (status === 'awaiting_confirmation' || status === 'awaiting_delivery') return 'processing'
  return 'warning'
}

export function invoiceDate(value: string, locale: string) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString(locale, {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  })
}
