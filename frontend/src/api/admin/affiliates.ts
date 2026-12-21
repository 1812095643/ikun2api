/**
 * Admin Affiliate API endpoints
 * Manage per-user affiliate (邀请返利) configurations:
 * exclusive invite codes (overrides aff_code) and exclusive rebate rates.
 */

import { apiClient } from '../client'
import type { PaginatedResponse } from '@/types'

export interface AffiliateAdminEntry {
  user_id: number
  email: string
  username: string
  aff_code: string
  aff_code_custom: boolean
  aff_first_rebate_percent?: number | null
  aff_repeat_rebate_percent?: number | null
  aff_count: number
}

export interface ListAffiliateUsersParams {
  page?: number
  page_size?: number
  search?: string
}

export interface AffiliateRecordsScope {
  user_id?: number
  start_at?: string
  end_at?: string
  timezone?: string
}

export interface ListAffiliateRecordsParams extends AffiliateRecordsScope {
  page?: number
  page_size?: number
  search?: string
  action?: AffiliateOutflowAction
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export interface AffiliateRecordsSummary {
  invite_count: number
  inviter_count: number
  rebate_count: number
  rebate_amount: number
  transfer_count: number
  transfer_total: number
  withdraw_count: number
  withdraw_total: number
}

export interface AffiliateInviteRecord {
  inviter_id: number
  inviter_email: string
  inviter_username: string
  invitee_id: number
  invitee_email: string
  invitee_username: string
  aff_code: string
  total_rebate: number
  created_at: string
}

/**
 * One rebate accrual. Non-order sources (redeem codes, admin recharges) carry no
 * order, so order fields are null; invitee_id is null when the invitee account
 * was deleted.
 */
export interface AffiliateRebateRecord {
  ledger_id: number
  order_id: number | null
  out_trade_no: string
  inviter_id: number
  inviter_email: string
  inviter_username: string
  invitee_id: number | null
  invitee_email: string
  invitee_username: string
  order_amount: number | null
  pay_amount: number | null
  rebate_amount: number
  payment_type: string
  order_status: string
  created_at: string
}

/** transfer = user moved quota into balance; withdraw = admin-recorded offline withdrawal. */
export type AffiliateOutflowAction = 'transfer' | 'withdraw'

/** One affiliate quota outflow: a transfer into balance or an offline withdrawal. */
export interface AffiliateTransferRecord {
  ledger_id: number
  action: AffiliateOutflowAction
  user_id: number
  user_email: string
  username: string
  amount: number
  balance_after?: number | null
  available_quota_after?: number | null
  frozen_quota_after?: number | null
  history_quota_after?: number | null
  snapshot_available: boolean
  created_at: string
}

export interface WithdrawAffiliateQuotaRequest {
  /** Amount already paid to the user outside the site (USD). */
  amount: number
}

export interface FirstRechargeCampaign {
  enabled: boolean
  pay_percent: number
  max_discount_usd: number
  all_inviters: boolean
  inviter_ids: number[]
  first_rebate_percent: number
  repeat_rebate_percent: number
}

export interface FirstRechargeCampaignDetails extends FirstRechargeCampaign {
  inviter_users?: SimpleUser[]
}

export interface AffiliatePolicy {
  rebate_rate: number
  freeze_hours: number
  duration_days: number
  per_invitee_cap: number
  admin_recharge: boolean
  promotion_template: string
}

export interface FirstRechargeStats {
  enabled: boolean
  registrations: number
  paid: number
  net_paid: Record<string, number>
  discount_usd: number
  rebate_usd: number
}

export interface AffiliateTrendPoint {
  date: string
  invitations: number
  first_recharge: number
  net_rebate: number
  transfer: number
  withdraw: number
}

export interface AffiliateTrends {
  bucket: 'day' | 'week' | 'month' | 'year'
  default_range: boolean
  points: AffiliateTrendPoint[]
}

export interface AffiliateWithdrawResult {
  ledger_id: number
  user_id: number
  amount: number
  available_quota_after: number
  frozen_quota_after: number
  history_quota_after: number
}

export interface AffiliateWithdrawResponse {
  result: AffiliateWithdrawResult
  /** True when the key matched an earlier registration and nothing was deducted again. */
  replayed: boolean
}

export interface AffiliateUserOverview {
  user_id: number
  email: string
  username: string
  aff_code: string
  rebate_rate_percent: number
  recharge_offer?: import('@/types/payment').FirstRechargeOffer
  invited_count: number
  rebated_invitee_count: number
  available_quota: number
  history_quota: number
}

export interface AffiliateRateUpdate {
  aff_first_rebate_percent?: number
  aff_repeat_rebate_percent?: number
  clear_first?: boolean
  clear_repeat?: boolean
}

export interface UpdateAffiliateUserRequest extends AffiliateRateUpdate {
  aff_code?: string
}

export interface BatchSetRateRequest extends AffiliateRateUpdate {
  user_ids: number[]
}

export interface SimpleUser {
  id: number
  email: string
  username: string
}

export async function listUsers(
  params: ListAffiliateUsersParams = {},
): Promise<PaginatedResponse<AffiliateAdminEntry>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateAdminEntry>>(
    '/admin/affiliates/users',
    {
      params: {
        page: params.page ?? 1,
        page_size: params.page_size ?? 20,
        search: params.search ?? '',
      },
    },
  )
  return data
}

