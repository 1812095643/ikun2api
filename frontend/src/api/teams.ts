/**
 * 团队空间与共享计费接口。
 */

import { apiClient } from './client'
import type {
  CreateApiKeyRequest,
  PaginatedResponse,
  UpdateApiKeyRequest,
} from '@/types'
import type {
  ApiKeyVerificationPayload,
  CreateTeamInvitationRequest,
  CreateTeamRequest,
  Team,
  TeamAPIKey,
  TeamAPIKeyListParams,
  TeamAPIKeySecret,
  TeamAPIKeyUpdateResult,
  TeamDetail,
  TeamDissolveRequest,
  TeamDissolveResult,
  TeamInvitation,
  TeamInvitationCreated,
  TeamInvitationPreview,
  TeamMember,
  TeamMemberUsageItem,
  TeamSummary,
  TeamTransferOwnershipRequest,
  TeamUsageDateRangeParams,
  TeamUsageLog,
  TeamUsageQueryParams,
  TeamUsageSummary,
  TeamWalletDepositRequest,
  TeamWalletLedgerEntry,
  TeamWalletTransferResult,
  TeamWalletWithdrawRequest,
  UpdateTeamMemberRequest,
  UpdateTeamRequest,
} from '@/types/teams'

export async function listMyTeams(signal?: AbortSignal): Promise<TeamSummary[]> {
  const { data } = await apiClient.get<{ items?: TeamSummary[] } | TeamSummary[]>('/teams', { signal })
  if (Array.isArray(data)) return data
  return Array.isArray(data?.items) ? data.items : []
}

export async function createTeam(payload: CreateTeamRequest): Promise<TeamDetail> {
  const { data } = await apiClient.post<TeamDetail>('/teams', payload)
  return data
}

export async function getTeamDetail(teamId: number, signal?: AbortSignal): Promise<TeamDetail> {
  const { data } = await apiClient.get<TeamDetail>(`/teams/${teamId}`, { signal })
  return data
}

export async function updateTeam(teamId: number, payload: UpdateTeamRequest): Promise<Team> {
  const { data } = await apiClient.patch<Team>(`/teams/${teamId}`, payload)
  return data
}

export async function dissolveTeam(
  teamId: number,
  payload?: TeamDissolveRequest,
): Promise<TeamDissolveResult> {
  const { data } = await apiClient.delete<TeamDissolveResult>(`/teams/${teamId}`, {
    data: payload ?? {},
  })
  return data
}

// ==================== Team Wallet ====================

export async function depositToTeam(
  teamId: number,
  payload: TeamWalletDepositRequest,
): Promise<TeamWalletTransferResult> {
  const { data } = await apiClient.post<TeamWalletTransferResult>(`/teams/${teamId}/wallet/deposit`, payload)
  return data
}

export async function withdrawFromTeam(
  teamId: number,
  payload: TeamWalletWithdrawRequest,
): Promise<TeamWalletTransferResult> {
  const { data } = await apiClient.post<TeamWalletTransferResult>(`/teams/${teamId}/wallet/withdraw`, payload)
  return data
}

export async function listWalletLedger(
  teamId: number,
  params?: { page?: number; page_size?: number },
  signal?: AbortSignal,
): Promise<PaginatedResponse<TeamWalletLedgerEntry>> {
  const { data } = await apiClient.get<PaginatedResponse<TeamWalletLedgerEntry>>(`/teams/${teamId}/wallet/ledger`, {
    params,
    signal,
  })
  return data
}

// ==================== Members & Ownership ====================

export async function listMembers(teamId: number, signal?: AbortSignal): Promise<TeamMember[]> {
  const { data } = await apiClient.get<{ items?: TeamMember[] } | TeamMember[]>(`/teams/${teamId}/members`, { signal })
  if (Array.isArray(data)) return data
  return Array.isArray(data?.items) ? data.items : []
}

export async function updateMember(
  teamId: number,
  userId: number,
  payload: UpdateTeamMemberRequest,
): Promise<TeamMember> {
  const { data } = await apiClient.patch<TeamMember>(`/teams/${teamId}/members/${userId}`, payload)
  return data
}

export async function resetMemberQuota(teamId: number, userId: number): Promise<TeamMember> {
  const { data } = await apiClient.post<TeamMember>(`/teams/${teamId}/members/${userId}/reset-quota`)
  return data
}

export async function removeMember(teamId: number, userId: number): Promise<{ message: string }> {
  const { data } = await apiClient.delete<{ message: string }>(`/teams/${teamId}/members/${userId}`)
  return data
}

export async function leaveTeam(teamId: number): Promise<{ message: string }> {
  const { data } = await apiClient.post<{ message: string }>(`/teams/${teamId}/leave`)
  return data
}

export async function transferOwnership(
  teamId: number,
  payload: TeamTransferOwnershipRequest,
): Promise<Team> {
  const { data } = await apiClient.post<Team>(`/teams/${teamId}/transfer-ownership`, payload)
  return data
}

// ==================== Invitations ====================

export async function listMyInvitations(signal?: AbortSignal): Promise<TeamInvitation[]> {
  const { data } = await apiClient.get<{ items?: TeamInvitation[] } | TeamInvitation[]>('/teams/invitations/mine', { signal })
  if (Array.isArray(data)) return data
  return Array.isArray(data?.items) ? data.items : []
}

