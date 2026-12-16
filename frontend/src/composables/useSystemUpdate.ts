import { computed, onUnmounted, shallowRef } from 'vue'
import { getUpdateStatus, checkUpdates, performUpdate, rollback as rollbackAPI, restartService, getVersion, SYSTEM_UPDATE_WAIT_MS, type VersionInfo } from '@/api/admin/system'

type UpdatePhase = 'idle' | 'checking' | 'interrupting' | 'updating' | 'downloading' | 'validating' | 'backing_up' | 'restarting' | 'failed'
const POLL_INTERVAL_MS = 2_000
// 监护进程最多用 30 分钟备份、3 分钟确认新版启动。服务恢复即刷新。
const RESTART_WAIT_MS = 34 * 60_000

export function useSystemUpdate(options: { autoRestart?: boolean } = { autoRestart: false }) {
  const info = shallowRef<VersionInfo | null>(null)
  const phase = shallowRef<UpdatePhase>('idle')
  const error = shallowRef('')
  const needRestart = shallowRef(false)
  let disposed = false
  onUnmounted(() => { disposed = true })
  const busy = computed(() => phase.value !== 'idle' && phase.value !== 'failed')
  const taskPhases = ['draining', 'interrupting', 'downloading', 'validating', 'backing_up', 'restarting']
  function taskPhase(value: string): UpdatePhase {
    if (value === 'restarting' || value === 'downloading' || value === 'validating' || value === 'backing_up') return value
    if (value === 'interrupting' || value === 'draining') return 'interrupting'
    return 'updating'
  }
  function fail(e: unknown) { error.value = errorMessage(e); phase.value = 'failed' }
  async function check(force = false) {
    if (busy.value || disposed) return
    phase.value = 'checking'; error.value = ''
    try {
      const [release, task] = await Promise.allSettled([checkUpdates(force), getUpdateStatus()])
      if (disposed) return
      if (release.status === 'fulfilled') info.value = release.value
      if (task.status === 'rejected') throw task.reason
      const status = task.value
      needRestart.value = status.phase === 'ready'
      if (status.phase === 'failed') {
        fail(new Error(status.error || '上次更新未完成，请查看服务器日志。'))
      } else if (taskPhases.includes(status.phase)) {
        phase.value = taskPhase(status.phase)
        const timeout = status.phase === 'restarting' ? RESTART_WAIT_MS : SYSTEM_UPDATE_WAIT_MS
        void watchUpdate(Date.now() + timeout).catch(e => { if (!disposed) fail(e) })
      } else if (release.status === 'rejected' && !needRestart.value) {
        throw release.reason
      } else {
        phase.value = 'idle'
      }
    } catch (e) { if (!disposed) fail(e) }
  }
  async function restart() {
    if (disposed || phase.value === 'restarting') return
    phase.value = 'restarting'; error.value = ''
    const deadline = Date.now() + RESTART_WAIT_MS
    try {
      try { await restartService() } catch (e) {
        // 重启可能先关闭连接，再由反代返回网关错误。
        if (!isConnectionInterrupted(e)) throw e
      }
      while (!disposed && Date.now() < deadline) {
        await waitForPoll(deadline)
        if (disposed) return
        let status: Awaited<ReturnType<typeof getUpdateStatus>>
        try {
          status = await getUpdateStatus()
        } catch {
          continue
        }
        if (disposed) return
        if (status.phase === 'failed') {
          needRestart.value = false
          throw new Error(status.error || '重启未完成，请检查恢复快照。')
        }
        if (!status.active && status.phase === 'idle') {
          window.location.reload()
          return
        }
      }
      if (!disposed) throw new Error('服务未在预计时间内恢复，请检查服务器日志后刷新。')
    } catch (e) { if (!disposed) fail(e) }
  }
  async function watchUpdate(deadline: number) {
    const previous = info.value?.current_version
    while (!disposed && Date.now() < deadline) {
      await waitForPoll(deadline)
      if (disposed) return
      try {
        const status = await getUpdateStatus()
        if (disposed) return
        if (status.phase === 'failed') { error.value = status.error || '更新失败，现有程序仍保留。'; phase.value = 'failed'; return }
        if (status.phase === 'ready') { needRestart.value = true; phase.value = 'idle'; return }
        if (taskPhases.includes(status.phase)) phase.value = taskPhase(status.phase)
        if (status.phase === 'idle' && !status.active) {
          const version = await getVersion()
          if (disposed) return
          if (version.version && previous && version.version !== previous) window.location.reload()
          else { phase.value = 'idle'; await check(true) }
          return
        }
      } catch { /* 监护进程重启服务时，监听端口可能暂时不可用。 */ }
    }
    if (!disposed) throw new Error('更新状态等待超时，请刷新查看版本或检查日志。')
  }
  async function install(target?: string) {
    if (busy.value || disposed) return
    phase.value = 'updating'; error.value = ''; needRestart.value = false
    const deadline = Date.now() + SYSTEM_UPDATE_WAIT_MS
    try {
      const result = target ? await rollbackAPI(target) : await performUpdate()
      if (disposed) return
      if (result.started) {
        phase.value = 'downloading'
        await watchUpdate(deadline)
        return
      }
      needRestart.value = result.need_restart
      if (result.need_restart && options.autoRestart !== false) await restart()
      else if (result.need_restart) phase.value = 'idle'
      else { phase.value = 'idle'; await check(true) }
    } catch (e) {
      if (disposed) return
      // 服务端任务独立于请求生命周期，连接超时后先确认后台状态。
      if (isConnectionInterrupted(e)) {
        try {
          const status = await getUpdateStatus()
          if (disposed) return
          if (status.phase === 'failed') { fail(new Error(status.error || errorMessage(e))); return }
          if (status.phase === 'ready') { needRestart.value = true; phase.value = 'idle'; return }
          if (taskPhases.includes(status.phase)) {
            phase.value = taskPhase(status.phase)
            await watchUpdate(deadline)
            return
          }
        } catch (statusError) {
          if (!disposed && Date.now() >= deadline) { fail(statusError); return }
        }
      }
      if (!disposed) fail(e)
    }
  }
  return { info, phase, error, needRestart, busy, check, update: () => install(), rollback: (version: string) => install(version), restart }
}
function waitForPoll(deadline: number) {
  return new Promise(resolve => setTimeout(resolve, Math.max(0, Math.min(POLL_INTERVAL_MS, deadline - Date.now()))))
}

function isConnectionInterrupted(error: unknown): boolean {
  const err = error as { status?: number; response?: { status?: number }; code?: string }
  const status = err.status ?? err.response?.status
  return status === 0 || status === 502 || status === 503 || status === 504 || status === 524
    || (!err.response && ['ERR_NETWORK', 'ECONNABORTED', 'ETIMEDOUT'].includes(err.code ?? ''))
}

function errorMessage(error: unknown): string {
  const e = error as { response?: { data?: { message?: string } }; message?: string }
  return e.response?.data?.message || e.message || '操作失败，请稍后重试。'
}
