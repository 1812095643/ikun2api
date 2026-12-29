import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { RouteRecordRaw } from 'vue-router'
import { MY_SUBSCRIPTIONS_TAB, REDEEM_CODE_TAB, mySubscriptionsLocation, redeemCodeLocation } from '@/utils/siteBillingMode'
import { PURCHASE_ROUTE_NAME } from '@/router/title'

type NavigationGuard = (
  to: Record<string, any>,
  from: Record<string, any>,
  next: ReturnType<typeof vi.fn>
) => Promise<void>

const routerHarness = vi.hoisted(() => ({
  guard: null as NavigationGuard | null,
  routes: [] as RouteRecordRaw[],
}))

const authStore = vi.hoisted(() => ({
  checkAuth: vi.fn(),
  isAuthenticated: true,
  isAdmin: false,
  isSimpleMode: false,
  hasPendingAuthSession: false,
}))

const appStore = vi.hoisted(() => ({
  siteName: 'IKUN2api',
  backendModeEnabled: false,
  publicSettingsLoaded: false,
  cachedPublicSettings: null as null | {
    payment_enabled?: boolean
    risk_control_enabled?: boolean
    web_chat_enabled?: boolean
    subscription_enabled?: boolean
    custom_menu_items?: []
  },
  fetchPublicSettings: vi.fn(),
}))

vi.mock('vue-router', () => ({
  createWebHistory: vi.fn(() => ({})),
  createRouter: vi.fn((options: { routes: RouteRecordRaw[] }) => ({
    beforeEach: vi.fn((guard: NavigationGuard) => {
      routerHarness.guard = guard
      routerHarness.routes = options.routes
    }),
    afterEach: vi.fn(),
    onError: vi.fn(),
  })),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({ customMenuItems: [] }),
}))

vi.mock('@/stores/adminCompliance', () => ({
  useAdminComplianceStore: () => ({
    initialized: true,
    fetchStatus: vi.fn(),
    requireAcknowledgement: vi.fn(),
  }),
}))

vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({
    startNavigation: vi.fn(),
    endNavigation: vi.fn(),
    isLoading: { value: false },
  }),
}))

vi.mock('@/composables/useRoutePrefetch', () => ({
  useRoutePrefetch: () => ({
    triggerPrefetch: vi.fn(),
    cancelPendingPrefetch: vi.fn(),
    resetPrefetchState: vi.fn(),
  }),
}))

function createDeferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise
  })
  return { promise, resolve }
}

function runGuard(meta: Record<string, unknown>, path: string, query: Record<string, string> = {}, name = 'FeatureRoute') {
  if (!routerHarness.guard) {
    throw new Error('router guard was not registered')
  }

  const next = vi.fn()
  const navigation = routerHarness.guard(
    {
      path,
      fullPath: path,
      name,
      query,
      params: {},
      meta: { requiresAuth: true, ...meta },
    },
    {},
    next
  )
  return { navigation, next }
}

describe('feature route guard', () => {
  beforeAll(async () => {
    await import('@/router')
  })

  beforeEach(() => {
    authStore.isAuthenticated = true
    authStore.isAdmin = false
    authStore.isSimpleMode = false
    appStore.backendModeEnabled = false
    appStore.publicSettingsLoaded = false
    appStore.cachedPublicSettings = null
    appStore.fetchPublicSettings.mockReset()
  })

  it.each([
    [true, false, true], [false, false, false], [undefined, false, false], [true, true, false],
  ])('网页对话按最新设置准入，开关 %s，简易模式 %s', async (enabled, simple, allow) => {
    const chat = routerHarness.routes.find(route => route.path === '/chat')!
    authStore.isSimpleMode = simple
    appStore.publicSettingsLoaded = true
    appStore.cachedPublicSettings = { web_chat_enabled: !enabled }
    appStore.fetchPublicSettings.mockResolvedValue(enabled === undefined ? null : { web_chat_enabled: enabled })
    const { navigation, next } = runGuard(chat.meta!, chat.path, {}, String(chat.name))
    await navigation
    if (allow) expect(next).toHaveBeenCalledWith()
    else expect(next).toHaveBeenCalledWith('/dashboard')
    expect(next).toHaveBeenCalledOnce()
  })

  it.each([false, true])('已登录可留在首页，登录和注册入口仍跳转到对应仪表盘，管理员：%s', async (admin) => {
    authStore.isAdmin = admin
    const { navigation, next } = runGuard({ requiresAuth: false }, '/home')
    await navigation
    expect(next).toHaveBeenCalledWith()
    for (const path of ['/login', '/register']) {
      const auth = runGuard({ requiresAuth: false }, path)
      await auth.navigation
      expect(auth.next).toHaveBeenCalledWith(admin ? '/admin/dashboard' : '/dashboard')
    }
  })

  it('后台模式不将普通用户送入受限仪表盘或造成重定向循环', async () => {
    appStore.backendModeEnabled = true
    const home = runGuard({ requiresAuth: false }, '/home')
    await home.navigation
    expect(home.next).toHaveBeenCalledWith()
    const login = runGuard({ requiresAuth: false }, '/login')
    await login.navigation
    expect(login.next).toHaveBeenCalledWith()
  })

  it.each(['/', '/home', '/pricing-guide', '/tutorial', '/tutorial/account', '/tutorial/keys'])('后台模式下未登录仍可阅读公开页面：%s', async (path) => {
    authStore.isAuthenticated = false
    appStore.backendModeEnabled = true
    const { navigation, next } = runGuard({ requiresAuth: false }, path)
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

  it.each(['/dashboard', '/keys', '/admin/users'])('公开教程不放开未登录的业务数据：%s', async (path) => {
    authStore.isAuthenticated = false
    appStore.backendModeEnabled = true
    const { navigation, next } = runGuard({}, path)
    await navigation
    expect(next).toHaveBeenCalledWith({ path: '/login', query: { redirect: path } })
  })

  it('waits for the first public-settings request before deciding payment access', async () => {
    const deferred = createDeferred<{ payment_enabled: boolean }>()
    appStore.fetchPublicSettings.mockImplementation(async () => {
      const settings = await deferred.promise
      appStore.cachedPublicSettings = settings
      appStore.publicSettingsLoaded = true
      return settings
    })

    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase')

    await vi.waitFor(() => expect(appStore.fetchPublicSettings).toHaveBeenCalledTimes(1))
    expect(next).not.toHaveBeenCalled()

    deferred.resolve({ payment_enabled: true })
    await navigation
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, '/purchase'],
    ['risk control', { requiresRiskControl: true }, '/admin/risk-control'],
  ])('does not treat a failed %s settings load as explicitly disabled', async (_name, meta, path) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.fetchPublicSettings.mockResolvedValue(null)

    const { navigation, next } = runGuard(meta, path)
    await navigation

    expect(appStore.publicSettingsLoaded).toBe(false)
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, { payment_enabled: false }, '/dashboard'],
    [
      'risk control',
      { requiresRiskControl: true },
      { risk_control_enabled: false },
      '/admin/settings',
    ],
  ])('redirects when loaded settings explicitly disable %s', async (_name, meta, settings, target) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.cachedPublicSettings = settings
    appStore.publicSettingsLoaded = true

    const { navigation, next } = runGuard(meta, '/feature')
    await navigation

    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith(target)
  })
})

