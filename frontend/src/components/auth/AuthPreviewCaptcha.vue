<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircleOutlined, SafetyOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import TurnstileWidget from '@/components/TurnstileWidget.vue'

const emit = defineEmits<{ change: [verified: boolean] }>()
const { t } = useI18n()
const TEST_SITE_KEY = '1x00000000000000000000AA'
const fallback = shallowRef(false)
const verified = shallowRef(false)
let timer: ReturnType<typeof setTimeout> | undefined

function update(value: boolean) {
  verified.value = value
  emit('change', value)
}

function showFallback() {
  fallback.value = true
  clearTimeout(timer)
}

function verify() {
  clearTimeout(timer)
  update(true)
}

onMounted(() => { timer = setTimeout(() => { if (!verified.value) showFallback() }, 6000) })
onUnmounted(() => clearTimeout(timer))
</script>

<template>
  <TurnstileWidget v-if="!fallback" :site-key="TEST_SITE_KEY" @verify="verify" @expire="update(false)" @error="showFallback" />
  <div v-else class="auth-preview-captcha">
    <SafetyOutlined aria-hidden="true" />
    <div>
      <strong>Cloudflare Turnstile</strong>
      <small>{{ t('auth.page.previewCaptchaUnavailable') }}</small>
    </div>
    <AntButton v-if="!verified" size="small" html-type="button" @click="verify">{{ t('auth.page.previewVerify') }}</AntButton>
    <span v-else role="status"><CheckCircleOutlined /> {{ t('auth.page.previewVerified') }}</span>
  </div>
</template>
