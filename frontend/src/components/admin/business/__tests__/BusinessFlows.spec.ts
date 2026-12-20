import { mount, flushPromises, enableAutoUnmount } from '@vue/test-utils'
import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import ReceivableDrawer from '../ReceivableDrawer.vue'
import DownstreamStatusDrawer from '../DownstreamStatusDrawer.vue'
import AntSelect from 'ant-design-vue/es/select'
import type { AdminUser } from '@/types'
import DownstreamActionDialog from '../DownstreamActionDialog.vue'
import type { ReceivableAccount } from '@/api/admin/business'
const mocks = vi.hoisted(() => ({
  history: vi.fn(),
  payment: vi.fn(),
  credit: vi.fn(),
  list: vi.fn(),
  apply: vi.fn(),
  getAllIncludingInactive: vi.fn(),
  downstreams: vi.fn(),
  downstreamPricing: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn()
}))
vi.mock('@/api/client', () => ({ apiClient: {} }))
vi.mock('@/api/admin/business', async (original) => ({
  ...(await original<typeof import('@/api/admin/business')>()),
  businessAPI: mocks
}))
vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: { getAllIncludingInactive: mocks.getAllIncludingInactive },
    users: { list: mocks.list }
  }
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks }))
vi.mock('vue-i18n', async (original) => ({
  ...(await original<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}))
const user: ReceivableAccount = {
  user_id: 8,
  email: 'reseller@example.invalid',
  username: '',
  deleted: false,
  is_downstream: true,
  balance: '7',
  credited: '10',
  received: '0',
  outstanding: '10'
}
const global = {
  stubs: {
    ADrawer: {
      props: ['open'],
      template: '<div v-if="open"><slot /><slot name="footer" /></div>'
    },
    BaseDialog: {
      props: ['show'],
      template: '<div v-if="show"><slot /><slot name="footer" /></div>'
    },
    BusinessError: true
  }
}
enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  mocks.history.mockResolvedValue({ account: user, items: [], total: 0 })
  mocks.getAllIncludingInactive.mockResolvedValue([
    { id: 10, name: 'Claude', platform: 'anthropic', rate_multiplier: 1 }
  ])
  mocks.downstreams.mockResolvedValue({ items: [{ id: 8, group_rates: [{ group_id: 10, rate: 0.5, manual_override: true }] }] })
  mocks.downstreamPricing.mockResolvedValue({ groups: [], tiers: [{ id: 2, name: 'Gold', discount_percent: 90 }] })
  mocks.apply.mockResolvedValue({ affected: 1 })
  mocks.list.mockResolvedValue({ items: [{ id: 8, email: user.email }], total: 1 })
})
describe('下游购买限制', () => {
  it('批量操作必须明确选择购买限制，不会默认取消已有的限制', async () => {
    const wrapper = mount(DownstreamActionDialog, { props: { mode: 'purchase', userIds: [8, 9] }, global })
    const confirm = wrapper.findAll('button').find(button => button.text() === 'common.confirm')!
    expect(confirm.attributes('disabled')).toBeDefined()
    wrapper.getComponent(AntSelect).vm.$emit('change', 1)
    await wrapper.vm.$nextTick()
    await confirm.trigger('click')
    await flushPromises()
    expect(mocks.apply).toHaveBeenCalledWith({ user_ids: [8, 9], downstream_recharge_only: true, operation_key: expect.any(String) })
    wrapper.getComponent(AntSelect).vm.$emit('change', 0)
    await wrapper.vm.$nextTick()
    await confirm.trigger('click')
    await flushPromises()
    expect(mocks.apply.mock.lastCall?.[0]).toMatchObject({downstream_recharge_only:false})
    expect(mocks.getAllIncludingInactive).not.toHaveBeenCalled()
  })
})

