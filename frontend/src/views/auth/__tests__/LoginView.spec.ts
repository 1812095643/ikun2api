import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import LoginView from '@/views/auth/LoginView.vue'

const { getPublicSettingsMock, pushMock, warnMock, loginMock } = vi.hoisted(() => ({
  getPublicSettingsMock: vi.fn(),
  warnMock: vi.fn(),
  loginMock: vi.fn(),
  pushMock: vi.fn()
}))

const publicSettings = {
  registration_enabled: true,
  turnstile_enabled: false,
  turnstile_site_key: '',
  tencent_captcha_enabled: false,
  tencent_captcha_app_id: '',
  aliyun_captcha_enabled: false,
  aliyun_captcha_scene_id: '',
  aliyun_captcha_prefix: '',
  linuxdo_oauth_enabled: false,
  dingtalk_oauth_enabled: false,
  wechat_oauth_enabled: false,
  backend_mode_enabled: false,
  oidc_oauth_enabled: false,
  oidc_oauth_provider_name: 'OIDC',
  github_oauth_enabled: false,
  google_oauth_enabled: false,
  password_reset_enabled: false,
  passkey_enabled: false,
  login_agreement_enabled: false,
  login_agreement_documents: []
}

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: pushMock,
    currentRoute: { value: { query: {} } }
  })
}))

vi.mock('vue-i18n', () => ({
  createI18n: () => ({
    global: {
      t: (key: string) => key
    }
  }),
  useI18n: () => ({
    t: (key: string) => key
  })
}))

vi.mock('@/stores', () => ({
  useAuthStore: () => ({
    login: loginMock,
    loginWithPasskey: vi.fn(),
    login2FA: vi.fn()
  }),
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showWarning: warnMock
  })
}))

vi.mock('@/api/auth', () => ({
  buildOAuthLoginStartURL: vi.fn(),
  getPublicSettings: (...args: unknown[]) => getPublicSettingsMock(...args),
  isTotp2FARequired: vi.fn(() => false),
  isWeChatWebOAuthEnabled: vi.fn(() => false),
  startOAuthLogin: vi.fn()
}))

function mountLogin() {
  return mount(LoginView, {
    global: {
      stubs: {
        AuthPanel: { template: '<div><slot /><slot name="footer" /></div>' },
        DingTalkOAuthSection: true,
        EmailOAuthButtons: true,
        Icon: true,
        LinuxDoOAuthSection: true,
        OidcOAuthSection: true,
        RouterLink: { template: '<a><slot /></a>' },
        TotpLoginModal: true,
        TurnstileWidget: true,
        WechatOAuthSection: true,
        transition: false
      }
    }
  })
}

describe('LoginView registration entry', () => {
  beforeEach(() => {
    warnMock.mockClear()
    loginMock.mockReset()
    localStorage.removeItem('sub2api_login_agreement_consent')
    getPublicSettingsMock.mockReset()
    pushMock.mockReset()
    getPublicSettingsMock.mockResolvedValue(publicSettings)
  })

  it('会话过期只提示一次，不在表单保留错误框', async () => {
    sessionStorage.setItem('auth_expired', '1')
    const wrapper = mountLogin()
    await flushPromises()
    expect(warnMock).toHaveBeenCalledWith('auth.reloginRequired', 3500)
    expect(wrapper.find('form .ant-alert').exists()).toBe(false)
    wrapper.unmount()
    const remounted = mountLogin()
    await flushPromises()
    expect(warnMock).toHaveBeenCalledTimes(1)
    remounted.unmount()
  })

  it('可先填写账号，阅读弹窗解锁并明确同意后才能登录，协议更新后重新确认', async () => {
    const settings = {
      ...publicSettings,
      login_agreement_enabled: true,
      login_agreement_mode: 'checkbox',
      login_agreement_revision: 'v1',
      login_agreement_documents: [
        { id: 'terms', title: '服务条款', content_md: '版本一' },
        { id: 'policy', title: '使用政策', content_md: '' }
      ]
    }
    getPublicSettingsMock.mockResolvedValue(settings)
    const wrapper = mountLogin()
    await flushPromises()
    await wrapper.get('#email').setValue('user@example.com')
    await wrapper.get('#password').setValue('test-password')
    await wrapper.get('form').trigger('submit')
    expect(loginMock).not.toHaveBeenCalled()
    expect(wrapper.findAll('.auth-consent button')).toHaveLength(1)
    expect(wrapper.get('.auth-consent').text()).not.toContain('服务条款')
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
    try {
      await wrapper.get('#login-agreement-consent').setValue(true)
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('#login-agreement-consent').element.checked).toBe(false)
      const dialog = document.body.querySelector<HTMLElement>('.ant-modal')!
      const actions = dialog.querySelectorAll<HTMLButtonElement>('.agreement-actions button')
      expect(dialog.querySelectorAll('[role="tab"]')).toHaveLength(2)
      expect(actions).toHaveLength(1)
      expect(actions[0].textContent).toBe('legal.loginAgreementPrompt.accept')
      await vi.advanceTimersByTimeAsync(4000)
      expect(actions[0].disabled).toBe(true)
      expect(dialog.querySelector('.ant-modal-close')).toBeNull()
      await vi.advanceTimersByTimeAsync(1000)
      expect(actions[0].disabled).toBe(false)
      actions[0].click()
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('#login-agreement-consent').element.checked).toBe(true)
      await wrapper.get('.auth-consent button').trigger('click')
      await flushPromises()
      const reopened = document.body.querySelector<HTMLButtonElement>('.agreement-actions button')!
      expect(reopened.textContent).toBe('legal.loginAgreementPrompt.accept')
      expect(reopened.disabled).toBe(true)
      await vi.advanceTimersByTimeAsync(5000)
      reopened.click()
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('#login-agreement-consent').element.checked).toBe(true)
    } finally {
      vi.useRealTimers()
    }
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(loginMock).toHaveBeenCalledTimes(1)
    wrapper.unmount()
    const same = mountLogin()
    await flushPromises()
    expect(same.get<HTMLInputElement>('#login-agreement-consent').element.checked).toBe(true)
    same.unmount()
    getPublicSettingsMock.mockResolvedValue({ ...settings, login_agreement_revision: 'v2' })
    const revised = mountLogin()
    await flushPromises()
    expect(revised.get<HTMLInputElement>('#login-agreement-consent').element.checked).toBe(false)
    revised.unmount()
  })

  it('shows the registration entry when registration is enabled', async () => {
    const wrapper = mountLogin()
    await flushPromises()

    const register = wrapper.findAll('button').find(button => button.text() === 'auth.page.registerAction')
    expect(register).toBeDefined()
    await register?.trigger('click')
    expect(wrapper.emitted('register')).toEqual([[]])
    expect(pushMock).not.toHaveBeenCalled()
  })

  it('hides the registration entry when registration is disabled', async () => {
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings,
      registration_enabled: false
    })

    const wrapper = mountLogin()
    await flushPromises()

    expect(wrapper.findAll('button').some(button => button.text() === 'auth.page.registerAction')).toBe(false)
  })
})
