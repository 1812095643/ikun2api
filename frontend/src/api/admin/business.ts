import { apiClient } from '../client'
export interface BusinessPage<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}
export interface ReceivableAccount {
  user_id: number
  email: string
  username: string
  deleted: boolean
  is_downstream: boolean
  balance: string
  credited: string
  received: string
  outstanding: string
  last_credit_at?: string | null
  last_payment_at?: string | null
}
export interface ReceivableEntry {
  id: number
  user_id: number
  kind: 'credit' | 'manual_credit' | 'payment'
  amount: string
  outstanding_after: string
  actor_id: number
  actor_name: string
  notes: string
  payment_method: string
  occurred_at: string
  created_at: string
}
export interface ReceivablePage extends BusinessPage<ReceivableAccount> {
  summary: {
    outstanding: string
    credited: string
    received: string
    debtors: number
  }
}
export interface ReceivableHistory extends BusinessPage<ReceivableEntry> {
  account: ReceivableAccount
}
export interface DownstreamGroupRate {
  platform?: string
  group_id: number
  group_name: string
  rate: number
  public_rate?: number
  inherited_rate?: number
  base_source?: 'snapshot' | 'default' | 'group'
  base_rate?: number
  discount_percent?: number
  manual_override?: boolean
}
export interface DownstreamUser {
  downstream_recharge_only: boolean
  group_rates: DownstreamGroupRate[]
  lifetime_spend?: string
  tier_id?: number
  tier_fixed?: boolean
  tier_name?: string
  tier_discount_percent?: number
  id: number
  email: string
  username: string
  status: string
  balance: string
  outstanding: string
  requests: number
  tokens: number
  cost: string
  last_used_at?: string | null
}
export interface DownstreamPage extends BusinessPage<DownstreamUser> {
  summary: { balance: string }
  from: string
  to: string
}
export interface DownstreamPricingGroup {
  group_id: number
  group_name: string
  platform: string
  group_rate_multiplier: number
  default_rate_multiplier: number | null
}
export interface DownstreamRateTier {
  pinned_count?: number
  id?: number
  name: string
  spend_threshold: number
  discount_percent: number
}
export interface DownstreamPricingConfig {
  groups: DownstreamPricingGroup[]
  tiers: DownstreamRateTier[]
}
export interface DownstreamPricingUpdate {
  group_rates: Record<number, number | null>
  tiers: DownstreamRateTier[]
}
export interface PricingImpact {
  affected_users: number
  affected_groups: number
  price_changes: number
  tier_changes: number
  transitions: { before: string; after: string; users: number; old_discount: number; new_discount: number }[]
}
export interface DownstreamApply {
  tier_id?: number
  base_source?: 'default' | 'group'
  downstream_recharge_only?: boolean
  user_ids: number[]
  is_downstream?: boolean
  group_rates?: Record<number, number | null>
  operation_key: string
}
export interface DownstreamUsageReport {
  items: DownstreamUsage[]
  models: string[]
  endpoints: string[]
}
export interface DownstreamUsage {
  group_id: number
  group_name: string
  model: string
  requests: number
  tokens: number
  cost: string
}
const base = '/admin/workspace'
export const businessAPI = {
  async receivables(params: Record<string, unknown>, signal?: AbortSignal) {
    return (
      await apiClient.get<ReceivablePage>(`${base}/receivables`, {
        params,
        signal
      })
    ).data
  },
  async history(id: number, page = 1, signal?: AbortSignal) {
    return (
      await apiClient.get<ReceivableHistory>(`${base}/receivables/${id}`, {
        params: { page },
        signal
      })
    ).data
  },
  async payment(
    id: number,
    request: {
      amount: string
      payment_method: string
      notes: string
      occurred_at?: string
      operation_key: string
    }
  ) {
    return (
      await apiClient.post<ReceivableEntry>(
        `${base}/receivables/${id}/payments`,
        request
      )
    ).data
  },
  async credit(id: number, request: {
    amount: string
    notes: string
    occurred_at?: string
    operation_key: string
  }) {
    return (await apiClient.post<ReceivableEntry>(`${base}/receivables/${id}/credits`, request)).data
  },
  async downstreams(params: Record<string, unknown>, signal?: AbortSignal) {
    return (
      await apiClient.get<DownstreamPage>(`${base}/downstreams`, {
        params,
        signal
      })
    ).data
  },
  async downstreamPricing(signal?: AbortSignal) {
    return (await apiClient.get<DownstreamPricingConfig>(`${base}/downstreams/pricing`, { signal })).data
  },
  async previewDownstreamPricing(request: DownstreamPricingUpdate, signal?: AbortSignal) {
    return (await apiClient.post<PricingImpact>(`${base}/downstreams/pricing/preview`, request, { signal })).data
  },
  async updateDownstreamPricing(request: DownstreamPricingUpdate) {
    return (await apiClient.put<{ updated: boolean }>(`${base}/downstreams/pricing`, request)).data
  },
  async apply(request: DownstreamApply) {
    return (
      await apiClient.post<{ affected: number }>(
        `${base}/downstreams/apply`,
        request
      )
    ).data
  },
  async usage(
    id: number,
    params: Record<string, unknown>,
    signal?: AbortSignal
  ) {
    return (
      await apiClient.get<DownstreamUsageReport>(
        `${base}/downstreams/${id}/usage`,
        { params, signal }
      )
    ).data
  }
}
