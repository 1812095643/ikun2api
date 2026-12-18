import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import AccountOperationsDrawer from '../AccountOperationsDrawer.vue'
import AccountTimerModal from '../AccountTimerModal.vue'
import AccountWarmupPanel from '@/components/admin/account-warmup/AccountWarmupPanel.vue'
import AccountAutomationPanel from '@/components/account/AccountAutomationPanel.vue'
import type { Account } from '@/types'

const api = vi.hoisted(() => ({ list: vi.fn(), getById: vi.fn(), summaries: vi.fn() }))
vi.mock('@/api/admin/accounts', () => ({ list: api.list, getById: api.getById }))
vi.mock('@/api/admin/schedulableTimers', () => ({ schedulableTimersAPI: { summaries: api.summaries } }))
vi.mock('vue-i18n', async importOriginal => ({ ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../AccountTimerModal.vue', () => ({ default: defineComponent({ props: ['account', 'initialTab'], template: '<div data-test="timer-panel" />' }) }))
vi.mock('@/components/account/AccountAutomationPanel.vue', () => ({ default: defineComponent({ props: ['account'], template: '<div data-test="automation-panel" />' }) }))
vi.mock('@/components/admin/account-warmup/AccountWarmupPanel.vue', () => ({ default: defineComponent({ props: ['accountId'], template: '<div data-test="warmup-panel" />' }) }))
const account = { id: 7, name: '测试 OAuth', platform: 'anthropic', type: 'oauth', status: 'active' } as Account
const Drawer = defineComponent({ props: ['show'], emits: ['close'], template: '<section><slot name="extra" /><slot /><slot name="footer" /></section>' })
const Table = defineComponent({ props: ['data'], template: '<div><div v-for="row in data" :key="row.id"><slot name="cell-name" :row="row" /><slot name="cell-timers" :row="row" /><slot name="cell-tests" :row="row" /><slot name="cell-actions" :row="row" /></div></div>' })
function render(initialTab: 'warmup' | 'timer' | 'tests' | 'automation' = 'warmup', selected: Account | null = null) {
  return mount(AccountOperationsDrawer, { props: { initialTab, account: selected }, global: { stubs: { AccountDrawer: Drawer, DataTable: Table, Pagination: true, PlatformBrandIcon: true } } })
}
enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  api.list.mockResolvedValue({ items: [account], total: 1 })
  api.getById.mockResolvedValue(account)
  api.summaries.mockResolvedValue({ 7: { tasks: [], recurring: null, tests: [] } })
})

describe('账号计划与自动化统一入口', () => {
  it('顶部入口查看全局热身，不额外读取账号详情', async () => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.getComponent(AccountWarmupPanel).props('accountId')).toBeNull()
    expect(api.getById).not.toHaveBeenCalled()
    expect(api.list).not.toHaveBeenCalled()
  })
  it('账号行入口带入当前账号并打开原来的定时测试配置', async () => {
    const wrapper = render('tests', account)
    await flushPromises()
    expect(api.getById).toHaveBeenCalledWith(7)
    expect(wrapper.getComponent(AccountTimerModal).props()).toMatchObject({ account, initialTab: 'tests' })
    expect(api.list).not.toHaveBeenCalled()
  })
  it('单账号热身传入账号范围', async () => {
    const wrapper = render('warmup', account)
    await flushPromises()
    expect(wrapper.getComponent(AccountWarmupPanel).props('accountId')).toBe(7)
  })
  it('全局定时任务读取当前页账号的启停与测试计划', async () => {
    api.list.mockResolvedValue({ items: [account, { ...account, id: 8 }], total: 2 })
    api.summaries.mockResolvedValue({
      7: { tasks: [], recurring: { timezone: 'Asia/Shanghai', periods: [{ start: '08:00', end: '20:00' }] },
        tests: [{ id: 2, model_id: 'claude-test', cron_expression: '0 * * * *', enabled: true }] },
      8: { tasks: [], recurring: null, tests: [] },
    })
    const wrapper = render('timer')
    await flushPromises()
    expect(api.summaries).toHaveBeenCalledTimes(1)
    expect(api.summaries).toHaveBeenCalledWith([7, 8], expect.any(AbortSignal))
    expect(wrapper.text()).toContain('08:00–20:00')
    expect(wrapper.text()).toContain('0 * * * *')
    expect(wrapper.text()).toContain('claude-test')
  })
  it('汇总读取异常时保留配置入口，不显示成没有计划', async () => {
    api.summaries.mockRejectedValue(new Error('offline'))
    const wrapper = render('timer')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.accounts.summaryUnavailable')
    expect(wrapper.findAll('button').some(button => button.text().includes('accountTimer.title'))).toBe(true)
  })
  it('全局自动化列表只筛选 API Key 账号', async () => {
    render('automation')
    await flushPromises()
    expect(api.list).toHaveBeenCalledWith(1, 20, expect.objectContaining({ type: 'apikey', lite: '1' }), expect.objectContaining({ signal: expect.any(AbortSignal) }))
    expect(api.summaries).not.toHaveBeenCalled()
  })
  it('OAuth 账号不会打开仅适用 API Key 的自动化表单', async () => {
    const wrapper = render('automation', account)
    await flushPromises()
    expect(wrapper.findComponent(AccountAutomationPanel).exists()).toBe(false)
    expect(wrapper.text()).toContain('admin.accounts.automationApiKeyOnly')
  })
  it('不支持热身的账号显示适用范围，不会误把全局规则当作此账号配置', async () => {
    const openai = { ...account, platform: 'openai' } as Account
    api.getById.mockResolvedValue(openai)
    const wrapper = render('warmup', openai)
    await flushPromises()
    expect(wrapper.findComponent(AccountWarmupPanel).exists()).toBe(false)
    expect(wrapper.text()).toContain('admin.accounts.warmupUnsupported')
  })
})
