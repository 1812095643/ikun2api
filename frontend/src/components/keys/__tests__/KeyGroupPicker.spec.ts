import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import type { Group, PublicSettings } from '@/types'
import { useAppStore } from '@/stores/app'
import dashboard from '@/i18n/locales/zh/dashboard'
import KeyGroupPicker from '../KeyGroupPicker.vue'

const { getWorkspaceModels } = vi.hoisted(() => ({ getWorkspaceModels: vi.fn().mockResolvedValue({ groups: [] }) }))
const getKeyRecommendations = vi.hoisted(() => vi.fn().mockResolvedValue([]))
vi.mock('@/api/groups', () => ({ getKeyRecommendations }))
const chatCatalog = vi.hoisted(() => vi.fn().mockResolvedValue({ offers: [] }))
vi.mock('@/api/chat', () => ({ chatCatalog }))
vi.mock('@/api/modelPlaza', () => ({ getWorkspaceModels }))

function group(id: number, name: string, platform: Group['platform'], rate: number, extra: Partial<Group> = {}) {
  return { id, name, platform, rate_multiplier: rate, ...extra } as Group
}

function render(groups: Group[], userRates: Record<number, number> = {}) {
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...dashboard, common: { refresh: '刷新' } } } })
  return mount(KeyGroupPicker, {
    props: { groups, userRates, value: null, loading: false, failed: false, ratesFailed: false },
    global: { plugins: [i18n, createPinia()], stubs: { RouterLink: true } },
  })
}

