import type { OrderStatus } from './payment'

export type InvoiceStatus =
  | 'pending_review' | 'awaiting_confirmation' | 'needs_revision' | 'rejected'
  | 'awaiting_payment' | 'awaiting_issue' | 'awaiting_delivery' | 'delivery_failed' | 'completed'

export interface InvoiceHeader {
  kind: 'personal' | 'company'
  name: string
  tax_id: string
  address: string
  phone: string
  bank: string
  bank_account: string
  email: string
}

export interface InvoiceSavedHeader extends InvoiceHeader {
  id: number
  is_default: boolean
}

export interface InvoiceApplication {
  order_ids?: number[]
  redeem_ids?: number[]
  order_id?: number
  header_id?: number
  header: InvoiceHeader
  amount: string
  currency: string
}

export interface InvoicePolicy {
  minimum: string
  daily_limit: number
  balance_pay_enabled?: boolean
  balance_cny_per_usd?: string
}
export interface InvoiceOrderOption { id: number; available: string; created_at: string }
export interface InvoiceStats { today: number; pending: number; payment: number; issue: number; completed: number; issued_amounts: Record<string, string> }

export interface InvoiceTemplate {
  policy: InvoicePolicy
  enabled: boolean
  finance_email?: string
  default_tax_rate: string
  seller_name: string
  seller_tax_id: string
  item_name: string
  notes: string
}

export interface InvoicePreview extends Omit<InvoiceTemplate, 'enabled' | 'policy' | 'finance_email' | 'default_tax_rate'> {
  header: InvoiceHeader
  invoice_type: string
  currency: string
  subtotal: string
  tax: string
  total: string
  tax_rate?: string
}

export type InvoiceReviewAmounts = Pick<InvoicePreview, 'subtotal' | 'tax' | 'total'> & { tax_rate: string }

export interface InvoiceApproval {
  version: number
  preview: Omit<InvoicePreview, 'currency' | 'subtotal' | 'tax' | 'tax_rate'> & { tax_rate: string }
  fee?: string
  platform_pays: boolean
  note: string
}

export interface InvoiceRequest {
  id: number
  user_id: number
  source_order_ids?: number[]
  source_redeem_ids?: number[]
  applicant?: { username: string; email: string; notes: string; total_recharged: number; paid_recharges?: Record<string,string> }
  source_order_id: number | null
  requested_amount: string
  currency: string
  header: InvoiceHeader
  status: InvoiceStatus
  preview: InvoicePreview | null
  review_amounts?: InvoiceReviewAmounts
  version: number
  confirmed_at: string | null
  fee: string
  fee_currency: string
  platform_pays: boolean
  balance_payment_usd?: string
  balance_paid_usd?: string
  payment_order_id: number | null
  number: string | null
  attachment_expires_at: string | null
  sent_at: string | null
  resend_requested_at: string | null
  resent_at: string | null
  mail_failed: boolean
  events?: { kind: string; note: string; created_at: string }[]
  created_at: string
  updated_at: string
}

export const invoiceStatuses: InvoiceStatus[] = [
  'pending_review', 'awaiting_confirmation', 'needs_revision', 'awaiting_payment', 'awaiting_issue',
  'awaiting_delivery', 'delivery_failed', 'completed', 'rejected',
]

export const billingSources = [
  'online', 'redeem', 'subscription', 'manual', 'subscription_redeem', 'balance_gift', 'balance_deduction', 'on_account', 'invoice_fee',
] as const
export type BillingSource = (typeof billingSources)[number]

export interface BillingOrder {
  id: number
  source: BillingSource
  status: OrderStatus
  out_trade_no?: string
  payment_type?: string
  provider_instance_id?: string
  amount: string
  pay_amount?: string
  currency: string
  amount_cny?: string
  fee_rate?: string
  bonus_amount?: string
  available?: string
  invoice_id?: number
  description?: string
  subscription_days?: number
  created_at: string
}

export interface BillingOrdersPage {
  items: BillingOrder[]
  total: number
  invoice_enabled: boolean
  policy?: InvoicePolicy
}

export type InvoiceFundingSelection = Pick<BillingOrder, 'id' | 'source'> & { available: string }
export const INVOICE_CURRENCY = 'CNY'

export function blankInvoiceHeader(email = ''): InvoiceHeader {
  return { kind: 'company', name: '', tax_id: '', address: '', phone: '', bank: '', bank_account: '', email }
}

export function invoiceAmount(value: string, currency: string) {
  return `${currency} ${value}`
}

export function invoiceID(value: unknown): number | undefined {
  if (typeof value !== 'string' || !/^[1-9]\d{0,15}$/.test(value)) return
  const id = Number(value)
  return Number.isSafeInteger(id) ? id : undefined
}
