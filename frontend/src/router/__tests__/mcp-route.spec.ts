import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ checkAuth: vi.fn(), isAuthenticated: false, isAdmin: false, isSimpleMode: false }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ siteName: 'Sub2API', backendModeEnabled: false, cachedPublicSettings: null }) }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({ customMenuItems: [] }) }))
vi.mock('@/stores/adminCompliance', () => ({ useAdminComplianceStore: () => ({}) }))
vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({ startNavigation: vi.fn(), endNavigation: vi.fn() })
}))
vi.mock('@/composables/useRoutePrefetch', () => ({ useRoutePrefetch: () => ({ triggerPrefetch: vi.fn() }) }))
vi.mock('@/views/auth/LoginView.vue', () => ({ default: { template: '<div>Login</div>' } }))
vi.mock('@/router/title', () => ({ PURCHASE_ROUTE_NAME: 'PurchaseSubscription', resolveRouteDocumentTitle: () => 'MCP OAuth' }))

afterEach(() => { vi.restoreAllMocks() })

describe('管理员助理与旧授权入口', () => {
  it('仅管理员可进入助理，不再接受旧控制台 MCP 授权', async () => {
    const { default: router } = await import('@/router')
    const routes = router.getRoutes()
    expect(routes.some(r => r.path === '/oauth/mcp/authorize' || r.path === '/settings/mcp')).toBe(false)
    expect(routes.find(r => r.name === 'AdminAssistant')?.meta).toMatchObject({ requiresAuth: true, requiresAdmin: true })
  })
})
