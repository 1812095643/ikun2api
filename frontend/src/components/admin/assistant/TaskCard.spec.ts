import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { applyEvent, assistant, type Receipt, type Snapshot, type Task, type TaskStep } from '@/api/admin/assistant'
import TaskCard from './TaskCard.vue'

enableAutoUnmount(afterEach)
afterEach(() => vi.restoreAllMocks())
const agent = 'meijiaoyang'
const task = (state = 'running'): Task => ({
  id: 'one', conversation_id: 'room', created_at_ms: 1000,
  runs: [{ agent, state, phase: '', updated_at_ms: 66000 }]
})
const note: TaskStep = { task_id: 'one', agent, seq: 3, kind: 'note', text: '先核对 **用量**。', created_at_ms: 1200 }
const receipt: Receipt = { invocation_id: 'call', task_id: 'one', tool: 'admin_usage_stats', agent, duration_ms: 79, ok: true,
  parameters: { query: { user_id: 27 } }, result: { total_tokens: 8123 }, automatic: true }
const messages = [{ task_id: 'one', pos: 1, created_at_ms: 1000, text: '他今天用了多少？' }]
function render(item: Task) {
  return mount(TaskCard, {
    props: { task: item, messages, busy: '', reading: new Set<string>(), enabled: true },
    global: { plugins: [createPinia(), createI18n({ legacy: false, locale: 'zh' })], stubs: { RouterLink: true } }
  })
}

describe('助理多轮任务', () => {
  it('在原任务中选择入账方式，选择不是授权执行', async () => {
    const pending = task('waiting_input')
    const run = pending.runs[0]
    run.phase = 'credit_choice'
    run.question = '给用户 #8 增加 $100，按哪种方式入账？'
    run.question_options = ['赠送', '充值', '跑付']
    const card = render(pending)
    const options = card.findAll('.choices button')
    expect(options.map(b => b.text().replace(/\s/g, ''))).toEqual(run.question_options)
    expect(card.find('input').exists()).toBe(false)
    await options[2].trigger('click')
    expect(card.emitted('resume')).toEqual([[run, '跑付']])
    expect(card.emitted('decide')).toBeUndefined()
  })
  it('将流式说明和工具按序保留，完成后只展示 Markdown 结论，展开能查到每次调用', async () => {
    const room: Snapshot = { conversation: { id: 'room', title: '', updated_at_ms: 1000, seq: 1 }, tasks: [task()], messages: [...messages] }
    applyEvent(room, 2, { event: 'reply_delta', data: { task_id: 'one', agent, text: note.text! } })
    applyEvent(room, 3, { event: 'step', data: note })
    applyEvent(room, 4, { event: 'tool', data: receipt })
    applyEvent(room, 4, { event: 'tool', data: receipt })
    applyEvent(room, 5, { event: 'task', data: task('queued') })
    applyEvent(room, 6, { event: 'tool', data: { ...receipt, invocation_id: 'next', tool: 'admin_dashboard_stats' } })
    const card = render(room.tasks[0])
    expect(card.findAll('.note')).toHaveLength(1)
    expect(card.get('.note strong').text()).toBe('用量')
    expect(card.findAll('.tool-call')).toHaveLength(2)
    expect(card.get('.tool-group > summary').text()).toContain('已调用 2 个工具')
    applyEvent(room, 7, { event: 'message', data: { task_id: 'one', pos: 2, agent, created_at_ms: 66000,
      text: '**今日用量**\n\n| 指标 | 数量 |\n| --- | --- |\n| Token | 8123 |\n\n- 查询完成\n\n<img src=x> [点击](https://example.test)' } })
    applyEvent(room, 8, { event: 'task', data: task('completed') })
    await card.setProps({ task: room.tasks[0], messages: room.messages })
    const toggle = card.get('.process-toggle')
    expect(toggle.text()).toContain('用时 1分 5秒')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(card.find('.steps').exists()).toBe(false)
    expect(card.get('.chat-answer strong').text()).toBe('今日用量')
    expect(card.get('.chat-answer table').text()).toContain('8123')
    expect(card.get('.chat-answer li').text()).toBe('查询完成')
    expect(card.find('.chat-answer img, .chat-answer a').exists()).toBe(false)
    await toggle.trigger('click')
    expect(card.get('.steps').text().indexOf('先核对')).toBeLessThan(card.get('.steps').text().indexOf('admin_usage_stats'))
    await card.get('.tool-call > summary').trigger('click')
    expect(card.get('.receipt').text()).toContain('完全访问')
    expect(card.get('.receipt').text()).toContain('user_id')
    expect(card.get('.receipt').text()).toContain('8123')
    await toggle.trigger('click')
    expect(card.find('.steps').exists()).toBe(false)
  })
  it('重开会话按需加载过程，历史审批不显示为可执行卡片', async () => {
    const page = vi.spyOn(assistant, 'steps').mockResolvedValueOnce({ items: [note], more: true })
      .mockResolvedValueOnce({ items: [{ ...note, seq: 1, kind: 'phase', text: '开始处理' }], more: false })
    const past = task('completed')
    past.history_seq = 3
    past.runs[0].approval = { title: '先前审批', tool: 'admin_usage_list', id: 'old', step_up: false, expires_at_ms: 5000, preview: {} }
    const card = render(past)
    expect(page).not.toHaveBeenCalled()
    expect(card.find('.review').exists()).toBe(false)
    await card.get('.process-toggle').trigger('click')
    await flushPromises()
    expect(page).toHaveBeenCalledWith('one', 4)
    await card.get('.older').trigger('click')
    await flushPromises()
    expect(page).toHaveBeenLastCalledWith('one', 3)
    expect(card.findAll('.line').map(row => row.text())).toEqual(['开始处理', '先核对 用量。'])
  })
})
