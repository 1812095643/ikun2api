import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import DownstreamPricingRulesDrawer from './DownstreamPricingRulesDrawer.vue'

const mocks = vi.hoisted(() => ({
  downstreamPricing: vi.fn(),
  updateDownstreamPricing: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))
vi.mock('@/api/admin/business', () => ({ businessAPI: mocks }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  mocks.downstreamPricing.mockResolvedValue({
    groups: [
      { group_id: 10, group_name: 'Claude', platform: 'anthropic', group_rate_multiplier: 5, default_rate_multiplier: null },
      { group_id: 11, group_name: 'GPT', platform: 'openai', group_rate_multiplier: 0.8, default_rate_multiplier: null },
    ],
    tiers: [],
  })
  mocks.updateDownstreamPricing.mockResolvedValue({ updated: true })
})

describe('下游定价规则', () => {
  it('按输入百分比为全部分组计算普通下游倍率', async () => {
    const wrapper = mount(DownstreamPricingRulesDrawer, {
      props: { open: true },
      global: { stubs: {
        ADrawer: { props: ['open'], template: '<div v-if="open"><slot /><slot name="footer" /></div>' },
      } },
    })
    await flushPromises()
    await wrapper.get('#downstream-pricing-discount').setValue('90')
    await wrapper.findAll('button').find(button => button.text() === 'business.applyToAllGroups')!.trigger('click')
    const rates = wrapper.findAll('.downstream-pricing-row .ant-input-number-input')
    expect(Number((rates[0].element as HTMLInputElement).value)).toBe(4.5)
    expect(Number((rates[1].element as HTMLInputElement).value)).toBe(0.72)
    await wrapper.findAll('button').find(button => button.text() === 'common.save')!.trigger('click')
    await flushPromises()
    expect(mocks.updateDownstreamPricing).toHaveBeenCalledWith({
      group_rates: { 10: 4.5, 11: 0.72 },
      tiers: [],
    })
  })
})
