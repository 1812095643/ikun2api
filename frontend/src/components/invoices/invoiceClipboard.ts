import type { InvoiceRequest } from '@/types/invoices'

export function invoiceClipboardText(invoice: InvoiceRequest, label: (key: string) => string): string {
  const preview = invoice.preview
  const h = preview?.header ?? invoice.header
  const ids = invoice.source_order_ids?.length ? invoice.source_order_ids : invoice.source_order_id ? [invoice.source_order_id] : []
  const fields: [string, string | undefined][] = [
    ['name', h.name], ['taxId', h.tax_id], ['address', h.address], ['phone', h.phone], ['bank', h.bank], ['bankAccount', h.bank_account],
    ['requestedAmount', invoice.currency + ' ' + invoice.requested_amount], ['email', invoice.header.email], ['sourceOrder', ids.map(id => '#' + id).join(', ')],
    ['invoiceType', preview?.invoice_type], ['item', preview?.item_name], ['subtotal', preview?.subtotal], ['tax', preview?.tax], ['remark', preview?.notes], ['billNumber', invoice.number ?? undefined],
  ]
  return fields.filter(([,value]) => value?.trim()).map(([key,value]) => label('invoices.' + key) + '：' + value!.replace(/[\r\n\u2028\u2029]+/g, ' ').trim()).join('\n')
}
