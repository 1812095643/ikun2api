import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import Dashboard from '@/views/admin/orders/AdminPaymentDashboardView.vue'
import UsageDateRange from '@/components/usage/UsageDateRange.vue'
import OrderStatsCards from '../OrderStatsCards.vue'
import DailyRevenueChart from '../DailyRevenueChart.vue'
import PaymentMethodChart from '../PaymentMethodChart.vue'
import PaymentOrderStatusCard from '../PaymentOrderStatusCard.vue'
import zh from '@/i18n/locales/zh'
import type { DashboardStats } from '@/types/payment'

const { getDashboard } = vi.hoisted(() => ({ getDashboard: vi.fn() }))
vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: { getDashboard }, default: { getDashboard } }))
vi.mock('vue-chartjs', () => ({
  Line: { name: 'PaymentLine', props: ['data', 'options'], template: '<div />' },
  Bar: { name: 'PaymentBar', props: ['data', 'options'], template: '<div />' },
}))
enableAutoUnmount(afterEach)

const sample = (): DashboardStats => ({
  today_amount: { USD: 21 }, total_amount: { USD: 21, CNY: 70 }, today_count: 2, total_count: 3,
  avg_amount: { USD: 10.5, CNY: 70 }, pending_orders: 1, order_count: 4, paying_users: 2,
  repeat_payers: 1, paid_order_rate: 75, refund_amount: { USD: 27.5 }, refund_count: 2,
  net_amount: { USD: -6.5, CNY: 70 }, previous_amount: { USD: 22 }, previous_count: 1,
  order_statuses: [{ status: 'COMPLETED', count: 3 }, { status: 'PENDING', count: 1 }],
  attention_orders: { REFUND_REQUESTED: 1, FAILED: 2 },
  order_types: [{ type: 'balance', amount: { USD: 21 }, count: 3 }],
  hourly_series: [{ hour: 1, count: 3 }],
  daily_series: [{ date: '2026-11-01', amount: { USD: 21, CNY: 70 }, count: 3, refund: { USD: 27.5 }, net: { USD: -6.5, CNY: 70 } }],
  payment_methods: [{ type: 'alipay', amount: { USD: 21 }, count: 3 }], top_users: {},
})
const createLocale = () => createI18n({ legacy: false, locale: 'zh', messages: { zh } })

async function setup() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div />' } },
      { path: '/admin/orders', name: 'AdminOrders', component: { template: '<div />' } },
    ],
  })
  await router.push('/')
  return mount(Dashboard, { global: { plugins: [createLocale(), router], stubs: {
    AppLayout: { template: '<main><slot /></main>' }, UsageDateRange: true, OrderStatsCards: true,
    DailyRevenueChart: true, PaymentHourlyChart: true, TopUsersLeaderboard: true,
  } } })
}

const readComputedStyle = window.getComputedStyle.bind(window)
beforeEach(() => {
  getDashboard.mockReset().mockResolvedValue({ data: sample() })
  vi.spyOn(window, 'getComputedStyle').mockImplementation(element => readComputedStyle(element))
})
afterEach(() => { vi.restoreAllMocks() })