describe('KeyGroupPicker', () => {
  it('网页对话关闭后撤下试聊链接，菜单设置不能绕过开关', async () => {
    chatCatalog.mockClear()
    getWorkspaceModels.mockResolvedValueOnce({ groups: [{ id: 1, models: [{ name: 'deepseek-chat' }] }] })
    const wrapper = render([group(1, '线路一', 'deepseek', 1)])
    const app = useAppStore()
    try {
      await flushPromises()
      expect(chatCatalog).not.toHaveBeenCalled()
      chatCatalog.mockResolvedValueOnce({ offers: [{ group: { id: 1 }, model: { name: 'deepseek-chat' } }] })
      app.cachedPublicSettings = { web_chat_enabled: true, menu_visibility: { '/chat': true } } as PublicSettings
      await flushPromises()
      expect(wrapper.find('li router-link-stub').exists()).toBe(true)
      app.cachedPublicSettings.web_chat_enabled = false
      await flushPromises()
      expect(wrapper.find('li router-link-stub').exists()).toBe(false)
      expect(chatCatalog).toHaveBeenCalledOnce()
    } finally {
      wrapper.unmount()
    }
  })

  it('按分组隔离可用模型，按模型搜索和查看详情', async () => {
    getWorkspaceModels.mockResolvedValueOnce({ groups: [
      { id: 1, models: ['a', 'b', 'c', 'model-d', 'model-d'].map(name => ({ name })) },
      { id: 2, models: [{ name: 'restricted-model' }] },
    ] })
    const wrapper = render([group(1, '线路一', 'deepseek', 1), group(3, '线路三', 'deepseek', 1)])
    await flushPromises()
    await wrapper.setProps({ value: 1 })
    expect(wrapper.findAll('code')).toHaveLength(4)
    expect(wrapper.text()).not.toContain('restricted-model')
    await wrapper.setProps({ value: 3 })
    expect(wrapper.get('.group-detail').text()).toContain('暂无可用模型')
    await wrapper.get('input').setValue('MODEL-D')
    expect(wrapper.findAll('[data-catalog-group]')).toHaveLength(1)
    expect(wrapper.get('.is-match code').text()).toBe('model-d')
    await wrapper.get('input').setValue('restricted-model')
    expect(wrapper.find('[data-catalog-group]').exists()).toBe(false)
    expect(wrapper.find('.group-detail').exists()).toBe(false)
    wrapper.unmount()
  })

  it('按厂商分区，个人倍率（含零倍率）优先排序，并可用厂商或说明搜索', async () => {
    const wrapper = render([
      group(1, '标准线路', 'openai', 0.5),
      group(2, '专享线路', 'openai_bps', 2),
      group(3, '其他标准线路', 'openai', 1),
      group(4, 'Gemini 线路', 'gemini', 0.3, { description: '低延迟' }),
    ], { 2: 0 })
    const names = () => wrapper.findAll('.picker-name').map(row => row.text())
    expect(wrapper.findAll('[data-vendor]')).toHaveLength(2)
    await wrapper.get('[data-vendor="openai"]').trigger('click')
    expect(names()).toEqual(['专享线路', '标准线路', '其他标准线路'])
    expect(wrapper.get('.picker-row').text()).toContain('0×')
    await wrapper.get('input').setValue('低延迟')
    expect(names()).toEqual(['Gemini 线路'])
    await wrapper.get('input').setValue('openai')
    expect(names()).toHaveLength(3)
    await wrapper.setProps({ ratesFailed: true })
    expect(names()).toEqual(['标准线路', '其他标准线路', '专享线路'])
    expect(wrapper.find('.key-tag').exists()).toBe(false)
    wrapper.unmount()
  })

  it('按站长顺序选中首个可绑定组，模型列表只显示名称', async () => {
    getKeyRecommendations.mockResolvedValueOnce([
      { label: '体验区', description: '先试用再选择', enabled: true, color: '#88aa55', group_ids: [4, 3, 1, 2] },
      { label: '不可用', enabled: true, group_ids: [4] },
      { label: '暂停展示', enabled: false, group_ids: [2] },
    ])
    getWorkspaceModels.mockResolvedValueOnce({ groups: [
      { id: 1, models: [{ name: 'gpt-codex' }] },
      { id: 2, models: [{ name: 'deepseek-chat' }] },
      { id: 3, models: [
        { name: 'gpt-image', pricing: { billing_mode: 'image', per_request_price: 0.2 } },
        { name: 'claude-fable-5', pricing: { billing_mode: 'token', input_price: 10e-6, output_price: 50e-6 } },
      ],
        image_rate_independent: true, image_rate_multiplier: 0.5 },
      { id: 4, models: [{ name: 'codex-exclusive' }] },
    ] })
    const wrapper = render([
      group(1, '编程', 'openai', 1), group(2, '按量', 'deepseek', 2),
      group(3, '绘画', 'gemini', 0.05, { allow_image_generation: true }),
    ], { 2: 0, 3: 1 })
    await flushPromises()
    await wrapper.get('input').setValue('无结果')
    expect(wrapper.findAll('.key-tag').map(el => el.text())).toEqual(['体验区'])
    await wrapper.get('.key-tag').trigger('click')
    expect(wrapper.emitted('change')?.at(-1)).toEqual([3])
    await wrapper.setProps({ value: 3 })
    expect(wrapper.get('input').element.value).toBe('')
    expect(wrapper.get('.picker-note').text()).toContain('先试用再选择')
    expect(wrapper.findAll('.picker-name').map(el => el.text())).toEqual(['绘画', '编程', '按量'])
    expect(wrapper.get('[data-catalog-group].is-selected').attributes('data-catalog-group')).toBe('3')
    expect(wrapper.findAll('.group-detail li').map(row => row.text())).toEqual(['gpt-image', 'claude-fable-5'])
    expect(wrapper.text()).not.toContain('codex-exclusive')
    wrapper.unmount()
  })

  it('未设置推荐或推荐不可用时不显示默认标签，仍可使用搜索和选组', async () => {
    for (const unavailable of [false, true]) {
      if (unavailable) getKeyRecommendations.mockRejectedValueOnce(new Error('offline'))
      getWorkspaceModels.mockResolvedValueOnce({ groups: [{ id: 1, models: [{ name: 'gpt-codex' }] }] })
      const wrapper = render([group(1, '文本', 'openai', 0.1)])
      await flushPromises()
      expect(wrapper.find('.key-tag').exists()).toBe(false)
      await wrapper.get('input').setValue('codex')
      expect(wrapper.get('.picker-name').text()).toBe('文本')
      wrapper.unmount()
    }
  })

  it('明确说明外接条件，且只列出实际配置的分组限制', async () => {
    const wrapper = render([
      group(1, '开放', 'anthropic', 0.2),
      group(2, '仅官方', 'anthropic', 0.5, { claude_code_only: true }),
      group(3, '仅桥接', 'anthropic', 0.7, { bridge_required: true }),
      group(4, '桥接及官方', 'anthropic', 1, {
        bridge_required: true,
        claude_code_only: true,
        allow_claude_desktop: true,
        fallback_group_id: 1,
        rpm_limit: 120,
        monthly_limit_usd: 35,
      }),
    ])
    const descriptions = []
    for (const id of [1, 2, 3, 4]) {
      await wrapper.setProps({ value: id })
      descriptions.push(wrapper.get('.group-detail').text())
    }
    const [open, code, bridge, combined] = descriptions
    expect(open).toContain('可外接')
    expect(open).toContain('无分组上限')
    expect(code).toContain('仅限 Claude Code')
    expect(code).not.toContain('Desktop')
    expect(bridge).toContain('仅限 IKUN Bridge')
    expect(bridge).not.toContain('可外接')
    expect(combined).toContain('仅限 IKUN Bridge')
    expect(combined).toContain('仅限 Claude Code / Desktop')
    expect(combined).toContain('其他客户端转备用分组')
    expect(combined).toContain('120 次/分钟')
    expect(combined).toContain('月限额')
    expect(combined).toContain('35.00')
    expect(combined).not.toContain('日限额')
    wrapper.unmount()
  })
})
