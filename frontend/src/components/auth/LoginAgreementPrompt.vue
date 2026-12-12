<script setup lang="ts">
import { ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntTooltip from 'ant-design-vue/es/tooltip'
import { FileTextOutlined } from '@ant-design/icons-vue'
import LoginAgreementDialog from './LoginAgreementDialog.vue'
import type { LoginAgreementDocument } from '@/types'

const props = defineProps<{
  accepted: boolean
  documents: LoginAgreementDocument[]
  mode: string
  updatedAt?: string
  visible: boolean
  checkboxHint: number
  disabled?: boolean
}>()
const emit = defineEmits<{ change: [value: boolean]; open: [] }>()
const { t } = useI18n()
const row = useTemplateRef<HTMLElement>('row')
const reading = ref(false)
const showHint = ref(false)

watch(() => props.checkboxHint, (count, _, onCleanup) => {
  showHint.value = count > 0 && !props.accepted
  if (!showHint.value) return
  row.value?.querySelector('input')?.focus({ preventScroll: true })
  row.value?.scrollIntoView?.({ block: 'nearest' })
  const timer = setTimeout(() => { showHint.value = false }, 3000)
  onCleanup(() => clearTimeout(timer))
}, { flush: 'post' })

function openAgreement() {
  showHint.value = false
  reading.value = true
}

function toggleConsent(checked: boolean) {
  if (checked) openAgreement()
  else emit('change', false)
}

function finishReading(agree: boolean) {
  reading.value = false
  // 关闭已勾选协议的详情不撤销确认，也不替用户勾选。
  if (agree || props.visible) emit('change', agree)
}
</script>

<template>
  <div v-if="mode === 'checkbox'" ref="row" class="auth-consent">
    <AntTooltip :open="showHint && !reading" placement="topLeft" :title="t('legal.loginAgreementPrompt.registerCheckboxHint')">
      <AntCheckbox id="login-agreement-consent" :checked="accepted" :disabled="disabled" @update:checked="toggleConsent">
        {{ t('legal.loginAgreementPrompt.checkboxPrefix') }}
      </AntCheckbox>
    </AntTooltip>
    <button type="button" class="auth-link" aria-haspopup="dialog" :disabled="disabled" @click="openAgreement">
      {{ t('legal.loginAgreementPrompt.agreementLink') }}
    </button>
  </div>
  <button v-else-if="!accepted" type="button" class="auth-link" aria-haspopup="dialog" :disabled="disabled" @click="emit('open')">
    <FileTextOutlined />{{ t('legal.loginAgreementPrompt.agreementLink') }}
  </button>

  <LoginAgreementDialog v-if="visible || reading" :documents="documents" :updated-at="updatedAt"
    :disabled="disabled" :prompt="visible" @finish="finishReading" />
</template>

<style scoped>
.auth-consent { display: flex; flex-wrap: wrap; align-items: center; color: var(--auth-muted); font-size: 13px; line-height: 1.8; }
.auth-consent :deep(.ant-checkbox-wrapper) { color: inherit; font-size: inherit; align-items: center; }
.auth-consent :deep(.ant-checkbox + span) { padding-inline: 7px 2px; }
</style>
