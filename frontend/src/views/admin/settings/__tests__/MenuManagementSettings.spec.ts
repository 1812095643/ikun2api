import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import MenuManagementSettings from '../MenuManagementSettings.vue'
import { buildSidebarGroups } from '@/components/layout/userSidebarGroups'
import AntSwitch from 'ant-design-vue/es/switch'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: ref('zh'), t: (key: string) => key }) }))

describe('menu management', () => {
  it('keeps the user and admin live pool controls independent', async () => {
    const visibility = { '/news': false }
    const wrapper = mount(MenuManagementSettings, { props: { visibility, customItems: [] } })
    await wrapper.get('input[type="search"]').setValue('实时号池')
    expect(wrapper.findAllComponents(AntSwitch)).toHaveLength(1)
    expect(wrapper.getComponent(AntSwitch).props('checked')).toBe(false)
    await wrapper.getComponent(AntSwitch).trigger('click')
    expect(wrapper.emitted('update:visibility')?.at(-1)).toEqual([{ '/news': false, '/pool': true }])
    await wrapper.setProps({ visibility: { ...visibility, '/pool': true } })
    await wrapper.findAll('button').find(button => button.text() === 'admin.settings.menuTree.other')!.trigger('click')
    await wrapper.get('input[type="search"]').setValue('实时号池')
    expect(wrapper.getComponent(AntSwitch).props('checked')).toBe(false)
    await wrapper.getComponent(AntSwitch).trigger('click')
    expect(wrapper.emitted('update:visibility')?.at(-1)).toEqual([{ '/news': false, '/pool': true, '/admin/pool': true }])
    expect(visibility).toEqual({ '/news': false })
    wrapper.unmount()
  })

  it('searches canonical pages and preserves unrelated visibility when toggling', async () => {
    const wrapper = mount(MenuManagementSettings, { props: { visibility: { '/news': false }, customItems: [] } })
    await wrapper.get('input[type="search"]').setValue('无限画布')
    expect(wrapper.findAllComponents(AntSwitch)).toHaveLength(1)
    expect(wrapper.text()).toContain('无限画布')
    await wrapper.getComponent(AntSwitch).trigger('click')
    expect(wrapper.emitted('update:visibility')?.slice(-1)[0]).toEqual([{ '/news': false, '/image-studio': false }])
    expect(wrapper.props('visibility')).toEqual({ '/news': false })
  })

  it('manages custom pages separately and can hide a same-origin page', async () => {
    const item = { id: 'status-page', label: '在线智商检测', url: '/status-detection/', icon_svg: '', visibility: 'user' as const, sort_order: 0 }
    const wrapper = mount(MenuManagementSettings, { props: { visibility: {}, customItems: [item] }, global: { stubs: { ImageUpload: true } } })
    await wrapper.findAll('button').find(button => button.text() === 'admin.settings.menuTree.custom')!.trigger('click')
    const control = wrapper.get('button[aria-label="在线智商检测 admin.settings.menus.visible"]')
    await control.trigger('click')
    expect(wrapper.emitted('update:visibility')?.slice(-1)[0]).toEqual([{ '/custom/status-page': false }])
    const url = wrapper.findAll('input[type="text"]').find(input => (input.element as HTMLInputElement).value === '/status-detection/')
    expect(url).toBeDefined()
    await url!.setValue('/status-detection/?compact=1')
    expect(wrapper.emitted('update:customItems')?.slice(-1)[0]).toEqual([[{ ...item, url: '/status-detection/?compact=1' }]])
  })

  it('applies saved directory and item order and never adds items missing from the visible list', () => {
    const actual = buildSidebarGroups([
      { path: '/keys' }, { path: '/teams' }, { path: '/image-studio/' }, { path: '/custom/visible' },
    ], [
      { id: 'ops', label: '运维', items: ['/teams', '/admin/users', '/custom/hidden', '/image-studio'] },
      { id: 'workspace', items: ['/keys'] },
    ])
    expect(actual.map(group => group.id)).toEqual(['ops', 'workspace', 'account'])
    expect(actual[0].items.map(item => item.path)).toEqual(['/teams', '/image-studio/'])
    expect(actual[2].items.map(item => item.path)).toEqual(['/custom/visible'])
  })

  it('shows the fixed entries once and assigns the remaining pages to their default directories', () => {
    const wrapper = mount(MenuManagementSettings, { props: { visibility: {}, customItems: [] } })
    const groups = wrapper.findAll('[data-menu-group]')
    expect(groups.map(group => group.attributes('data-menu-group'))).toEqual(['section:user-fixed', 'workspace', 'tools', 'status', 'account'])
    const menuPaths = (id: string) => wrapper.get(`[data-menu-group="${id}"]`).findAll('[data-menu-path]').map(item => item.attributes('data-menu-path'))
    expect(menuPaths('section:user-fixed')).toEqual(['/dashboard', '/model-square'])
    expect(menuPaths('workspace')).toEqual(['/keys', '/usage', '/teams', '/settings/mcp'])
    expect(menuPaths('tools')).toEqual(['/chat', '/image-studio', '/batch-image', '/news'])
    expect(menuPaths('status')).toEqual(['/available-channels', '/monitor', '/pool', '/reset-monitor'])
    expect(menuPaths('account')).toEqual(['/purchase', '/orders', '/tickets', '/affiliate', '/lottery', '/profile'])
    wrapper.unmount()
  })

  it('keeps saved legacy directories and does not put fixed entries back into them', async () => {
    const wrapper = mount(MenuManagementSettings, { props: {
      visibility: {},
      customItems: [],
      userLayout: [
        { id: 'billing', label: '我的计费', items: ['/orders'] },
        { id: 'tools', label: '查状态', items: ['/model-square', '/monitor'] },
        { id: 'workspace', items: ['/dashboard', '/keys'] },
      ],
    } })
    expect(wrapper.get('[data-menu-group="billing"]').text()).toContain('我的计费')
    const tools = wrapper.get('[data-menu-group="tools"]').findAll('[data-menu-path]')
    expect(tools[0].attributes('data-menu-path')).toBe('/monitor')
    expect(tools.filter(item => item.attributes('data-menu-path') === '/chat')).toHaveLength(1)
    expect(wrapper.findAll('[data-menu-path="/model-square"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-menu-path="/dashboard"]')).toHaveLength(1)
    await wrapper.get('[data-menu-path="/model-square"]').getComponent(AntSwitch).trigger('click')
    expect(wrapper.emitted('update:visibility')?.at(-1)).toEqual([{ '/model-square': false }])
    wrapper.unmount()
  })
})
