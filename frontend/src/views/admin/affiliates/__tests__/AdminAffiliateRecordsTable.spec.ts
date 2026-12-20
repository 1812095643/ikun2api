import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'

import AdminAffiliateRecordsTable from '../AdminAffiliateRecordsTable.vue'
import AdminAffiliatesView from '../AdminAffiliatesView.vue'

const { listInviteRecords, listRebateRecords, listTransferRecords, getUserOverview, getRecordsSummary, getFirstRechargeStats, getTrends } = vi.hoisted(() => ({
  listInviteRecords: vi.fn(),
  listRebateRecords: vi.fn(),
  listTransferRecords: vi.fn(),
  getUserOverview: vi.fn(),
  getRecordsSummary: vi.fn(),
  getFirstRechargeStats: vi.fn(),
  getTrends: vi.fn(),
}))

vi.mock('@/api/admin/affiliates', () => {
  const affiliatesAPI = { listInviteRecords, listRebateRecords, listTransferRecords, getUserOverview, getRecordsSummary, getFirstRechargeStats, getTrends }
  return { affiliatesAPI, default: affiliatesAPI }
})

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
      locale: { value: 'en' },
    }),
  }
})

const TablePageLayoutStub = {
  template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>',
}

const DataTableStub = {
  props: ['columns', 'data'],
  template: `
    <table>
      <tr v-for="(row, index) in data" :key="index" :data-test="'row-' + index">
        <td v-for="column in columns" :key="column.key" :data-test="'cell-' + column.key">
          <slot :name="'cell-' + column.key" :row="row" />
        </td>
      </tr>
    </table>
  `,
}

const WithdrawDialogStub = {
  name: 'AffiliateOfflineWithdrawDialog',
  props: ['show'],
  emits: ['close', 'success'],
  template: '<div data-test="withdraw-dialog" :data-show="String(show)" />',
}

function mountTable(type: 'invites' | 'rebates' | 'transfers') {
  return mount(AdminAffiliateRecordsTable, {
    props: { type },
    global: {
      stubs: {
        DataTable: DataTableStub,
        APagination: true,
        OrderStatusBadge: true,
      },
    },
  })
}

function page<T>(items: T[]) {
  return { items, total: items.length, page: 1, page_size: 20, pages: 1 }
}

