import type { AdminPaymentOrder } from '@/types/payment'

export type OrderAction = 'cancel' | 'retry' | 'refund' | 'queryRefund'
export interface OrderDrawerRequest {
  id: number
  order?: AdminPaymentOrder
  action?: OrderAction
}

export function orderAction(order: AdminPaymentOrder): OrderAction | undefined {
  if (order.status === 'PENDING') return 'cancel'
  if (order.status === 'FAILED' && order.paid_at) return 'retry'
  if (order.order_type === 'invoice_fee') return
  if (order.status === 'REFUND_PENDING') return 'queryRefund'
  if (['REFUND_REQUESTED', 'REFUND_FAILED', 'COMPLETED'].includes(order.status)) return 'refund'
}

export function orderActionKey(order: AdminPaymentOrder, action: OrderAction): string {
  if (action === 'cancel') return 'payment.orders.cancel'
  if (action === 'retry') return 'payment.admin.orderFulfill'
  if (action === 'queryRefund') return 'payment.admin.queryRefundStatus'
  const key = order.status === 'REFUND_REQUESTED' ? 'approveRefund' : order.status === 'REFUND_FAILED' ? 'retryRefund' : 'refund'
  return `payment.admin.${key}`
}

export function orderKindKey(kind: AdminPaymentOrder['order_type']): string {
  if (kind === 'invoice_fee') return 'invoices.payment'
  return kind === 'subscription' ? 'payment.admin.subscriptionOrder' : 'payment.admin.balanceOrder'
}

export function orderStatusColor(status: string) {
  if (status === 'COMPLETED') return 'success'
  if (status === 'FAILED' || status === 'REFUND_FAILED') return 'error'
  if (status === 'PAID' || status === 'RECHARGING' || status === 'REFUNDED') return 'processing'
  if (status === 'PENDING' || status.startsWith('REFUND') || status === 'PARTIALLY_REFUNDED') return 'warning'
  return 'default'
}

export function createOrderDateFormatter(locale: string, timezone?: string, seconds = false) {
  const options: Intl.DateTimeFormatOptions = {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
    second: seconds ? '2-digit' : undefined, hourCycle: 'h23',
  }
  let formatter: Intl.DateTimeFormat
  try {
    formatter = new Intl.DateTimeFormat(locale, { ...options, timeZone: timezone || undefined })
  } catch {
    formatter = new Intl.DateTimeFormat(undefined, options)
  }
  return (date?: string) => {
    const time = date ? Date.parse(date) : NaN
    return Number.isFinite(time) ? formatter.format(time) : '—'
  }
}
