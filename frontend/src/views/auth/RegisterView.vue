<template>
  <AuthPanel :title="t('auth.createAccount')"
    :registration-step="registrationEnabled && emailVerifyEnabled ? 0 : undefined">
    <AntAlert v-if="settingsFailed" type="warning" show-icon :message="t('auth.page.retrySettings')">
      <template #action><AntButton size="small" @click="loadSettings">{{ t('common.tryAgain') }}</AntButton></template>
    </AntAlert>
    <AntAlert v-else-if="!registrationEnabled && settingsLoaded" type="warning" show-icon :message="t('auth.registrationDisabled')" />

    <form v-else class="auth-form" novalidate @submit.prevent="handleRegister">
      <AntAlert v-if="errorMessage" type="error" show-icon :message="errorMessage" />
      <AuthField id="email" v-model:value="email" :label="t('auth.emailLabel')" type="email"
        name="email" required autocomplete="email" :disabled="registrationActionDisabled" :error="errors.email"
        :email-domains="registrationEmailSuffixWhitelist" :placeholder="t('auth.emailPlaceholder')" />
      <AuthField id="password" v-model:value="formData.password" :label="t('auth.passwordLabel')" type="password"
        name="password" required autocomplete="new-password" :disabled="registrationActionDisabled"
        :hint="t('auth.passwordHint')" :error="errors.password" />
      <AuthField id="confirmPassword" v-model:value="confirmPassword" :label="t('auth.confirmPassword')" type="password"
        name="confirm-password" required autocomplete="new-password" :disabled="registrationActionDisabled"
        :valid="matches" :error="errors.confirmPassword" @blur="validateConfirmation" />

      <AuthField v-if="invitationCodeEnabled" id="invitation_code" v-model:value="formData.invitation_code"
        :label="t('auth.invitationCodeLabel')" required autocomplete="off" :disabled="registrationActionDisabled"
        :valid="invitationValidation.valid"
        :hint="invitationValidation.valid ? t('auth.invitationCodeValid') : undefined"
        :error="errors.invitation_code || (invitationValidation.invalid ? invitationValidation.message : '')"
        :placeholder="t('auth.invitationCodePlaceholder')" @input="handleInvitationCodeInput">
        <template v-if="invitationValidating || invitationValidation.valid" #trailing>
          <LoadingOutlined v-if="invitationValidating" />
          <CheckCircleOutlined v-else class="is-valid" />
        </template>
      </AuthField>
      <div v-if="optionalCodes.length" class="auth-optional-codes">
        <button type="button" class="auth-link" :aria-expanded="codesOpen" aria-controls="register-optional-fields" @click="codesOpen = !codesOpen">
          <DownOutlined :class="{ expanded: codesOpen }" />{{ t('auth.page.optionalCode', { codes: optionalCodes.join(' / ') }) }}
        </button>
        <div v-show="codesOpen" id="register-optional-fields" class="auth-codes" :class="{ 'auth-fields-row': optionalCodes.length > 1 }">
          <div v-if="affiliateEnabled" data-testid="affiliate-invitation-field">
            <AuthField id="affiliate_code" v-model:value="formData.aff_code" :label="t('affiliate.firstRecharge.referralCode')"
              optional autocomplete="off" :disabled="registrationActionDisabled" :placeholder="t('affiliate.firstRecharge.referralCode')"
              :hint="firstRechargeHint || undefined" @update:value="!$event.trim() && clearAffiliateReferralCode()" />
          </div>
          <AuthField v-if="promoCodeEnabled" id="promo_code" v-model:value="formData.promo_code"
            :label="t('auth.promoCodeLabel')" optional autocomplete="off" :disabled="registrationActionDisabled"
            :valid="promoValidation.valid"
            :hint="promoValidation.valid ? t('auth.promoCodeValid', { amount: promoValidation.bonusAmount?.toFixed(2) }) : undefined"
            :error="promoValidation.invalid ? promoValidation.message : undefined" @input="handlePromoCodeInput">
            <template v-if="promoValidating || promoValidation.valid" #trailing>
              <LoadingOutlined v-if="promoValidating" />
              <CheckCircleOutlined v-else class="is-valid" />
            </template>
          </AuthField>
        </div>
      </div>

      <component :is="AuthPreviewCaptcha" v-if="preview && AuthPreviewCaptcha" @change="previewVerified = $event" />
      <div v-else-if="captchaEnabled" class="auth-captcha" data-testid="registration-turnstile">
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

      <LoginAgreementPrompt v-if="agreement" v-bind="agreement" :disabled="isLoading"
        @change="setAgreementAccepted" @open="requireAgreement" />
      <AntButton type="primary" html-type="submit" size="large" block class="auth-primary"
        :loading="isLoading" :disabled="registrationActionDisabled || captchaIncomplete">
        {{ isLoading ? t('auth.processing') : t(emailVerifyEnabled ? 'auth.page.verifyNext' : 'auth.createAccount') }}
      </AntButton>
    </form>

    <AuthAlternatives v-if="registrationEnabled && showOAuthLogin" @click.capture="guardAlternatives">
      <EmailOAuthButtons :disabled="registrationActionDisabled" :aff-code="formData.aff_code"
        :promo-code="formData.promo_code" :github-enabled="githubOAuthEnabled" :google-enabled="googleOAuthEnabled"
        :preview="preview" :show-divider="false" @start="handleOAuthStart" />
      <LinuxDoOAuthSection v-if="linuxdoOAuthEnabled" :disabled="registrationActionDisabled" :aff-code="formData.aff_code"
        :promo-code="formData.promo_code" :show-divider="false" @start="handleOAuthStart" />
      <WechatOAuthSection v-if="wechatOAuthEnabled" :disabled="registrationActionDisabled" :aff-code="formData.aff_code"
        :show-divider="false" @start="handleOAuthStart" />
      <OidcOAuthSection v-if="oidcOAuthEnabled" :disabled="registrationActionDisabled" :provider-name="oidcOAuthProviderName"
        :aff-code="formData.aff_code" :show-divider="false" @start="handleOAuthStart" />
    </AuthAlternatives>
    <template #footer>
      <nav class="auth-account-switch" :aria-label="t('auth.page.accountNavigation')">
        <button type="button" class="auth-link" :disabled="isLoading" @click="emit('login')">{{ t('auth.page.backToAccount') }}</button>
      </nav>
    </template>
  </AuthPanel>
