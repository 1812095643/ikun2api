import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import ProxySelector from '../ProxySelector.vue'
import type { Proxy } from '@/types'

const testProxy = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin', () => ({ adminAPI: { proxies: { testProxy } } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
beforeEach(() => { vi.clearAllMocks() })

async function openSelector() {
  const wrapper = mount(ProxySelector, {
    attachTo: document.body,
    props: { modelValue: null, proxies: [1, 2].map(id => ({
      id, name: `Proxy ${id}`, host: 'localhost', port: 8080, protocol: 'http'
    } as Proxy)) }
  })
  await wrapper.get('.ant-select-selector').trigger('mousedown', { button: 0 })
  await vi.waitFor(() => expect(document.querySelector('.proxy-row')).toBeTruthy())
  return new DOMWrapper(document.body)
}

describe('proxy connection tests', () => {
  it('does not restart an individual test when a batch is started', async () => {
    let finish!: (result: object) => void
    testProxy.mockImplementation((id: number) => id === 1
      ? new Promise(resolve => { finish = resolve })
      : Promise.resolve({ success: true, country: 'GB' }))
    const wrapper = await openSelector()
    await wrapper.findAll('.test-btn')[0].trigger('click')
    await wrapper.get('.batch-test-btn').trigger('click')
    await flushPromises()
    expect(testProxy.mock.calls.map(([id]) => id)).toEqual([1, 2])
    expect(wrapper.findAll('.test-btn')[0].attributes('disabled')).toBeDefined()
    finish({ success: true, country: 'US' })
    await flushPromises()
    expect(document.body.textContent).toContain('US')
    expect(wrapper.findAll('.test-btn')[0].attributes('disabled')).toBeUndefined()
  })

  it('shows per-proxy outcomes and allows another batch after a failure', async () => {
    testProxy.mockImplementation((id: number) => id === 1
      ? Promise.reject(new Error('offline'))
      : Promise.resolve({ success: true, country: 'GB' }))
    const wrapper = await openSelector()
    await wrapper.get('.batch-test-btn').trigger('click')
    await flushPromises()
    expect(testProxy).toHaveBeenCalledTimes(2)
    expect(document.body.textContent).toContain('admin.proxies.testFailed')
    expect(document.body.textContent).toContain('GB')
    expect(wrapper.get('.batch-test-btn').attributes('disabled')).toBeUndefined()
    await wrapper.get('.batch-test-btn').trigger('click')
    await flushPromises()
    expect(testProxy).toHaveBeenCalledTimes(4)
  })

  it('filters options by name or host/IP case-insensitively and trims whitespace', async () => {
    const wrapper = mount(ProxySelector, {
      attachTo: document.body,
      props: {
        modelValue: null,
        proxies: [
          { id: 1, name: 'Tokyo Node', host: '198.51.100.10', port: 8080, protocol: 'http' } as Proxy,
          { id: 2, name: 'US West', host: 'Proxy.Example.COM', port: 1080, protocol: 'socks5' } as Proxy
        ]
      }
    })
    await wrapper.get('.ant-select-selector').trigger('mousedown', { button: 0 })
    await vi.waitFor(() => expect(document.querySelector('.proxy-row')).toBeTruthy())

    const searchInput = wrapper.get('input.ant-select-selection-search-input')
    await searchInput.setValue('  100.10  ')
    await vi.waitFor(() => expect(document.querySelectorAll('.ant-select-item-option')).toHaveLength(2))
    expect(document.body.textContent).toContain('Tokyo Node')
    expect(document.body.textContent).not.toContain('US West')

    await searchInput.setValue('  example.com  ')
    await vi.waitFor(() => expect(document.querySelectorAll('.ant-select-item-option')).toHaveLength(2))
    expect(document.body.textContent).toContain('US West')
    expect(document.body.textContent).not.toContain('Tokyo Node')

    await searchInput.setValue('tokyo')
    await vi.waitFor(() => expect(document.querySelectorAll('.ant-select-item-option')).toHaveLength(2))
    expect(document.body.textContent).toContain('Tokyo Node')
    expect(document.body.textContent).not.toContain('US West')

    await searchInput.setValue('   ')
    await vi.waitFor(() => expect(document.querySelectorAll('.ant-select-item-option')).toHaveLength(3))
  })
})
