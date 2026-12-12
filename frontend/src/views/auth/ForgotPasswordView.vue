<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, useTemplateRef, watch } from 'vue'
import { useResendCountdown } from '@/components/auth/useResendCountdown'
import { isValidEmail } from '@/components/auth/authFields'
import { useI18n } from 'vue-i18n'
import { ArrowLeftOutlined, MailOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AuthField from '@/components/auth/AuthField.vue'
import { focusFirstAuthError } from '@/components/auth/authFormFocus'
import AuthPanel from '@/components/auth/AuthPanel.vue'
import { AuthPreviewCaptcha, isLocalAuthPreview, withAuthPreviewSettings } from '@/components/auth/authPreview'
import TurnstileWidget from '@/components/CaptchaChallenge.vue'
import { getPublicSettings, forgotPassword } from '@/api/auth'

const { t } = useI18n()
const email = defineModel<string>('email', { default: '' })
const emit = defineEmits<{ login: []; previewReset: [] }>()
const preview = isLocalAuthPreview()
const previewVerified = ref(false)

const { countdown, startCountdown } = useResendCountdown()
const sentAddress = ref('')
const cooldown = computed(() => sentAddress.value === email.value.trim().toLowerCase() ? countdown.value : 0)
const settingsLoaded = ref(false)
const settingsFailed = ref(false)
const isLoading = ref<boolean>(false)
const isSubmitted = ref<boolean>(false)
const errorMessage = ref<string>('')

// Public settings
const turnstileEnabled = ref<boolean>(false)
const turnstileSiteKey = ref<string>('')
const tencentCaptchaEnabled = ref<boolean>(false)
const tencentCaptchaAppId = ref<string>('')
const tencentCaptchaRegion = ref<string>('cn')
const aliyunCaptchaEnabled = ref<boolean>(false)
const aliyunCaptchaSceneId = ref<string>('')
const aliyunCaptchaPrefix = ref<string>('')
const aliyunCaptchaRegion = ref<string>('cn')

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
// 动作触发式验证码（腾讯/阿里云）：提交时弹窗验证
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

const errors = reactive({
  email: '',
  turnstile: ''
})

const emailField = useTemplateRef<InstanceType<typeof AuthField>>('emailField')
watch(email, () => { errors.email = ''; errorMessage.value = '' })

function markSent() {
  sentAddress.value = email.value.trim().toLowerCase()
  startCountdown(60)
  isSubmitted.value = true
  previewVerified.value = false
}

async function changeEmail() {
  resetCaptchaProof()
  errorMessage.value = ''
  previewVerified.value = false
  isSubmitted.value = false
  await nextTick()
  emailField.value?.focus()
}

// ==================== Lifecycle ====================

onMounted(loadSettings)
async function loadSettings() {
  settingsFailed.value = false
  try {
    const settings = withAuthPreviewSettings(await getPublicSettings())
    turnstileEnabled.value = settings.turnstile_enabled
    turnstileSiteKey.value = settings.turnstile_site_key || ''
    tencentCaptchaEnabled.value = settings.tencent_captcha_enabled === true
    tencentCaptchaAppId.value = settings.tencent_captcha_app_id || ''
    tencentCaptchaRegion.value = settings.tencent_captcha_region || 'cn'
    aliyunCaptchaEnabled.value = settings.aliyun_captcha_enabled === true
    aliyunCaptchaSceneId.value = settings.aliyun_captcha_scene_id || ''
    aliyunCaptchaPrefix.value = settings.aliyun_captcha_prefix || ''
    aliyunCaptchaRegion.value = settings.aliyun_captcha_region || 'cn'
    settingsLoaded.value = true
  } catch (error) {
    settingsFailed.value = true
    console.error('Failed to load public settings:', error)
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
  errors.email = ''
  errors.turnstile = ''

  let isValid = true

  // Email validation
  if (!email.value.trim()) {
    errors.email = t('auth.emailRequired')
    isValid = false
  } else if (!isValidEmail(email.value)) {
    errors.email = t('auth.invalidEmail')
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

async function handleSubmit(event: SubmitEvent): Promise<void> {
  if (isLoading.value || !settingsLoaded.value || cooldown.value) return
  errorMessage.value = ''

  if (!validateForm()) {
    focusFirstAuthError(event)
    return
  }

  if (preview) {
    markSent()
    return
  }

  isLoading.value = true

  try {
    if (!(await acquireActionProof())) return
    await forgotPassword({
      email: email.value.trim(),
      turnstile_token:
        turnstileEnabled.value || aliyunCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_ticket: tencentCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_randstr: tencentCaptchaEnabled.value ? tencentCaptchaRandstr.value : undefined
    })

    markSent()
  } catch (error: unknown) {
    const err = error as { message?: string; response?: { data?: { detail?: string } } }

    if (err.response?.data?.detail) {
      errorMessage.value = err.response.data.detail
    } else if (err.message) {
      errorMessage.value = err.message
    } else {
      errorMessage.value = t('auth.sendResetLinkFailed')
    }
  } finally {
    if (captchaEnabled.value) {
      resetCaptchaProof()
    }
    isLoading.value = false
  }
}
</script>

<template>
  <AuthPanel
    :title="t(isSubmitted ? 'auth.page.checkInbox' : 'auth.page.recoverPassword')"
    :description="t(isSubmitted ? (preview ? 'auth.page.previewSubmit' : 'auth.resetEmailSentHint') : 'auth.page.resetRequestHint')"
    :tone="isSubmitted ? 'mail' : undefined"
    :recovery-step="isSubmitted ? 1 : 0"
  >
    <form class="auth-form" novalidate @submit.prevent="handleSubmit">
      <AntAlert v-if="settingsFailed" type="warning" show-icon :message="t('auth.page.retrySettings')">
        <template #action><AntButton size="small" @click="loadSettings">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <AntAlert v-else-if="errorMessage" type="error" show-icon :message="errorMessage" />
      <div v-if="isSubmitted" class="auth-account-address">
        <MailOutlined aria-hidden="true" />
        <span>{{ email.trim() }}</span>
      </div>
      <AuthField v-else id="email" ref="emailField" v-model:value="email" :label="t('auth.emailLabel')" type="email"
        name="email" required autocomplete="email" :disabled="isLoading" :error="errors.email"
        :placeholder="t('auth.emailPlaceholder')" />

      <AntButton v-if="isSubmitted && preview" type="primary" size="large" @click="emit('previewReset')">
        {{ t('auth.page.previewResetAction') }}
      </AntButton>
      <component :is="AuthPreviewCaptcha" v-if="!cooldown && preview && AuthPreviewCaptcha" @change="previewVerified = $event" />
      <div v-else-if="!cooldown && captchaEnabled" class="auth-captcha">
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

      <AntButton :type="isSubmitted && preview ? 'default' : 'primary'" html-type="submit" size="large" block class="auth-primary"
        :loading="isLoading" :disabled="!settingsLoaded || isLoading || !!cooldown || captchaIncomplete">
        {{ cooldown ? t('auth.resendCountdown', { countdown: cooldown }) : t(isLoading ? 'auth.sendingResetLink' : isSubmitted ? 'auth.page.resendReset' : 'auth.sendResetLink') }}
      </AntButton>
    </form>

    <template #footer>
      <div class="auth-inline-actions">
        <button type="button" class="auth-link" :disabled="isLoading" @click="emit('login')">
          <ArrowLeftOutlined aria-hidden="true" />{{ t('auth.backToLogin') }}
        </button>
        <button v-if="isSubmitted" type="button" class="auth-link" :disabled="isLoading" @click="changeEmail">{{ t('auth.page.changeEmail') }}</button>
      </div>
    </template>
  </AuthPanel>
</template>