describe('receivable collection', () => {
  it('补录仅调用记账接口，超时重试使用同一操作编号', async () => {
    mocks.credit.mockRejectedValue({ message: 'timeout' })
    const w = mount(ReceivableDrawer, { props: { initialMode: 'credit' }, global })
    await flushPromises()
    w.getComponent(AntSelect).vm.$emit('change', 8)
    await flushPromises()
    await w.get('#ledger-amount').setValue('7.12345678')
    await w.get('form').trigger('submit')
    await flushPromises()
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.credit).toHaveBeenCalledTimes(2)
    expect(mocks.credit.mock.calls[0][1].amount).toBe('7.12345678')
    expect(mocks.credit.mock.calls[1][1].operation_key).toBe(mocks.credit.mock.calls[0][1].operation_key)
    expect(mocks.payment).not.toHaveBeenCalled()
    expect(w.emitted('saved')).toBeUndefined()
  })
  it('部分收款保留八位小数，超时重试复用操作编号', async () => {
    mocks.payment.mockRejectedValue({ message: 'timeout' })
    const w = mount(ReceivableDrawer, { props: { initialMode: 'payment', initialAccount: user }, global })
    await flushPromises()
    expect((w.get('#ledger-amount').element as HTMLInputElement).value).toBe('10')
    await w.get('#ledger-amount').setValue('3.12345678')
    expect(w.text()).toContain('$6.87654322')
    await w.get('form').trigger('submit')
    await flushPromises()
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.payment.mock.calls[0][1].amount).toBe('3.12345678')
    expect(mocks.payment.mock.calls[1][1].operation_key).toBe(
      mocks.payment.mock.calls[0][1].operation_key
    )
    expect(w.emitted('saved')).toBeUndefined()
  })
  it('用最新欠款填入全额，阻止超收；登记后在原抽屉打开最新明细', async () => {
    mocks.history.mockResolvedValue({
      account: { ...user, outstanding: '2' },
      items: [],
      total: 0
    })
    const w = mount(ReceivableDrawer, { props: { initialMode: 'payment', initialAccount: user }, global })
    await flushPromises()
    expect((w.get('#ledger-amount').element as HTMLInputElement).value).toBe('2')
    await w.get('#ledger-amount').setValue('2.00000001')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.payment).not.toHaveBeenCalled()
    expect(w.get('#ledger-amount-error').text()).toBe('business.excessPayment')
    await w.findAll('button').find(button => button.text() === 'business.fillOutstanding')!.trigger('click')
    mocks.history.mockResolvedValueOnce({ account: { ...user, outstanding: '0', credited: '2', received: '2' }, items: [], total: 0 })
    mocks.payment.mockResolvedValueOnce({ outstanding_after: '0' })
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.payment.mock.lastCall?.[1].amount).toBe('2')
    expect(w.emitted('saved')).toHaveLength(1)
    expect(w.find('form').exists()).toBe(false)
    expect(w.get('.ledger-account-totals').text()).toContain('$0.00')
  })
})
describe('existing per-group multiplier shortcut', () => {
  it('批量调价显示公开价格与混合专属价格，仅保存修改过的分组', async () => {
    mocks.getAllIncludingInactive.mockResolvedValue([
      { id: 10, name: 'Claude', platform: 'anthropic', rate_multiplier: 1 },
      { id: 11, name: 'GPT', platform: 'openai', rate_multiplier: 0.8 }
    ])
    const users = [
      { id: 8, group_rates: [{ group_id: 10, rate: 0.5 }] },
      { id: 9, group_rates: [{ group_id: 10, rate: 0.6 }] }
    ] as import('@/api/admin/business').DownstreamUser[]
    const w = mount(DownstreamActionDialog, { props: { mode: 'price', userIds: [8, 9], users }, global })
    await flushPromises()
    expect(w.get('#downstream-rate-10').attributes('placeholder')).toBe('business.mixedRate')
    expect(w.text()).toContain('business.publicRate')
    await w.get('#downstream-rate-11').setValue('0.4')
    await w.findAll('button').find(button => button.text() === 'common.confirm')!.trigger('click')
    await flushPromises()
    expect(mocks.apply).toHaveBeenCalledWith({ user_ids: [8, 9], group_rates: { 11: 0.4 }, operation_key: expect.any(String) })
  })
  it('edits the chosen group without introducing a grade or global multiplier', async () => {
    const w = mount(DownstreamActionDialog, {
      props: { mode: null, userIds: [8], initialGroup: 10 },
      global
    })
    await w.setProps({ mode: 'price' })
    await flushPromises()
    expect((w.get('#downstream-rate-10').element as HTMLInputElement).value).toBe(
      '0.5'
    )
    await w.get('#downstream-rate-10').setValue('0.3333')
    const confirm = w
      .findAll('button')
      .find((button) => button.text() === 'common.confirm')!
    await confirm.trigger('click')
    await flushPromises()
    expect(mocks.apply).toHaveBeenCalledWith({
      user_ids: [8],
      group_rates: { 10: 0.3333 },
      operation_key: expect.any(String)
    })
  })
  it('prevents a multiplier from being silently rounded by database precision', async () => {
    const w = mount(DownstreamActionDialog, {
      props: { mode: null, userIds: [8], initialGroup: 10 },
      global
    })
    await w.setProps({ mode: 'price' })
    await flushPromises()
    await w.get('#downstream-rate-10').setValue('0.12345')
    const confirm = w
      .findAll('button')
      .find((button) => button.text() === 'common.confirm')!
    expect(confirm.attributes('disabled')).toBeDefined()
    expect(mocks.apply).not.toHaveBeenCalled()
  })
})
describe('下游快捷折扣', () => {
  const groups = [
    { id: 10, name: 'Claude', platform: 'anthropic', rate_multiplier: 1 },
    { id: 11, name: 'GPT', platform: 'openai', rate_multiplier: 0.8 }
  ]
  const users = [{
    id: 8,
    group_rates: [
      { group_id: 10, group_name: 'Claude', rate: 0.5 },
      { group_id: 11, group_name: 'GPT', rate: 0.6 }
    ]
  }] as import('@/api/admin/business').DownstreamUser[]

  beforeEach(() => {
    mocks.getAllIncludingInactive.mockResolvedValue(groups)
  })

  it('对勾选分组按公开倍率应用输入折扣', async () => {
    const wrapper = mount(DownstreamActionDialog, {
      props: { mode: null, userIds: [8], initialGroup: 10, users }, global
    })
    await wrapper.setProps({ mode: 'price' })
    await flushPromises()
    await wrapper.get('#downstream-quick-discount').setValue('95')
    await wrapper.findAll('button').find(button => button.text() === 'business.applyToSelectedGroups')!.trigger('click')
    expect((wrapper.get('#downstream-rate-10').element as HTMLInputElement).value).toBe('0.95')
    expect((wrapper.get('#downstream-rate-11').element as HTMLInputElement).value).toBe('0.6')
    await wrapper.findAll('button').find(button => button.text() === 'common.confirm')!.trigger('click')
    await flushPromises()
    expect(mocks.apply).toHaveBeenCalledWith({ user_ids: [8], group_rates: { 10: 0.95 }, operation_key: expect.any(String) })
  })

  it('按公开倍率将折扣应用到全部分组', async () => {
    const wrapper = mount(DownstreamActionDialog, {
      props: { mode: null, userIds: [8], users }, global
    })
    await wrapper.setProps({ mode: 'price' })
    await flushPromises()
    await wrapper.get('#downstream-quick-discount').setValue('90')
    await wrapper.findAll('button').find(button => button.text() === 'business.applyToAllGroups')!.trigger('click')
    expect((wrapper.get('#downstream-rate-10').element as HTMLInputElement).value).toBe('0.9')
    expect((wrapper.get('#downstream-rate-11').element as HTMLInputElement).value).toBe('0.72')
    await wrapper.findAll('button').find(button => button.text() === 'common.confirm')!.trigger('click')
    await flushPromises()
    expect(mocks.apply).toHaveBeenCalledWith({ user_ids: [8], group_rates: { 10: 0.9, 11: 0.72 }, operation_key: expect.any(String) })
  })
})