describe('AdminAffiliateRecordsTable', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  it('renders non-order rebate accruals with empty order fields', async () => {
    listRebateRecords.mockResolvedValue(page([
      {
        order_id: null,
        out_trade_no: '',
        inviter_id: 1,
        inviter_email: 'inviter@example.com',
        inviter_username: 'inviter',
        invitee_id: 2,
        invitee_email: 'invitee@example.com',
        invitee_username: 'invitee',
        order_amount: null,
        pay_amount: null,
        rebate_amount: 2,
        payment_type: '',
        order_status: '',
        created_at: '2026-09-17T08:00:00Z',
      },
    ]))

    const wrapper = mountTable('rebates')
    await flushPromises()

    const row = wrapper.get('[data-test="row-0"]')
    expect(row.get('[data-test="cell-order"]').text()).toBe('admin.affiliates.records.nonOrder')
    expect(row.get('[data-test="cell-rebate_amount"]').text()).toBe('$2.00')
    expect(wrapper.find('[data-test="affiliate-withdraw-open"]').exists()).toBe(false)
  })

  it('lists offline withdrawals next to balance transfers with their type', async () => {
    listTransferRecords.mockResolvedValue(page([
      {
        ledger_id: 11,
        action: 'withdraw',
        user_id: 42,
        user_email: 'inviter@example.com',
        username: 'inviter',
        amount: 12.5,
        balance_after: 5.5,
        available_quota_after: 7.5,
        frozen_quota_after: 0,
        history_quota_after: 30,
        snapshot_available: true,
        created_at: '2026-09-17T08:00:00Z',
      },
      {
        ledger_id: 10,
        action: 'transfer',
        user_id: 42,
        user_email: 'inviter@example.com',
        username: 'inviter',
        amount: 3,
        balance_after: 5.5,
        available_quota_after: 20,
        frozen_quota_after: 0,
        history_quota_after: 30,
        snapshot_available: true,
        created_at: '2026-09-16T08:00:00Z',
      },
    ]))

    const wrapper = mountTable('transfers')
    await flushPromises()

    const withdrawRow = wrapper.get('[data-test="row-0"]')
    expect(withdrawRow.get('[data-test="cell-action"]').text()).toBe('admin.affiliates.outflowTypes.withdraw')
    expect(withdrawRow.get('[data-test="cell-amount"]').text()).toBe('$12.50')
    expect(withdrawRow.get('[data-test="cell-available_quota_after"]').text()).toBe('$7.50')
    expect(withdrawRow.get('[data-test="cell-snapshot"]').text()).toContain('$5.50')

    const transferRow = wrapper.get('[data-test="row-1"]')
    expect(transferRow.get('[data-test="cell-action"]').text()).toBe('admin.affiliates.outflowTypes.transfer')
  })

  it('keeps summaries and settings in the overview and opens the requested records on demand', async () => {
    localStorage.setItem('admin-affiliate-transfers-table-sort', JSON.stringify({ key: 'amount', order: 'asc' }))
    listInviteRecords.mockResolvedValue(page([]))
    listTransferRecords.mockResolvedValue(page([]))
    getRecordsSummary.mockResolvedValue({
      invite_count: 12, inviter_count: 3, rebate_count: 8, rebate_amount: 42.1,
      transfer_count: 2, transfer_total: 6.5, withdraw_count: 1, withdraw_total: 5.25,
    })
    getFirstRechargeStats.mockResolvedValue({
      enabled: true, registrations: 4, paid: 1, net_paid: { CNY: 90 }, discount_usd: 10, rebate_usd: 10,
    })
    getTrends.mockResolvedValue({ bucket: 'day', default_range: true, points: [] })
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/admin/affiliates', name: 'AdminAffiliates', component: AdminAffiliatesView }],
    })
    await router.push('/admin/affiliates')

    const wrapper = mount(AdminAffiliatesView, {
      global: {
        plugins: [router],
        stubs: {
          AppLayout: { template: '<main><slot /></main>' },
          TablePageLayout: TablePageLayoutStub,
          DataTable: DataTableStub,
          UsageDateRange: true,
          AffiliateOfflineWithdrawDialog: WithdrawDialogStub,
        },
      },
    })

    await flushPromises()
    expect(listInviteRecords).not.toHaveBeenCalled()
    expect(listTransferRecords).not.toHaveBeenCalled()
    expect(listRebateRecords).not.toHaveBeenCalled()
    expect(wrapper.get('.affiliate-metrics').text()).toContain('$42.10')
    expect(wrapper.get('.campaign-summary').text()).toContain('25%')
    expect(wrapper.get('.affiliate-settings').text()).toContain('admin.affiliates.policy.title')
    expect(wrapper.get('.affiliate-tabbar .affiliate-settings').exists()).toBe(true)
    expect(wrapper.findAll('.affiliate-trend-card')).toHaveLength(2)
    expect(getTrends).toHaveBeenCalledTimes(1)
    await wrapper.get('.affiliate-metric').trigger('click')
    await flushPromises()
    expect(listInviteRecords).toHaveBeenCalledTimes(1)
    expect(wrapper.find('.affiliate-metrics').exists()).toBe(false)
    expect(wrapper.find('.affiliate-settings').exists()).toBe(false)
    expect(wrapper.find('.affiliate-trends').exists()).toBe(false)

    const button = wrapper.get('[data-test="affiliate-withdraw-open"]')
    expect(button.text()).toBe('admin.affiliates.withdraw.button')
    await button.trigger('click')
    expect(wrapper.get('[data-test="withdraw-dialog"]').attributes('data-show')).toBe('true')

    wrapper.findComponent(WithdrawDialogStub).vm.$emit('success', { ledger_id: 12, user_id: 42 }, { id: 42, username: 'inviter', email: '' })
    await flushPromises()

    expect(wrapper.get('[data-test="withdraw-dialog"]').attributes('data-show')).toBe('false')
    expect(listTransferRecords).toHaveBeenCalledTimes(1)
    expect(listTransferRecords.mock.calls[0][0]).toMatchObject({ page: 1, action: 'withdraw', user_id: 42, sort_by: 'created_at', sort_order: 'desc' })
    expect(wrapper.get('.affiliate-record-filter').text()).toContain('inviter · #42')
    expect(getRecordsSummary).toHaveBeenCalledTimes(1)
  })
})
