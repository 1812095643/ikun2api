<template>
  <AuthPanel :title="t('auth.welcomeBack')">
    <form class="auth-form" novalidate @submit.prevent="handleLogin">
      <AntAlert v-if="settingsFailed" type="warning" show-icon :message="t('auth.page.retrySettings')">
        <template #action><AntButton size="small" @click="loadSettings">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>

      <AuthField id="email" v-model:value="email" :label="t('auth.emailLabel')" type="email"
        name="email" required autocomplete="username" :error="errors.email" :disabled="authActionDisabled"
        :last-used="lastMethod === 'password' && (showOAuthLogin || showPasskeyLogin)" :placeholder="t('auth.emailPlaceholder')" />
      <AuthField id="password" ref="passwordField" v-model:value="formData.password" :label="t('auth.passwordLabel')" type="password"
        name="password" required autocomplete="current-password" :error="errors.password"
        :disabled="authActionDisabled" :placeholder="t('auth.passwordPlaceholder')">
        <template v-if="publicSettingsLoaded && !backendModeEnabled" #action>
          <button type="button" class="auth-link" :disabled="accountSwitchBusy" @click="handleRecovery">{{ t('auth.forgotPassword') }}</button>
        </template>
      </AuthField>

      <component :is="AuthPreviewCaptcha" v-if="preview && AuthPreviewCaptcha" @change="previewVerified = $event" />
      <div v-else-if="captchaEnabled" class="auth-captcha">
        <TurnstileWidget
          ref="turnstileRef"
          :turnstile-enabled="turnstileEnabled"
          :turnstile-site-key="turnstileSiteKey"
          :tencent-enabled="tencentCaptchaEnabled"
          :tencent-app-id="tencentCaptchaAppId"
          :tencent-region="tencentCaptchaRegion"
          :aliyun-enabled="aliyunCaptchaEnabled"
          :aliyun-scene-id="aliyunCaptchaSceneId"
          :aliyun-prefix="aliyunCaptchaPrefix"
          :aliyun-region="aliyunCaptchaRegion"
          @verify="onTurnstileVerify"
          @expire="onTurnstileExpire"
          @error="onTurnstileError"
        />
        <p v-if="errors.turnstile" class="auth-field-message is-error" role="alert">{{ errors.turnstile }}</p>
      </div>

      <LoginAgreementPrompt v-if="agreement" v-bind="agreement" :disabled="accountSwitchBusy"
        @change="setAgreementAccepted" @open="requireAgreement" />

      <AntButton type="primary" html-type="submit" size="large" block class="auth-primary"
        :loading="isLoading" :disabled="authActionDisabled || captchaIncomplete">
        {{ isLoading ? t('auth.signingIn') : t('auth.signIn') }}
      </AntButton>
    </form>

    <AuthAlternatives v-if="showPasskeyLogin || showOAuthLogin" @click.capture="guardAlternatives">
      <AntButton v-if="showPasskeyLogin" class="auth-provider-button" data-testid="passkey-sign-in" :loading="passkeyLoading"
        :disabled="authActionDisabled" @click="handlePasskeyLogin">
        <template #icon><KeyOutlined aria-hidden="true" /></template>
        {{ passkeyLoading ? t('auth.passkeySigningIn') : t('auth.passkeySignIn') }}
        <span v-if="lastMethod === 'passkey'" class="auth-last-used">{{ t('auth.page.lastUsed') }}</span>
      </AntButton>

      <template v-if="showOAuthLogin">
        <EmailOAuthButtons :disabled="authActionDisabled" :github-enabled="githubOAuthEnabled"
          :google-enabled="googleOAuthEnabled" :preview="preview" :show-divider="false" @start="handleOAuthStart" />
        <LinuxDoOAuthSection v-if="linuxdoOAuthEnabled" :disabled="authActionDisabled"
          :show-divider="false" @start="handleOAuthStart" />
        <DingTalkOAuthSection v-if="dingtalkOAuthEnabled" :disabled="authActionDisabled"
          :show-divider="false" @start="handleOAuthStart" />
        <WechatOAuthSection v-if="wechatOAuthEnabled" :disabled="authActionDisabled"
          :show-divider="false" @start="handleOAuthStart" />
        <OidcOAuthSection v-if="oidcOAuthEnabled" :disabled="authActionDisabled"
          :provider-name="oidcOAuthProviderName" :show-divider="false" @start="handleOAuthStart" />
      </template>
    </AuthAlternatives>

    <template v-if="canRegister" #footer>
      <nav class="auth-account-switch" :aria-label="t('auth.page.accountNavigation')">
        <span class="auth-account-prompt">
          {{ t('auth.page.noAccount') }}
          <button type="button" class="auth-link" :disabled="accountSwitchBusy" @click="emit('register')">{{ t('auth.page.registerAction') }}</button>
        </span>
      </nav>
    </template>

    <TotpLoginModal v-if="show2FAModal" ref="totpModalRef" :temp-token="totpTempToken"
      :user-email-masked="totpUserEmailMasked" @verify="handle2FAVerify" @cancel="handle2FACancel" />
  </AuthPanel>
  <AntModal v-model:open="recoveryHelp" :title="t('auth.forgotPassword')" :width="420" centered :footer="null">
    <p>{{ t('auth.passwordResetUnavailable') }}</p>
    <div v-if="appStore.contactInfo?.trim()" class="mt-3 whitespace-pre-wrap break-words">
      <strong>{{ t('common.contactSupport') }}</strong>
      <p>{{ appStore.contactInfo.trim() }}</p>
    </div>
    <div class="mt-4 flex justify-end gap-2">
      <AntButton @click="recoveryHelp = false">{{ t('common.close') }}</AntButton>
      <AntButton type="primary" href="/tutorial/account" target="_blank" rel="noopener noreferrer">{{ t('auth.page.accountHelp') }}</AntButton>
    </div>
  </AntModal>
