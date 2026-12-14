import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import OpenAIServiceTierSettings from '../OpenAIServiceTierSettings.vue'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import { readOpenAIServiceTierDraft } from '@/utils/openaiServiceTiers'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

describe('OpenAIServiceTierSettings', () => {
  it('edits capabilities and prices through independent updates', async () => {
    const modelValue = readOpenAIServiceTierDraft()
    const wrapper = mount(OpenAIServiceTierSettings, { props: { modelValue } })
    expect(wrapper.findComponent(AntAutoComplete).exists()).toBe(false)
    const switches = wrapper.findAll('input[type="checkbox"]')
    expect(switches).toHaveLength(2)
    expect((switches[0].element as HTMLInputElement).checked).toBe(true)
    await switches[0].setValue(false)
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toMatchObject({ fastEnabled: false, ultrafastEnabled: true })
    const prices = wrapper.findAll('input[type="number"]')
    await prices[0].setValue('2')
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toMatchObject({ fast: '2' })
    expect(modelValue.fast).toBe('')
  })

  it('优先选择账号白名单模型，也保留手工填写的型号与独立倍率', () => {
    const modelValue = { ...readOpenAIServiceTierDraft(), models: [{ model: 'custom-model', fast: '2', ultrafast: '4' }] }
    const wrapper = mount(OpenAIServiceTierSettings, { props: { modelValue, modelOptions: ['gpt-6-astra', 'gpt-6.1-sol'] } })
    const select = wrapper.getComponent(AntAutoComplete)
    expect(select.props('options')).toEqual([
      { value: 'custom-model', label: 'custom-model' },
      { value: 'gpt-6-astra', label: 'gpt-6-astra' },
      { value: 'gpt-6.1-sol', label: 'gpt-6.1-sol' }
    ])
    expect(select.props('filterOption')).toBeTypeOf('function')
    select.vm.$emit('update:value', 'gpt-6.1-sol')
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toMatchObject({
      models: [{ model: 'gpt-6.1-sol', fast: '2', ultrafast: '4' }]
    })
    wrapper.unmount()
  })
})
