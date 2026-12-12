import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, onMounted, ref, shallowRef } from 'vue'
import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { apiClient } from '@/api/client'
import { buildFallbackVendorStatusSnapshot } from '@/api/vendorStatusCatalog'
import zhCommon from '@/i18n/locales/zh/common'
import zhMisc from '@/i18n/locales/zh/misc'

const mounts = { sidebar: 0, header: 0 }
const pageChanges = { count: 0 }
let authenticated = false

vi.mock('@/stores', () => ({
  useAppStore: () => ({ sidebarCollapsed: false }),
  useAuthStore: () => ({ isAuthenticated: authenticated }),
}))
vi.mock('../AppSidebar.vue', async () => {
  const { onLayoutPageChange } = await import('../layoutShell')
  return {
    default: defineComponent({
      setup() {
        onMounted(() => { mounts.sidebar++ })
        onLayoutPageChange(() => { pageChanges.count++ })
        return () => h('aside', { 'data-test': 'sidebar' })
      },
    }),
  }
})
vi.mock('../AppHeader.vue', async () => {
  const { default: OfficialVendorStatusButton } = await import('@/components/user/monitor/OfficialVendorStatusButton.vue')
  return {
    default: defineComponent({
      setup() {
        onMounted(() => { mounts.header++ })
        return () => h('header', { 'data-test': 'header' }, [h(OfficialVendorStatusButton, { notice: true })])
      },
    }),
  }
})

vi.mock('../ConsolePageHeading.vue', () => ({ default: defineComponent({ render: () => h('div') }) }))

const { default: PersistentLayout } = await import('../PersistentLayout.vue')
const { default: AppLayout } = await import('../AppLayout.vue')

const pageA = defineComponent({ setup: () => () => h(AppLayout, { class: 'page-a' }, () => h('p', 'A')) })
const pageB = defineComponent({ setup: () => () => h(AppLayout, { class: 'page-b' }, () => h('p', 'B')) })
const plain = defineComponent({ setup: () => () => h('section', { class: 'login' }, 'login') })

function layoutTestOptions() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: plain }],
  })
  return { global: { plugins: [createPinia(), createI18n({ legacy: false, locale: 'zh' }), router] } }
}

function mountShell() {
  const current = shallowRef<unknown>(pageA)
  const param = ref(0)
  const wrapper = mount(defineComponent({
    setup: () => () => h(PersistentLayout, null, () => h(current.value as never, { key: undefined, param: param.value })),
  }), layoutTestOptions())
  return { wrapper, current, param }
}

describe('PersistentLayout', () => {
  it('keeps sidebar and header mounted across layout pages and forwards page classes', async () => {
    mounts.sidebar = 0; mounts.header = 0; pageChanges.count = 0
    const { wrapper, current, param } = mountShell()
    await nextTick()
    expect(wrapper.find('[data-test="sidebar"]').exists()).toBe(true)
    expect(wrapper.find('[role="main"]').attributes('data-tour')).toBe('user-page-content')
    expect(wrapper.element.firstElementChild?.classList.contains('page-a')).toBe(true)

    current.value = pageB
    await nextTick(); await nextTick()
    expect(wrapper.text()).toContain('B')
    expect(wrapper.element.firstElementChild?.classList.contains('page-b')).toBe(true)
    expect(wrapper.element.firstElementChild?.classList.contains('page-a')).toBe(false)
    expect(mounts).toEqual({ sidebar: 1, header: 1 })
    expect(pageChanges.count).toBe(1)

    // 同一页面实例更新（如路由参数变化）不算换页，与原来不重建的行为一致
    param.value++
    await nextTick()
    expect(pageChanges.count).toBe(1)
  })

  it('renders pages without AppLayout bare, and brings the shell back for layout pages', async () => {
    mounts.sidebar = 0; mounts.header = 0
    const { wrapper, current } = mountShell()
    await nextTick()
    current.value = plain
    await nextTick(); await nextTick()
    expect(wrapper.find('[data-test="sidebar"]').exists()).toBe(false)
    expect(wrapper.find('[role="main"]').exists()).toBe(false)
    expect(wrapper.element.firstElementChild?.className).toBe('contents')
    expect(wrapper.find('section.login').exists()).toBe(true)

    current.value = pageA
    await nextTick(); await nextTick()
    expect(wrapper.find('[data-test="sidebar"]').exists()).toBe(true)
    expect(mounts.sidebar).toBe(2)
  })

  it('AppLayout without a persistent shell still renders the full layout', () => {
    mounts.sidebar = 0
    const wrapper = mount(pageA, layoutTestOptions())
    expect(wrapper.find('[data-test="sidebar"]').exists()).toBe(true)
    expect(wrapper.find('main').attributes('data-tour')).toBe('user-page-content')
    expect(wrapper.classes()).toContain('page-a')
    expect(mounts.sidebar).toBe(1)
  })

  it('从仪表盘进入官方状态抽屉，展示全部厂商并只计算已确认故障', async () => {
    const snapshot = buildFallbackVendorStatusSnapshot()
    snapshot.vendors = snapshot.vendors.map(vendor => {
      if (vendor.id === 'openai') return { ...vendor, status: 'degraded' }
      if (vendor.id === 'anthropic') return { ...vendor, status: 'outage', stale: true }
      if (vendor.id === 'cohere') return { ...vendor, status: 'maintenance' }
      return vendor
    })
    const getStatus = vi.spyOn(apiClient, 'get').mockResolvedValue({ data: snapshot })
    const visibility = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/dashboard', component: pageA },
        { name: 'ChannelStatus', path: '/monitor', component: pageB },
      ],
    })
    await router.push('/dashboard')
    authenticated = true
    const wrapper = mount(defineComponent({
      setup: () => () => h(PersistentLayout, null, () => h(RouterView)),
    }), {
      attachTo: document.body,
      global: { plugins: [createPinia(), router, createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zhCommon, ...zhMisc } } })] },
    })
    try {
      await vi.waitFor(() => expect(wrapper.get('.ikun-vendor-notice').attributes('aria-label')).toBe('1 个上游异常'))
      await wrapper.get('.ikun-vendor-notice').trigger('click')
      await vi.waitFor(() => {
        expect(router.currentRoute.value.fullPath).toBe('/monitor?official_status=1')
        expect(document.querySelectorAll('.vendor-status-card')).toHaveLength(snapshot.vendors.length)
      }, { timeout: 5000 })
      const drawer = document.querySelector<HTMLElement>('.vendor-status-layout')!
      expect(drawer.querySelector('.vendor-status-filters input:checked')?.closest('label')?.textContent?.trim())
        .toBe(`全部 ${snapshot.vendors.length}`)
      drawer.querySelector<HTMLButtonElement>('.vendor-drawer-close')!.click()
      await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/monitor'))
      expect(getStatus).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
      authenticated = false
      getStatus.mockRestore()
      visibility.mockRestore()
    }
  })
})
