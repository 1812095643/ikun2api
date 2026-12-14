import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const copyToClipboard = vi.fn().mockResolvedValue(true)
const messages: Record<string, string> = {
  'keys.endpoints.title': 'API 端点',
  'keys.endpoints.copied': '已复制',
  'keys.endpoints.copiedHint': '已复制到剪贴板',
  'keys.endpoints.clickToCopy': '点击可复制此端点',
  'keys.endpoints.speedTest': '测速',
  'keys.endpoints.list': '接入线路',
}

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => messages[key] ?? key }),
}))
vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard }),
}))

import EndpointPopover from '../EndpointPopover.vue'

describe('EndpointPopover', () => {
  beforeEach(() => vi.clearAllMocks())

  it('把备用线路收进同一个入口，展开后仍可读说明、复制完整地址和测速', async () => {
    const wrapper = mount(EndpointPopover, {
      props: {
        apiBaseUrl: 'https://default.example.com/v1',
        customEndpoints: [{
          name: '备用线路',
          endpoint: 'https://backup.example.com/v1',
          description: '自定义说明',
        }],
      },
    })

    expect(wrapper.text()).not.toContain('备用线路')
    const trigger = wrapper.get('button[aria-label="接入线路"]')
    await trigger.trigger('click')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(wrapper.text()).toContain('自定义说明')
    expect(wrapper.get('a[aria-label="测速: 备用线路"]').attributes('href')).toContain(encodeURIComponent('https://backup.example.com/v1'))
    await wrapper.get('button[aria-label^="备用线路:"]').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith('https://backup.example.com/v1', '已复制')
    await trigger.trigger('keydown', { key: 'Escape' })
    expect(trigger.attributes('aria-expanded')).toBe('false')
    wrapper.unmount()
  })

  it('多个端点时提供紧凑入口并保留完整列表', async () => {
    const wrapper = mount(EndpointPopover, {
      props: {
        apiBaseUrl: 'https://default.example.com/v1',
        customEndpoints: [{ name: '备用线路', endpoint: 'https://backup.example.com/v1', description: '' }],
        compact: true,
      },
    })

    expect(wrapper.classes()).toContain('is-compact')
    expect(wrapper.text()).toContain('API 端点')
    expect(wrapper.text()).toContain('+1')
    await wrapper.get('button[aria-label="接入线路"]').trigger('click')
    expect(wrapper.text()).toContain('备用线路')
    wrapper.unmount()
  })

  it('没有默认 API 地址时，让首条自定义线路留在工具栏并提供复制反馈', async () => {
    const wrapper = mount(EndpointPopover, {
      props: {
        apiBaseUrl: '',
        customEndpoints: [{ name: '直连', endpoint: 'https://direct.example.com/v1', description: '' }],
      },
    })

    await wrapper.get('button[aria-label^="直连:"]').trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenCalledWith('https://direct.example.com/v1', '已复制')
    expect(wrapper.get('button[aria-label^="直连:"]').attributes('aria-label')).toContain('已复制到剪贴板')
    expect(wrapper.find('.endpoint-more-single').exists()).toBe(true)
    wrapper.unmount()
  })
})
