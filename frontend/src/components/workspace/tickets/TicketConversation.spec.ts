import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import TicketConversation from './TicketConversation.vue'
import type { Ticket } from '@/api/workspace'

const message = { id: 1, content: 'message', kind: 'message', author_role: 'user', author_name: '用户', author_id: 1, event_type: '', created_at: '2026-11-11T10:00:00Z', images: [] }
const ticket = { id: 1, subject: '工单测试', status: 'open', origin: 'user', messages: [message] } as unknown as Ticket
function setup() { return mount(TicketConversation, { props: { ticket: structuredClone(ticket), admin: true, busy: false, submit: vi.fn() }, global: { stubs: { TicketComposer: true, TicketAttachment: true, Icon: true } } }) }
describe('工单滚动位置', () => {
  it('相同内容轮询时不重设滚动位置', async () => {
    const wrapper = setup()
    await flushPromises()
    const el = wrapper.get('.conversation-messages').element as HTMLElement
    Object.defineProperties(el, { scrollHeight: { value: 600, configurable: true }, clientHeight: { value: 500, configurable: true } })
    el.scrollTop = 90
    await wrapper.setProps({ ticket: structuredClone(ticket) })
    await flushPromises()
    expect(el.scrollTop).toBe(90)
    wrapper.unmount()
  })
  it('正在阅读历史消息时有新消息也保留位置，接近底部才跟随', async () => {
    const wrapper = setup()
    await flushPromises()
    const el = wrapper.get('.conversation-messages').element as HTMLElement
    Object.defineProperties(el, { scrollHeight: { value: 1000, configurable: true }, clientHeight: { value: 500, configurable: true } })
    el.scrollTop = 20
    const next = { ...ticket, messages: [message, { ...message, id: 2 }] }
    await wrapper.setProps({ ticket: next })
    await flushPromises()
    expect(el.scrollTop).toBe(20)
    el.scrollTop = 480
    await wrapper.setProps({ ticket: { ...next, messages: [...next.messages, { ...message, id: 3 }] } })
    await flushPromises()
    expect(el.scrollTop).toBe(1000)
    wrapper.unmount()
  })
})

describe('工单身份布局', () => {
  it('将编号和标题合并，并只把当前登录人发出的消息靠右显示', () => {
    const messages = [
      message,
      { ...message, id: 2, author_role: 'admin', author_id: 7, author_name: '管理员 A' },
      { ...message, id: 3, author_role: 'admin', author_id: 2, author_name: '管理员 B' },
    ]
    const wrapper = mount(TicketConversation, {
      props: { ticket: { ...ticket, messages }, admin: true, busy: false, viewerId: 2, submit: vi.fn() },
      global: { stubs: { TicketComposer: true, TicketAttachment: true } },
    })

    expect(wrapper.get('.ikun-ticket-conversation-heading h2').text()).toBe('#1 工单测试')
    expect(wrapper.findAll('.ikun-ticket-message.is-own')).toHaveLength(1)
    expect(wrapper.findAll('.ikun-ticket-message').map(row => row.classes().includes('is-own')))
      .toEqual([false, false, true])
    wrapper.unmount()
  })
})

describe('工单坐席作者', () => {
  it('用户能看到历史坐席的身份，不会获得管理员审稿入口', () => {
    const messages = [
      message,
      { ...message, id: 2, author_role: 'ai_agent', author_id: 0, author_agent_id: 'zhengxiatou', author_display_name: '旧站点坐席' },
      { ...message, id: 3, author_role: 'admin', author_id: 7, author_display_name: '支持团队' }
    ]
    const wrapper = mount(TicketConversation, {
      props: { ticket: { ...ticket, messages }, admin: false, busy: false, viewerId: 1, submit: vi.fn() },
      global: { stubs: { TicketComposer: true, TicketAttachment: true } }
    })
    expect(wrapper.text()).toContain('旧站点坐席')
    expect(wrapper.text()).toContain('AI 坐席')
    expect(wrapper.text()).toContain('支持团队')
    expect(wrapper.findAll('.ikun-ticket-message.is-own')).toHaveLength(1)
    expect(wrapper.find('.seat-bar').exists()).toBe(false)
    wrapper.unmount()
  })
})
