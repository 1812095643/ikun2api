import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import ClaudeWebAccountFields from '../ClaudeWebAccountFields.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('ClaudeWebAccountFields', () => {
  it('uses a password field for single-account credentials', async () => {
    const wrapper = mount(ClaudeWebAccountFields, { props: { modelValue: '', batch: false, busy: false, results: [] } })
    const input = wrapper.get('input')
    expect(input.attributes('type')).toBe('password')
    await input.setValue('session-for-component-test')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual(['session-for-component-test'])
    expect(wrapper.find('textarea').exists()).toBe(false)
  })

  it('offers multiline batch entry and retains per-row results', () => {
    const wrapper = mount(ClaudeWebAccountFields, { props: {
      modelValue: '', batch: true, busy: false,
      results: [{ line: 1, name: 'Web 1', state: 'paused', error: 'Weekly quota not verified' }, { line: 2, name: 'Web 2', state: 'added' }]
    } })
    expect(wrapper.find('textarea').exists()).toBe(true)
    expect(wrapper.text()).toContain('admin.accounts.web.states.paused')
    expect(wrapper.text()).toContain('Weekly quota not verified')
    expect(wrapper.text()).toContain('admin.accounts.web.states.added')
  })

  it('keeps the selected import mode fixed during verification', () => {
    const wrapper = mount(ClaudeWebAccountFields, { props: { modelValue: '', batch: true, busy: true, results: [] } })
    expect(wrapper.findAll('button').every(button => button.attributes('disabled') !== undefined)).toBe(true)
    expect(wrapper.get('textarea').attributes('disabled')).toBeDefined()
  })
})
