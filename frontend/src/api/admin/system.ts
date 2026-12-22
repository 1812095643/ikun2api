/**
 * System API endpoints for admin operations
 */

import { apiClient } from '../client'
import { newBusinessOperationKey } from '@/utils/business'

export interface ReleaseInfo {
  name: string
  body: string
  published_at: string
  html_url: string
}

export interface VersionInfo {
  supports_self_update?: boolean
  current_version: string
  latest_version: string
  has_update: boolean
  release_info?: ReleaseInfo
  cached: boolean
  warning?: string
  build_type: string // "source" for manual builds, "release" for CI builds
}

/**
 * Get current version
 */
export async function getVersion(): Promise<{ version: string }> {
  const { data } = await apiClient.get<{ version: string }>('/admin/system/version')
  return data
}

/**
 * Check for updates
 * @param force - Force refresh from GitHub API
 */
export async function checkUpdates(force = false): Promise<VersionInfo> {
  const { data } = await apiClient.get<VersionInfo>('/admin/system/check-updates', {
    params: force ? { force: 'true' } : undefined
  })
  return data
}

export interface UpdateResult {
  message: string
  need_restart: boolean
  started?: boolean
}

export interface RollbackVersionInfo {
  version: string
  published_at: string
  html_url: string
}

/**
 * Get versions available for rollback (up to 3 versions older than current)
 */
export async function getRollbackVersions(): Promise<{ versions: RollbackVersionInfo[] }> {
  const { data } = await apiClient.get<{ versions: RollbackVersionInfo[] }>(
    '/admin/system/rollback-versions'
  )
  return data
}

// 服务端最多执行 21 分钟，额外留出一分钟接收结果或确认任务状态。
export const SYSTEM_UPDATE_WAIT_MS = 22 * 60 * 1000

/**
 * Perform system update
 * Downloads and applies the latest version
 */
export async function performUpdate(): Promise<UpdateResult> {
  const { data } = await apiClient.post<UpdateResult>('/admin/system/update', undefined, {
    params: { background: true },
    headers: { 'Idempotency-Key': newBusinessOperationKey() },
    timeout: SYSTEM_UPDATE_WAIT_MS
  })
  return data
}

/**
 * Rollback to a previous version
 * @param version - Target version (e.g. "0.1.146"); omit to restore the local backup binary
 */
export async function rollback(version?: string): Promise<UpdateResult> {
  const { data } = await apiClient.post<UpdateResult>(
    '/admin/system/rollback',
    version ? { version } : undefined,
    { timeout: SYSTEM_UPDATE_WAIT_MS, headers: { 'Idempotency-Key': newBusinessOperationKey() } }
  )
  return data
}

export interface RestartResult {
  message: string
  operation_id?: string
  boot_id?: string
}

/**
 * Restart the service
 */
export async function restartService(): Promise<RestartResult> {
  const { data } = await apiClient.post<RestartResult>('/admin/system/restart', undefined, {
    headers: { 'Idempotency-Key': newBusinessOperationKey() }
  })
  return data
}

export const systemAPI = {
  getVersion,
  checkUpdates,
  performUpdate,
  getRollbackVersions,
  rollback,
  restartService
}

export default systemAPI

export async function getUpdateStatus(): Promise<{ phase: string; error?: string; active: boolean }> {
  const { data } = await apiClient.get('/admin/system/update-status', { timeout: 5_000 })
  return data
}

export interface UpgradeBackupPolicy {
  auto_cleanup: boolean
  keep: number
}

export interface UpgradeBackupStatus {
  policy: UpgradeBackupPolicy
  count: number
  complete_count: number
  protected_count: number
  bytes: number
}

export async function getUpgradeBackups(): Promise<UpgradeBackupStatus> {
  const { data } = await apiClient.get<UpgradeBackupStatus>('/admin/system/upgrade-backups')
  return data
}

export async function configureUpgradeBackups(policy: UpgradeBackupPolicy): Promise<UpgradeBackupStatus> {
  const { data } = await apiClient.put<UpgradeBackupStatus>('/admin/system/upgrade-backups', policy)
  return data
}