</template>

<script setup lang="ts">
import { redirectAfterAuth } from '@/components/auth/redirectAfterAuth'
import { DEFAULT_SITE_NAME } from '@/utils/branding'
import { computed, ref, reactive, onMounted, onUnmounted, watch, toRef } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { businessMoney } from '@/utils/business'
import type { FirstRechargeDiscount } from '@/types/payment'
import { useLoginAgreement } from '@/components/auth/useLoginAgreement'
import { isValidEmail, usePasswordPair } from '@/components/auth/authFields'
import { rememberLoginMethod } from '@/components/auth/loginMethod'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { CheckCircleOutlined, DownOutlined, LoadingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AuthAlternatives from '@/components/auth/AuthAlternatives.vue'
import AuthField from '@/components/auth/AuthField.vue'
import { focusFirstAuthError } from '@/components/auth/authFormFocus'
import AuthPanel from '@/components/auth/AuthPanel.vue'
import { AuthPreviewCaptcha, isLocalAuthPreview, withAuthPreviewSettings } from '@/components/auth/authPreview'
import LinuxDoOAuthSection from '@/components/auth/LinuxDoOAuthSection.vue'
import OidcOAuthSection from '@/components/auth/OidcOAuthSection.vue'
import WechatOAuthSection from '@/components/auth/WechatOAuthSection.vue'
import EmailOAuthButtons from '@/components/auth/EmailOAuthButtons.vue'
import LoginAgreementPrompt from '@/components/auth/LoginAgreementPrompt.vue'
import TurnstileWidget from '@/components/CaptchaChallenge.vue'
import { useAuthStore, useAppStore } from '@/stores'
import {
  buildOAuthLoginStartURL,
  getPublicSettings,
  isWeChatWebOAuthEnabled,
  startOAuthLogin,
  type OAuthLoginStart,
  validatePromoCode,
  previewFirstRecharge,
  validateInvitationCode
} from '@/api/auth'
import { buildAuthErrorMessage } from '@/utils/authError'
import { extractApiErrorCode, extractI18nErrorMessage } from '@/utils/apiError'
import {
  formatRegistrationEmailSuffixWhitelistForMessage,
  isRegistrationEmailSuffixAllowed,
  normalizeRegistrationEmailSuffixWhitelist
} from '@/utils/registrationEmailPolicy'
import {
  clearAffiliateReferralCode,
  loadAffiliateReferralCode,
  resolveAffiliateReferralCode
} from '@/utils/oauthAffiliate'
import type { RegisterRequest } from '@/types'

const { t, locale } = useI18n()
const email = defineModel<string>('email', { default: '' })
const emit = defineEmits<{ login: []; verify: [draft: RegisterRequest] }>()
const props = defineProps<{ previousCodes?: Pick<RegisterRequest, 'invitation_code' | 'aff_code' | 'promo_code'> }>()
const settingsFailed = ref(false)

// ==================== Router & Stores ====================

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const appStore = useAppStore()

// ==================== State ====================

const isLoading = ref<boolean>(false)
const settingsLoaded = ref<boolean>(false)
const errorMessage = ref<string>('')
const confirmPassword = ref('')
const preview = isLocalAuthPreview()
const previewVerified = ref(false)

// Public settings
const registrationEnabled = ref<boolean>(true)
const emailVerifyEnabled = ref<boolean>(false)
// Public settings are injected into the app store before Vue mounts. Use that
// value for the first render so a disabled promo-code field never flashes
// while the async settings request is still in flight. If injection is
// unavailable, fail closed until the request explicitly enables the field.
const promoCodeEnabled = ref<boolean>(
  appStore.cachedPublicSettings?.promo_code_enabled === true
)
const invitationCodeEnabled = ref<boolean>(false)
const affiliateEnabled = ref<boolean>(false)
const turnstileEnabled = ref<boolean>(false)
const turnstileSiteKey = ref<string>('')
const tencentCaptchaEnabled = ref<boolean>(false)
const tencentCaptchaAppId = ref<string>('')
const tencentCaptchaRegion = ref<string>('cn')
const aliyunCaptchaEnabled = ref<boolean>(false)
const aliyunCaptchaSceneId = ref<string>('')
const aliyunCaptchaPrefix = ref<string>('')
const aliyunCaptchaRegion = ref<string>('cn')
const siteName = ref<string>(DEFAULT_SITE_NAME)
const linuxdoOAuthEnabled = ref<boolean>(false)
const wechatOAuthEnabled = ref<boolean>(false)
const oidcOAuthEnabled = ref<boolean>(false)
const oidcOAuthProviderName = ref<string>('OIDC')
const githubOAuthEnabled = ref<boolean>(false)
const googleOAuthEnabled = ref<boolean>(false)
const registrationEmailSuffixWhitelist = ref<string[]>([])
// 域名限量注册开关：开启时非白名单域名可注册 1 个账户（由后端判定），前端不做白名单预检。
const emailDomainQuotaEnabled = ref<boolean>(false)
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
// 动作触发式验证码（腾讯/阿里云）：提交、OAuth 启动时弹窗验证
const actionCaptchaEnabled = computed(
  () =>
    (tencentCaptchaEnabled.value && Boolean(tencentCaptchaAppId.value)) ||
    aliyunCaptchaReady.value
)
const captchaEnabled = computed(
  () =>
    (turnstileEnabled.value && Boolean(turnstileSiteKey.value)) || actionCaptchaEnabled.value
)
const captchaIncomplete = computed(() => preview ? !previewVerified.value : turnstileEnabled.value && !turnstileToken.value)

// Promo code validation
const promoValidating = ref<boolean>(false)
const promoValidation = reactive({
  valid: false,
  invalid: false,
  bonusAmount: null as number | null,
  message: ''
})
let promoValidateTimeout: ReturnType<typeof setTimeout> | null = null

// Invitation code validation
const invitationValidating = ref<boolean>(false)
const invitationValidation = reactive({
  valid: false,
  invalid: false,
  message: ''
})
let invitationValidateTimeout: ReturnType<typeof setTimeout> | null = null

const formData = reactive({
  password: '',
  promo_code: '',
  invitation_code: '',
  aff_code: ''
})

const errors = reactive({
  email: '',
  password: '',
  confirmPassword: '',
  turnstile: '',
  invitation_code: ''
})

const showOAuthLogin = computed(
  () =>
    linuxdoOAuthEnabled.value ||
    wechatOAuthEnabled.value ||
    oidcOAuthEnabled.value ||
    githubOAuthEnabled.value ||
    googleOAuthEnabled.value
)

const registrationActionDisabled = computed(() => isLoading.value || !settingsLoaded.value)
const { matches, validatePasswords, validateConfirmation } = usePasswordPair(toRef(formData, 'password'), confirmPassword, errors)
const codesOpen = ref(false)
const firstRechargeOffer = ref<FirstRechargeDiscount | null>(null)
const firstRechargeHint = computed(() => {
  const offer = firstRechargeOffer.value
  if (!offer || !affiliateEnabled.value) return ''
  return t('affiliate.firstRecharge.headline', { rate: offer.pay_percent / 10, saving: 100 - offer.pay_percent }) +
    ' · ' + (offer.max_discount_usd > 0 ? t('affiliate.firstRecharge.cap', { amount: businessMoney(offer.max_discount_usd) }) : t('affiliate.firstRecharge.uncapped'))
})
watch(() => formData.aff_code, () => { firstRechargeOffer.value = null }, { flush: 'sync' })
watchDebounced([affiliateEnabled, () => formData.aff_code], async ([enabled, raw], _, onCleanup) => {
  const code = raw.trim()
  if (!enabled || !/^[a-z0-9_-]{4,32}$/i.test(code)) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const offer = await previewFirstRecharge(code, controller.signal)
    if (!controller.signal.aborted && formData.aff_code.trim() === code) firstRechargeOffer.value = offer
  } catch {
    // 预览网络异常不阻止注册，资格由服务端注册事务判定。
  }
}, { debounce: 280 })
const optionalCodes = computed(() => [
  affiliateEnabled.value && t('affiliate.firstRecharge.referralCode'),
  promoCodeEnabled.value && t('auth.promoCodeLabel')
].filter(Boolean))
watch(email, () => { errors.email = ''; errorMessage.value = '' })
watch([() => formData.password, confirmPassword], () => { errorMessage.value = '' })

