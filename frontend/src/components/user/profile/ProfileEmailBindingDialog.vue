<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntInputPassword from 'ant-design-vue/es/input/Password'
import AntModal from 'ant-design-vue/es/modal'
import { bindEmailIdentity, sendEmailBindingCode } from '@/api/user'
import { useAppStore } from '@/stores'
import type { User } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ open: boolean; bound: boolean; currentEmail: string }>()
const emit = defineEmits<{ close: []; saved: [user: User] }>()
const { t } = useI18n()
const appStore = useAppStore()
const formId = useId()
const form = reactive({ email: '', verifyCode: '', password: '' })
const sending = ref(false)
const saving = ref(false)
const busy = computed(() => sending.value || saving.value)
const action = computed(() => t(props.bound
  ? 'profile.authBindings.confirmEmailReplaceAction'
  : 'profile.authBindings.confirmEmailBindAction'))

watch(() => props.open, open => {
  if (open) {
    form.email = props.bound ? '' : props.currentEmail
    form.verifyCode = ''
    form.password = ''
  }
})

function clearForm() {
  form.email = ''
  form.verifyCode = ''
  form.password = ''
}

function close() {
  if (!busy.value) emit('close')
}

function validateEmail(email: string) {
  if (!email) {
    appStore.showError(t('auth.emailRequired'))
    return false
  }
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    appStore.showError(t('auth.invalidEmail'))
    return false
  }
  return true
}

async function sendCode() {
  const email = form.email.trim()
  if (busy.value || !validateEmail(email)) return

  sending.value = true
  try {
    await sendEmailBindingCode(email)
    appStore.showSuccess(t('profile.authBindings.codeSentTo', { email }))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('auth.sendCodeFailed')))
  } finally {
    sending.value = false
  }
}

async function submit() {
  const email = form.email.trim()
  const code = form.verifyCode.trim()
  if (busy.value || !validateEmail(email)) return
  if (!code) return appStore.showError(t('auth.codeRequired'))
  if (!form.password) return appStore.showError(t('auth.passwordRequired'))
  if (!props.bound && form.password.length < 6) {
    return appStore.showError(t('auth.passwordMinLength'))
  }

  saving.value = true
  try {
    const user = await bindEmailIdentity({ email, verify_code: code, password: form.password })
    appStore.showSuccess(t(props.bound ? 'profile.authBindings.replaceSuccess' : 'profile.authBindings.bindSuccess'))
    emit('saved', user)
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.tryAgain')))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AntModal
    :open="open"
    :title="action"
    :width="440"
    :mask-closable="false"
    :closable="!busy"
    :keyboard="!busy"
    :after-close="clearForm"
    centered
    destroy-on-close
    @cancel="close"
  >
    <form :id="formId" class="profile-email-form" data-testid="profile-binding-email-form" novalidate @submit.prevent="submit">
      <p v-if="bound && currentEmail" class="profile-email-current">
        <span>{{ t('profile.authBindings.currentEmail') }}</span>
        <strong>{{ currentEmail }}</strong>
      </p>
      <div class="profile-email-field">
        <label :for="formId + '-email'">{{ t(bound ? 'profile.authBindings.newEmail' : 'profile.email') }}</label>
        <AntInput
          :id="formId + '-email'"
          v-model:value="form.email"
          data-testid="profile-binding-email-input"
          type="email"
          autocomplete="email"
          :disabled="busy"
        />
      </div>
      <div class="profile-email-field">
        <label :for="formId + '-code'">{{ t('profile.authBindings.verificationCode') }}</label>
        <div class="profile-email-code">
          <AntInput
            :id="formId + '-code'"
            v-model:value="form.verifyCode"
            data-testid="profile-binding-email-code-input"
            inputmode="numeric"
            autocomplete="one-time-code"
            :maxlength="6"
            :disabled="saving"
          />
          <AntButton data-testid="profile-binding-email-send-code" :loading="sending" :disabled="saving" @click="sendCode">
            {{ t('profile.authBindings.sendCodeAction') }}
          </AntButton>
        </div>
      </div>
      <div class="profile-email-field">
        <label :for="formId + '-password'">
          {{ t(bound ? 'profile.authBindings.currentPassword' : 'profile.authBindings.passwordPlaceholder') }}
        </label>
        <AntInputPassword
          :id="formId + '-password'"
          v-model:value="form.password"
          data-testid="profile-binding-email-password-input"
          :autocomplete="bound ? 'current-password' : 'new-password'"
          :disabled="saving"
        />
      </div>
    </form>
    <template #footer>
      <AntButton :disabled="busy" @click="close">{{ t('common.cancel') }}</AntButton>
      <AntButton
        data-testid="profile-binding-email-submit"
        type="primary"
        html-type="submit"
        :form="formId"
        :loading="saving"
        :disabled="sending"
      >
        {{ action }}
      </AntButton>
    </template>
  </AntModal>
</template>

<style scoped>
.profile-email-form {
  display: grid;
  gap: 13px;
  padding-block: 6px 4px;
}

.profile-email-current {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 2px 10px;
  margin: 0;
  overflow-wrap: anywhere;
}

.profile-email-current span {
  opacity: 0.78;
}

.profile-email-current strong {
  font-weight: 500;
}

.profile-email-field {
  display: grid;
  gap: 5px;
}

.profile-email-code {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
}
</style>
