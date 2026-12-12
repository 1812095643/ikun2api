import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { ApiKey } from '@/types'
import KeyAgentGuide from '../KeyAgentGuide.vue'

const { fetchModels, copy } = vi.hoisted(() => ({ fetchModels: vi.fn(), copy: vi.fn() }))
vi.mock('@/api/ccswitch', () => ({ fetchCcSwitchModels: fetchModels }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ locale: { value: 'zh' }, t: (key: string) => key }),
}))

const key = (extra = {}) => ({
  id: 1, name: '预览密钥', key: 'sk-guide-only-fixture', status: 'inactive',
  group: { id: 7, name: '预览分组', platform: 'gemini', ...extra },
}) as ApiKey

const SelectStub = {
  name: 'ASelect', props: ['value', 'options', 'disabled'], emits: ['update:value'],
  template: `<select :value="value" :disabled="disabled" @change="$emit('update:value', $event.target.value)">
    <template v-for="item in options" :key="item.value || item.label">
      <optgroup v-if="item.options" :label="item.label"><option v-for="option in item.options" :key="option.value" :value="option.value">{{option.label}}</option></optgroup>
      <option v-else :value="item.value">{{item.label}}</option>
    </template>
  </select>`,
}
const AutoCompleteStub = {
  name: 'AAutoComplete', props: ['value', 'options'], emits: ['update:value'],
  template: '<input :value="value" @input="$emit(\'update:value\', $event.target.value)" />',
}
const wrappers: ReturnType<typeof mount>[] = []
function render(apiKey = key(), allowImport = true) {
  const wrapper = mount(KeyAgentGuide, {
    props: { apiKey, baseUrl: 'https://gateway.example/v1', allowImport },
    global: { stubs: { ASelect: SelectStub, AAutoComplete: AutoCompleteStub, UseKeyModal: true } },
  })
  wrappers.push(wrapper)
  return wrapper
}

beforeEach(() => { vi.clearAllMocks(); fetchModels.mockResolvedValue(['live-model-id']) })
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()) })