function syncAffiliateReferralCode(): string {
  const code = resolveAffiliateReferralCode(route.query.aff, route.query.aff_code)
  if (code) {
    formData.aff_code = code
  }
  return code
}

// ==================== Lifecycle ====================

onMounted(loadSettings)

async function loadSettings() {
  settingsFailed.value = false
  try {
    const settings = withAuthPreviewSettings(await getPublicSettings())
    registrationEnabled.value = settings.registration_enabled
    emailVerifyEnabled.value = settings.email_verify_enabled
    promoCodeEnabled.value = settings.promo_code_enabled
    invitationCodeEnabled.value = settings.invitation_code_enabled
    affiliateEnabled.value = settings.affiliate_enabled
    turnstileEnabled.value = settings.turnstile_enabled
    turnstileSiteKey.value = settings.turnstile_site_key || ''
    tencentCaptchaEnabled.value = settings.tencent_captcha_enabled === true
    tencentCaptchaAppId.value = settings.tencent_captcha_app_id || ''
    tencentCaptchaRegion.value = settings.tencent_captcha_region || 'cn'
    aliyunCaptchaEnabled.value = settings.aliyun_captcha_enabled === true
    aliyunCaptchaSceneId.value = settings.aliyun_captcha_scene_id || ''
    aliyunCaptchaPrefix.value = settings.aliyun_captcha_prefix || ''
    aliyunCaptchaRegion.value = settings.aliyun_captcha_region || 'cn'
    siteName.value = settings.site_name || DEFAULT_SITE_NAME
    linuxdoOAuthEnabled.value = settings.linuxdo_oauth_enabled
    wechatOAuthEnabled.value = isWeChatWebOAuthEnabled(settings)
    oidcOAuthEnabled.value = settings.oidc_oauth_enabled
    oidcOAuthProviderName.value = settings.oidc_oauth_provider_name || 'OIDC'
    githubOAuthEnabled.value = settings.github_oauth_enabled
    googleOAuthEnabled.value = settings.google_oauth_enabled
    registrationEmailSuffixWhitelist.value = normalizeRegistrationEmailSuffixWhitelist(
      settings.registration_email_suffix_whitelist || []
    )
    emailDomainQuotaEnabled.value = settings.registration_email_domain_quota_enabled === true
    applyLoginAgreementSettings(settings)

    const previous = props.previousCodes
    if (promoCodeEnabled.value) {
      const promo = previous ? previous.promo_code : route.query.promo
      if (typeof promo === 'string' && promo.trim()) {
        formData.promo_code = promo
        codesOpen.value = true
        void validatePromoCodeDebounced(promo)
      }
    }
    if (invitationCodeEnabled.value && previous?.invitation_code) {
      formData.invitation_code = previous.invitation_code
      void validateInvitationCodeDebounced(formData.invitation_code)
    }
    if (previous) formData.aff_code = previous.aff_code || ''
    else syncAffiliateReferralCode()
    if (formData.aff_code && affiliateEnabled.value) codesOpen.value = true
    settingsLoaded.value = true
  } catch (error) {
    console.error('Failed to load public settings:', error)
    settingsFailed.value = true
  }
}

