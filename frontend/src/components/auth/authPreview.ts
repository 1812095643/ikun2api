import { defineAsyncComponent } from 'vue'
import type { PublicSettings } from '@/types'

export function isLocalAuthPreview(): boolean {
  return import.meta.env.DEV && typeof window !== 'undefined' && window.location.hostname === 'auth-preview.localhost'
}

export const AuthPreviewCaptcha = import.meta.env.DEV
  ? defineAsyncComponent(() => import('./AuthPreviewCaptcha.vue'))
  : null

export function withAuthPreviewSettings(settings: PublicSettings): PublicSettings {
  if (import.meta.env.DEV && import.meta.env.VITE_PREVIEW_LOGIN_AGREEMENTS === 'true' &&
    ['127.0.0.1', 'localhost'].includes(window.location.hostname) && !settings.login_agreement_enabled) {
    return previewAgreements(settings)
  }
  if (!isLocalAuthPreview()) return settings

  // 演示只在本机预览域名生效，并且不使用生产验证码或 OAuth 配置。
  return {
    ...previewAgreements(settings),
    registration_enabled: true,
    email_verify_enabled: true,
    password_reset_enabled: true,
    github_oauth_enabled: true,
    google_oauth_enabled: true,
    passkey_enabled: false,
    linuxdo_oauth_enabled: false,
    dingtalk_oauth_enabled: false,
    oidc_oauth_enabled: false,
    wechat_oauth_enabled: false,
    wechat_oauth_open_enabled: false,
    wechat_oauth_mp_enabled: false,
    turnstile_enabled: false,
    tencent_captcha_enabled: false,
    aliyun_captcha_enabled: false,
    promo_code_enabled: false,
    affiliate_enabled: false,
    invitation_code_enabled: false,
    registration_email_suffix_whitelist: [],
  }
}

function previewAgreements(settings: PublicSettings): PublicSettings {
  return {
    ...settings,
    login_agreement_enabled: true,
    login_agreement_mode: 'checkbox',
    login_agreement_revision: `preview:${settings.login_agreement_revision || settings.login_agreement_updated_at}`
  }
}
