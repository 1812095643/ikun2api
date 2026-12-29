import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterLink } from 'vue-router'

import HomeView from '../HomeView.vue'

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({ menuLabels: {} }),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key === 'home.prism.tutorial' ? '新手教程' : key }),
  }
})

const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: '/:pathMatch(.*)*', component: HomeView }],
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      plugins: [router],
      stubs: {
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
        PrismScene: { template: '<div data-testid="scene" />' },
      },
    },
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.findAllComponents(RouterLink).find(link => link.attributes('data-testid') === 'compact-entry')?.props('to')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLink)
    .find((link) => link.props('to') === '/model-square')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(async () => {
    await router.replace('/home?aff=invite')
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home ',
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it('renders the legacy Sub2 homepage when selected', () => {
    const wrapper = mountHome({ home_mode: 'legacy' })
    expect(wrapper.find('[data-testid=\"legacy-home\"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid=\"prism-landing\"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('renders custom HTML only when the custom mode is selected', () => {
    const wrapper = mountHome({ home_mode: 'custom', home_content: '<section id=\"custom-home\">Custom</section>' })
    expect(wrapper.get('#custom-home').text()).toBe('Custom')
    wrapper.unmount()
  })

  it.each([undefined, false])('默认首页在关闭注册时仅提供登录入口：%s', async (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)
    await flushPromises()

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    const targets = wrapper.findAllComponents(RouterLink).map(link => link.props('to'))
    expect(wrapper.get('h1').text()).toBe('Test site')
    expect(targets).toContainEqual({ path: '/login', query: { aff: 'invite' } })
    expect(targets).not.toContainEqual(expect.objectContaining({ path: '/register' }))
    wrapper.unmount()
  })

  it('允许注册时保留邀请参数，教程关闭时不展示客户端入口', () => {
    const wrapper = mountHome({ registration_enabled: true, menu_visibility: { '/tutorial': false } })
    expect(wrapper.get('.gateway-actions a').attributes('href')).toBe('/register?aff=invite')
    expect(wrapper.find('a[href^="/tutorial"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('访客可从首页选择登录、注册以及对应的客户端教程', () => {
    const wrapper = mountHome({ registration_enabled: true })
    for (const section of ['.gateway-main', '.gateway-benefits']) {
      expect(wrapper.get(section).findAll('.gateway-actions a').map(link => link.attributes('href'))).toEqual([
        '/register?aff=invite', '/login?aff=invite',
      ])
    }
    expect(wrapper.get('a[href="/tutorial/codex"]').attributes('target')).toBe('_blank')
    wrapper.unmount()
  })

  it.each([false, true])('已登录时首尾两屏直接提供控制台入口，管理员：%s', (admin) => {
    authStore.isAuthenticated = true
    authStore.isAdmin = admin
    const wrapper = mountHome({ registration_enabled: true })
    const target = admin ? '/admin/dashboard' : '/dashboard'
    expect(wrapper.findAll('.gateway-actions a').map(link => link.attributes('href'))).toEqual([target, target])
    wrapper.unmount()
  })

  it.each([{}, { home_mode: 'legacy' }, { home_mode: 'compact' }, { home_mode: 'custom' }, { home_content: '<p>首页</p>' }])('各版首页均提供独立的无限画布入口：%s', settings => {
    const wrapper = mountHome({ ...settings, menu_labels: { '/image-studio': '绘画空间' } })
    const link = wrapper.get('nav a[href="/image-studio/"]')
    expect(link.text()).toContain('绘画空间')
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel')).toBe('noopener noreferrer')
    wrapper.unmount()
  })

  it('管理员隐藏无限画布时首页同步隐藏入口', () => {
    authStore.isAuthenticated = true
    const wrapper = mountHome({ menu_visibility: { '/image-studio': false } })
    expect(wrapper.find('a[href="/image-studio/"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it('links authenticated users to their dashboard', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/dashboard')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it.each(['prism', 'compact', 'legacy', 'custom'])('访客首页不展示模型广场：%s', (home_mode) => {
    const wrapper = mountHome({ home_mode, model_plaza_enabled: true, model_plaza_require_auth: false })
    expect(modelPlazaDestination(wrapper)).toBeUndefined()
    wrapper.unmount()
  })

  it('keeps the native model square link for authenticated visitors', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-square')
  })

  it('登录后仍遵循模型广场菜单开关', () => {
    authStore.isAuthenticated = true
    const wrapper = mountHome({ compact_home_enabled: true, menu_visibility: { '/model-square': false } })
    expect(modelPlazaDestination(wrapper)).toBeUndefined()
    wrapper.unmount()
  })

  it('uses the configured site name and logo in the landing header', async () => {
    const wrapper = mountHome({ site_name: '示例站点', site_logo: '/custom-brand.png' })
    await flushPromises()
    expect(wrapper.get('.auth-brand').text()).toBe('示例站点')
    expect(wrapper.get('.auth-brand img').attributes('src')).toBe('/custom-brand.png')
    wrapper.unmount()
  })

  it('uses the configured ICP number for the footer link', async () => {
    const wrapper = mountHome({ site_icp_number: '测试ICP备12345678号-1' })
    await flushPromises()

    expect(wrapper.get('.auth-site-footer a[href="https://beian.miit.gov.cn/"]').text()).toBe('测试ICP备12345678号-1')
    expect(wrapper.find('.auth-site-footer-example').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each(['dark', 'light'])('preserves the %s theme on the branded homepage', async (theme) => {
    localStorage.setItem('theme', theme)
    const wrapper = mountHome()
    await flushPromises()
    expect(document.documentElement.classList.contains('dark')).toBe(theme === 'dark')
    expect(wrapper.get('.auth-theme-toggle').attributes('aria-label')).toBe(theme === 'dark' ? 'nav.lightMode' : 'nav.darkMode')
    expect(wrapper.get('.auth-brand img').attributes('src')).toBe('/logo.svg')
    wrapper.unmount()
  })

  it('opens the glass homepage mobile navigation and closes it with Escape', async () => {
    const wrapper = mountHome({ home_mode: 'custom' })
    const button = wrapper.get('button[aria-controls="landing-mobile-links"]')
    expect(button.attributes('aria-expanded')).toBe('false')
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('#landing-mobile-links a[href="/tutorial"]').attributes('target')).toBe('_blank')
    await wrapper.get('.mobile-menu').trigger('keydown', { key: 'Escape' })
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('#landing-mobile-links').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([
    {},
    { compact_home_enabled: true },
    { home_content: '<section>欢迎使用</section>' },
    { home_content: 'https://example.com/home' },
  ])('不同欢迎页模式均提供独立教程入口：%s', async (settings) => {
    const wrapper = mountHome(settings)
    await flushPromises()
    expect(wrapper.find('a[href="/pricing-guide"]').exists()).toBe(true)
    const links = wrapper.findAll('a[href="/tutorial"]')
    expect(links.length).toBeGreaterThan(0)
    for (const link of links) {
      expect(link.text()).toContain('新手教程')
      expect(link.attributes('target')).toBe('_blank')
      expect(link.attributes('rel')).toBe('noopener noreferrer')
    }
  })
})
