import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { adminAPI } from '@/api/admin'
import type { AntigravityQuotaAssessment } from '@/api/admin/accounts'
import Assessment from '../AntigravityQuotaAssessment.vue'

vi.mock('@/api/admin', () => ({ adminAPI: { accounts: { getAntigravityQuotaAssessment: vi.fn() } } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({
  t: (key: string, values?: Record<string, string>) => [key.split('.').at(-1), ...Object.values(values ?? {})].join(' '),
  n: (v: number, opts?: Intl.NumberFormatOptions) => new Intl.NumberFormat('en', opts).format(v),
}) }))
vi.mock('@/utils/format', () => ({ formatDateTime: (date?: string) => date?.startsWith('2030-') ? date : '' }))
const lookup = vi.mocked(adminAPI.accounts.getAntigravityQuotaAssessment)
afterEach(() => vi.resetAllMocks())

describe('Antigravity 逐模型查询', () => {
  it('手动查询后分开展示真实零值、未上报和本地限流时间', async () => {
    lookup.mockResolvedValue({
      details: { a: { supports_images: false, supports_thinking: true, thinking_budget: 0 }, b: {} },
      quota: { a: { utilization: 0, reset_time: '2030-01-01' }, b: { utilization: null, reset_time: 'unknown date' } },
      local_rate_limit_until: '2030-01-02', model_rate_limit_until: { b: '2030-01-03' },
    })
    const wrapper = mount(Assessment, { props: { accountId: 17 } })
    expect(lookup).not.toHaveBeenCalled()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(lookup).toHaveBeenCalledWith(17, expect.any(AbortSignal))
    const [a, b] = wrapper.findAll('tbody tr')
    expect(a.findAll('td').map(cell => cell.text())).toEqual(['0%', '2030-01-01', expect.stringMatching(/noImages.*thinking.*thinkingBudget 0/)])
    expect(b.findAll('td').map(cell => cell.text())).toEqual(['unknown', expect.stringMatching(/unknown.*localUntil 2030-01-03/), 'unknown'])
    expect(wrapper.text()).toContain('localUntil 2030-01-02')
  })

  it('仅在服务端确认需要重新授权时提示重登', async () => {
    const wrapper = mount(Assessment, { props: { accountId: 8 } })
    for (const needsReauth of [false, true]) {
      lookup.mockResolvedValueOnce({ quota: null, details: null, error_code: 'unauthenticated', needs_reauth: needsReauth })
      await wrapper.get('button').trigger('click')
      await flushPromises()
      expect(wrapper.get('[role="status"]').text()).toBe(needsReauth ? 'reauth' : 'tokenUnavailable')
    }
  })

  it('关闭时取消尚未完成的查询', async () => {
    let finish!: (result: AntigravityQuotaAssessment) => void
    lookup.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mount(Assessment, { props: { accountId: 3 } })
    await wrapper.get('button').trigger('click')
    const signal = lookup.mock.calls[0][1]
    expect(signal?.aborted).toBe(false)
    wrapper.unmount()
    expect(signal?.aborted).toBe(true)
    finish({ quota: null, details: null })
    await flushPromises()
  })
})
