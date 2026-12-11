import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import UsageTokenCounts from './UsageTokenCounts.vue'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('使用记录 Token 摘要', () => {
  const row = {
    input_tokens: 100,
    output_tokens: 50,
    cache_read_tokens: 300,
    cache_creation_tokens: 200,
    cache_creation_5m_tokens: 0,
    cache_creation_1h_tokens: 0,
    image_input_tokens: 25,
    image_output_tokens: 10,
  }

  it('第三行显示单条请求的缓存率，图片明细不挤占额外行', async () => {
    const wrapper = mount(UsageTokenCounts, { props: { row, showCacheRate: true } })
    const rate = wrapper.get('[data-testid="usage-token-cache-rate"]')
    expect(wrapper.element.children).toHaveLength(3)
    expect(wrapper.element.children[2]).toBe(rate.element)
    expect(rate.text()).toContain('50.0%')

    await wrapper.setProps({ row: { ...row, cache_read_tokens: 0, cache_creation_tokens: 0 } })
    expect(rate.text()).toContain('0.0%')
    await wrapper.setProps({ row: { ...row, input_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0 } })
    expect(rate.text()).toContain('—')
    wrapper.unmount()
  })
})

describe('OpenAI 缓存写入周期', () => {
  it('共享 Token 列显示 30m/12h，并在标题中保留各自数量', () => {
    const wrapper = mount(UsageTokenCounts, { props: { row: { input_tokens: 1, output_tokens: 2, cache_read_tokens: 0, cache_creation_tokens: 2399, cache_creation_5m_tokens: 0, cache_creation_1h_tokens: 0, cache_creation_30m_tokens: 9, cache_creation_12h_tokens: 2390, image_input_tokens: 0, image_output_tokens: 0 } }, global: { stubs: { Icon: true } } })
    expect(wrapper.text()).toContain('30m')
    expect(wrapper.text()).toContain('12h')
    expect(wrapper.text()).not.toContain('1h')
    const title = wrapper.findAll('[title]').map(el => el.attributes('title')).join(' ')
    expect(title).toContain('30m: 9')
    expect(title).toContain('12h: 2,390')
    wrapper.unmount()
  })
})