describe('下游设置', () => {
  const users = [{ id: 8, email: 'one@example.test' }] as AdminUser[]
  it('入驻时同时应用购买限制和等级，重试复用操作编号，保存后可以继续调价', async () => {
    const w = mount(DownstreamStatusDrawer, { props: { mode: 'enable', users }, global })
    await flushPromises()
    const fields = w.findAllComponents(AntSelect)
    fields[0].vm.$emit('update:value', 'group')
    fields[1].vm.$emit('update:value', 2)
    fields[2].vm.$emit('update:value', 'on')
    await w.vm.$nextTick()
    const confirm = w.findAll('button').find(button => button.text() === 'business.saveAndPricing')!
    mocks.apply.mockRejectedValueOnce(new Error('timeout'))
    await confirm.trigger('click')
    await flushPromises()
    expect(w.emitted('saved')).toBeUndefined()
    await confirm.trigger('click')
    await flushPromises()
    expect(mocks.apply.mock.calls[0][0]).toEqual({ user_ids: [8], is_downstream: true, tier_id: 2, downstream_recharge_only: true, base_source: 'group', operation_key: expect.any(String) })
    expect(mocks.apply.mock.calls[1][0]).toEqual(mocks.apply.mock.calls[0][0])
    expect(w.emitted('saved')).toEqual([[true]])
  })
  it('多人等级和限制不一致时，仅提交明确修改的字段', async () => {
    mocks.downstreams.mockResolvedValueOnce({ items: [{id: 8, tier_fixed: true, tier_id: 2, downstream_recharge_only: true}, {id: 9, tier_fixed: false, downstream_recharge_only: false}] })
    const w = mount(DownstreamStatusDrawer, { props: { mode: 'manage', users: [...users, { id: 9 } as AdminUser] }, global })
    await flushPromises()
    expect(mocks.downstreams).toHaveBeenCalledWith({user_ids: '8,9'}, expect.anything())
    const save = w.findAll('button').find(button => button.text() === 'common.save')!
    expect(save.attributes('disabled')).toBeDefined()
    w.findAllComponents(AntSelect)[1].vm.$emit('update:value', 'off')
    await w.vm.$nextTick()
    await save.trigger('click')
    await flushPromises()
    expect(mocks.apply).toHaveBeenCalledWith({ user_ids: [8, 9], downstream_recharge_only: false, operation_key: expect.any(String) })
  })
  it('跨页调价时若部分下游已移出，禁止覆盖剩余用户的价格', async () => {
    const w = mount(DownstreamActionDialog, { props: { mode: 'price', userIds: [8, 9] }, global })
    await flushPromises()
    expect(mocks.downstreams).toHaveBeenCalledWith({ user_ids: '8,9' })
    expect(w.findAll('button').find(button => button.text() === 'common.confirm')!.attributes('disabled')).toBeDefined()
    expect(mocks.apply).not.toHaveBeenCalled()
  })
})
