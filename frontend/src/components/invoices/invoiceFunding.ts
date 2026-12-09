import type { BillingSource, InvoiceFundingSelection, InvoiceRequest } from '@/types/invoices'

export const MAX_INVOICE_SOURCES = 250

export function isRechargeLedgerSource(source: BillingSource) {
  return source === 'redeem' || source === 'manual'
}

export function isBillingActivitySource(source: BillingSource) {
  return isRechargeLedgerSource(source) || source === 'subscription_redeem' ||
    source === 'balance_gift' || source === 'balance_deduction' || source === 'on_account'
}

export function fundingKey(item: Pick<InvoiceFundingSelection, 'source' | 'id'>) {
  return (isBillingActivitySource(item.source) ? 'recharge:' : 'order:') + item.id
}

export function fundingNumber(item: Pick<InvoiceFundingSelection, 'source' | 'id'>) {
  return (isBillingActivitySource(item.source) ? 'R-' : '#') + item.id
}

export function invoiceSourceNumbers(invoice: Pick<InvoiceRequest, 'source_order_ids' | 'source_order_id' | 'source_redeem_ids'>) {
  const orderIDs = invoice.source_order_ids?.length ? invoice.source_order_ids : invoice.source_order_id ? [invoice.source_order_id] : []
  return [...orderIDs.map(id => '#' + id), ...(invoice.source_redeem_ids ?? []).map(id => 'R-' + id)]
}

function thousandths(value: string) {
  const [whole, fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(3, '0'))
}

export function sumInvoiceFunding(items: readonly InvoiceFundingSelection[]) {
  if (!items.length) return ''
  const digits = items[0].available.split('.')[1]?.length ?? 0
  const total = items.reduce((sum, item) => sum + thousandths(item.available), 0n).toString().padStart(4, '0')
  const whole = total.slice(0, -3)
  return digits ? whole + '.' + total.slice(-3).slice(0, digits) : whole
}

export function compareInvoiceAmounts(a: string, b: string) {
  const difference = thousandths(a) - thousandths(b)
  return difference === 0n ? 0 : difference > 0n ? 1 : -1
}

export function invoiceFundingIDs(items: readonly InvoiceFundingSelection[]) {
  const order_ids: number[] = []
  const redeem_ids: number[] = []
  for (const item of items) {
    (isRechargeLedgerSource(item.source) ? redeem_ids : order_ids).push(item.id)
  }
  return { order_ids, redeem_ids }
}
