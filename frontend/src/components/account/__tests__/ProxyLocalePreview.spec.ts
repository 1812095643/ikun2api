import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import ProxyLocalePreview from '../ProxyLocalePreview.vue'
import { readClaudeRequestTimezone, writeClaudeRequestTimezone } from '@/utils/claudeRequestTimezone'
const { resolveRequestLocale } = vi.hoisted(() => ({ resolveRequestLocale: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { accounts: { resolveRequestLocale } } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
beforeEach(() => resolveRequestLocale.mockReset())
describe('Proxy locale selection', () => {
  it('resolves the selected proxy and discards results after the selection changes', async () => {
    const { promise, resolve: complete } = Promise.withResolvers<unknown>()
    resolveRequestLocale.mockReturnValueOnce(promise)
    const wrapper = mount(ProxyLocalePreview, { props: { proxyId: 8 } })
    await wrapper.get('button').trigger('click')
    expect(resolveRequestLocale).toHaveBeenCalledWith(8)
    await wrapper.setProps({ proxyId: 9 })
    complete({ ip: '203.0.113.1', country: 'US', timezone: 'America/New_York' })
    await flushPromises()
    expect(wrapper.text()).not.toContain('America/New_York')
    resolveRequestLocale.mockResolvedValueOnce({ ip: '203.0.113.2', country: 'JP', timezone: 'Asia/Tokyo' })
    await wrapper.get('button').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('Asia/Tokyo')
    resolveRequestLocale.mockRejectedValueOnce(new Error('failed'))
    await wrapper.get('button').trigger('click'); await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('requestLocaleResolveFailed')
    expect(wrapper.text()).not.toContain('Asia/Tokyo')
  })
  it('persists Claude modes separately and never carries a manual zone into automatic mode', () => {
    const extra: Record<string, unknown> = { custom: true, claude_request_timezone: 'Asia/Tokyo' }
    writeClaudeRequestTimezone(extra, { timezoneMode: 'proxy', timezone: 'Asia/Tokyo' })
    expect(extra).toEqual({ custom: true, claude_request_timezone_mode: 'proxy' })
    expect(readClaudeRequestTimezone(extra)).toEqual({ timezoneMode: 'proxy', timezone: '' })
    expect(readClaudeRequestTimezone()).toEqual({ timezoneMode: 'preserve', timezone: '' })
    writeClaudeRequestTimezone(extra, { timezoneMode: 'override', timezone: 'Europe/London' })
    expect(readClaudeRequestTimezone(extra)).toEqual({ timezoneMode: 'override', timezone: 'Europe/London' })
  })
})