watch(
  () => [route.query.aff, route.query.aff_code],
  () => {
    syncAffiliateReferralCode()
  }
)

onUnmounted(() => {
  if (promoValidateTimeout) {
    clearTimeout(promoValidateTimeout)
  }
  if (invitationValidateTimeout) {
    clearTimeout(invitationValidateTimeout)
  }
})

// ==================== Promo Code Validation ====================

function handlePromoCodeInput(): void {
  errorMessage.value = ''
  const code = formData.promo_code.trim()

  // Clear previous validation
  promoValidation.valid = false
  promoValidation.invalid = false
  promoValidation.bonusAmount = null
  promoValidation.message = ''

  if (!code) {
    promoValidating.value = false
    return
  }

  // Debounce validation
  if (promoValidateTimeout) {
    clearTimeout(promoValidateTimeout)
  }

  promoValidateTimeout = setTimeout(() => {
    validatePromoCodeDebounced(code)
  }, 500)
}

async function validatePromoCodeDebounced(code: string): Promise<void> {
  if (!code.trim()) return

  promoValidating.value = true

  try {
    const result = await validatePromoCode(code)

    if (result.valid) {
      promoValidation.valid = true
      promoValidation.invalid = false
      promoValidation.bonusAmount = result.bonus_amount || 0
      promoValidation.message = ''
    } else {
      promoValidation.valid = false
      promoValidation.invalid = true
      promoValidation.bonusAmount = null
      // 根据错误码显示对应的翻译
      promoValidation.message = getPromoErrorMessage(result.error_code)
    }
  } catch (error) {
    console.error('Failed to validate promo code:', error)
    promoValidation.valid = false
    promoValidation.invalid = true
    promoValidation.message = t('auth.promoCodeInvalid')
  } finally {
    promoValidating.value = false
  }
}

