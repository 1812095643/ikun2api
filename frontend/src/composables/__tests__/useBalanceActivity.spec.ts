import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { BALANCE_ACTIVITY_DURATION, useBalanceActivity } from '../useBalanceActivity'

const scopes: ReturnType<typeof effectScope>[] = []

function createActivity() {
  const user = ref<{ id: number; balance: number; frozen_balance: number } | null>({
    id: 1, balance: 100, frozen_balance: 0
  })
  const scope = effectScope()
  scopes.push(scope)
  const active = scope.run(() => useBalanceActivity(() => user.value))!
  return { user, active, scope }
}

describe('余额消耗提示', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => {
    scopes.splice(0).forEach(scope => scope.stop())
    vi.useRealTimers()
  })

  it('初次显示和余额不变时保持静止，小额消耗也能触发', async () => {
    const { user, active } = createActivity()
    expect(active.value).toBe(false)
    user.value = { ...user.value!, balance: 100 }
    await nextTick()
    expect(active.value).toBe(false)
    user.value!.balance = 99.999999
    await nextTick()
    expect(active.value).toBe(true)
  })

  it('连续结算延续提示，余额不再变化后自动停止', async () => {
    const { user, active } = createActivity()
    user.value!.balance = 99
    await nextTick()
    await vi.advanceTimersByTimeAsync(60_000)
    user.value!.balance = 98
    await nextTick()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(active.value).toBe(true)
    await vi.advanceTimersByTimeAsync(BALANCE_ACTIVITY_DURATION - 60_000)
    expect(active.value).toBe(false)
  })

  it('冻结和释放预留余额不误报，实际结算才触发', async () => {
    const { user, active } = createActivity()
    user.value = { id: 1, balance: 90, frozen_balance: 10 }
    await nextTick()
    expect(active.value).toBe(false)
    user.value = { id: 1, balance: 95, frozen_balance: 0 }
    await nextTick()
    expect(active.value).toBe(true)
  })

  it('充值后停止消耗提示', async () => {
    const { user, active } = createActivity()
    user.value!.balance = 99
    await nextTick()
    user.value!.balance = 110
    await nextTick()
    expect(active.value).toBe(false)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('切换账号和退出登录不沿用上一账号的提示', async () => {
    const { user, active } = createActivity()
    user.value!.balance = 99
    await nextTick()
    user.value = { id: 2, balance: 20, frozen_balance: 0 }
    await nextTick()
    expect(active.value).toBe(false)
    user.value!.balance = 19
    await nextTick()
    expect(active.value).toBe(true)
    user.value = null
    await nextTick()
    expect(active.value).toBe(false)
  })

  it('页面销毁时清理计时器', async () => {
    const { user, active, scope } = createActivity()
    user.value!.balance = 99
    await nextTick()
    expect(vi.getTimerCount()).toBe(1)
    scope.stop()
    expect(active.value).toBe(false)
    expect(vi.getTimerCount()).toBe(0)
  })
})
