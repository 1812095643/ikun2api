/**
 * Payment System Type Definitions
 */

// ==================== Enums / Union Types ====================

export type OrderStatus =
  | 'PENDING'
  | 'PAID'
  | 'RECHARGING'
  | 'COMPLETED'
  | 'EXPIRED'
  | 'CANCELLED'
  | 'FAILED'
  | 'REFUND_REQUESTED'
  | 'REFUNDING'
  | 'REFUND_PENDING'
  | 'PARTIALLY_REFUNDED'
  | 'REFUNDED'
  | 'REFUND_FAILED'

export type PaymentType = 'alipay' | 'wxpay' | 'alipay_direct' | 'wxpay_direct' | 'stripe' | 'easypay' | 'airwallex'

export type OrderType = 'balance' | 'subscription' | 'invoice_fee'

// ==================== Configuration ====================

/** 充值赠送档位：支付金额 ≥ min_amount 时在到账基数上赠送 bonus_percent% */
export interface RechargeBonusTier {
  min_amount: number
  bonus_percent: number
}

export interface PaymentConfig {
  payment_enabled: boolean
  min_amount: number
  max_amount: number
  daily_limit: number
  max_pending_orders: number
  order_timeout_minutes: number
  balance_disabled: boolean
  balance_recharge_multiplier: number
  subscription_usd_to_cny_rate: number
  enabled_payment_types: PaymentType[]
  help_image_url: string
  help_text: string
  stripe_publishable_key: string
}

export interface MethodLimit {
  first_recharge_supported?: boolean
  currency?: string
  display_name?: string
  daily_limit: number
  daily_used: number
  daily_remaining: number
  single_min: number
  single_max: number
  fee_rate: number
  available: boolean
}

/** Response from /payment/limits API */
export interface MethodLimitsResponse {
  methods: Record<string, MethodLimit>
  global_min: number  // widest min across all methods; 0 = no minimum
  global_max: number  // widest max across all methods; 0 = no maximum
}

/** Response from /payment/checkout-info API — single call for the payment page */
export interface CheckoutInfoResponse {
  first_recharge?: FirstRechargeDiscount & { pending_order_id?: number }
  subscription_purchase_disabled?: boolean
  methods: Record<string, MethodLimit>
  global_min: number
  global_max: number
  plans: SubscriptionPlan[]
  balance_disabled: boolean
  balance_recharge_multiplier: number
  /** Subscription CNY conversion rate (1 USD = X CNY); 0 = disabled, plan price is charged as-is */
  subscription_usd_to_cny_rate: number
  recharge_fee_rate: number
  recharge_fee_rates?: Record<string, number>
  /** 充值赠送阶梯（按 min_amount 升序）；缺失/空数组 = 不赠送 */
  recharge_bonus_tiers?: RechargeBonusTier[]
  /** 阶梯模式：bonus 赠金 / discount 折扣；缺失按 bonus */
  recharge_bonus_mode?: string
  /** 充值页金额区顶部的 Markdown 活动文案；空 = 不展示 */
  recharge_bonus_notice?: string
  help_text: string
  help_image_url: string
  stripe_publishable_key: string
  /** When true, Alipay payments on mobile always show the QR code instead of redirecting */
  alipay_force_qrcode?: boolean
  /** When true, official Alipay mobile orders use precreate plus an Alipay app deep link */
  alipay_mobile_precreate_deep_link?: boolean
}

export interface FirstRechargeDiscount {
  pay_percent: number
  max_discount_usd: number
}

export interface RechargeRates {
  first_rebate_percent: number
  repeat_rebate_percent: number
}

export type FirstRechargeOffer = FirstRechargeDiscount & RechargeRates

export interface FirstRechargeExpectation {
  currency: string
  pay_amount: number
  credited_amount: number
}

export interface FirstRechargeQuote extends FirstRechargeExpectation {
  original_amount: number
  pay_base: number
  discount_amount: number
  discount_usd: number
}

// ==================== Orders ====================

export interface PaymentOrder {
  first_recharge?: boolean
  id: number
  user_id: number
  amount: number
  pay_amount: number
  currency?: string
  fee_rate: number
  /** 充值赠送额度（USD），已计入 amount */
  bonus_amount?: number
  payment_type: string
  out_trade_no: string
  status: OrderStatus
  order_type: OrderType
  created_at: string
  expires_at: string
  paid_at?: string
  completed_at?: string
  refund_amount: number
  refund_reason?: string
  refund_requested_at?: string
  refund_requested_by?: number
  refund_request_reason?: string
  plan_id?: number
  provider_instance_id?: string
}

