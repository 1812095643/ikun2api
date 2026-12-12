import { mount } from '@vue/test-utils'
import { describe, it, expect } from 'vitest'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import UniversalSubscriptionCard from '../UniversalSubscriptionCard.vue'
import type { UniversalSubscription } from '@/api/universalSubscriptions'
describe('通用订阅卡片', () => {
 it('shows the remaining credit, settlement hold and all three period limits', () => {
  const subscription = { id: 1, name: '通用月卡', status: 'active', total_credit_usd: 100, remaining_usd: 74, total_used_usd: 24.8, daily_used_usd: 3.2, daily_limit_usd: 10, weekly_used_usd: 24.8, weekly_limit_usd: 40, monthly_used_usd: 24.8, monthly_limit_usd: 100, held_usd: 1.2, starts_at: '2026-11-01T00:00:00Z', expires_at: '2026-12-01T00:00:00Z' } as UniversalSubscription
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
  const wrapper = mount(UniversalSubscriptionCard, { props: { subscription }, global: { plugins: [i18n] } })
  expect(wrapper.text()).toContain('$74')
  expect(wrapper.text()).toContain('$1.2 正在结算或待核对')
  expect(wrapper.text()).toContain('到期时间')
  expect(wrapper.findAll('[role="progressbar"]')).toHaveLength(3)
 })
})
