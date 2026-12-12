import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import RedeemCodePanel from '../RedeemCodePanel.vue'
import zh from '@/i18n/locales/zh'
import { mySubscriptionsLocation } from '@/utils/siteBillingMode'

const api = vi.hoisted(() => ({
  redeem: vi.fn(),
  getHistory: vi.fn(),
  refreshUser: vi.fn(),
  fetchActiveSubscriptions: vi.fn(),
  showWarning: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/redeem', () => ({ redeemAPI: { redeem: api.redeem, getHistory: api.getHistory } }))
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ user: { balance: 10, concurrency: 2 }, refreshUser: api.refreshUser }),
}))
vi.mock('@/stores/subscriptions', () => ({
  useSubscriptionStore: () => ({ fetchActiveSubscriptions: api.fetchActiveSubscriptions }),
}))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showWarning: api.showWarning, showSuccess: api.showSuccess }),
}))

enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.resetAllMocks()
  api.refreshUser.mockResolvedValue({ balance: 30 })
  api.fetchActiveSubscriptions.mockResolvedValue([])
})

async function submitCode() {
  const wrapper = mount(RedeemCodePanel, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })],
      stubs: { RouterLink: RouterLinkStub },
    },
  })
  await wrapper.get('input').setValue(' Redeem-Code ')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  return wrapper
}

describe('兑换码充值页签', () => {
  it('保持卡密大小写，刷新余额，账单入口承接兑换记录', async () => {
    api.redeem.mockResolvedValue({ type: 'balance', value: 20 })
    const wrapper = await submitCode()
    expect(api.redeem.mock.calls).toEqual([['Redeem-Code']])
    expect(api.refreshUser).toHaveBeenCalledOnce()
    expect(api.getHistory).not.toHaveBeenCalled()
    expect(wrapper.get('input').element.value).toBe('')
    expect(wrapper.get('.ant-alert-success').text()).toContain('$20.00')
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/orders')).toBe(true)
  })

  it('订阅到账后可以查看已有订阅，额度刷新异常不抹去兑换结果', async () => {
    api.redeem.mockResolvedValue({ type: 'subscription', value: 20, subscription_name: '体验订阅', validity_days: 7 })
    api.fetchActiveSubscriptions.mockRejectedValue(new Error('Network error'))
    const wrapper = await submitCode()
    expect(api.fetchActiveSubscriptions.mock.calls).toEqual([[true]])
    expect(api.showWarning).toHaveBeenCalledWith(zh.redeem.subscriptionRefreshFailed)
    expect(wrapper.get('.ant-alert-success').text()).toContain('体验订阅')
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === mySubscriptionsLocation)).toBe(true)
  })

  it('兑换请求未成功时保留原输入，方便修改后再提交', async () => {
    const message = '请核对兑换码的大小写'
    api.redeem.mockRejectedValue({ response: { data: { detail: message } } })
    const wrapper = await submitCode()
    expect(wrapper.get('[aria-live="polite"]').text()).toBe(message)
    expect(wrapper.get('input').element.value).toBe(' Redeem-Code ')
    expect(api.refreshUser).not.toHaveBeenCalled()
    expect(api.showSuccess).not.toHaveBeenCalled()
  })
})
