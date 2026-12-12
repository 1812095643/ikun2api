<script setup lang="ts">
import { computed, onMounted, reactive, ref, toRef, watch } from 'vue'
import { usePasswordPair } from '@/components/auth/authFields'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeftOutlined, MailOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AuthField from '@/components/auth/AuthField.vue'
import { focusFirstAuthError } from '@/components/auth/authFormFocus'
import AuthPanel from '@/components/auth/AuthPanel.vue'
import { isLocalAuthPreview } from '@/components/auth/authPreview'
import { resetPassword } from '@/api/auth'

const { t } = useI18n()
const props = defineProps<{ previewEmail?: string }>()
const emit = defineEmits<{ login: []; recover: [] }>()
const preview = isLocalAuthPreview()

// ==================== Router & Stores ====================

const route = useRoute()

// ==================== State ====================

const isLoading = ref<boolean>(false)
const isSuccess = ref<boolean>(false)
const errorMessage = ref<string>('')

// URL parameters
const email = defineModel<string>('email', { default: '' })
const token = ref<string>('')

const formData = reactive({
  password: '',
  confirmPassword: ''
})

const errors = reactive({
  password: '',
  confirmPassword: ''
})

const { matches, validatePasswords, validateConfirmation } = usePasswordPair(toRef(formData, 'password'), toRef(formData, 'confirmPassword'), errors)
watch(formData, () => { errorMessage.value = '' })
const isInvalidLink = computed(() => !email.value || (!preview && !/^[a-f0-9]{64}$/i.test(token.value)))
const pageTitle = computed(() => t(isInvalidLink.value
  ? 'auth.invalidResetLink'
  : isSuccess.value ? (preview ? 'auth.page.previewResetComplete' : 'auth.passwordResetSuccess') : 'auth.resetPasswordTitle'))
const pageDescription = computed(() => isInvalidLink.value
  ? t('auth.invalidResetLinkHint')
  : isSuccess.value ? t(preview ? 'auth.page.previewSubmit' : 'auth.passwordResetSuccessHint') : undefined)
const pageTone = computed(() => isInvalidLink.value ? 'warning' : isSuccess.value ? 'success' : undefined)

// ==================== Lifecycle ====================

onMounted(() => {
  if (preview && props.previewEmail) {
    email.value = props.previewEmail
    return
  }

  // New links keep the bearer token in the fragment, so it is not sent in
  // HTTP requests or Referer headers. Keep query parsing for old links.
  const fragment = new URLSearchParams((route.hash || '').replace(/^#/, ''))
  email.value = (fragment.get('email') || (typeof route.query.email === 'string' ? route.query.email : '')).trim()
  token.value = fragment.get('token') || (typeof route.query.token === 'string' ? route.query.token : '')

  // Remove the token from the visible URL after the SPA has captured it.
  if (typeof window !== 'undefined' && (route.hash || route.query.token || route.query.email)) {
    window.history.replaceState(window.history.state, document.title, window.location.pathname)
  }

})

// ==================== Form Handlers ====================

async function handleSubmit(event: SubmitEvent): Promise<void> {
  if (isLoading.value || isInvalidLink.value) return
  errorMessage.value = ''

  if (!validatePasswords()) {
    focusFirstAuthError(event)
    return
  }

  isLoading.value = true

  try {
    if (!preview) {
      await resetPassword({
        email: email.value,
        token: token.value,
        new_password: formData.password
      })
    }

    formData.password = ''
    formData.confirmPassword = ''
    isSuccess.value = true
  } catch (error: unknown) {
    const err = error as { code?: string; reason?: string; message?: string; response?: { data?: { detail?: string; code?: string } } }

    if (err.reason === 'INVALID_RESET_TOKEN' || err.code === 'INVALID_RESET_TOKEN' || err.response?.data?.code === 'INVALID_RESET_TOKEN') {
      token.value = ''
      formData.password = ''
      formData.confirmPassword = ''
    } else if (err.response?.data?.detail) {
      errorMessage.value = err.response.data.detail
    } else if (err.message) {
      errorMessage.value = err.message
    } else {
      errorMessage.value = t('auth.resetPasswordFailed')
    }
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <AuthPanel :title="pageTitle" :description="pageDescription" :tone="pageTone"
    :recovery-step="isInvalidLink ? 0 : isSuccess ? 3 : 2">
    <div v-if="isInvalidLink" class="auth-outcome">
      <AntButton type="primary" size="large" block class="auth-primary" @click="emit('recover')">
        {{ t('auth.requestNewResetLink') }}
      </AntButton>
    </div>

    <div v-else-if="isSuccess" class="auth-outcome">
      <AntButton type="primary" size="large" block class="auth-primary" @click="emit('login')">
        {{ t('auth.page.loginAfterReset') }}
      </AntButton>
    </div>

    <form v-else class="auth-form" novalidate @submit.prevent="handleSubmit">
      <AntAlert v-if="errorMessage" type="error" show-icon :message="errorMessage" />
      <div class="auth-account-address">
        <MailOutlined aria-hidden="true" />
        <span><span class="sr-only">{{ t('auth.emailLabel') }} </span>{{ email }}</span>
      </div>
      <AuthField id="password" v-model:value="formData.password" :label="t('auth.newPassword')" type="password"
        name="password" required autocomplete="new-password" :disabled="isLoading"
        :hint="t('auth.passwordHint')" :error="errors.password" />
      <AuthField id="confirmPassword" v-model:value="formData.confirmPassword" :label="t('auth.confirmPassword')" type="password"
        name="confirm-password" required autocomplete="new-password" :disabled="isLoading" :error="errors.confirmPassword"
        :valid="matches" @blur="validateConfirmation" />

      <AntButton type="primary" html-type="submit" size="large" block class="auth-primary" :loading="isLoading" :disabled="isLoading">
        {{ isLoading ? t('auth.resettingPassword') : t('auth.page.updatePassword') }}
      </AntButton>
    </form>

    <template v-if="!isSuccess" #footer>
      <button type="button" class="auth-link" :disabled="isLoading" @click="emit('login')">
        <ArrowLeftOutlined aria-hidden="true" />{{ t('auth.backToLogin') }}
      </button>
    </template>
  </AuthPanel>
</template>