export interface AdminPaymentOrder extends Omit<PaymentOrder, 'order_type' | 'refund_requested_by'> {
  provider_key?: string
  order_type: OrderType | ''
  user_email?: string
  user_name?: string
  payment_trade_no?: string
  failed_reason?: string
  refund_at?: string
  refund_requested_by?: string | number
  full_refund_only?: boolean
}

export interface PaymentAuditLog {
  id: number
  action: string
  detail?: string | null
  operator?: string | null
  created_at: string
}

// ==================== Plans & Channels ====================

export interface SubscriptionPlan {
  plan_type?: 'group' | 'universal_credit'
  total_credit_usd?: number | null
  id: number
  group_id: number
  group_platform?: string
  group_name?: string
  rate_multiplier?: number
  peak_rate_enabled?: boolean
  peak_start?: string
  peak_end?: string
  peak_rate_multiplier?: number
  daily_limit_usd?: number | null
  weekly_limit_usd?: number | null
  monthly_limit_usd?: number | null
  supported_model_scopes?: string[]
  name: string
  description: string
  price: number
  original_price?: number
  product_name?: string
  /** Display-only ISO 4217 currency label (e.g. "NZD"); empty means no label */
  currency?: string
  validity_days: number
  validity_unit: string
  /** Stored as JSON string in backend; API layer should parse before use */
  features: string[]
  for_sale: boolean
  sort_order: number
}

export interface PaymentChannel {
  id: number
  group_id?: number
  name: string
  platform: string
  rate_multiplier: number
  description: string
  models: string[]
  features: string[]
  enabled: boolean
}

// ==================== Providers ====================

export interface ProviderInstance {
  id: number
  provider_key: string
  name: string
  config: Record<string, string>
  supported_types: string[]
  enabled: boolean
  payment_mode: string
  refund_enabled: boolean
  allow_user_refund: boolean
  limits: string
  sort_order: number
}

// ==================== Request / Response ====================

export interface CreateOrderRequest {
  first_recharge_expected?: FirstRechargeExpectation
  amount: number
  payment_type: string
  order_type: string
  plan_id?: number
  invoice_id?: number
  return_url?: string
  payment_source?: string
  openid?: string
  wechat_resume_token?: string
  is_mobile?: boolean
}

export type CreateOrderResultType = 'order_created' | 'oauth_required' | 'jsapi_ready'

export interface WechatOAuthInfo {
  authorize_url?: string
  appid?: string
  openid?: string
  scope?: string
  state?: string
  redirect_url?: string
}

export interface WechatJSAPIPayload {
  appId?: string
  timeStamp?: string
  nonceStr?: string
  package?: string
  signType?: string
  paySign?: string
}

export interface CreateOrderResult {
  order_id: number
  amount: number
  pay_url?: string
  qr_code?: string
  client_secret?: string
  intent_id?: string
  currency?: string
  country_code?: string
  payment_env?: string
  pay_amount: number
  fee_rate: number
  bonus_amount?: number
  expires_at: string
  result_type?: CreateOrderResultType
  payment_type?: string
  out_trade_no?: string
  payment_mode?: string
  resume_token?: string
  alipay_mobile_precreate_deep_link?: boolean
  oauth?: WechatOAuthInfo
  jsapi?: WechatJSAPIPayload
  jsapi_payload?: WechatJSAPIPayload
}

export type CurrencyAmounts = Record<string, number>

export interface DailyPaymentStats {
  date: string
  amount: CurrencyAmounts
  count: number
  refund?: CurrencyAmounts
  net?: CurrencyAmounts
}

export interface PaymentMethodStats {
  type: string
  amount: CurrencyAmounts
  count: number
}

export interface TopUserPaymentStats {
  user_id: number
  email: string
  amount: number
}

export interface DashboardStats {
  today_amount: CurrencyAmounts
  total_amount: CurrencyAmounts
  today_count: number
  total_count: number
  avg_amount: CurrencyAmounts
  pending_orders: number
  order_count: number
  paying_users: number
  repeat_payers: number
  paid_order_rate: number
  refund_amount: CurrencyAmounts
  refund_count: number
  net_amount: CurrencyAmounts
  previous_amount: CurrencyAmounts
  previous_count: number
  order_statuses: { status: string; count: number }[]
  attention_orders?: Partial<Record<OrderStatus, number>>
  order_types: PaymentMethodStats[]
  hourly_series: { hour: number; count: number }[]
  daily_series: DailyPaymentStats[]
  payment_methods: PaymentMethodStats[]
  top_users: Record<string, TopUserPaymentStats[]>
}

export interface PaymentDashboardQuery {
  start_date: string
  end_date: string
  timezone: string
}

export type PaymentOrderDateScope = 'created' | 'paid'