describe('密钥接入指南', () => {
  it('覆盖终端、编辑器、桌面和手机客户端，并复用当前分组的手动配置', async () => {
    const wrapper = render()
    const names = wrapper.findAll('[data-test="guide-client"] option').map(option => option.text())
    expect(names).toEqual(expect.arrayContaining(['Gemini CLI', 'Codex CLI', 'Cursor', 'Cline', 'OpenClaw', 'Chatbox', 'Kelivo', 'RikkaHub', 'Cherry Studio Mobile']))
    expect(names).not.toContain('Claude Code')
    expect(wrapper.findComponent({ name: 'UseKeyModal' }).props('client')).toBe('gemini')
    await wrapper.get('[data-test="guide-client"]').setValue('codex')
    expect(wrapper.findComponent({ name: 'UseKeyModal' }).props('client')).toBe('codex')
  })

  it('合并后仍能选择原有的 Codex WebSocket 和 System One 配置', async () => {
    const openai = render(key({ platform: 'openai' }))
    expect(openai.findComponent({ name: 'UseKeyModal' }).props('client')).toBe('codex')
    await openai.get('[data-test="guide-client"]').setValue('codex-ws')
    expect(openai.findComponent({ name: 'UseKeyModal' }).props('client')).toBe('codex-ws')

    const typesafe = render(key({ platform: 'typesafe' }))
    expect(typesafe.findComponent({ name: 'UseKeyModal' }).props('client')).toBe('systemone')
  })

  it('区分手机 Gemini 的地址规则，并使用当前密钥返回的模型', async () => {
    const wrapper = render()
    await wrapper.get('[data-test="guide-client"]').setValue('chatbox')
    await flushPromises()
    const address = () => wrapper.findAll('.keys-agent-fields code')[1].text()
    expect(address()).toBe('https://gateway.example')
    expect(wrapper.get<HTMLInputElement>('#guide-model').element.value).toBe('live-model-id')
    expect(wrapper.text()).not.toContain('sk-guide-only-fixture')
    await wrapper.get('[data-test="guide-client"]').setValue('kelivo')
    expect(address()).toBe('https://gateway.example/v1beta')
    await wrapper.get('[data-test="guide-format"]').setValue('openai_chat')
    expect(address()).toBe('https://gateway.example/v1')
  })

  it('按 Anthropic 原生入口保留 Antigravity 路由，复制时提供完整密钥', async () => {
    const wrapper = render(key({ platform: 'antigravity' }))
    await wrapper.get('[data-test="guide-client"]').setValue('cline')
    await flushPromises()
    await wrapper.get('[data-test="guide-format"]').setValue('anthropic')
    expect(wrapper.findAll('.keys-agent-fields code')[1].text()).toBe('https://gateway.example/antigravity')
    await wrapper.findAll('.keys-agent-fields button')[1].trigger('click')
    expect(copy).toHaveBeenCalledWith('sk-guide-only-fixture', 'keys.copied')
  })

  it('受限分组展示接入限制并停止读取聊天客户端模型目录', async () => {
    const wrapper = render(key({ platform: 'anthropic', claude_code_only: true }))
    await wrapper.get('[data-test="guide-client"]').setValue('chatbox')
    await flushPromises()
    expect(wrapper.text()).toContain('keys.access.guide.unavailable')
    expect(wrapper.find('.keys-agent-fields').exists()).toBe(false)
    expect(fetchModels).not.toHaveBeenCalled()
  })

  it('按选中的 Agent 跳转一键导入，隐藏导入时提供手动配置', async () => {
    const wrapper = render()
    await wrapper.get('[data-test="guide-client"]').setValue('openclaw')
    const button = wrapper.findAll('button').find(item => item.text() === 'keys.access.guide.openImport')!
    await button.trigger('click')
    expect(wrapper.emitted('import')).toEqual([['openclaw']])
    await wrapper.setProps({ allowImport: false })
    await flushPromises()
    expect(wrapper.text()).toContain('keys.access.guide.manualImportStep')
    expect(wrapper.find('.keys-agent-fields').exists()).toBe(true)
    expect(wrapper.findAll('button').some(item => item.text() === 'keys.access.guide.openImport')).toBe(false)
  })

  it('切换密钥时取消旧目录请求，忽略迟到的模型结果', async () => {
    let finishOld!: (value: string[]) => void
    fetchModels.mockImplementationOnce(() => new Promise<string[]>(resolve => { finishOld = resolve }))
    const wrapper = render()
    await wrapper.get('[data-test="guide-client"]').setValue('chatbox')
    const oldSignal = fetchModels.mock.calls[0][3] as AbortSignal
    await wrapper.setProps({ apiKey: { ...key(), id: 2, key: 'sk-guide-second' } })
    await wrapper.get('[data-test="guide-client"]').setValue('chatbox')
    await flushPromises()
    finishOld(['old-key-model'])
    await flushPromises()
    expect(oldSignal.aborted).toBe(true)
    expect(wrapper.get<HTMLInputElement>('#guide-model').element.value).toBe('live-model-id')
    expect(wrapper.findComponent({ name: 'AAutoComplete' }).props('options')).toEqual([{ value: 'live-model-id', label: 'live-model-id' }])
  })

  it.each(['claude-code', 'codex', 'gemini-cli', 'opencode', 'claude-vscode', 'codex-vscode',
    'claude-desktop', 'openclaw', 'hermes', 'pi', 'antigravity', 'cline'])('为 %s 提供 Magpie 步骤和直达入口', async clientId => {
    const wrapper = render(key({ platform: 'antigravity' }))
    await wrapper.get('[data-test="guide-client"]').setValue(clientId)
    const methods = wrapper.findComponent({ name: 'ASegmented' })
    expect(methods.props('options')).toEqual(expect.arrayContaining([{ value: 'magpie', label: 'Magpie' }]))
    methods.vm.$emit('update:value', 'magpie')
    await flushPromises()
    expect(wrapper.text()).toContain('keys.access.guide.magpieImport')
    expect(wrapper.find('.keys-agent-fields').exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'UseKeyModal' }).exists()).toBe(false)
    await wrapper.get('[data-test="guide-magpie-import"]').trigger('click')
    expect(wrapper.emitted('magpie')).toHaveLength(1)
  })

  it('Grok Build 支持 Magpie，切换到手动配置后仍复用原入口', async () => {
    const wrapper = render(key({ platform: 'grok' }))
    const methods = wrapper.findComponent({ name: 'ASegmented' })
    methods.vm.$emit('update:value', 'magpie')
    await flushPromises()
    await wrapper.get('[data-test="guide-magpie-import"]').trigger('click')
    expect(wrapper.emitted('magpie')).toHaveLength(1)
    methods.vm.$emit('update:value', 'manual')
    await flushPromises()
    expect(wrapper.findComponent({ name: 'UseKeyModal' }).props('client')).toBe('grok')
  })

  it('限制分组、桥接及管理员隐藏导入时均不提供 Magpie 入口', () => {
    for (const extra of [
      { platform: 'anthropic', claude_code_only: true },
      { platform: 'openai', bridge_required: true },
      { platform: 'openai_bps' },
      { platform: 'typesafe' },
    ]) {
      const wrapper = render(key(extra))
      const methods = wrapper.findComponent({ name: 'ASegmented' })
      if (methods.exists()) expect(methods.props('options')).not.toContainEqual({ value: 'magpie', label: 'Magpie' })
      expect(wrapper.find('[data-test="guide-magpie-import"]').exists()).toBe(false)
    }
    const hidden = render(key(), false)
    expect(hidden.find('[data-test="guide-method"]').exists()).toBe(false)
  })
})
