import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'

const isV1 = vi.fn(() => false)
vi.mock('@/utils/featureFlags', () => ({
  isChannelMonitorV1Mode: () => isV1(),
}))

vi.mock('../ChannelStatusV1View.vue', () => ({
  default: defineComponent({ name: 'ChannelStatusV1View', setup: () => () => h('div', { 'data-testid': 'v1' }) }),
}))
vi.mock('../ChannelStatusCardsView.vue', () => ({ default: defineComponent({ name: 'ChannelStatusCardsView', setup: () => () => h('div', { 'data-testid': 'cards' }) }) }))

import ChannelStatusView from '../ChannelStatusView.vue'

describe('ChannelStatusView mode switch', () => {
  it('renders status cards when not in v1 mode', () => {
    isV1.mockReturnValue(false)
    const wrapper = mount(ChannelStatusView)
    expect(wrapper.find('[data-testid="cards"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="v1"]').exists()).toBe(false)
  })

  it('旧版详细统计链接打开渠道卡片', async () => {
    isV1.mockReturnValue(false)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/monitor', component: ChannelStatusView }],
    })
    await router.push('/monitor?monitor_view=details&range=7d')
    const wrapper = mount(RouterView, { global: { plugins: [router] } })
    expect(wrapper.find('[data-testid="cards"]').exists()).toBe(true)
  })

  it('renders V1 when in v1 mode', () => {
    isV1.mockReturnValue(true)
    const wrapper = mount(ChannelStatusView)
    expect(wrapper.find('[data-testid="v1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="cards"]').exists()).toBe(false)
  })
})
