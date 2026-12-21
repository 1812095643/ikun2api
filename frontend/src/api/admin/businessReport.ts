import { apiClient } from '../client'

export type BusinessCurrency = 'CNY' | 'CREDIT'
export interface BusinessCostInput {
  amount: number
  currency: BusinessCurrency
  occurred_at: string
  description: string
  category?: string
}
export interface BusinessReportTrendPoint {
  date: string
  revenue: number
  cost: number
  profit: number
}

export interface BusinessReportOverview {
  start_date: string
  end_date: string
  revenue: number
  usage_cost: number
  self_use_cost: number
  account_purchase_cost: number
  proxy_purchase_cost: number
  operating_cost: number
  total_cost: number
  profit: number
  profit_margin: number | null
  trend: BusinessReportTrendPoint[]
}

export interface BusinessAccountCostRow {
  email: string
  name: string
  platforms: string
  status: 'active' | 'inactive' | 'deleted'
  account_count: number
  cost_id: number | null
  amount: number | null
  currency: BusinessCurrency | null
  exchange_rate: number | null
  credit_amount: number | null
  occurred_at: string | null
  description: string | null
}

export interface BusinessCostEntry {
  id: number
  type: 'account_purchase' | 'proxy_purchase' | 'operating_expense'
  category: string
  email: string
  proxy_id: number | null
  name: string
  amount: number
  currency: BusinessCurrency
  exchange_rate: number
  credit_amount: number
  occurred_at: string
  description: string
  created_at: string
  updated_at: string
  voided_at?: string
  void_reason?: string
}

export interface SelfUseAPIKey {
  id: number
  name: string
  status: string
  created_at: string
  owner_user_id: number
  owner_email: string
  owner_username: string
  self_use: boolean
  effective_at: string | null
}
export type SelfUseKeyState = '' | 'self_use' | 'revenue'

export interface BusinessCostRevision {
  before: { source_amount: number; currency: BusinessCurrency; occurred_at: string; description: string }
  after: { source_amount: number; currency: BusinessCurrency; occurred_at: string; description: string; void_reason?: string }
  changed_at: string
  changed_by: number
}

interface ListResult<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export const businessReportAPI = {
  async getOverview(params: { start_date: string; end_date: string; timezone?: string }, signal?: AbortSignal) {
    return (await apiClient.get<BusinessReportOverview>('/admin/business-report/overview', { params, signal })).data
  },
  async getAccounts(params: { page: number; page_size: number; search?: string; state?: string }, signal?: AbortSignal) {
    return (await apiClient.get<ListResult<BusinessAccountCostRow> & { no_email: number }>('/admin/business-report/accounts', { params, signal })).data
  },
  async listCosts(params: { page: number; page_size: number; type?: string; search?: string; include_voided?: boolean }, signal?: AbortSignal) {
    return (await apiClient.get<ListResult<BusinessCostEntry>>('/admin/business-report/costs', { params, signal })).data
  },
  async createExpense(payload: BusinessCostInput) {
    return (await apiClient.post<BusinessCostEntry>('/admin/business-report/costs', payload)).data
  },
  async updateCost(id: number, payload: BusinessCostInput) {
    return (await apiClient.put<BusinessCostEntry>(`/admin/business-report/costs/${id}`, payload)).data
  },
  async voidExpense(id: number, reason: string) {
    return (await apiClient.post<{ voided: boolean }>(`/admin/business-report/costs/${id}/void`, { reason })).data
  },
  async getCostHistory(id: number, signal?: AbortSignal) {
    return (await apiClient.get<BusinessCostRevision[]>(`/admin/business-report/costs/${id}/history`, { signal })).data
  },
  async createAccountPurchaseBatch(payload: Omit<BusinessCostInput, 'amount'> & { emails?: string[]; account_ids?: number[]; total_amount: number }) {
    return (await apiClient.post<{ created: number; skipped: number; missing: number }>('/admin/business-report/account-purchases/batch', payload)).data
  },
  async getProxyPurchase(proxyId: number, signal?: AbortSignal) {
    return (await apiClient.get<{ exists: boolean; cost?: BusinessCostEntry }>(`/admin/business-report/proxies/${proxyId}/cost`, { signal })).data
  },
  async upsertProxyPurchase(proxyId: number, payload: BusinessCostInput) {
    return (await apiClient.put<BusinessCostEntry>(`/admin/business-report/proxies/${proxyId}/cost`, payload)).data
  },
  async getSelfUseKeys(params: { page: number; page_size: number; search?: string; state: SelfUseKeyState }, signal?: AbortSignal) {
    return (await apiClient.get<ListResult<SelfUseAPIKey>>('/admin/business-report/self-use-keys', { params, signal })).data
  },
  async updateSelfUseKeys(payload: { key_ids: number[]; self_use: boolean; effective_at?: string; timezone?: string }) {
    return (await apiClient.put<{ updated: number }>('/admin/business-report/self-use-keys', payload)).data
  },
  async getExchangeRate() {
    return (await apiClient.get<{ cny_to_credit: number }>('/admin/business-report/exchange-rate')).data
  },
}

export default businessReportAPI
