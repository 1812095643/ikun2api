import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import ProfileView from '@/views/user/ProfileView.vue'

const {
  fetchPublicSettingsMock,
  refreshUserMock,
  authState
} = vi.hoisted(() => ({
  fetchPublicSettingsMock: vi.fn(),
  refreshUserMock: vi.fn(),
  authState: {
    user: null as Record<string, unknown> | null,
    refreshUser: vi.fn()
  }
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    fetchPublicSettings: fetchPublicSettingsMock
  })
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

describe('ProfileView', () => {
  beforeEach(() => {
    refreshUserMock.mockReset()
    fetchPublicSettingsMock.mockReset()
    refreshUserMock.mockResolvedValue(undefined)
    authState.refreshUser = refreshUserMock
    authState.user = {
      id: 1,
      username: 'alice',
      email: 'alice@example.com',
      role: 'user',
      balance: 10,
      concurrency: 2,
      status: 'active',
      allowed_groups: null,
      balance_notify_enabled: true,
      balance_notify_threshold: null,
      balance_notify_extra_emails: [],
      created_at: '2026-04-20T00:00:00Z',
      updated_at: '2026-04-20T00:00:00Z'
    }
    fetchPublicSettingsMock.mockResolvedValue({
      contact_info: '',
      balance_low_notify_enabled: false,
      balance_low_notify_threshold: 0,
      linuxdo_oauth_enabled: true,
      wechat_oauth_enabled: true,
      wechat_oauth_open_enabled: true,
      wechat_oauth_mp_enabled: false,
      oidc_oauth_enabled: true,
      oidc_oauth_provider_name: 'OIDC'
    })
  })

  it('places bindings in basic information and login sessions in account security', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/profile', component: ProfileView }],
    })
    await router.push('/profile?tab=bindings')
    const wrapper = mount(ProfileView, {
      global: {
        plugins: [router],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          ProfileInfoCard: { template: '<div data-testid="profile-info-card"><slot name="bindings" /></div>' },
          ProfileIdentityBindingsSection: { template: '<div />' },
          ProfileBalanceNotifyCard: { template: '<div data-testid="profile-balance-notify-card" />' },
          ProfileWebhookCard: { template: '<div data-testid="profile-webhook-card" />' },
          ProfileLoginSessions: { template: '<div data-testid="profile-login-sessions" />' },
          ProfilePasskeyCard: { template: '<div data-testid="profile-passkeys" />' },
          ProfilePasswordForm: { template: '<div data-testid="profile-password-form" />' },
          ProfileTotpCard: { template: '<div data-testid="profile-totp-card" />' }
        }
      }
    })

    await flushPromises()

    const shell = wrapper.get('[data-testid="profile-shell"]')
    expect(shell.findAll('[role="tab"]').map(tab => tab.text())).toEqual(['profile.tabs.profile', 'profile.tabs.security', 'profile.tabs.notifications'])
    expect(shell.get('[role="tab"][aria-selected="true"]').text()).toBe('profile.tabs.profile')
    expect(shell.get('[data-testid="profile-info-card"]').get('[data-testid="profile-auth-bindings-panel"]').exists()).toBe(true)

    await shell.findAll('[role="tab"]')[1].trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.query.tab).toBe('security')
    expect(shell.get('[role="tab"][aria-selected="true"]').text()).toBe('profile.tabs.security')
    for (const id of ['profile-login-sessions', 'profile-password-form', 'profile-totp-card', 'profile-passkeys']) {
      expect(shell.find(`[data-testid="${id}"]`).exists()).toBe(true)
    }
    await shell.findAll('[role="tab"]')[2].trigger('click')
    await flushPromises()
    expect(shell.find('[data-testid="profile-webhook-card"]').isVisible()).toBe(true)
    expect(shell.get('[data-testid="profile-balance-notify-card"]').isVisible()).toBe(true)
    wrapper.unmount()
  })
})
