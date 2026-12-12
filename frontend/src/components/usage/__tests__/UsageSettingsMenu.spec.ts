import { DOMWrapper, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import UsageSettingsMenu from '../UsageSettingsMenu.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

function mountMenu() {
  return mount(UsageSettingsMenu, {
    attachTo: document.body,
    props: {
      kind: 'filter', label: 'Filters', canReset: true,
      options: [{ key: 'model', label: 'Model', checked: true }, { key: 'group', label: 'Group', checked: false }],
    },
  })
}

describe('使用记录筛选设置', () => {
  it('显示已选字段，支持修改、恢复和键盘退出', async () => {
    const wrapper = mountMenu()
    const trigger = wrapper.get('[data-testid="usage-filter-settings"]')
    await trigger.trigger('click')
    const portal = new DOMWrapper(document.body)
    await vi.waitFor(() => expect(portal.find('.usage-settings-options').exists()).toBe(true))
    const model = portal.get<HTMLInputElement>('input[data-testid="usage-filter-toggle-model"]')
    const group = portal.get<HTMLInputElement>('input[data-testid="usage-filter-toggle-group"]')
    expect(model.element.checked).toBe(true)
    expect(group.element.checked).toBe(false)
    await model.setValue(false)
    expect(wrapper.emitted('toggle')).toEqual([['model']])
    await portal.get('[data-testid="usage-filter-reset"]').trigger('click')
    expect(wrapper.emitted('reset')).toHaveLength(1)
    await model.trigger('keydown', { key: 'Escape' })
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })

  it('点击浮层外关闭筛选设置', async () => {
    const wrapper = mountMenu()
    const trigger = wrapper.get('[data-testid="usage-filter-settings"]')
    await trigger.trigger('click')
    await vi.waitFor(() => expect(document.querySelector('.usage-settings-options')).not.toBeNull())
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await vi.waitFor(() => expect(trigger.attributes('aria-expanded')).toBe('false'))
    wrapper.unmount()
  })
})
