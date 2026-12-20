import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'
import AdminPaymentPlansView from '../AdminPaymentPlansView.vue'
import type { SubscriptionPlan } from '@/types/payment'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

const plan: SubscriptionPlan = {
  id: 1, name: 'CNY plan', group_id: 0, description: '', price: 499, original_price: 599, currency: 'CNY',
  validity_days: 30, validity_unit: 'day', sort_order: 0, for_sale: true, features: [],
}
const mountPlans = () => mount(AdminPaymentPlansView, {
  props: { plans: [plan, { ...plan, id: 2, name: 'USD plan', currency: '', price: 10, original_price: 0 }] },
  global: { plugins: [createPinia()], stubs: { PlanEditDialog: true } },
})

describe('订阅套餐列表', () => {
  it('显示设定的币种标注，未标注的价格保留 USD 符号', () => {
    const wrapper = mountPlans()
    expect(wrapper.text()).toContain('¥499.00CNY')
    expect(wrapper.text()).toContain('¥599.00')
    expect(wrapper.text()).toContain('$10.00')
    wrapper.unmount()
  })

  it('从套餐行查看订阅或发放时带上该套餐编号', async () => {
    const wrapper = mountPlans()
    const row = wrapper.findAll('tbody tr').find(item => item.text().includes('USD plan'))!
    for (const [key, event] of [['viewSubscriptions', 'subscriptions'], ['grantShort', 'grant']]) {
      await row.findAll('button').find(button => button.text() === 'admin.subscriptions.workspace.' + key)!.trigger('click')
      expect(wrapper.emitted(event)).toEqual([[2]])
    }
    wrapper.unmount()
  })
})
