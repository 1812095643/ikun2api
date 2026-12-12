import { defineComponent, reactive } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useTickets } from './useTickets'

const api = vi.hoisted(() => ({ list: vi.fn(), get: vi.fn(), read: vi.fn(), create: vi.fn(), reply: vi.fn(), status: vi.fn(), delete: vi.fn(), cleanup: vi.fn() }))
const replace = vi.hoisted(() => vi.fn())
const showError = vi.hoisted(() => vi.fn())
const route = reactive({ params: { id: '' } })
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ replace }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError }) }))
vi.mock('@/api/workspace', async importOriginal => ({
  ...(await importOriginal<typeof import('@/api/workspace')>()),
  ticketAPI: () => api,
}))

describe('工单限额与清理', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    route.params.id = ''
    api.list.mockResolvedValue({ items: [], total: 0, quota: { can_create: false, ticket_id: 3 } })
  })
  function setup() {
    let state!: ReturnType<typeof useTickets>
    const wrapper = mount(defineComponent({ setup() { state = useTickets(false); return () => null } }))
    return { state, wrapper }
  }
  it('新建被后端限制后刷新名额并保留提示', async () => {
    const { state, wrapper } = setup()
    await flushPromises()
    api.create.mockRejectedValue(new Error('今天已提交工单'))
    expect(await state.create({ content: '追加问题', images: [], subject: '标题' })).toBe(false)
    expect(state.result.value?.quota?.ticket_id).toBe(3)
    expect(showError).toHaveBeenCalledOnce()
    expect(showError).toHaveBeenCalledWith('今天已提交工单')
    expect(api.list).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
  it('删除请求没有成功时保留当前页面', async () => {
    const { state, wrapper } = setup()
    await flushPromises()
    api.delete.mockRejectedValue(new Error('请稍后重试'))
    expect(await state.deleteTicket(9)).toBe(false)
    expect(replace).not.toHaveBeenCalled()
    expect(state.busy.value).toBe(false)
    wrapper.unmount()
  })
  it('切换未读筛选会请求服务端，取消的旧列表不会覆盖新列表', async () => {
    const { state, wrapper } = setup()
    await flushPromises()
    let complete!: (value: object) => void
    api.list.mockImplementationOnce(() => new Promise(resolve => { complete = resolve }))
    const pending = state.loadList()
    state.filters.unread_only = true
    api.list.mockResolvedValue({ items: [], total: 3, quota: { can_create: true } })
    await flushPromises()
    complete({ items: [], total: 99 })
    await pending
    expect(state.result.value?.total).toBe(3)
    expect(state.filters.unread_only).toBe(true)
    wrapper.unmount()
  })
  it('主动刷新失败时给出全局通知，后台读取失败不重复弹窗', async () => {
    const { state, wrapper } = setup()
    await flushPromises()
    api.list.mockRejectedValue({ status: 500, message: 'Request failed with status code 500' })
    await state.loadList()
    expect(showError).toHaveBeenCalledWith('暂时无法读取工单列表，请点击「刷新」重试。')
    await state.loadList(true)
    await state.loadList(true)
    expect(showError).toHaveBeenCalledOnce()
    expect(state.result.value?.quota?.ticket_id).toBe(3)
    wrapper.unmount()
  })
  it('重新读取对话失败时保留已加载的消息', async () => {
    route.params.id = '3'
    api.get.mockResolvedValue({ id: 3, messages: [{ content: '之前的消息' }] })
    const { state, wrapper } = setup()
    await flushPromises()
    api.get.mockRejectedValue({ status: 500 })
    await state.loadDetail()
    expect(showError).toHaveBeenCalledOnce()
    expect(state.detail.value?.messages?.[0].content).toBe('之前的消息')
    expect(state.detailUnavailable.value).toBe(false)
    wrapper.unmount()
  })
  it('清理完成后返回删除数量并刷新列表', async () => {
    const { state, wrapper } = setup()
    await flushPromises()
    api.cleanup.mockResolvedValue({ deleted: 2 })
    expect(await state.cleanupEnded()).toBe(2)
    expect(api.list).toHaveBeenCalledTimes(2)
    expect(state.busy.value).toBe(false)
    wrapper.unmount()
  })
})
