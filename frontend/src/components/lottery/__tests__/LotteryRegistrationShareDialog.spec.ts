import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import LotteryRegistrationShareDialog from '../LotteryRegistrationShareDialog.vue'
import type { LotteryActivity } from '@/api/lottery'

const mocks = vi.hoisted(() => ({ encode: vi.fn(), copyText: vi.fn() }))
vi.mock('qrcode', () => ({ default: { toCanvas: mocks.encode } }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: mocks.copyText }) }))

describe('抽奖报名分享', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('复制报名地址和 PNG，图片剪贴板不可用时允许保存', async () => {
    const router = createRouter({
      history: createMemoryHistory('/portal/'),
      routes: [{ name: 'WorkspaceLottery', path: '/lottery', component: { template: '<div />' } }],
    })
    await router.push('/lottery')
    const png = new Blob([new Uint8Array([137, 80, 78, 71])], { type: 'image/png' })
    mocks.encode.mockResolvedValue({ toBlob: (callback: (blob: Blob) => void) => callback(png) })
    class PNGClipboardItem {
      constructor(public readonly data: Record<string, Blob>) {}
    }
    const write = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('ClipboardItem', PNGClipboardItem)
    vi.stubGlobal('navigator', { clipboard: { write } })
    const revoke = vi.fn()
    vi.stubGlobal('URL', class extends URL {
      static revokeObjectURL = revoke
      static createObjectURL = vi.fn().mockReturnValue('blob:registration-preview')
    })

    const wrapper = mount(LotteryRegistrationShareDialog, {
      props: { activity: { id: 42, spec: { title: '报名测试' } } as LotteryActivity },
      global: {
        plugins: [router, createPinia()],
        stubs: { BusinessDrawer: { template: '<div><slot/><slot name="footer"/></div>' } },
      },
    })
    await flushPromises()
    const url = new URL('/portal/lottery?activity=42', window.location.origin).href
    expect(mocks.encode).toHaveBeenCalledWith(url, expect.objectContaining({ errorCorrectionLevel: 'M' }))
    expect(wrapper.get('img').attributes('src')).toBe('blob:registration-preview')

    const button = (text: string) => wrapper.findAll('button').find(item => item.text() === text)!
    await button('复制报名链接').trigger('click')
    expect(mocks.copyText).toHaveBeenCalledWith(url, expect.any(String))
    await button('复制二维码图片').trigger('click')
    await flushPromises()
    expect(write.mock.calls[0][0][0].data['image/png']).toBe(png)

    write.mockRejectedValueOnce(new Error('denied'))
    await button('复制二维码图片').trigger('click')
    await flushPromises()
    expect(wrapper.get('a[download]').attributes('download')).toBe('lottery-42.png')
    wrapper.unmount()
    expect(revoke).toHaveBeenCalledWith('blob:registration-preview')
  })
})
