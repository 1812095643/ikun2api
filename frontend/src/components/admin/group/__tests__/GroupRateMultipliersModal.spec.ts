import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import type { AdminGroup } from '@/types'
import GroupRateMultipliersModal from '../GroupRateMultipliersModal.vue'

const mocks = vi.hoisted(() => ({ list: vi.fn(), getAllIncludingInactive: vi.fn(), getGroupRateMultipliers: vi.fn(), batchSetGroupRateMultipliers: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { users: { list: mocks.list }, groups: mocks } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
afterEach(() => vi.useRealTimers())
beforeEach(() => {
  vi.clearAllMocks()
  vi.useFakeTimers()
  mocks.getGroupRateMultipliers.mockResolvedValue([])
  mocks.list.mockResolvedValue({ items: [{ id: 7, email: 'user@example.com', status: 'active' }] })
  mocks.batchSetGroupRateMultipliers.mockResolvedValue(undefined)
})

async function selectUser() {
  const wrapper = mount(GroupRateMultipliersModal, {
    props: { show: false, group: { id: 1, name: 'Group', platform: 'openai' } as AdminGroup },
    global: { stubs: {
      ADrawer: { props: ['open'], template: '<div v-if="open"><slot /><slot name="footer" /></div>' },
      Pagination: true
    } }
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  await wrapper.get('input[type="text"]').setValue('user')
  await vi.advanceTimersByTimeAsync(300)
  await flushPromises()
  await wrapper.findAll('button').find(b => b.text().includes('user@example.com'))!.trigger('click')
  return wrapper
}

describe('GroupRateMultipliersModal new override validation', () => {
  it.each(['', '0', '-1'])('does not add invalid rate %j', async (value) => {
    const wrapper = await selectUser()
    const input = wrapper.get('input[placeholder="1.0"]')
    await input.setValue('100')
    await input.setValue(value)
    const add = wrapper.findAll('button').find(b => b.text() === 'common.add')!
    expect(add.attributes('disabled')).toBeDefined()
    await add.trigger('click')
    expect(wrapper.find('tbody tr').exists()).toBe(false)
    expect(mocks.batchSetGroupRateMultipliers).not.toHaveBeenCalled()
  })

  it.each([0.25, 1])('saves positive rate %s', async (value) => {
    const wrapper = await selectUser()
    await wrapper.get('input[placeholder="1.0"]').setValue(String(value))
    await wrapper.findAll('button').find(b => b.text() === 'common.add')!.trigger('click')
    await wrapper.findAll('button').find(b => b.text() === 'common.save')!.trigger('click')
    await flushPromises()
    expect(mocks.batchSetGroupRateMultipliers).toHaveBeenCalledWith(1, [{ user_id: 7, rate_multiplier: value }])
  })
})

describe('下游分组调价', () => {
  it('切换分组时丢弃上个分组迟到的响应，加载异常时不允许覆盖保存', async () => {
    mocks.getAllIncludingInactive.mockResolvedValue([
      { id: 10, name: 'Claude', platform: 'anthropic', rate_multiplier: 5 },
      { id: 11, name: 'GPT', platform: 'openai', rate_multiplier: 1 }
    ])
    let resolveFirst!: (entries: unknown[]) => void
    mocks.getGroupRateMultipliers.mockReturnValueOnce(new Promise(resolve => { resolveFirst = resolve }))
      .mockRejectedValueOnce(new Error('timeout'))
    const wrapper = mount(GroupRateMultipliersModal, {
      props: { show: true, group: null, selectable: true },
      global: { stubs: {
        ADrawer: { template: '<div><slot /><slot name="footer" /></div>' },
        ASelect: { name: 'ASelect', template: '<div />', emits: ['update:value'] }
      } }
    })
    await flushPromises()
    expect(mocks.getGroupRateMultipliers).toHaveBeenCalledWith(10)
    wrapper.getComponent({ name: 'ASelect' }).vm.$emit('update:value', 11)
    await flushPromises()
    expect(mocks.getGroupRateMultipliers).toHaveBeenLastCalledWith(11)
    resolveFirst([{ user_id: 8, user_email: 'old@example.test', rate_multiplier: 1 }])
    await flushPromises()
    expect(wrapper.text()).toContain('admin.groups.failedToLoad')
    expect(wrapper.text()).not.toContain('old@example.test')
    expect(wrapper.text()).not.toContain('common.save')
    await wrapper.get('.ant-alert button').trigger('click')
    await flushPromises()
    expect(mocks.getGroupRateMultipliers).toHaveBeenLastCalledWith(11)
    expect(wrapper.text()).toContain('admin.groups.noRateMultipliers')
  })
})
