import type { LotteryActivity } from '@/api/lottery'

export function lotteryLinkActivity(value: unknown): number | null {
  if (typeof value !== 'string' || !/^[1-9][0-9]*$/.test(value)) return null
  const id = Number(value)
  return Number.isSafeInteger(id) ? id : null
}

export function lotteryJoinWindow(item: LotteryActivity, now: number) {
  const started = now >= Date.parse(item.spec.start_at)
  const full = item.spec.capacity > 0 && item.entry_count >= item.spec.capacity
  const due = item.status === 'open' && (
    (!!item.spec.draw_at && now >= Date.parse(item.spec.draw_at)) || (item.spec.draw_mode !== 'time' && full)
  )
  return { started, full, due }
}
