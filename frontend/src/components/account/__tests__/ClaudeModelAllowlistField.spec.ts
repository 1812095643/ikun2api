import { mount } from '@vue/test-utils'
import { describe, it, expect } from 'vitest'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import ClaudeModelAllowlistField, { type AccountModelAllowlist } from '../ClaudeModelAllowlistField.vue'

function mountField(modelValue: AccountModelAllowlist) {
 return mount(ClaudeModelAllowlistField, {
  props: { modelValue },
  global: {
   plugins: [createPinia(), createI18n({ legacy: false, locale: 'zh', messages: { zh: {} } })],
   stubs: { ModelWhitelistSelector: true }
  }
 })
}
describe('Claude OAuth 账号白名单', () => {
 it('preserves selected models while toggling enforcement', async () => {
  const wrapper = mountField({ enabled: false, models: ['claude-sonnet-4-5'] })
  await wrapper.get('input[type="checkbox"]').setValue(true); expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([{ enabled: true, models: ['claude-sonnet-4-5'] }])
  wrapper.unmount()
 })
 it('warns against an enabled empty allowlist', () => {
  const wrapper = mountField({ enabled: true, models: [] })
  expect(wrapper.get('[role="alert"]').text()).toContain('至少选择一个模型')
  wrapper.unmount()
 })
})