describe('支付概览数据与筛选', () => {
  it('日期与时区传到后端，五项分析不经切换直接展示', async () => {
    const wrapper = await setup()
    await flushPromises()
    expect(getDashboard).toHaveBeenCalledWith(expect.objectContaining({
      start_date: expect.any(String), end_date: expect.any(String),
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    }), expect.objectContaining({ signal: expect.any(AbortSignal) }))
    expect(wrapper.getComponent(OrderStatsCards).props('stats')).toEqual(sample())
    expect(wrapper.getComponent(PaymentMethodChart).props('methods')).toEqual(sample().payment_methods)
    expect(wrapper.findAll('.payment-overview-analysis h2').map(heading => heading.text())).toEqual([
      '支付方式分布', '订单类型', '订单状态', '分时支付', '支付排行',
    ])
  })

  it('快速切换日期取消旧请求，迟到响应不能覆盖新范围', async () => {
    let resolveOld!: (value: unknown) => void
    getDashboard.mockImplementationOnce(() => new Promise(resolve => { resolveOld = resolve }))
    const wrapper = await setup()
    const oldSignal = getDashboard.mock.calls[0][1].signal
    wrapper.getComponent(UsageDateRange).vm.$emit('change', { startDate: '2026-11-01', endDate: '2026-11-02', preset: null })
    await flushPromises()
    expect(oldSignal.aborted).toBe(true)
    resolveOld({ data: { ...sample(), total_count: 999 } })
    await flushPromises()
    expect(wrapper.getComponent(OrderStatsCards).props('stats').total_count).toBe(3)
  })

  it('待办不受日期筛选限制，支付与创建明细分别带上对应的日期口径', async () => {
    const wrapper = await setup()
    await flushPromises()
    wrapper.getComponent(UsageDateRange).vm.$emit('change', { startDate: '2026-11-01', endDate: '2026-11-02', preset: null })
    await flushPromises()
    const href = (selector: string) => new URL(wrapper.get(selector).attributes('href'), 'https://example.test').searchParams
    expect(Object.fromEntries(href('a[href*="REFUND_REQUESTED"]'))).toEqual({ status: 'REFUND_REQUESTED' })
    expect(Object.fromEntries(href('a[href*="status=FAILED"]'))).toEqual({ status: 'FAILED', date_scope: 'paid' })
    expect(Object.fromEntries(href('a[href*="payment_type=alipay"]'))).toMatchObject({
      payment_type: 'alipay', date_scope: 'paid', start_date: '2026-11-01', end_date: '2026-11-02',
    })
    expect(wrapper.getComponent(PaymentOrderStatusCard).props('items')).toEqual(sample().order_statuses)
    expect(Object.fromEntries(href('a[href*="status=COMPLETED"]'))).toMatchObject({
      status: 'COMPLETED', date_scope: 'created', start_date: '2026-11-01', end_date: '2026-11-02',
    })
  })

  it('读取异常展示提示，不伪造全零统计', async () => {
    getDashboard.mockRejectedValue(new Error('network unavailable'))
    const wrapper = await setup()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('请刷新重试')
    expect(wrapper.findComponent(OrderStatsCards).exists()).toBe(false)
  })
})

describe('支付统计展示', () => {
  it('币种独立展示，允许净收款为负，并显示上期对比', () => {
    const wrapper = mount(OrderStatsCards, { props: { stats: sample() }, global: { plugins: [createLocale()] } })
    expect(wrapper.get('[data-testid="payment-stat-revenue"]').text()).toContain('21.00')
    expect(wrapper.get('[data-testid="payment-stat-revenue"]').text()).toContain('70.00')
    expect(wrapper.get('[data-testid="payment-stat-revenue"]').text()).toContain('-4.5%')
    const net = wrapper.get('[data-testid="payment-stat-net"]')
    expect(net.findAll('.payment-cash-number').map(amount => amount.text())).toEqual(['70.00', '-6.50'])
    expect(net.findAll('.payment-amount-unit').map(unit => unit.text())).toEqual(['CNY', 'USD'])
    expect(wrapper.findAll('[data-testid^="payment-stat-"]')).toHaveLength(8)
  })

  it('按所选币种查看金额，切到订单笔数时显示全部币种', async () => {
    const wrapper = mount(DailyRevenueChart, { props: { data: sample().daily_series }, global: { plugins: [createLocale()] } })
    const chart = () => wrapper.getComponent({ name: 'PaymentLine' }).props('data')
    expect(chart().datasets.map((series: { label: string; data: number[] }) => [series.label, series.data])).toEqual([['CNY', [70]]])
    await wrapper.getComponent(AntSegmented).vm.$emit('change', 'refund')
    expect(chart().datasets[0].data).toEqual([27.5])
    expect(chart().datasets[0].label).toBe('USD')
    await wrapper.getComponent(AntSegmented).vm.$emit('change', 'amount')
    await wrapper.getComponent(AntSelect).vm.$emit('change', 'USD')
    expect(chart().datasets[0].data).toEqual([21])
    await wrapper.getComponent(AntSegmented).vm.$emit('change', 'count')
    expect(wrapper.findComponent(AntSelect).exists()).toBe(false)
    expect(chart().datasets[0].data).toEqual([3])
  })

  it('支付方式显示同币种真实占比', () => {
    const wrapper = mount(PaymentMethodChart, { props: { methods: [
      { type: 'alipay', amount: { USD: 10, CNY: 65 }, count: 2 },
      { type: 'wxpay', amount: { USD: 30 }, count: 1 },
    ] }, global: { plugins: [createLocale()], stubs: { RouterLink: true } } })
    expect(wrapper.text()).toContain('25.0%')
    expect(wrapper.text()).toContain('75.0%')
    expect(wrapper.text()).toContain('100.0%')
  })
})