function getPromoErrorMessage(errorCode?: string): string {
  switch (errorCode) {
    case 'PROMO_CODE_NOT_FOUND':
      return t('auth.promoCodeNotFound')
    case 'PROMO_CODE_EXPIRED':
      return t('auth.promoCodeExpired')
    case 'PROMO_CODE_DISABLED':
      return t('auth.promoCodeDisabled')
    case 'PROMO_CODE_MAX_USED':
      return t('auth.promoCodeMaxUsed')
    case 'PROMO_CODE_ALREADY_USED':
      return t('auth.promoCodeAlreadyUsed')
    default:
      return t('auth.promoCodeInvalid')
  }
}

// ==================== Invitation Code Validation ====================

function handleInvitationCodeInput(): void {
  errorMessage.value = ''
  const code = formData.invitation_code.trim()

  // Clear previous validation
  invitationValidation.valid = false
  invitationValidation.invalid = false
  invitationValidation.message = ''
  errors.invitation_code = ''

  if (!code) {
    return
  }

  // Debounce validation
  if (invitationValidateTimeout) {
    clearTimeout(invitationValidateTimeout)
  }

  invitationValidateTimeout = setTimeout(() => {
    validateInvitationCodeDebounced(code)
  }, 500)
}

async function validateInvitationCodeDebounced(code: string): Promise<void> {
  invitationValidating.value = true

  try {
    const result = await validateInvitationCode(code)

    if (result.valid) {
      invitationValidation.valid = true
      invitationValidation.invalid = false
      invitationValidation.message = ''
    } else {
      invitationValidation.valid = false
      invitationValidation.invalid = true
      invitationValidation.message = getInvitationErrorMessage(result.error_code)
    }
  } catch {
    invitationValidation.valid = false
    invitationValidation.invalid = true
    invitationValidation.message = t('auth.invitationCodeInvalid')
  } finally {
    invitationValidating.value = false
  }
}

