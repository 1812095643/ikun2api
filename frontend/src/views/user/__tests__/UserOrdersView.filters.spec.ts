import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import BillingOrdersPanel from '@/components/invoices/BillingOrdersPanel.vue'
import InvoiceApplicationDialog from '@/components/invoices/InvoiceApplicationDialog.vue'
import { formatPaymentAmount } from '@/components/payment/currency'
import zh from '@/i18n/locales/zh'
import type { BillingOrder } from '@/types/invoices'

const api = vi.hoisted(() => ({
  billingOrders: vi.fn(),
  headers: vi.fn(),
  getRefundEligibleProviders: vi.fn(),
}))
vi.mock('@/api/invoices', () => ({ invoicesAPI: { billingOrders: api.billingOrders, headers: api.headers } }))
vi.mock('@/api/payment', () => ({ paymentAPI: { getRefundEligibleProviders: api.getRefundEligibleProviders } }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ cachedPublicSettings: { invoice_enabled: true }, showError: vi.fn(), showWarning: vi.fn() }),
  useAuthStore: () => ({ user: { email: 'preview@example.test' } }),
}))
enableAutoUnmount(afterEach)

const base = { status: 'COMPLETED', created_at: '2026-12-08T12:00:00Z' } as const
const orders: BillingOrder[] = [
  { ...base, id: 3, source: 'online', currency: 'CNY', amount: '300', available: '300.00' },
  { ...base, id: 3, source: 'redeem', currency: 'USD', amount: '30.17', amount_cny: '215.50', available: '215.50' },
  { ...base, id: 4, source: 'online', currency: 'CNY', amount: '760', available: '760.00' },
]

beforeEach(() => {
  vi.resetAllMocks()
  api.billingOrders.mockResolvedValue({ items: orders, total: 100, invoice_enabled: true, policy: { minimum: '500', daily_limit: 1 } })
  api.headers.mockResolvedValue([])
  api.getRefundEligibleProviders.mockResolvedValue({ data: { provider_instance_ids: [] } })
})

async function openOrders() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/orders', component: BillingOrdersPanel }],
  })
  await router.push('/orders')
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
  const wrapper = mount(BillingOrdersPanel, {
    props: { active: true },
    global: { plugins: [router, i18n], stubs: { InvoiceApplicationDialog: true } },
  })
  await flushPromises()
  return wrapper
}

describe('账单筛选与合并开票', () => {
  it('筛选状态时回到第一页，手动刷新保留所在页', async () => {
    const wrapper = await openOrders()
    const pagination = wrapper.getComponent(AntPagination)
    pagination.vm.$emit('change', 4, 20)
    await flushPromises()
    await wrapper.get('[aria-label="刷新"]').trigger('click')
    await flushPromises()
    expect(api.billingOrders).toHaveBeenLastCalledWith(expect.objectContaining({ page: 4, status: undefined }), expect.any(AbortSignal))
    wrapper.findAllComponents(AntSelect)[1].vm.$emit('change', 'PENDING')
    await flushPromises()
    expect(api.billingOrders).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, page_size: 20, status: 'PENDING' }), expect.any(AbortSignal))
    expect(pagination.props('current')).toBe(1)
  })

  it('允许跨订单及入账流水勾选，并以人民币合并金额', async () => {
    const wrapper = await openOrders()
    await wrapper.get('input[aria-label="选择 #3 开票"]').setValue(true)
    expect(wrapper.get('.billing-invoice-summary button.ant-btn-primary').attributes()).toHaveProperty('disabled')
    await wrapper.get('input[aria-label="选择 #4 开票"]').setValue(true)
    await wrapper.get('input[aria-label="选择 R-3 开票"]').setValue(true)
    expect(wrapper.get('.billing-invoice-summary').text()).toContain(formatPaymentAmount(1275.5, 'CNY', 'zh'))
    await wrapper.get('.billing-invoice-summary button.ant-btn-primary').trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(InvoiceApplicationDialog).props('items')).toMatchObject([
      { id: 3, source: 'online' },
      { id: 4, source: 'online' },
      { id: 3, source: 'redeem' },
    ])
  })

  it('赠送、扣减和订阅兑换与同编号订单共存，流水不提供开票选项', async () => {
    api.billingOrders.mockResolvedValue({
      items: [
        orders[0],
        { ...base, id: 3, source: 'balance_gift', currency: 'USD', amount: '0.1', description: '每日签到' },
        { ...base, id: 4, source: 'balance_deduction', currency: 'USD', amount: '-1.5' },
        { ...base, id: 5, source: 'subscription_redeem', currency: '', amount: '0', subscription_days: 7, description: '体验订阅' },
      ],
      total: 4,
      invoice_enabled: true,
    })
    const wrapper = await openOrders()
    const rows = wrapper.findAll('.billing-order-row')
    expect(rows.map(row => row.get('.billing-order-amount').text())).toMatchObject([
      expect.stringContaining('300.00'), '+$0.10', '−$1.50', '7 天',
    ])
    expect(rows[1].text()).toContain('R-3')
    expect(rows[1].text()).toContain('每日签到')
    expect(rows[3].text()).toContain('体验订阅')
    expect(wrapper.findAll('.billing-order-check input')).toHaveLength(1)
  })
})
