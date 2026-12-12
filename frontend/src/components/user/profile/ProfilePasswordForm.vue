<template>
  <div :class="props.embedded ? 'space-y-4' : 'card'">
    <div
      v-if="!props.embedded"
      class="profile-section-head"
    >
      <h2 class="profile-section-title">
        {{ t('profile.changePassword') }}
      </h2>
    </div>
    <div>
      <form @submit.prevent="handleChangePassword" :class="props.embedded ? 'profile-password-embedded' : 'profile-form'">
        <div v-if="props.embedded">
          <p class="text-sm font-semibold text-gray-900 dark:text-white">
            {{ t('profile.changePassword') }}
          </p>
        </div>
        <div>
          <label for="old_password" class="profile-form-label">
            {{ t('profile.currentPassword') }}
          </label>
          <AntPassword
            id="old_password"
            v-model:value="form.old_password"
            type="password"
            required
            autocomplete="current-password"
          />
        </div>

        <div>
          <label for="new_password" class="profile-form-label">
            {{ t('profile.newPassword') }}
          </label>
          <AntPassword
            id="new_password"
            v-model:value="form.new_password"
            type="password"
            required
            autocomplete="new-password"
          />
          <p class="profile-section-description">
            {{ t('profile.passwordHint') }}
          </p>
        </div>

        <div>
          <label for="confirm_password" class="profile-form-label">
            {{ t('profile.confirmNewPassword') }}
          </label>
          <AntPassword
            id="confirm_password"
            v-model:value="form.confirm_password"
            type="password"
            required
            autocomplete="new-password"
          />
        </div>

        <div class="profile-form-actions">
          <AntButton html-type="submit" type="primary" :loading="loading" class="profile-control">
            {{ t('profile.changePasswordButton') }}
          </AntButton>
        </div>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { InputPassword as AntPassword } from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { userAPI } from '@/api'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()
const props = withDefaults(defineProps<{
  embedded?: boolean
}>(), {
  embedded: false,
})

const loading = ref(false)
const form = ref({
  old_password: '',
  new_password: '',
  confirm_password: ''
})

const handleChangePassword = async () => {
  if (form.value.new_password !== form.value.confirm_password) {
    appStore.showError(t('profile.passwordsNotMatch'))
    return
  }

  if (form.value.new_password.length < 8) {
    appStore.showError(t('profile.passwordTooShort'))
    return
  }

  loading.value = true
  try {
    await userAPI.changePassword(form.value.old_password, form.value.new_password)
    form.value = { old_password: '', new_password: '', confirm_password: '' }
    appStore.showSuccess(t('profile.passwordChangeSuccess'))
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('profile.passwordChangeFailed')))
  } finally {
    loading.value = false
  }
}
</script>