</template>

<script setup lang="ts">
import { redirectAfterAuth } from '@/components/auth/redirectAfterAuth'
import AntModal from 'ant-design-vue/es/modal'
import { computed, ref, reactive, onMounted, nextTick, watch, useTemplateRef } from 'vue'
import { useLoginAgreement } from '@/components/auth/useLoginAgreement'
import { isValidEmail } from '@/components/auth/authFields'
import { lastLoginMethod, rememberLoginMethod } from '@/components/auth/loginMethod'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { KeyOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AuthAlternatives from '@/components/auth/AuthAlternatives.vue'
import AuthField from '@/components/auth/AuthField.vue'
import { focusFirstAuthError } from '@/components/auth/authFormFocus'
import AuthPanel from '@/components/auth/AuthPanel.vue'
import { AuthPreviewCaptcha, isLocalAuthPreview, withAuthPreviewSettings } from '@/components/auth/authPreview'
import LinuxDoOAuthSection from '@/components/auth/LinuxDoOAuthSection.vue'
import DingTalkOAuthSection from '@/components/auth/DingTalkOAuthSection.vue'
import OidcOAuthSection from '@/components/auth/OidcOAuthSection.vue'
import WechatOAuthSection from '@/components/auth/WechatOAuthSection.vue'
import EmailOAuthButtons from '@/components/auth/EmailOAuthButtons.vue'
import LoginAgreementPrompt from '@/components/auth/LoginAgreementPrompt.vue'
import TotpLoginModal from '@/components/auth/TotpLoginModal.vue'
import TurnstileWidget from '@/components/CaptchaChallenge.vue'
import { useAuthStore, useAppStore } from '@/stores'
import {
  buildOAuthLoginStartURL,
  getPublicSettings,
  isTotp2FARequired,
  isWeChatWebOAuthEnabled,
  startOAuthLogin,
  type OAuthLoginStart
} from '@/api/auth'
import type {
  ActionCaptchaRequestProof,
  TotpLoginResponse
} from '@/types'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { clearAllAffiliateReferralCodes } from '@/utils/oauthAffiliate'

const { t } = useI18n()
const email = defineModel<string>('email', { default: '' })
const emit = defineEmits<{ register: []; recover: [] }>()
const props = defineProps<{ focusPassword?: boolean }>()
const passwordField = useTemplateRef<InstanceType<typeof AuthField>>('passwordField')
const lastMethod = lastLoginMethod()
const settingsFailed = ref(false)

// ==================== Router & Stores ====================

const router = useRouter()
const authStore = useAuthStore()
const appStore = useAppStore()

// ==================== State ====================

const isLoading = ref<boolean>(false)
const passkeyLoading = ref<boolean>(false)
const publicSettingsLoaded = ref<boolean>(false)
const preview = isLocalAuthPreview()
const previewVerified = ref(false)

// Public settings
const registrationEnabled = ref<boolean>(false)
const turnstileEnabled = ref<boolean>(false)
const turnstileSiteKey = ref<string>('')
const tencentCaptchaEnabled = ref<boolean>(false)
const tencentCaptchaAppId = ref<string>('')
const tencentCaptchaRegion = ref<string>('cn')
const aliyunCaptchaEnabled = ref<boolean>(false)
const aliyunCaptchaSceneId = ref<string>('')
const aliyunCaptchaPrefix = ref<string>('')
const aliyunCaptchaRegion = ref<string>('cn')
const linuxdoOAuthEnabled = ref<boolean>(false)
const dingtalkOAuthEnabled = ref<boolean>(false)
const wechatOAuthEnabled = ref<boolean>(false)
const backendModeEnabled = ref<boolean>(false)
const oidcOAuthEnabled = ref<boolean>(false)
const oidcOAuthProviderName = ref<string>('OIDC')
const githubOAuthEnabled = ref<boolean>(false)
const googleOAuthEnabled = ref<boolean>(false)
const recoveryHelp = ref(false)
const passwordResetEnabled = ref<boolean>(false)
const passkeyEnabled = ref(false)
const { agreement, applyLoginAgreementSettings, requireAgreement, guardAlternatives, setAgreementAccepted } = useLoginAgreement()

// Turnstile
const turnstileRef = ref<InstanceType<typeof TurnstileWidget> | null>(null)
const turnstileToken = ref<string>('')
const tencentCaptchaRandstr = ref<string>('')
const aliyunCaptchaReady = computed(
  () =>
    aliyunCaptchaEnabled.value &&
    Boolean(aliyunCaptchaSceneId.value) &&
    Boolean(aliyunCaptchaPrefix.value)
)
// 动作触发式验证码（腾讯/阿里云）：提交、OAuth 启动、passkey 时弹窗验证
const actionCaptchaEnabled = computed(
  () =>
    (tencentCaptchaEnabled.value && Boolean(tencentCaptchaAppId.value)) ||
    aliyunCaptchaReady.value
)
const captchaEnabled = computed(
  () =>
    (turnstileEnabled.value && Boolean(turnstileSiteKey.value)) || actionCaptchaEnabled.value
)

// 2FA state
const show2FAModal = ref<boolean>(false)
const totpTempToken = ref<string>('')
const totpUserEmailMasked = ref<string>('')
const totpModalRef = ref<InstanceType<typeof TotpLoginModal> | null>(null)

const formData = reactive({
  password: ''
})

const errors = reactive({
  email: '',
  password: '',
  turnstile: ''
})

watch(email, () => { errors.email = '' })
watch(() => formData.password, () => { errors.password = '' })

const authActionDisabled = computed(
  () => isLoading.value || passkeyLoading.value || !publicSettingsLoaded.value || show2FAModal.value
)
const accountSwitchBusy = computed(() => isLoading.value || passkeyLoading.value || show2FAModal.value)
const canRegister = computed(() => !backendModeEnabled.value && publicSettingsLoaded.value && registrationEnabled.value)
const captchaIncomplete = computed(() => preview ? !previewVerified.value : turnstileEnabled.value && !turnstileToken.value)

const showPasskeyLogin = computed(
  () => passkeyEnabled.value && typeof window.PublicKeyCredential !== 'undefined'
)

const showOAuthLogin = computed(
  () =>
    !backendModeEnabled.value &&
    (linuxdoOAuthEnabled.value ||
      dingtalkOAuthEnabled.value ||
      wechatOAuthEnabled.value ||
      oidcOAuthEnabled.value ||
      githubOAuthEnabled.value ||
      googleOAuthEnabled.value)
)

// ==================== Lifecycle ====================

onMounted(async () => {
  const expiredFlag = sessionStorage.getItem('auth_expired')
  if (expiredFlag) {
    sessionStorage.removeItem('auth_expired')
    appStore.showWarning(t('auth.reloginRequired'), 3500)
  }
  await loadSettings()
})

async function loadSettings() {
  settingsFailed.value = false
  try {
    const settings = withAuthPreviewSettings(await getPublicSettings())
    registrationEnabled.value = settings.registration_enabled === true
    turnstileEnabled.value = settings.turnstile_enabled
    turnstileSiteKey.value = settings.turnstile_site_key || ''
    tencentCaptchaEnabled.value = settings.tencent_captcha_enabled === true
    tencentCaptchaAppId.value = settings.tencent_captcha_app_id || ''
    tencentCaptchaRegion.value = settings.tencent_captcha_region || 'cn'
    aliyunCaptchaEnabled.value = settings.aliyun_captcha_enabled === true
    aliyunCaptchaSceneId.value = settings.aliyun_captcha_scene_id || ''
    aliyunCaptchaPrefix.value = settings.aliyun_captcha_prefix || ''
    aliyunCaptchaRegion.value = settings.aliyun_captcha_region || 'cn'
    linuxdoOAuthEnabled.value = settings.linuxdo_oauth_enabled
    dingtalkOAuthEnabled.value = settings.dingtalk_oauth_enabled ?? false
    wechatOAuthEnabled.value = isWeChatWebOAuthEnabled(settings)
    oidcOAuthEnabled.value = settings.oidc_oauth_enabled
    oidcOAuthProviderName.value = settings.oidc_oauth_provider_name || 'OIDC'
    githubOAuthEnabled.value = settings.github_oauth_enabled
    googleOAuthEnabled.value = settings.google_oauth_enabled
    backendModeEnabled.value = settings.backend_mode_enabled
    passwordResetEnabled.value = settings.password_reset_enabled
    passkeyEnabled.value = settings.passkey_enabled === true
    applyLoginAgreementSettings(settings)
    publicSettingsLoaded.value = true
    if (props.focusPassword && email.value && !agreement.value?.visible) {
      await nextTick()
      passwordField.value?.focus()
    }
  } catch (error) {
    console.error('Failed to load public settings:', error)
    settingsFailed.value = true
  }
}

// ==================== Turnstile Handlers ====================

function onTurnstileVerify(token: string, randstr = ''): void {
  turnstileToken.value = token
  tencentCaptchaRandstr.value = randstr
  errors.turnstile = ''
}

function onTurnstileExpire(): void {
  turnstileToken.value = ''
  tencentCaptchaRandstr.value = ''
  errors.turnstile = t('auth.turnstileExpired')
}

function onTurnstileError(): void {
  turnstileToken.value = ''
  tencentCaptchaRandstr.value = ''
  errors.turnstile = t('auth.turnstileFailed')
}

function resetCaptchaProof(): void {
  turnstileRef.value?.reset()
  turnstileToken.value = ''
  tencentCaptchaRandstr.value = ''
  errors.turnstile = ''
}

async function acquireActionProof(): Promise<boolean> {
  if (!actionCaptchaEnabled.value) return true

  const proof = await turnstileRef.value?.verifyAction()
  if (!proof) return false

  turnstileToken.value = proof.token
  tencentCaptchaRandstr.value = proof.randstr
  return true
}

// ==================== Validation ====================

function validateForm(): boolean {
  // Reset errors
  errors.email = ''
  errors.password = ''
  errors.turnstile = ''

  let isValid = true

  if (!requireAgreement()) return false

  // Email validation
  if (!email.value.trim()) {
    errors.email = t('auth.emailRequired')
    isValid = false
  } else if (!isValidEmail(email.value)) {
    errors.email = t('auth.invalidEmail')
    isValid = false
  }

  // Password validation
  if (!formData.password) {
    errors.password = t('auth.passwordRequired')
    isValid = false
  } else if (formData.password.length < 6) {
    errors.password = t('auth.passwordMinLength')
    isValid = false
  }

  // Turnstile validation
  if (captchaIncomplete.value) {
    errors.turnstile = t('auth.completeVerification')
    isValid = false
  }

  return isValid
}

// ==================== Form Handlers ====================

function handleRecovery() {
  if (passwordResetEnabled.value) emit('recover')
  else recoveryHelp.value = true
}

function showLoginError(error: unknown, fallback: string) {
  const message = extractI18nErrorMessage(error, t, 'auth.errors', fallback)
  // 兼容仅返回英文提示、未提供 INVALID_CREDENTIALS 的旧接口。
  const invalidCredentials = /^invalid email or password\.?$/i.test(message.trim())
  appStore.showError(invalidCredentials ? t('auth.errors.INVALID_CREDENTIALS') : message, 3500)
}

async function handleLogin(event: SubmitEvent): Promise<void> {
  if (authActionDisabled.value) return

  // Validate form
  if (!validateForm()) {
    focusFirstAuthError(event)
    return
  }

  if (preview) {
    appStore.showInfo(t('auth.page.previewSubmit'))
    return
  }

  isLoading.value = true

  try {
    if (!(await acquireActionProof())) return
    // Call auth store login（阿里云 captchaVerifyParam 复用 turnstile_token 字段）
    const response = await authStore.login({
      email: email.value.trim(),
      password: formData.password,
      turnstile_token:
        turnstileEnabled.value || aliyunCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_ticket: tencentCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_randstr: tencentCaptchaEnabled.value
        ? tencentCaptchaRandstr.value
        : undefined
    })

    // Check if 2FA is required
    if (isTotp2FARequired(response)) {
      const totpResponse = response as TotpLoginResponse
      totpTempToken.value = totpResponse.temp_token || ''
      totpUserEmailMasked.value = totpResponse.user_email_masked || ''
      show2FAModal.value = true
      isLoading.value = false
      return
    }

    rememberLoginMethod('password')
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))

    // Redirect to dashboard or intended route
    const redirectTo = redirectAfterAuth(router.currentRoute.value.query.redirect)
    await router.push(redirectTo)
  } catch (error: unknown) {
    showLoginError(error, t('auth.loginFailed'))
  } finally {
    if (captchaEnabled.value) {
      resetCaptchaProof()
    }
    isLoading.value = false
  }
}

