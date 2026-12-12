export type PaymentState = 'pending' | 'crediting' | 'success' | 'failed' | 'cancelled' | 'expired' | 'refund' | 'unknown'

// 付款和入账是两个阶段；本地超时、回跳参数和查询异常都不是网关的失败凭据。
export function paymentState(status?: string | null): PaymentState {
  const value = status?.trim().toUpperCase()
  switch (value) {
    case 'PENDING':
    case 'CREATED':
    case 'WAITING':
    case 'PROCESSING': return 'pending'
    case 'PAID':
    case 'RECHARGING': return 'crediting'
    case 'COMPLETED': return 'success'
    case 'FAILED': return 'failed'
    case 'CANCELLED': return 'cancelled'
    case 'EXPIRED': return 'expired'
    default: return value?.startsWith('REFUND') || value === 'PARTIALLY_REFUNDED' ? 'refund' : 'unknown'
  }
}