function getInvitationErrorMessage(errorCode?: string): string {
  switch (errorCode) {
    case 'INVITATION_CODE_NOT_FOUND':
      return t('auth.invitationCodeInvalid')
    case 'INVITATION_CODE_INVALID':
      return t('auth.invitationCodeInvalid')
    case 'INVITATION_CODE_USED':
      return t('auth.invitationCodeInvalid')
    case 'INVITATION_CODE_DISABLED':
      return t('auth.invitationCodeInvalid')
    default:
      return t('auth.invitationCodeInvalid')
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

async function handleOAuthStart(request: OAuthLoginStart): Promise<void> {
  if (registrationActionDisabled.value || !requireAgreement()) return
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
    errorMessage.value = extractI18nErrorMessage(
      error,
      t,
      'auth.errors',
      t('auth.turnstileFailed')
    )
  } finally {
    resetCaptchaProof()
    isLoading.value = false
  }
}

// ==================== Validation ====================

function buildEmailSuffixNotAllowedMessage(): string {
  const normalizedWhitelist = normalizeRegistrationEmailSuffixWhitelist(
    registrationEmailSuffixWhitelist.value
  )
  if (normalizedWhitelist.length === 0) {
    return t('auth.emailSuffixNotAllowed')
  }
  const separator = String(locale.value || '').toLowerCase().startsWith('zh') ? '、' : ', '
  return t('auth.emailSuffixNotAllowedWithAllowed', {
    suffixes: formatRegistrationEmailSuffixWhitelistForMessage(normalizedWhitelist, {
      separator,
      more: (count) => t('auth.emailSuffixAllowedMore', { count })
    })
  })
}

function validateForm(): boolean {
  // Reset errors
  errors.email = ''
  errors.password = ''
  errors.confirmPassword = ''
  errors.turnstile = ''
  errors.invitation_code = ''

  let isValid = true

  if (!requireAgreement()) return false

  // Email validation
  if (!email.value.trim()) {
    errors.email = t('auth.emailRequired')
    isValid = false
  } else if (!isValidEmail(email.value)) {
    errors.email = t('auth.invalidEmail')
    isValid = false
  } else if (
    !emailDomainQuotaEnabled.value &&
    !isRegistrationEmailSuffixAllowed(email.value, registrationEmailSuffixWhitelist.value)
  ) {
    // 域名限量注册关闭时保持严格白名单预检；开启时交给后端按域名额度判定
    errors.email = buildEmailSuffixNotAllowedMessage()
    isValid = false
  }

  if (!validatePasswords()) isValid = false

  // Invitation code validation (required when enabled)
  if (invitationCodeEnabled.value) {
    if (!formData.invitation_code.trim()) {
      errors.invitation_code = t('auth.invitationCodeRequired')
      isValid = false
    }
  }

  // Turnstile validation
  if (captchaIncomplete.value) {
    errors.turnstile = t('auth.completeVerification')
    isValid = false
  }

  return isValid
}

// ==================== Form Handlers ====================

async function handleRegister(event: SubmitEvent): Promise<void> {
  if (isLoading.value || !settingsLoaded.value || !registrationEnabled.value) return
  // Clear previous error
  errorMessage.value = ''

  // Validate form
  if (!validateForm()) {
    focusFirstAuthError(event)
    return
  }

  if (preview) {
    formData.password = ''
    confirmPassword.value = ''
    emit('verify', { email: email.value.trim(), password: '' })
    return
  }

  // Check promo code validation status
  if (formData.promo_code.trim()) {
    // If promo code is being validated, wait
    if (promoValidating.value) {
      errorMessage.value = t('auth.promoCodeValidating')
      return
    }
    // If promo code is invalid, block submission
    if (promoValidation.invalid) {
      codesOpen.value = true
      errorMessage.value = t('auth.promoCodeInvalidCannotRegister')
      return
    }
  }

  // Check invitation code validation status (if enabled and code provided)
  if (invitationCodeEnabled.value) {
    // If still validating, wait
    if (invitationValidating.value) {
      errorMessage.value = t('auth.invitationCodeValidating')
      return
    }
    // If invitation code is invalid, block submission
    if (invitationValidation.invalid) {
      errorMessage.value = t('auth.invitationCodeInvalidCannotRegister')
      return
    }
    // If invitation code is required but not validated yet
    if (formData.invitation_code.trim() && !invitationValidation.valid) {
      errorMessage.value = t('auth.invitationCodeValidating')
      // Trigger validation
      await validateInvitationCodeDebounced(formData.invitation_code.trim())
      if (!invitationValidation.valid) {
        errorMessage.value = t('auth.invitationCodeInvalidCannotRegister')
        return
      }
    }
  }

  isLoading.value = true

  try {
    if (!(await acquireActionProof())) return
    const affCode = formData.aff_code.trim() || loadAffiliateReferralCode()
    if (affCode) {
      formData.aff_code = affCode
    }

    const draft: RegisterRequest = {
      email: email.value.trim(),
      password: formData.password,
      turnstile_token:
        turnstileEnabled.value || aliyunCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_ticket: tencentCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_randstr: tencentCaptchaEnabled.value ? tencentCaptchaRandstr.value : undefined,
      promo_code: formData.promo_code || undefined,
      invitation_code: formData.invitation_code || undefined,
      ...(affCode ? { aff_code: affCode } : {})
    }
    if (emailVerifyEnabled.value) {
      emit('verify', draft)
      return
    }

    await authStore.register(draft)
    rememberLoginMethod('password')
    clearAffiliateReferralCode()

    // Show success toast
    appStore.showSuccess(t('auth.accountCreatedSuccess', { siteName: siteName.value }))

    await router.push(redirectAfterAuth(route.query.redirect))
  } catch (error: unknown) {
    // Handle registration error
    errorMessage.value = buildRegistrationErrorMessage(error, t('auth.registrationFailed'))
  } finally {
    if (captchaEnabled.value) {
      resetCaptchaProof()
    }
    isLoading.value = false
  }
}

function buildRegistrationErrorMessage(error: unknown, fallback: string): string {
  if (extractApiErrorCode(error) === 'EMAIL_DOMAIN_REGISTRATION_LIMIT') {
    return t('auth.emailDomainRegistrationLimit')
  }
  if (extractApiErrorCode(error) === 'EMAIL_BLOCKED') {
    return t('auth.errors.EMAIL_BLOCKED')
  }
  return buildAuthErrorMessage(error, { fallback })
}
</script>