async function handlePasskeyLogin(): Promise<void> {
  if (authActionDisabled.value || !requireAgreement()) return

  passkeyLoading.value = true
  try {
    let proof: ActionCaptchaRequestProof | undefined
    if (actionCaptchaEnabled.value) {
      const result = await turnstileRef.value?.verifyAction()
      if (!result) return
      proof = tencentCaptchaEnabled.value
        ? {
            tencent_captcha_ticket: result.token,
            tencent_captcha_randstr: result.randstr
          }
        : { turnstile_token: result.token }
    }

    await authStore.loginWithPasskey(proof)
    rememberLoginMethod('passkey')
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))
    const redirectTo = redirectAfterAuth(router.currentRoute.value.query.redirect)
    await router.push(redirectTo)
  } catch (error: unknown) {
    const fallback = error instanceof DOMException && error.name === 'NotAllowedError'
      ? t('auth.passkeyCancelled')
      : t('auth.passkeyFailed')
    showLoginError(error, fallback)
  } finally {
    if (actionCaptchaEnabled.value) {
      resetCaptchaProof()
    }
    passkeyLoading.value = false
  }
}

async function handleOAuthStart(request: OAuthLoginStart): Promise<void> {
  if (authActionDisabled.value || !requireAgreement()) return
  if (preview) {
    appStore.showInfo(t('auth.page.previewOAuth', { provider: request.provider === 'github' ? 'GitHub' : 'Google' }))
    return
  }

  if (!actionCaptchaEnabled.value) {
    window.location.href = buildOAuthLoginStartURL(request)
    return
  }

  isLoading.value = true
  try {
    const proof = await turnstileRef.value?.verifyAction()
    if (!proof) return

    const result = await startOAuthLogin(
      request,
      tencentCaptchaEnabled.value
        ? {
            tencent_captcha_ticket: proof.token,
            tencent_captcha_randstr: proof.randstr
          }
        : { turnstile_token: proof.token }
    )
    window.location.href = result.authorize_url
  } catch (error: unknown) {
    showLoginError(error, t('auth.turnstileFailed'))
  } finally {
    resetCaptchaProof()
    isLoading.value = false
  }
}

// ==================== 2FA Handlers ====================

async function handle2FAVerify(code: string): Promise<void> {
  if (totpModalRef.value) {
    totpModalRef.value.setVerifying(true)
  }

  try {
    await authStore.login2FA(totpTempToken.value, code)
    rememberLoginMethod('password')

    // Close modal and show success
    show2FAModal.value = false
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))

    // Redirect to dashboard or intended route
    const redirectTo = redirectAfterAuth(router.currentRoute.value.query.redirect)
    await router.push(redirectTo)
  } catch (error: unknown) {
    const err = error as { message?: string; response?: { data?: { message?: string } } }
    const message = err.response?.data?.message || err.message || t('profile.totp.loginFailed')

    if (totpModalRef.value) {
      totpModalRef.value.setError(message)
      totpModalRef.value.setVerifying(false)
    }
  }
}

function handle2FACancel(): void {
  show2FAModal.value = false
  totpTempToken.value = ''
  totpUserEmailMasked.value = ''
}
</script>
