import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import type { Group, PublicSettings } from '@/types'
import { useAppStore } from '@/stores/app'
import dashboard from '@/i18n/locales/zh/dashboard'
import KeyGroupCatalogDrawer from '../KeyGroupCatalogDrawer.vue'

const { getWorkspaceModels } = vi.hoisted(() => ({ getWorkspaceModels: vi.fn().mockResolvedValue({ groups: [] }) }))
const chatCatalog = vi.hoisted(() => vi.fn().mockResolvedValue({ offers: [] }))
vi.mock('@/api/chat', () => ({ chatCatalog }))
vi.mock('@/api/modelPlaza', () => ({ getWorkspaceModels }))

function group(id: number, name: string, platform: Group['platform'], rate: number, extra: Partial<Group> = {}) {
  return { id, name, platform, rate_multiplier: rate, ...extra } as Group
}

function render(groups: Group[], userRates: Record<number, number> = {}) {
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...dashboard, common: { refresh: '刷新' } } } })
  return mount(KeyGroupCatalogDrawer, {
    props: { groups, userRates, loading: false, failed: false, ratesFailed: false },
    global: { plugins: [i18n, createPinia()], stubs: { RouterLink: true, ADrawer: { template: '<div><slot /></div>' } } },
  })
}

describe('KeyGroupCatalogDrawer', () => {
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
      expect(wrapper.find('router-link-stub').exists()).toBe(true)
      app.cachedPublicSettings.web_chat_enabled = false
      await flushPromises()
      expect(wrapper.find('router-link-stub').exists()).toBe(false)
      expect(chatCatalog).toHaveBeenCalledOnce()
    } finally {
      wrapper.unmount()
    }
  })

  it('按分组隔离可用模型，支持展开和搜索折叠项', async () => {
    getWorkspaceModels.mockResolvedValueOnce({ groups: [
      { id: 1, models: ['a', 'b', 'c', 'model-d', 'model-d'].map(name => ({ name })) },
      { id: 2, models: [{ name: 'restricted-model' }] },
    ] })
    const wrapper = render([group(1, '线路一', 'deepseek', 1), group(3, '线路三', 'deepseek', 1)])
    await flushPromises()
    const rows = wrapper.findAll('.group-catalog-entry')
    const firstGroup = rows.find(row => row.get('.group-catalog-name').text() === '线路一')!
    expect(firstGroup.findAll('code')).toHaveLength(3)
    expect(rows.find(row => row.get('.group-catalog-name').text() === '线路三')?.text()).toContain('暂无可用模型')
    expect(wrapper.text()).not.toContain('restricted-model')
    await firstGroup.get('.group-catalog-models button').trigger('click')
    expect(firstGroup.findAll('code').map(model => model.text())).toEqual(['a', 'b', 'c', 'model-d'])
    await wrapper.get('input').setValue('MODEL-D')
    expect(wrapper.findAll('.group-catalog-entry')).toHaveLength(1)
    expect(wrapper.get('code.is-match').text()).toBe('model-d')
    await wrapper.get('input').setValue('restricted-model')
    expect(wrapper.find('.group-catalog-entry').exists()).toBe(false)
    wrapper.unmount()
  })

  it('按厂商分区，个人倍率（含零倍率）优先排序，并可用厂商或说明搜索', async () => {
    const wrapper = render([
      group(1, '标准线路', 'openai', 0.5),
      group(2, '专享线路', 'openai_bps', 2),
      group(3, '其他标准线路', 'openai', 1),
      group(4, 'Gemini 线路', 'gemini', 0.3, { description: '低延迟' }),
    ], { 2: 0 })
    const [openai, gemini] = wrapper.findAll('.ant-collapse-item')
    expect(openai.get('h3').text()).toContain('OpenAI')
    expect(openai.findAll('.group-catalog-name').map(row => row.text())).toEqual(['专享线路', '标准线路', '其他标准线路'])
    expect(openai.get('li').text()).toContain('0×')
    expect(gemini.get('h3').text()).toContain('Gemini')

    await wrapper.get('input').setValue('openai')
    expect(wrapper.findAll('.ant-collapse-item')).toHaveLength(1)
    expect(wrapper.findAll('.group-catalog-entry')).toHaveLength(3)
    await wrapper.get('input').setValue('低延迟')
    expect(wrapper.findAll('.group-catalog-entry')).toHaveLength(1)
    expect(wrapper.get('li').text()).toContain('Gemini 线路')

    await wrapper.get('input').setValue('')
    await wrapper.setProps({ ratesFailed: true })
    expect(wrapper.findAll('.ant-collapse-item')[0].findAll('.group-catalog-name').map(row => row.text())).toEqual(['标准线路', '其他标准线路', '专享线路'])
    wrapper.unmount()
  })

  it('点击厂商整组折叠，搜索时展开匹配的分组', async () => {
    const wrapper = render([group(1, '低倍率', 'deepseek', 0.25), group(2, '标准', 'deepseek', 1)])
    const header = wrapper.get('.ant-collapse-header')
    expect(header.attributes('aria-expanded')).toBe('true')
    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('false')
    await wrapper.get('input').setValue('低倍率')
    expect(wrapper.get('.ant-collapse-header').attributes('aria-expanded')).toBe('true')
    expect(wrapper.findAll('.group-catalog-entry')).toHaveLength(1)
    wrapper.unmount()
  })

  it('明确说明外接条件，且只列出实际配置的分组限制', () => {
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
    const [open, code, bridge, combined] = wrapper.findAll('.group-catalog-entry').map(row => row.text())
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
