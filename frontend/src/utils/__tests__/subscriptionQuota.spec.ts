import { describe, expect, it } from 'vitest'

import type { UserSubscription } from '@/types'
import { getCurrentSubscriptionCredit, getExpirationDateRelation, getRemainingExpiryDuration } from '../subscriptionQuota'

describe('subscription expiry timing', () => {
  it('uses local calendar dates for today and tomorrow', () => {
    const now = new Date(2026, 2, 7, 23, 30)

    expect(getExpirationDateRelation(new Date(2026, 2, 7, 23, 45), now)).toBe('today')
    expect(getExpirationDateRelation(new Date(2026, 2, 8, 3, 30), now)).toBe('tomorrow')
  })

  it('treats the exact expiry instant and elapsed expiries as expired', () => {
    const now = new Date(2026, 6, 30, 9, 0)

    expect(getExpirationDateRelation(now, now)).toBe('expired')
    expect(getRemainingExpiryDuration(now, now)).toBeNull()
    expect(getExpirationDateRelation(new Date(2026, 6, 30, 8, 59), now)).toBe('expired')
    expect(getRemainingExpiryDuration(new Date(2026, 6, 30, 8, 59), now)).toBeNull()
  })

  it('rejects invalid target and current dates', () => {
    const invalid = new Date('invalid')
    const valid = new Date(2026, 6, 30, 9, 0)

    expect(getExpirationDateRelation(invalid, valid)).toBeNull()
    expect(getExpirationDateRelation(valid, invalid)).toBeNull()
    expect(getRemainingExpiryDuration(invalid, valid)).toBeNull()
    expect(getRemainingExpiryDuration(valid, invalid)).toBeNull()
  })

  it('returns rounded-up hours and minutes for an expiry under 24 hours away', () => {
    const now = new Date(2026, 6, 30, 9, 0)

    expect(getRemainingExpiryDuration(new Date(2026, 6, 31, 8, 30), now)).toEqual({
      unit: 'hoursMinutes',
      hours: 23,
      minutes: 30
    })
    expect(getRemainingExpiryDuration(new Date(now.getTime() + 1), now)).toEqual({
      unit: 'hoursMinutes',
      hours: 0,
      minutes: 1
    })
    expect(getRemainingExpiryDuration(new Date(now.getTime() + 23 * 60 * 60 * 1000 + 1), now)).toEqual({
      unit: 'hoursMinutes',
      hours: 23,
      minutes: 1
    })
  })

  it('preserves rounded-up day display from 24 hours onward', () => {
    const now = new Date(2026, 6, 30, 9, 0)

    expect(getRemainingExpiryDuration(new Date(now.getTime() + 24 * 60 * 60 * 1000), now)).toEqual({
      unit: 'days',
      days: 1
    })
    expect(getRemainingExpiryDuration(new Date(now.getTime() + 24 * 60 * 60 * 1000 + 1), now)).toEqual({
      unit: 'days',
      days: 2
    })
  })
})


describe('current subscription credit', () => {
  const now = new Date('2026-12-08T12:00:00Z')
  const startsAt = '2026-12-01T12:00:00Z'
  const active: UserSubscription = {
    id: 1,
    user_id: 7,
    group_id: 0,
    status: 'active',
    starts_at: startsAt,
    expires_at: '2026-12-12T12:00:00Z',
    daily_usage_usd: 2,
    weekly_usage_usd: 8,
    monthly_usage_usd: 8,
    daily_window_start: null,
    weekly_window_start: null,
    monthly_window_start: null,
    created_at: startsAt,
    updated_at: startsAt,
    universal_total_credit_usd: 40,
    universal_remaining_usd: 31.25
  }

  it('uses the server remaining credit for the currently billable term only', () => {
    expect(getCurrentSubscriptionCredit([
      { ...active, id: 2, starts_at: active.expires_at!, universal_remaining_usd: 80 },
      { ...active, id: 3, expires_at: now.toISOString(), universal_remaining_usd: 90 },
      { ...active, id: 4, user_id: 8, universal_remaining_usd: 100 },
      { ...active, id: 5, status: 'suspended', universal_remaining_usd: 500 },
      active
    ], 7, now)).toEqual({ name: '', remaining: 31.25 })
  })

  it('distinguishes a depleted term from absent or unknown credit', () => {
    expect(getCurrentSubscriptionCredit([{ ...active, universal_remaining_usd: 0 }], 7, now)?.remaining).toBe(0)
    expect(getCurrentSubscriptionCredit([{ ...active, universal_remaining_usd: undefined }], 7, now)).toBeNull()
    expect(getCurrentSubscriptionCredit([active], 7, new Date('2026-12-12T12:00:00Z'))).toBeNull()
  })
})
