import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AntSelect from 'ant-design-vue/es/select'
import AccountTestModal from '../AccountTestModal.vue'

const { getAvailableModels, copyToClipboard } = vi.hoisted(() => ({
  getAvailableModels: vi.fn(),
  copyToClipboard: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      getAvailableModels
    }
  }
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard
  })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const messages: Record<string, string> = {
    'admin.accounts.imagePromptDefault': 'Generate a cute orange cat astronaut sticker on a clean pastel background.'
  }
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string | number>) => {
        if (key === 'admin.accounts.imageReceived' && params?.count) {
          return `received-${params.count}`
        }
        if (key === 'admin.accounts.imagePreviewAlt' && params?.index) {
          return `test-image-${params.index}`
        }
        if (params?.model || params?.prompt) return key + ':' + (params.model || params.prompt)
        return messages[key] || key
      }
    })
  }
})

function createStreamResponse(lines: string[]) {
  const encoder = new TextEncoder()
  const chunks = lines.map((line) => encoder.encode(line))
  let index = 0

  return {
    ok: true,
    body: {
      getReader: () => ({
        read: vi.fn().mockImplementation(async () => {
          if (index < chunks.length) {
            return { done: false, value: chunks[index++] }
          }
          return { done: true, value: undefined }
        })
      })
    }
  } as Response
}

function mountModal(account: Record<string, unknown> = {
  id: 42,
  name: 'Gemini Image Test',
  platform: 'gemini',
  type: 'apikey',
  status: 'active'
}) {
  return mount(AccountTestModal, {
    props: {
      show: false,
      account
    } as any,
    global: {
      stubs: {
        AccountDrawer: { template: '<div><slot /><slot name="footer" /></div>' },
        Icon: true
      }
    }
  })
}

