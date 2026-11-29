import { onScopeDispose, readonly, ref, watch } from 'vue'

interface BalanceSnapshot {
  id: number
  balance: number
  frozen_balance?: number
}

// 覆盖现有 60 秒余额刷新间隔，连续消耗时延续动效，不额外发请求。
export const BALANCE_ACTIVITY_DURATION = 65_000

export function useBalanceActivity(source: () => BalanceSnapshot | null) {
  const active = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined

  function reset() {
    if (timer !== undefined) clearTimeout(timer)
    timer = undefined
    active.value = false
  }

  watch(
    () => {
      const user = source()
      if (!user) return null
      // 冻结只是预留，只有总余额减少才代表已经结算的消耗。
      return { id: user.id, total: Number(user.balance) + Number(user.frozen_balance ?? 0) }
    },
    (current, previous) => {
      if (!current || !previous || current.id !== previous.id ||
          !Number.isFinite(current.total) || !Number.isFinite(previous.total)) {
        reset()
        return
      }
      if (current.total < previous.total) {
        reset()
        active.value = true
        timer = setTimeout(reset, BALANCE_ACTIVITY_DURATION)
      } else if (current.total > previous.total) {
        reset()
      }
    }
  )

  onScopeDispose(reset)
  return readonly(active)
}
