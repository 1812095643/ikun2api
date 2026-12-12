import { computed, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'

export function isValidEmail(email: string) {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())
}

export function usePasswordPair(password: Ref<string>, confirmation: Ref<string>, errors: { password: string; confirmPassword: string }) {
  const { t } = useI18n()
  const passwordError = computed(() => {
    if (!password.value) return t('auth.passwordRequired')
    if (password.value.length < 6) return t('auth.passwordMinLength')
    if (new TextEncoder().encode(password.value).length > 72) return t('auth.passwordMaxBytes')
    return ''
  })
  const matches = computed(() => !passwordError.value && password.value === confirmation.value)

  function validateConfirmation() {
    errors.confirmPassword = !confirmation.value ? t('auth.confirmPasswordRequired')
      : password.value !== confirmation.value ? t('auth.passwordsDoNotMatch') : ''
  }
  function validatePasswords() {
    errors.password = passwordError.value
    validateConfirmation()
    return !errors.password && !errors.confirmPassword
  }
  watch(password, () => { if (errors.password) errors.password = passwordError.value })
  watch([password, confirmation], () => { if (errors.confirmPassword) validateConfirmation() })
  return { matches, validateConfirmation, validatePasswords }
}