export async function getInvitationPreview(token: string): Promise<TeamInvitationPreview> {
  const { data } = await apiClient.post<TeamInvitationPreview>('/teams/invitations/preview', { token })
  return data
}

export async function acceptInvitationByToken(token: string): Promise<TeamMember> {
  const { data } = await apiClient.post<TeamMember>('/teams/invitations/accept', { token })
  return data
}

export async function acceptInvitationById(inviteId: number): Promise<TeamMember> {
  const { data } = await apiClient.post<TeamMember>(`/teams/invitations/${inviteId}/accept`)
  return data
}

export async function declineInvitation(inviteId: number): Promise<{ message: string }> {
  const { data } = await apiClient.post<{ message: string }>(`/teams/invitations/${inviteId}/decline`)
  return data
}

export async function listTeamInvitations(
  teamId: number,
  params?: { page?: number; page_size?: number },
  signal?: AbortSignal,
): Promise<PaginatedResponse<TeamInvitation>> {
  const { data } = await apiClient.get<PaginatedResponse<TeamInvitation>>(`/teams/${teamId}/invitations`, {
    params,
    signal,
  })
  return data
}

export async function createInvitation(
  teamId: number,
  payload: CreateTeamInvitationRequest,
): Promise<TeamInvitationCreated> {
  const { data } = await apiClient.post<TeamInvitationCreated>(`/teams/${teamId}/invitations`, payload)
  return data
}

export async function revokeInvitation(teamId: number, inviteId: number): Promise<{ message: string }> {
  const { data } = await apiClient.delete<{ message: string }>(`/teams/${teamId}/invitations/${inviteId}`)
  return data
}

// ==================== Usage & Attribution ====================

export async function getTeamUsage(
  teamId: number,
  params?: TeamUsageQueryParams,
  signal?: AbortSignal,
): Promise<PaginatedResponse<TeamUsageLog>> {
  const { data } = await apiClient.get<PaginatedResponse<TeamUsageLog>>(`/teams/${teamId}/usage`, {
    params,
    signal,
  })
  return data
}

export async function getTeamUsageSummary(
  teamId: number,
  params?: TeamUsageDateRangeParams & { user_id?: number },
  signal?: AbortSignal,
): Promise<TeamUsageSummary> {
  const { data } = await apiClient.get<TeamUsageSummary>(`/teams/${teamId}/usage/summary`, {
    params,
    signal,
  })
  return data
}

export async function getTeamMemberUsageBreakdown(
  teamId: number,
  params?: TeamUsageDateRangeParams,
): Promise<TeamMemberUsageItem[]> {
  const { data } = await apiClient.get<{ items?: TeamMemberUsageItem[] } | TeamMemberUsageItem[]>(
    `/teams/${teamId}/usage/members`,
    { params },
  )
  if (Array.isArray(data)) return data
  return Array.isArray(data?.items) ? data.items : []
}

// ==================== Team API Keys ====================

export async function listTeamAPIKeys(
  teamId: number,
  params?: TeamAPIKeyListParams,
  signal?: AbortSignal,
): Promise<PaginatedResponse<TeamAPIKey>> {
  const { data } = await apiClient.get<PaginatedResponse<TeamAPIKey>>(`/teams/${teamId}/api-keys`, {
    params,
    signal,
  })
  return data
}

export async function getOwnedTeamAPIKeySecret(teamId: number, keyId: number, signal?: AbortSignal): Promise<string> {
  const { data } = await apiClient.get<{ key: string }>(`/teams/${teamId}/api-keys/${keyId}/secret`, { signal })
  return data.key
}

export async function createTeamAPIKey(
  teamId: number,
  payload: CreateApiKeyRequest & { verification?: ApiKeyVerificationPayload },
): Promise<TeamAPIKeySecret> {
  const { data } = await apiClient.post<TeamAPIKeySecret>(`/teams/${teamId}/api-keys`, payload)
  return data
}

export async function updateTeamAPIKey(
  teamId: number,
  keyId: number,
  payload: UpdateApiKeyRequest & { verification?: ApiKeyVerificationPayload; regenerate_key?: boolean },
): Promise<TeamAPIKeyUpdateResult> {
  const { data } = await apiClient.put<TeamAPIKeyUpdateResult>(`/teams/${teamId}/api-keys/${keyId}`, payload)
  return data
}

export async function deleteTeamAPIKey(teamId: number, keyId: number): Promise<{ message: string }> {
  const { data } = await apiClient.delete<{ message: string }>(`/teams/${teamId}/api-keys/${keyId}`)
  return data
}

export const teamsAPI = {
  listMyTeams,
  createTeam,
  getTeamDetail,
  updateTeam,
  dissolveTeam,
  depositToTeam,
  withdrawFromTeam,
  listWalletLedger,
  listMembers,
  updateMember,
  resetMemberQuota,
  removeMember,
  leaveTeam,
  transferOwnership,
  listMyInvitations,
  getInvitationPreview,
  acceptInvitationByToken,
  acceptInvitationById,
  declineInvitation,
  listTeamInvitations,
  createInvitation,
  revokeInvitation,
  getTeamUsage,
  getTeamUsageSummary,
  getTeamMemberUsageBreakdown,
  listTeamAPIKeys,
  getOwnedTeamAPIKeySecret,
  createTeamAPIKey,
  updateTeamAPIKey,
  deleteTeamAPIKey,
}

export default teamsAPI