describe('merged subscription access', () => {
  beforeEach(() => {
    authStore.isAdmin = false
    authStore.isSimpleMode = false
    appStore.publicSettingsLoaded = true
    appStore.fetchPublicSettings.mockReset()
  })

  it.each([
    ['missing key', { payment_enabled: false }],
    ['explicit true', { payment_enabled: false, subscription_enabled: true }],
  ])('allows subscription details with payment disabled and subscription flag %s', async (_name, settings) => {
    appStore.cachedPublicSettings = settings

    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase', { tab: MY_SUBSCRIPTIONS_TAB }, PURCHASE_ROUTE_NAME)
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it('sends admins to the admin dashboard when subscriptions are disabled', async () => {
    authStore.isAdmin = true
    appStore.cachedPublicSettings = { subscription_enabled: false }

    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase', { tab: MY_SUBSCRIPTIONS_TAB }, PURCHASE_ROUTE_NAME)
    await navigation

    expect(next).toHaveBeenCalledWith('/admin/dashboard')
  })

  it('redirects old subscription bookmarks to the combined page', () => {
    expect(routerHarness.routes.find(route => route.path === '/subscriptions')).toMatchObject({ redirect: mySubscriptionsLocation })
  })

  it('旧兑换页跳到充值页签，关闭支付和订阅时仍可访问', async () => {
    expect(routerHarness.routes.find(route => route.path === '/redeem')).toMatchObject({ redirect: redeemCodeLocation })
    appStore.cachedPublicSettings = { payment_enabled: false, subscription_enabled: false }
    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase', { tab: REDEEM_CODE_TAB }, PURCHASE_ROUTE_NAME)
    await navigation
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it('简易模式下不能直接打开兑换页签', async () => {
    authStore.isSimpleMode = true
    appStore.cachedPublicSettings = { payment_enabled: true }
    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase', { tab: REDEEM_CODE_TAB }, PURCHASE_ROUTE_NAME)
    await navigation
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('does not open subscription details in simple mode', async () => {
    authStore.isSimpleMode = true
    appStore.cachedPublicSettings = { payment_enabled: true, subscription_enabled: true }
    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase', { tab: MY_SUBSCRIPTIONS_TAB }, PURCHASE_ROUTE_NAME)
    await navigation
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('keeps invoice payment behind the payment flag', async () => {
    appStore.cachedPublicSettings = { payment_enabled: false, subscription_enabled: true }
    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase', { invoice_id: '18' }, PURCHASE_ROUTE_NAME)
    await navigation
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('关闭在线支付时仍可查看账单，并保留旧发票详情链接', async () => {
    appStore.cachedPublicSettings = { payment_enabled: false }
    const orders = routerHarness.routes.find(route => route.path === '/orders')
    const legacy = routerHarness.routes.find(route => route.path === '/invoices')
    expect(typeof legacy?.redirect).toBe('function')
    if (typeof legacy?.redirect !== 'function') throw new Error('缺少旧发票入口')
    expect(legacy.redirect({ query: { request: '42' }, hash: '' } as Parameters<typeof legacy.redirect>[0]))
      .toMatchObject({ path: '/orders', query: { request: '42', tab: 'invoices' } })
    const { navigation, next } = runGuard(orders?.meta ?? {}, '/orders', { tab: 'invoices' }, String(orders?.name))
    await navigation
    expect(next).toHaveBeenCalledWith()
  })
})