export async function lookupUsers(q: string): Promise<SimpleUser[]> {
  const { data } = await apiClient.get<SimpleUser[]>(
    '/admin/affiliates/users/lookup',
    { params: { q } },
  )
  return data
}

export async function updateUserSettings(
  userId: number,
  payload: UpdateAffiliateUserRequest,
): Promise<{ user_id: number }> {
  const { data } = await apiClient.put<{ user_id: number }>(
    `/admin/affiliates/users/${userId}`,
    payload,
  )
  return data
}

export async function clearUserSettings(
  userId: number,
): Promise<{ user_id: number }> {
  const { data } = await apiClient.delete<{ user_id: number }>(
    `/admin/affiliates/users/${userId}`,
  )
  return data
}

export async function batchSetRate(
  payload: BatchSetRateRequest,
): Promise<{ affected: number }> {
  const { data } = await apiClient.post<{ affected: number }>(
    '/admin/affiliates/users/batch-rate',
    payload,
  )
  return data
}

function recordParams(params: ListAffiliateRecordsParams = {}) {
  return {
    page: params.page ?? 1,
    page_size: params.page_size ?? 20,
    search: params.search ?? '',
    user_id: params.user_id,
    action: params.action,
    start_at: params.start_at || undefined,
    end_at: params.end_at || undefined,
    sort_by: params.sort_by || undefined,
    sort_order: params.sort_order || undefined,
    timezone: params.timezone || undefined,
  }
}

export async function listInviteRecords(
  params: ListAffiliateRecordsParams = {},
  signal?: AbortSignal,
): Promise<PaginatedResponse<AffiliateInviteRecord>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateInviteRecord>>(
    '/admin/affiliates/invites',
    { params: recordParams(params), signal },
  )
  return data
}

export async function listRebateRecords(
  params: ListAffiliateRecordsParams = {},
  signal?: AbortSignal,
): Promise<PaginatedResponse<AffiliateRebateRecord>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateRebateRecord>>(
    '/admin/affiliates/rebates',
    { params: recordParams(params), signal },
  )
  return data
}

export async function listTransferRecords(
  params: ListAffiliateRecordsParams = {},
  signal?: AbortSignal,
): Promise<PaginatedResponse<AffiliateTransferRecord>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateTransferRecord>>(
    '/admin/affiliates/transfers',
    { params: recordParams(params), signal },
  )
  return data
}

export async function getRecordsSummary(params: AffiliateRecordsScope, signal?: AbortSignal): Promise<AffiliateRecordsSummary> {
  const { data } = await apiClient.get<AffiliateRecordsSummary>('/admin/affiliates/summary', { params, signal })
  return data
}

export async function getFirstRechargeCampaign(signal?: AbortSignal): Promise<FirstRechargeCampaignDetails> {
  const { data } = await apiClient.get<FirstRechargeCampaignDetails>('/admin/affiliates/first-recharge', { signal })
  return data
}

export async function getPolicy(signal?: AbortSignal): Promise<AffiliatePolicy> {
  const { data } = await apiClient.get<AffiliatePolicy>('/admin/affiliates/policy', { signal })
  return data
}

export async function savePolicy(policy: AffiliatePolicy): Promise<AffiliatePolicy> {
  const { data } = await apiClient.put<AffiliatePolicy>('/admin/affiliates/policy', policy)
  return data
}

export async function saveFirstRechargeCampaign(payload: FirstRechargeCampaign): Promise<FirstRechargeCampaign> {
  const { data } = await apiClient.put<FirstRechargeCampaign>('/admin/affiliates/first-recharge', payload)
  return data
}

export async function getFirstRechargeStats(params: AffiliateRecordsScope, signal?: AbortSignal): Promise<FirstRechargeStats> {
  const { data } = await apiClient.get<FirstRechargeStats>('/admin/affiliates/first-recharge/summary', { params, signal })
  return data
}

export async function getTrends(params: AffiliateRecordsScope, signal?: AbortSignal): Promise<AffiliateTrends> {
  const { data } = await apiClient.get<AffiliateTrends>('/admin/affiliates/trends', { params, signal })
  return data
}

export async function getUserOverview(userId: number, signal?: AbortSignal): Promise<AffiliateUserOverview> {
  const { data } = await apiClient.get<AffiliateUserOverview>(
    `/admin/affiliates/users/${userId}/overview`,
    { signal },
  )
  return data
}

/**
 * Records an offline withdrawal. `idempotencyKey` identifies one registration:
 * a retry with the same key deducts nothing and returns the first result, with
 * `replayed` set.
 */
export async function withdrawUserQuota(
  userId: number,
  payload: WithdrawAffiliateQuotaRequest,
  idempotencyKey: string,
): Promise<AffiliateWithdrawResponse> {
  const response = await apiClient.post<AffiliateWithdrawResult>(
    `/admin/affiliates/users/${userId}/withdraw`,
    payload,
    { headers: { 'Idempotency-Key': idempotencyKey } },
  )
  return {
    result: response.data,
    replayed: response.headers?.['x-idempotency-replayed'] === 'true',
  }
}

export const affiliatesAPI = {
  listUsers,
  lookupUsers,
  updateUserSettings,
  clearUserSettings,
  batchSetRate,
  listInviteRecords,
  listRebateRecords,
  listTransferRecords,
  getRecordsSummary,
  getFirstRechargeCampaign,
  getPolicy,
  savePolicy,
  saveFirstRechargeCampaign,
  getFirstRechargeStats,
  getTrends,
  getUserOverview,
  withdrawUserQuota,
}

export default affiliatesAPI
