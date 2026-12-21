import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

import type { DashboardStats } from '@/types'
import DashboardView from '../DashboardView.vue'

const { getSnapshotV2, getUserUsageTrend, getUserSpendingRanking, listTickets, getBusinessOverview } = vi.hoisted(() => ({
  getSnapshotV2: vi.fn(),
  getUserUsageTrend: vi.fn(),
  getUserSpendingRanking: vi.fn(),
  listTickets: vi.fn(),
  getBusinessOverview: vi.fn(),
}))

vi.mock('vue-chartjs', () => ({
  Chart: { name: 'Chart', props: ['type', 'data', 'options', 'plugins'], template: '<div class="trend-chart" />' },
  Line: { name: 'Line', props: ['data', 'options'], template: '<div class="line-chart" />' }
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    dashboard: {
      getSnapshotV2,
      getUserUsageTrend,
      getUserSpendingRanking
    }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn()
  })
}))

vi.mock('@/api/workspace', () => ({
  ticketAPI: (admin: boolean) => ({ list: admin ? listTickets : undefined }),
}))

vi.mock('@/api/admin/businessReport', () => ({
  businessReportAPI: { getOverview: getBusinessOverview },
}))

vi.mock('vue-router', async () => ({
  RouterLink: (await import('@vue/test-utils')).RouterLinkStub,
  useRouter: () => ({
    push: vi.fn()
  })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
      locale: { value: 'zh-CN' },
    })
  }
})

const formatLocalDate = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const createDashboardStats = (): DashboardStats => ({
  total_users: 0,
  today_new_users: 0,
  active_users: 0,
  hourly_active_users: 0,
  stats_updated_at: '',
  stats_stale: false,
  total_api_keys: 0,
  active_api_keys: 0,
  total_accounts: 0,
  normal_accounts: 0,
  error_accounts: 0,
  ratelimit_accounts: 0,
  overload_accounts: 0,
  total_requests: 0,
  total_input_tokens: 0,
  total_output_tokens: 0,
  total_cache_creation_tokens: 0,
  total_cache_read_tokens: 0,
  total_tokens: 0,
  total_cost: 0,
  total_actual_cost: 0,
  today_requests: 0,
  today_input_tokens: 0,
  today_output_tokens: 0,
  today_cache_creation_tokens: 0,
  today_cache_read_tokens: 0,
  today_tokens: 0,
  today_cost: 0,
  today_actual_cost: 0,
  average_duration_ms: 0,
  uptime: 0,
  rpm: 0,
  tpm: 0
})

