<script setup lang="ts">
import { computed, shallowRef, useId, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircleFilled, EyeInvisibleOutlined, EyeOutlined, LockOutlined, MailOutlined } from '@ant-design/icons-vue'
import { normalizeRegistrationEmailSuffixDomains } from '@/utils/registrationEmailPolicy'
import AntInput from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'

defineOptions({ inheritAttrs: false })

const props = defineProps<{
  id: string
  label: string
  type?: 'text' | 'email' | 'password'
  optional?: boolean
  disabled?: boolean
  hint?: string
  error?: string
  valid?: boolean
  emailDomains?: string[]
  lastUsed?: boolean
}>()

const value = defineModel<string>('value', { required: true })
const { t } = useI18n()
const control = useTemplateRef<HTMLDivElement>('control')
const revealed = shallowRef(false)
const capsLock = shallowRef(false)
const listId = useId()
const suggestions = computed(() => {
  if (props.type !== 'email') return []
  const parts = /^([^@\s]+)@([^@\s]*)$/.exec(value.value.trim())
  if (!parts) return []
  const domains = props.emailDomains?.length
    ? normalizeRegistrationEmailSuffixDomains(props.emailDomains).map(domain => domain.replace(/^\*\./, ''))
    : ['qq.com', 'gmail.com', '163.com', 'outlook.com', '126.com', 'icloud.com']
  const suffix = parts[2].toLowerCase()
  return [...new Set(domains)].filter(domain => domain.startsWith(suffix) && domain !== suffix)
    .slice(0, 6).map(domain => `${parts[1]}@${domain}`)
})

function updateCapsLock(event: KeyboardEvent) {
  if (props.type === 'password') capsLock.value = event.getModifierState('CapsLock')
}
const inputType = computed(() => props.type === 'password' && revealed.value ? 'text' : props.type)
const leadingIcon = computed(() => props.type === 'password' ? LockOutlined : props.type === 'email' ? MailOutlined : undefined)
const message = computed(() => props.error || props.hint)

defineExpose({ focus: () => control.value?.querySelector('input')?.focus() })
</script>

<template>
  <div class="auth-field">
    <div class="auth-field-header">
      <label :for="id">{{ label }} <span v-if="optional">{{ t('common.optional') }}</span>
        <span v-if="lastUsed" class="auth-last-used">{{ t('auth.page.lastUsed') }}</span>
        <CheckCircleFilled v-if="valid && !error && type === 'password'" class="auth-match" :aria-label="t('auth.page.verifiedMatch')" />
      </label>
      <span v-if="type === 'password' && hint" :id="`${id}-hint`" class="auth-input-hint">{{ hint }}</span>
      <slot name="action" />
    </div>
    <div ref="control" class="auth-field-control" @focusout="capsLock = false">
      <component :is="leadingIcon" v-if="leadingIcon" class="auth-field-prefix" aria-hidden="true" />
      <AntInput v-bind="$attrs" :id="id" v-model:value="value" :type="inputType" :disabled="disabled" size="large"
        :list="suggestions.length ? listId : undefined" @keydown="updateCapsLock" @keyup="updateCapsLock"
        class="auth-input" :class="{ 'has-prefix': leadingIcon, 'has-affix': type === 'password' || $slots.trailing, 'is-valid': valid && !error }"
        :status="error ? 'error' : undefined" :aria-invalid="error ? 'true' : undefined"
        :aria-describedby="error || (hint && type !== 'password') ? `${id}-message` : hint ? `${id}-hint` : undefined" />
      <datalist v-if="suggestions.length" :id="listId">
        <option v-for="address in suggestions" :key="address" :value="address" />
      </datalist>
      <AntButton v-if="type === 'password'" type="text" html-type="button" class="auth-field-toggle"
        :disabled="disabled" :title="t(revealed ? 'auth.page.hidePassword' : 'auth.page.showPassword')"
        :aria-label="t(revealed ? 'auth.page.hidePassword' : 'auth.page.showPassword')"
        @mousedown.prevent @click="revealed = !revealed">
        <template #icon><component :is="revealed ? EyeInvisibleOutlined : EyeOutlined" aria-hidden="true" /></template>
      </AntButton>
      <span v-else-if="$slots.trailing" class="auth-field-indicator" aria-hidden="true"><slot name="trailing" /></span>
    </div>
    <div aria-live="polite">
      <p v-if="capsLock" class="auth-field-message is-warning">{{ t('auth.page.capsLock') }}</p>
      <p v-if="error || (hint && type !== 'password')" :id="`${id}-message`" class="auth-field-message" :class="{ 'is-error': error, 'is-valid': valid && !error }">
        {{ message }}
      </p>
    </div>
  </div>
</template>
