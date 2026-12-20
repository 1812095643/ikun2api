import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { LotteryActivity, LotteryPreview } from '@/api/lottery'
import LotteryEditor from '../LotteryEditor.vue'

const previewAPI = vi.hoisted(() => vi.fn())
vi.mock('@/api/lottery', async () => {
  const actual = await vi.importActual<typeof import('@/api/lottery')>('@/api/lottery')
  return { ...actual, lotteryAPI: { ...actual.lotteryAPI, preview: previewAPI } }
})

const wrappers: Array<{ unmount: () => void }> = []
function setup(activity: LotteryActivity | null = null) {
  const wrapper = mount(LotteryEditor, {
    props: { activity, busy: false, error: '' },
    global: {
      stubs: {
        BusinessDrawer: {
          props: ['title', 'busy'],
          emits: ['close'],
          template: '<div><h2>{{ title }}</h2><button :disabled="busy" @click="$emit(\'close\')">关闭抽屉</button><slot/><slot name="footer"/></div>',
        },
        AModal: {
          props: ['open', 'okText', 'cancelText'],
          emits: ['ok', 'cancel'],
          template: '<div v-if="open" role="dialog"><slot/><button @click="$emit(\'ok\')">{{ okText }}</button><button @click="$emit(\'cancel\')">{{ cancelText }}</button></div>',
        },
      },
    },
  })
  wrappers.push(wrapper)
  return {
    wrapper,
    button: (text: string) => wrapper.findAll('button').find(item => item.text().replace(/\s/g, '') === text)!,
    setTitle: () => wrapper.get('#lottery-title').setValue('周末抽奖'),
  }
}

beforeEach(() => {
  previewAPI.mockReset()
  previewAPI.mockResolvedValue({ eligible_count: 20, prize_count: 6, prize_total: '15' })
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('抽奖设置抽屉', () => {
  it('一个表单显示全部分区，空名称不能保存或请求发布核对', async () => {
    const { wrapper, button } = setup()
    for (const title of ['基本信息', '报名与开奖', '奖项设置', '参与条件']) expect(wrapper.text()).toContain(title)
    await button('保存草稿').trigger('click')
    await button('核对并发布').trigger('click')
    expect(previewAPI).not.toHaveBeenCalled()
    expect(wrapper.emitted('save')).toBeUndefined()
  })

  it('发布使用服务端核对结果，确认后才保存并发布', async () => {
    const { wrapper, button, setTitle } = setup()
    await setTitle()
    await button('核对并发布').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="dialog"]').text()).toContain('总奖额$15')
    expect(wrapper.emitted('save')).toBeUndefined()
    await button('确认发布').trigger('click')
    expect(wrapper.emitted('save')?.[0]).toEqual([expect.objectContaining({ title: '周末抽奖' }), true])
  })

  it('不接受请求过程中改过规则的旧预览', async () => {
    let resolve!: (value: LotteryPreview) => void
    previewAPI.mockImplementation(() => new Promise(done => { resolve = done }))
    const { wrapper, button, setTitle } = setup()
    await setTitle()
    await button('核对并发布').trigger('click')
    await wrapper.get('[aria-label="一等奖金额"]').setValue('30')
    resolve({ eligible_count: 20, prize_count: 6, prize_total: '15' })
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.emitted('save')).toBeUndefined()
  })

  it('保存草稿将北京时间转为接口时间，金额精度保留原值', async () => {
    const { wrapper, button, setTitle } = setup()
    await setTitle()
    await wrapper.get('#lottery-start').setValue('2026-10-26T10:00')
    await wrapper.get('#lottery-draw').setValue('2026-10-27T10:00')
    await wrapper.get('[aria-label="一等奖金额"]').setValue('0.00000001')
    await button('保存草稿').trigger('click')
    expect(wrapper.emitted('save')?.[0]).toEqual([
      expect.objectContaining({
        title: '周末抽奖', conditions: [],
        prizes: expect.arrayContaining([{ key: 'first', amount: '0.00000001', count: 1 }]),
        start_at: '2026-10-26T02:00:00.000Z', draw_at: '2026-10-27T02:00:00.000Z',
      }),
      false,
    ])
  })

  it('提交期间禁止关闭或重复提交，保留后端提示', async () => {
    const { wrapper, button, setTitle } = setup()
    await setTitle()
    await wrapper.setProps({ busy: true, error: '请检查开奖人数' })
    await wrapper.get('form').trigger('submit')
    expect(button('关闭').attributes('disabled')).toBeDefined()
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(wrapper.get('[role="alert"]').text()).toBe('请检查开奖人数')
  })

  it('已有报名时锁定开始时间，确认后保留原始秒数', async () => {
    const activity = {
      id: 7, status: 'open', entry_count: 56, revision: 'revision-1',
      spec: {
        title: '进行中的抽奖', description: '', business_date: '2026-11-10', match: 'all', conditions: [],
        prizes: [{ key: 'first', amount: '10', count: 1 }], draw_mode: 'either', capacity: 116,
        start_at: '2026-11-10T00:00:39.123Z', draw_at: '2026-11-10T10:00:00Z',
      },
    } as LotteryActivity
    const { wrapper, button } = setup(activity)
    expect(wrapper.get('#lottery-start').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[aria-label="一等奖金额"]').attributes('min')).toBe('10')
    await wrapper.get('#lottery-draw').setValue('2026-11-10T19:30')
    await button('保存修改').trigger('click')
    expect(wrapper.emitted('save')).toBeUndefined()
    await button('确认保存').trigger('click')
    expect(wrapper.emitted('save')?.[0]).toEqual([expect.objectContaining({
      draw_mode: 'either', start_at: '2026-11-10T00:00:39.123Z', draw_at: '2026-11-10T11:30:00.000Z',
      capacity: 116, title: '进行中的抽奖',
    }), false])
  })
})
