import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PlanEditDialog from '../PlanEditDialog.vue'
import type { AdminPaymentConfig } from '@/api/admin/payment'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) => {
      if (key === 'payment.admin.subscriptionCnyPayPreview') return 'preview ' + params?.amount
      if (key === 'payment.admin.subscriptionCnyPayPreviewWithFee') return 'fee ' + params?.feeRate + ' ' + params?.total
      return key
    },
  }),
}))

vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn() }) }))
vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: { createPlan: vi.fn(), updatePlan: vi.fn() } }))

const mountDialog = (paymentConfig?: Partial<AdminPaymentConfig>) => mount(PlanEditDialog, {
  props: { show: true, plan: null, paymentConfig: paymentConfig as AdminPaymentConfig },
  global: { stubs: { BusinessDrawer: { template: '<div><slot /><slot name="footer" /></div>' } } },
})

describe('套餐实扣预览', () => {
  it('独立费率存在时分别预览支付宝和微信实付金额', async () => {
    const wrapper = mountDialog({
      subscription_usd_to_cny_rate: 1, recharge_fee_rate: 3, recharge_fee_rates: { alipay: 0.6, wxpay: 0 },
    })
    await wrapper.get('#plan-price').setValue('100')
    expect(wrapper.text()).toContain('payment.methods.alipay')
    expect(wrapper.text()).toContain('¥100.60')
    expect(wrapper.text()).toContain('payment.methods.wxpay')
    expect(wrapper.text()).toContain('¥100.00')
    expect(wrapper.text()).not.toContain('¥103.00')
    wrapper.unmount()
  })

  it('使用配置的订阅汇率和手续费计算人民币实收金额', async () => {
    const wrapper = mountDialog({ subscription_usd_to_cny_rate: 7.15, recharge_fee_rate: 2.5 })
    await wrapper.get('#plan-price').setValue('9.99')
    expect(wrapper.text()).toContain('preview ¥71.43')
    expect(wrapper.text()).toContain('fee 2.5 ¥73.22')
    wrapper.unmount()
  })

  it('没有配置订阅汇率时不显示预览', async () => {
    const wrapper = mountDialog({ subscription_usd_to_cny_rate: 0, recharge_fee_rate: 2.5 })
    await wrapper.get('#plan-price').setValue('9.99')
    expect(wrapper.text()).not.toContain('preview')
    expect(wrapper.text()).not.toContain('¥71.43')
    wrapper.unmount()
  })
})