describe('AccountTestModal', () => {
  beforeEach(() => {
    getAvailableModels.mockResolvedValue([
      { id: 'gemini-2.0-flash', display_name: 'Gemini 2.0 Flash' },
      { id: 'gemini-2.5-flash-image', display_name: 'Gemini 2.5 Flash Image' },
      { id: 'gemini-3.1-flash-image', display_name: 'Gemini 3.1 Flash Image' }
    ])
    copyToClipboard.mockReset()
    Object.defineProperty(globalThis, 'localStorage', {
      value: {
        getItem: vi.fn((key: string) => (key === 'auth_token' ? 'test-token' : null)),
        setItem: vi.fn(),
        removeItem: vi.fn(),
        clear: vi.fn()
      },
      configurable: true
    })
    global.fetch = vi.fn().mockResolvedValue(
      createStreamResponse([
        'data: {"type":"test_start","model":"gemini-2.5-flash-image"}\n',
        'data: {"type":"image","image_url":"data:image/png;base64,QUJD","mime_type":"image/png"}\n',
        'data: {"type":"test_complete","success":true}\n'
      ])
    ) as any
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('gemini 图片模型测试会携带提示词并渲染图片预览', async () => {
    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()
    ;(wrapper.vm as any).testKind = 'image'
    await flushPromises()

    const promptInput = wrapper.find('textarea#test-prompt')
    expect(promptInput.exists()).toBe(true)
    await promptInput.setValue('draw a tiny orange cat astronaut')

    const buttons = wrapper.findAll('button')
    const startButton = buttons.find((button) => button.text().includes('admin.accounts.startTest'))
    expect(startButton).toBeTruthy()

    await startButton!.trigger('click')
    await flushPromises()
    await flushPromises()

    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toEqual({
      model_id: 'gemini-3.1-flash-image',
      prompt: 'draw a tiny orange cat astronaut'
    })

    const preview = wrapper.find('img[alt="test-image-1"]')
    expect(preview.exists()).toBe(true)
    expect(preview.attributes('src')).toBe('data:image/png;base64,QUJD')
  })

  it('管理员测试完成后显示上游用量、缓存和速度指标', async () => {
    global.fetch = vi.fn().mockResolvedValue(createStreamResponse([
      'data: {"type":"test_start","model":"gpt-test","upstream_model":"mapped-test"}\n',
      'data: {"type":"response_model","model":"reported-test"}\n',
      'data: {"type":"content","text":"hello"}\n',
      'data: {"type":"test_complete","success":true,"metrics":{"usage_available":true,"input_tokens":24,"output_tokens":8,"cache_read_tokens":16,"cache_creation_tokens":4,"duration_ms":725,"first_token_ms":201,"tokens_per_second":12.4}}\n'
    ])) as any
    const wrapper = mountModal({ id: 46, name: 'OpenAI Key', platform: 'openai', type: 'apikey', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()
    const startButton = wrapper.findAll('button').find(button => button.text().includes('admin.accounts.startTest'))
    expect(startButton).toBeTruthy()
    await startButton!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('testOutboundModel:mapped-test')
    expect(wrapper.text()).toContain('testResponseModel:reported-test')
    const metrics = wrapper.get('[data-test="account-test-metrics"]')
    expect(metrics.text()).toContain('admin.accounts.testUsageAndSpeed')
    expect(metrics.text()).toContain('24')
    expect(metrics.text()).toContain('8')
    expect(metrics.text()).toContain('16')
    expect(metrics.text()).toContain('12.4 tok/s')
    wrapper.unmount()
  })

  it.each(['gemini-nano-banana-2.1', 'gemini-nano-banana-3', 'my-banana'])('Banana 模型或映射别名 %s 使用生图提示词和预览', async (model) => {
    getAvailableModels.mockResolvedValue([{ id: model, display_name: model }])
    const wrapper = mountModal({
      id: 4290, name: 'Nano Banana', platform: 'gemini', type: 'apikey', status: 'active',
      credentials: { model_mapping: { [model]: 'gemini-nano-banana-3' } }
    })
    await wrapper.setProps({ show: true })
    await flushPromises()
    ;(wrapper.vm as any).testKind = 'image'
    await flushPromises()

    const promptInput = wrapper.get('textarea#test-prompt')
    expect((promptInput.element as HTMLTextAreaElement).value).toContain('orange cat')
    const startButton = wrapper.findAll('button').find((button) => button.text().includes('admin.accounts.startTest'))
    await startButton!.trigger('click')
    await flushPromises()

    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toMatchObject({ model_id: model, prompt: expect.stringContaining('orange cat') })
    expect(wrapper.find('img[alt="test-image-1"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('OpenAI OAuth 只显示可区分的 Responses 与 Compact 测试端点', async () => {
    const wrapper = mountModal({ id: 42, name: 'OpenAI OAuth', platform: 'openai', type: 'oauth', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect((wrapper.vm as any).testEndpoint).toBe('responses')
    expect((wrapper.vm as any).testEndpointOptions.map((option: { value: string }) => option.value)).toEqual(['responses', 'compact'])
    wrapper.unmount()
  })
  it('千问测试可单选三个文本端点，不提供 Compact 和生图', async () => {
    getAvailableModels.mockResolvedValue([{ id: 'qwen3.5-flash', display_name: 'Qwen' }])
    const wrapper = mountModal({ id: 13, name: '千问', platform: 'qwen', type: 'apikey', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()
    const vm = wrapper.vm as any
    expect(vm.testEndpointOptions.map((option: { value: string }) => option.value)).toEqual(['auto', 'responses', 'chat_completions', 'anthropic'])
    vm.testPrompt = 'hello'
    vm.selectTestEndpoint('anthropic')
    await vm.startTest()
    await flushPromises()
    expect(JSON.parse((global.fetch as any).mock.calls[0][1].body)).toEqual({
      model_id: 'qwen3.5-flash', prompt: 'hello', endpoint: 'anthropic'
    })
    wrapper.unmount()
  })

  it('OpenAI 文本测试可切换 Chat Completions 端点并使用自定义提示词', async () => {
    getAvailableModels.mockResolvedValue([
      { id: 'gpt-5.4', display_name: 'GPT-5.4' },
      { id: 'gpt-image-2', display_name: 'GPT Image 2' }
    ])
    const wrapper = mountModal({ id: 41, name: 'OpenAI Key', platform: 'openai', type: 'apikey', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()
    ;(wrapper.vm as any).testPrompt = 'Return exactly the word ready.'
    ;(wrapper.vm as any).selectTestEndpoint('chat_completions')
    await (wrapper.vm as any).startTest()
    await flushPromises()

    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toMatchObject({
      model_id: 'gpt-5.4', prompt: 'Return exactly the word ready.', endpoint: 'chat_completions'
    })
    wrapper.unmount()
  })

  it('OpenAI 生图测试使用 Images API，并在独立预览区展示上游返回的图片链接', async () => {
    getAvailableModels.mockResolvedValue([
      { id: 'gpt-5.4', display_name: 'GPT-5.4' },
      { id: 'gpt-image-2', display_name: 'GPT Image 2' }
    ])
    const imageUrl = 'https://images.example.test/result.webp?signature=test%2Bvalue'
    global.fetch = vi.fn().mockResolvedValue(createStreamResponse([
      'data: {"type":"test_start","model":"gpt-image-2"}\r\n\r\n',
      'data: {"type":"image","image_url":"https://images.example.test/',
      'result.webp?signature=test%2Bvalue"}\r\n\r\n',
      'data: {"type":"test_complete","success":true}'
    ]))
    const wrapper = mountModal({ id: 41, name: 'OpenAI Key', platform: 'openai', type: 'apikey', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()
    ;(wrapper.vm as any).testKind = 'image'
    await flushPromises()
    expect((wrapper.vm as any).selectedModelId).toBe('gpt-image-2')
    expect((wrapper.vm as any).testEndpoint).toBe('images')
    ;(wrapper.vm as any).testPrompt = 'Draw a small red fox.'
    await (wrapper.vm as any).startTest()
    await flushPromises()

    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toMatchObject({
      model_id: 'gpt-image-2', prompt: 'Draw a small red fox.', endpoint: 'images'
    })
    const preview = wrapper.get('section[aria-labelledby="test-image-heading"]')
    const image = preview.get('img[alt="test-image-1"]')
    expect(image.attributes('src')).toBe(imageUrl)
    expect(wrapper.text()).toContain('admin.accounts.testCompleted')

    await image.trigger('error')
    expect(preview.text()).toContain('admin.accounts.testImageLoadFailed')
    expect(wrapper.text()).toContain('admin.accounts.testImagePreviewUnavailable')
    expect(wrapper.text()).not.toContain('admin.accounts.testCompleted')
    expect(global.fetch).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it.each([
    'data: {"type":"test_complete","success":true}\n\n',
    'data: {"type":"error","code":"image_no_output","error":"No image"}\n\n'
  ])('生图未返回图片时不会展示为测试成功', async (event) => {
    getAvailableModels.mockResolvedValue([{ id: 'gpt-image-2', display_name: 'GPT Image 2' }])
    global.fetch = vi.fn().mockResolvedValue(createStreamResponse([event]))
    const wrapper = mountModal({ id: 41, name: 'OpenAI Key', platform: 'openai', type: 'apikey', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()
    ;(wrapper.vm as any).testKind = 'image'
    await flushPromises()
    await (wrapper.vm as any).startTest()

    const preview = wrapper.get('section[aria-labelledby="test-image-heading"]')
    expect(preview.text()).toContain('admin.accounts.testImageNoOutput')
    expect(wrapper.text()).not.toContain('admin.accounts.testCompleted')
    expect(global.fetch).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('grok 账号测试默认选择 Grok 模型', async () => {
    getAvailableModels.mockResolvedValue([
      { id: 'grok-4.3', display_name: 'Grok 4.3' },
      { id: 'grok-build-0.1', display_name: 'Grok Build 0.1' }
    ])
    global.fetch = vi.fn().mockResolvedValue(
      createStreamResponse([
        'data: {"type":"test_start","model":"grok-4.3"}\n',
        'data: {"type":"content","text":"ok"}\n',
        'data: {"type":"test_complete","success":true}\n'
      ])
    ) as any

    const wrapper = mountModal({
      id: 13,
      name: 'Grok Account',
      platform: 'grok',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    const buttons = wrapper.findAll('button')
    const startButton = buttons.find((button) => button.text().includes('admin.accounts.startTest'))
    expect(startButton).toBeTruthy()

    await startButton!.trigger('click')
    await flushPromises()

    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toEqual({
      model_id: 'grok-4.3',
      prompt: '',
      mode: 'text'
    })
  })

  it('OpenAI Compact 探测会携带 compact 测试模式', async () => {
    getAvailableModels.mockResolvedValue([
      { id: 'gpt-5.4', display_name: 'GPT-5.4' }
    ])
    global.fetch = vi.fn().mockResolvedValue(
      createStreamResponse([
        'data: {"type":"test_complete","success":true}\n'
      ])
    ) as any

    const wrapper = mountModal({
      id: 42,
      name: 'OpenAI OAuth',
      platform: 'openai',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    ;(wrapper.vm as any).selectedModelId = 'gpt-5.4'
    ;(wrapper.vm as any).testMode = 'compact'
    await (wrapper.vm as any).startTest()
    await flushPromises()

    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toMatchObject({
      model_id: 'gpt-5.4',
      prompt: '',
      mode: 'compact'
    })
  })

  it('上游模型列表为空时展示提示，并支持手动输入 OpenAI 图片模型直接测试', async () => {
    getAvailableModels.mockResolvedValue([])
    global.fetch = vi.fn().mockResolvedValue(
      createStreamResponse([
        'data: {"type":"test_start","model":"gpt-image-2.6-sunburst"}\n',
        'data: {"type":"image","image_url":"data:image/png;base64,QUJD","mime_type":"image/png"}\n',
        'data: {"type":"test_complete","success":true}\n'
      ])
    ) as any

    const wrapper = mountModal({ id: 99, name: 'OpenAI Key', platform: 'openai', type: 'apikey', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()
    expect(wrapper.text()).toContain('admin.accounts.emptyTestModelsHint')
    const startButton = wrapper.findAll('button').find(btn => btn.text().includes('admin.accounts.startTest'))!
    expect(startButton.attributes('disabled')).toBeDefined()

    const model = 'gpt-image-2.6-sunburst'
    const select = wrapper.findAllComponents(AntSelect).find(item => item.attributes('id') === 'test-model' || item.find('#test-model').exists())!
    expect(select.props('disabled')).toBe(false)
    select.vm.$emit('search', model)
    await flushPromises()
    expect(select.props('options')).toContainEqual({ label: `admin.accounts.useCustomTestModel ${model}`, value: model })
    select.vm.$emit('update:value', model)
    await flushPromises()
    await wrapper.get('textarea#test-prompt').setValue('draw a sunburst poster')
    expect(startButton.attributes('disabled')).toBeUndefined()
    await startButton.trigger('click')
    await flushPromises()
    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toMatchObject({
      model_id: model, prompt: 'draw a sunburst poster', mode: 'default', endpoint: 'images'
    })
    wrapper.unmount()
  })

  it.each([false, true])('按透传状态区分生图模型别名与普通模型 (passthrough=%s)', async (passthrough) => {
    getAvailableModels.mockResolvedValue([{ id: 'my-image', display_name: 'Studio' }])
    const wrapper = mountModal({
      id: 42, name: 'OpenAI Key', platform: 'openai', type: 'apikey', status: 'active',
      extra: { openai_passthrough: passthrough },
      credentials: { model_mapping: { 'my-image': 'gpt-image-2' } }
    })
    await wrapper.setProps({ show: true })
    await flushPromises()
    const vm = wrapper.vm as any
    expect(vm.selectedModelId).toBe(passthrough ? 'my-image' : '')
    vm.testKind = 'image'
    await flushPromises()
    expect(vm.selectedModelId).toBe(passthrough ? '' : 'my-image')
    wrapper.unmount()
  })
})
