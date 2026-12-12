<script setup lang="ts">
import { onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AuthLayout from '@/components/layout/AuthLayout.vue'
import { isLocalAuthPreview } from '@/components/auth/authPreview'
import type { RegisterRequest } from '@/types'
import LoginView from './LoginView.vue'
import RegisterView from './RegisterView.vue'
import ForgotPasswordView from './ForgotPasswordView.vue'
import EmailVerifyView from './EmailVerifyView.vue'
import ResetPasswordView from './ResetPasswordView.vue'

type Mode = 'login' | 'register' | 'recovery' | 'verify' | 'reset'
const props = defineProps<{ initialMode?: Mode }>()
const { t } = useI18n()
const mode = shallowRef<Mode>(props.initialMode ?? 'login')
const email = shallowRef('')
const registration = shallowRef<RegisterRequest>()
const previousCodes = shallowRef<Pick<RegisterRequest, 'invitation_code' | 'aff_code' | 'promo_code'>>()
const focusPassword = shallowRef(false)
const panel = useTemplateRef<HTMLDivElement>('panel')
const preview = isLocalAuthPreview()

function switchMode(next: Mode) {
  focusPassword.value = mode.value === 'reset' && next === 'login'
  // 回退时只恢复非敏感字段，不延长密码、验证码的生命周期。
  const draft = registration.value
  previousCodes.value = next === 'register' && draft
    ? { invitation_code: draft.invitation_code, aff_code: draft.aff_code, promo_code: draft.promo_code }
    : undefined
  if (next !== 'verify') registration.value = undefined
  mode.value = next
}

function startVerification(draft: RegisterRequest) {
  registration.value = draft
  switchMode('verify')
}

watch(() => props.initialMode, next => switchMode(next ?? 'login'))
let transition: Animation | undefined
let oldHeight = 0
watch(mode, () => { oldHeight = panel.value?.getBoundingClientRect().height ?? 0 })
watch(mode, () => {
  const host = panel.value
  if (!host) return
  transition?.cancel()
  host.querySelector('h1')?.focus({ preventScroll: true })
  if (host.getBoundingClientRect().top < 0) host.scrollIntoView({ block: 'start' })
  if (!oldHeight || !host.animate || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  transition = host.animate([{ height: `${oldHeight}px`, overflow: 'clip' }, { height: `${host.offsetHeight}px`, overflow: 'clip' }], {
    duration: 180, easing: 'ease-out'
  })
}, { flush: 'post' })
onUnmounted(() => transition?.cancel())
</script>

<template>
  <AuthLayout account-mode="login">
    <template #panel>
      <div ref="panel" class="auth-panel-host">
        <LoginView v-if="mode === 'login'" v-model:email="email" :focus-password="focusPassword" @register="switchMode('register')" @recover="switchMode('recovery')" />
        <RegisterView v-else-if="mode === 'register'" v-model:email="email" :previous-codes="previousCodes" @login="switchMode('login')" @verify="startVerification" />
        <ForgotPasswordView v-else-if="mode === 'recovery'" v-model:email="email"
          @login="switchMode('login')" @preview-reset="switchMode('reset')" />
        <EmailVerifyView v-else-if="mode === 'verify'" :registration="registration" @register="switchMode('register')" />
        <ResetPasswordView v-else v-model:email="email" :preview-email="preview ? email : undefined"
          @login="switchMode('login')" @recover="switchMode('recovery')" />
        <p v-if="preview" class="auth-preview-label">{{ t('auth.page.localPreview') }}</p>
      </div>
    </template>
  </AuthLayout>
</template>