describe('admin DashboardView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())

    getSnapshotV2.mockReset()
    getUserUsageTrend.mockReset()
    getUserSpendingRanking.mockReset()
    listTickets.mockReset().mockResolvedValue({ items: [], stats: { unread: 0 } })
    getBusinessOverview.mockReset().mockRejectedValue(new Error('Business overview unavailable'))

    getSnapshotV2.mockResolvedValue({
      stats: createDashboardStats(),
      trend: [],
      models: []
    })
    getUserUsageTrend.mockResolvedValue({
      trend: [],
      start_date: '',
      end_date: '',
      granularity: 'hour'
    })
    getUserSpendingRanking.mockResolvedValue({
      ranking: [],
      total_actual_cost: 0,
      total_requests: 0,
      total_tokens: 0,
      start_date: '',
      end_date: ''
    })
  })

  it('shows gross profit as actual spending minus account cost for both periods', async () => {
    getSnapshotV2.mockResolvedValueOnce({
      stats: {
        ...createDashboardStats(),
        today_actual_cost: 5.47, today_account_cost: 3.69, today_cost: 6.76,
        total_actual_cost: 10, total_account_cost: 12.25, total_cost: 15,
      },
      trend: [],
      models: [],
    })
    const wrapper = mount(DashboardView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const rows = wrapper.findAll('.dash-cost-row')
    expect(rows.map(row => row.get('.dash-cost-profit').text())).toEqual(['$1.78', '−$2.25'])
    expect(rows[1].get('.dash-cost-profit').classes()).toContain('is-negative')
  })

  it('does not count missing account costs as profit', async () => {
    getSnapshotV2.mockResolvedValueOnce({
      stats: { ...createDashboardStats(), today_actual_cost: 5, total_actual_cost: 20 },
      trend: [],
      models: [],
    })
    const wrapper = mount(DashboardView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    expect(wrapper.findAll('.dash-cost-profit').map(profit => profit.text())).toEqual(['—', '—'])
  })

  it('保留盈亏区间，区分亏损、收入和各项成本', async () => {
    const trend = [{ date: '2026-01-30', revenue: 50, cost: 72, profit: -22 }]
    getBusinessOverview.mockResolvedValueOnce({ start_date: '2026-01-01', end_date: '2026-01-30',
      revenue: 50, total_cost: 72, profit: -22, profit_margin: -44, usage_cost: 60, self_use_cost: 4,
      account_purchase_cost: 10, proxy_purchase_cost: 0, operating_cost: 2, trend,
    })
    const wrapper = mount(DashboardView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const report = wrapper.get('.business-report-dashboard')
    const profit = report.get('.is-profit')
    expect(profit.classes()).toContain('is-negative')
    expect(profit.get('dd').text()).toContain('-22')
    expect(report.get('.business-report-dashboard__cost-list').findAll('dd').map(row => row.text())).toEqual(['60', '10', '0', '2'])
    expect(report.findComponent(RouterLinkStub).props('to')).toEqual({ name: 'AdminBusinessReport',
      query: { start_date: '2026-01-01', end_date: '2026-01-30' },
    })
    wrapper.unmount()
  })

  it('switches metrics and ignores a stale tokens response', async () => {
    let resolveTokens!: (value: any) => void
    getUserUsageTrend.mockImplementationOnce(() => new Promise(resolve => { resolveTokens = resolve }))
    getUserUsageTrend.mockResolvedValueOnce({ trend: [{ date: '2026-01-01 09:00', user_id: 2, username: 'spender', email: '', requests: 1, tokens: 10, cost: 5, actual_cost: 5 }] })
    const wrapper = mount(DashboardView, {
      global: { stubs: {
        AppLayout: { template: '<div><slot /></div>' }, LoadingSpinner: true,
        Icon: true, DateRangePicker: true, Select: true, ModelDistributionChart: true,
        TokenUsageTrend: true
      } }
    })
    await flushPromises()
    expect(getUserUsageTrend).toHaveBeenCalledWith(expect.objectContaining({ metric: 'tokens', limit: 12 }))
    await wrapper.findAll('button').find(button => button.text() === 'admin.dashboard.actualSpending')!.trigger('click')
    expect(getUserUsageTrend).toHaveBeenCalledWith(expect.objectContaining({ metric: 'actual_cost', limit: 12 }))
    await flushPromises()
    const chart = wrapper.findComponent({ name: 'Line' })
    expect(chart.props('data').datasets[0].data).toEqual([5])
    expect(chart.props('data').labels).toEqual(['2026-01-01 09:00'])
    expect(chart.props('options').scales.x.ticks.callback(0)).toBe('09:00')
    expect(chart.props('options').scales.y.ticks.callback(5)).toBe('$5.00')
    resolveTokens({ trend: [{ date: '2026-01-01', user_id: 1, username: 'tokens', email: '', requests: 1, tokens: 100, cost: 1, actual_cost: 1 }] })
    await flushPromises()
    expect(chart.props('data').datasets[0].data).toEqual([5])
  })

  it('区间趋势按实际用量展示四类 Token 和各时段缓存命中率', async () => {
    getSnapshotV2.mockResolvedValue({
      stats: createDashboardStats(),
      trend: [
        { date: '2026-01-01', requests: 7, input_tokens: 10, output_tokens: 10, cache_creation_tokens: 20, cache_read_tokens: 70, total_tokens: 110, cost: 1, actual_cost: 0.1 },
        { date: '2026-01-02', requests: 2, input_tokens: 900, output_tokens: 5, cache_creation_tokens: 0, cache_read_tokens: 0, total_tokens: 905, cost: 2, actual_cost: 0.4 },
        { date: '2026-01-03', requests: 0, input_tokens: 0, output_tokens: 0, cache_creation_tokens: 0, cache_read_tokens: 0, total_tokens: 0, cost: 0, actual_cost: 0 },
      ],
      models: [],
    })
    const wrapper = mount(DashboardView, {
      global: { stubs: {
        AppLayout: { template: '<div><slot /></div>' }, LoadingSpinner: true,
        DateRangePicker: true, ModelDistributionChart: true,
      } },
    })
    await flushPromises()
    const trend = wrapper.find('.dash-trend')
    const chart = () => trend.getComponent({ name: 'Chart' })
    const switchMetric = async (label: string) => {
      await trend.findAll('button').find(button => button.text() === label)!.trigger('click')
    }
    expect(chart().props('type')).toBe('bar')
    expect(chart().props('data').datasets[0].data).toEqual([7, 2, 0])
    await switchMetric('dashboard.tokens')
    expect(chart().props('type')).toBe('line')
    const { datasets } = chart().props('data')
    const tokenOptions = chart().props('options')
    expect(datasets.slice(0, 4).map((dataset: { data: number[] }) => dataset.data)).toEqual([[10, 900, 0], [10, 5, 0], [20, 0, 0], [70, 0, 0]])
    expect(datasets[4]).toMatchObject({ label: 'usage.cacheHitRate', yAxisID: 'yPercent', data: [70, 0, null] })
    expect(tokenOptions.scales.yPercent).toMatchObject({ position: 'right', min: 0, max: 100 })
    expect(tokenOptions.plugins.tooltip.callbacks.label({ dataset: datasets[4], parsed: { y: 70 } })).toBe('usage.cacheHitRate  70.0%')
    await switchMetric('dashboard.dashboardActual')
    expect(chart().props('data').datasets[0].data).toEqual([0.1, 0.4, 0])
    expect(chart().props('options').scales.yPercent).toBeUndefined()
    expect(trend.findAll('button').map(button => button.text())).not.toContain('usage.cacheHitRate')
    expect(trend.find('.dash-trend-total').exists()).toBe(false)
    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('展示真正的未读工单数，刷新后区分没有未读和暂未取到数据', async () => {
    listTickets.mockResolvedValueOnce({ items: [{ unread_count: 8 }], stats: { unread: 2 } })
    const wrapper = mount(DashboardView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } } })
    await flushPromises()

    const health = wrapper.get('.dash-health-foot')
    const unread = () => health.get('.dash-health-value').text()
    expect(health.findAllComponents(RouterLinkStub).map(link => link.props('to'))).toEqual([
      { name: 'WorkspaceAdminTickets' }, { name: 'AdminUsers' },
    ])
    expect(health.text()).toContain('admin.dashboard.unreadTickets')
    expect(health.text()).not.toContain('admin.dashboard.activeApiKeys')
    expect(unread()).toBe('2')

    await wrapper.get('.dash-refresh').trigger('click')
    await flushPromises()
    expect(unread()).toBe('0')

    listTickets.mockRejectedValueOnce(new Error('Unavailable'))
    await wrapper.get('.dash-refresh').trigger('click')
    await flushPromises()
    expect(unread()).toBe('—')
    wrapper.unmount()
  })

  it('uses last 24 hours as default dashboard range', async () => {
    mount(DashboardView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          LoadingSpinner: true,
          Icon: true,
          DateRangePicker: true,
          Select: true,
          ModelDistributionChart: true,
          TokenUsageTrend: true,
          Line: true
        }
      }
    })

    await flushPromises()

    const now = new Date()
    const yesterday = new Date(now.getTime() - 24 * 60 * 60 * 1000)

    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
    expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({
      start_date: formatLocalDate(yesterday),
      end_date: formatLocalDate(now),
      granularity: 'hour'
    }))
  })
})
