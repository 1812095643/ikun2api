import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ClaudeCodeRiskBadge from '../ClaudeCodeRiskBadge.vue'
import type { Account } from '@/types'

vi.mock('vue-i18n', async (load) => ({ ...await load<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string, values?: Record<string, string>) => `${key}${values ? JSON.stringify(values) : ''}` }) }))

function account(snapshot: Record<string, unknown>, overrides: Partial<Account> = {}): Account {
  return { id: 1, platform: 'anthropic', type: 'oauth', extra: { claude_code_risk: snapshot }, ...overrides } as Account
}
const hit = { status: 'ok', flagged: true, matched_flags: ['tengu_wiggly_dove'], checked_at: '2026-11-14T01:00:00Z', last_attempt_at: '2026-11-14T01:00:00Z', next_check_at: '2026-11-14T05:00:00Z' }

describe('ClaudeCodeRiskBadge', () => {
  it('keeps the risk visible after a failed check and removes it after a clean success', async () => {
    const wrapper = mount(ClaudeCodeRiskBadge, { props: { account: account(hit) } })
    expect(wrapper.find('.badge-danger').exists()).toBe(true)
    expect(wrapper.attributes('title')).toContain('tengu_wiggly_dove')
    await wrapper.setProps({ account: account({ ...hit, status: 'failed' }) })
    expect(wrapper.find('.badge-danger').exists()).toBe(true)
    expect(wrapper.text()).toContain('checkFailed')
    expect(wrapper.attributes('title')).toContain('failedPreserved')
    await wrapper.setProps({ account: account({ ...hit, flagged: false, matched_flags: [] }) })
    expect(wrapper.find('.badge-danger').exists()).toBe(false)
    expect(wrapper.find('.badge-success').exists()).toBe(true)
    expect(wrapper.attributes('title')).toContain('lastSuccess')
    wrapper.unmount()
  })

  it('shows an unknown-state failure without inventing a risk match', () => {
    const wrapper = mount(ClaudeCodeRiskBadge, { props: { account: account({ status: 'failed', flagged: false, matched_flags: [] }) } })
    expect(wrapper.text()).toContain('checkFailed')
    expect(wrapper.find('.badge-danger').exists()).toBe(false)
    expect(wrapper.find('.badge-success').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([{ platform: 'openai' }, { type: 'apikey' }, { parent_account_id: 2 }] as Partial<Account>[])(
    'does not apply retained Claude data to ineligible accounts: %o', (overrides) => {
      const wrapper = mount(ClaudeCodeRiskBadge, { props: { account: account(hit, overrides) } })
      expect(wrapper.text()).toBe('')
      wrapper.unmount()
    }
  )
})
