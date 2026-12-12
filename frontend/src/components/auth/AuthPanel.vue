<script setup lang="ts">
import { computed, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircleOutlined, CheckOutlined, MailOutlined, WarningOutlined } from '@ant-design/icons-vue'

const props = defineProps<{
  title?: string
  description?: string
  tone?: 'mail' | 'success' | 'warning'
  recoveryStep?: 0 | 1 | 2 | 3
  registrationStep?: 0 | 1
}>()

const { t } = useI18n()
const heading = useTemplateRef<HTMLHeadingElement>('heading')
const statusIcons = { mail: MailOutlined, success: CheckCircleOutlined, warning: WarningOutlined }
const progress = computed(() => {
  if (props.recoveryStep !== undefined) {
    return { label: 'recoveryProgress', current: props.recoveryStep, stages: ['emailAddress', 'readEmail', 'newPassword'] }
  }
  if (props.registrationStep !== undefined) {
    return { label: 'registrationProgress', current: props.registrationStep, stages: ['registerDetails', 'verifyEmail'] }
  }
  return undefined
})

watch(() => props.recoveryStep, () => heading.value?.focus({ preventScroll: true }), { flush: 'post' })
</script>

<template>
  <div class="auth-operation">
    <header v-if="title" class="auth-page-heading">
      <div v-if="tone" class="auth-status-symbol" :class="'is-' + tone">
        <component :is="statusIcons[tone]" aria-hidden="true" />
      </div>
      <h1 ref="heading" tabindex="-1">{{ title }}</h1>
      <p v-if="description">{{ description }}</p>
    </header>

    <ol v-if="progress" class="auth-progress" :aria-label="t('auth.page.' + progress.label)">
      <li v-for="(step, index) in progress.stages" :key="step"
        :aria-current="index === progress.current ? 'step' : undefined"
        :class="{ 'is-done': index < progress.current }">
        <span class="auth-step-indicator" aria-hidden="true">
          <CheckOutlined v-if="index < progress.current" />
          <template v-else>{{ index + 1 }}</template>
        </span>
        {{ t('auth.page.' + step) }}
      </li>
    </ol>

    <slot />
    <footer v-if="$slots.footer" class="auth-page-footer"><slot name="footer" /></footer>
  </div>
</template>
