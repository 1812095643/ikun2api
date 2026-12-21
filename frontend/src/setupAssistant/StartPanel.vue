<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import { CopyOutlined, DownloadOutlined, FileZipOutlined, SafetyOutlined } from '@ant-design/icons-vue'
import { useClipboard } from '@/composables/useClipboard'

defineProps<{ busy: boolean }>()
defineEmits<{ download: [] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
</script>

<template>
  <ol class="assistant-instructions">
    <li>
      <h3>{{ t('assistant.download') }}</h3>
      <p>{{ t('assistant.unzip') }}</p>
      <AntButton type="primary" size="large" :loading="busy" @click="$emit('download')">
        <template #icon><DownloadOutlined /></template>{{ t('assistant.download') }}
      </AntButton>
    </li>
    <li>
      <h3>{{ t('assistant.send') }}</h3>
      <p>{{ t('assistant.sendHelp') }}</p>
      <div class="assistant-message">
        <span><FileZipOutlined /> setup-assistant.zip</span>
        <div>{{ t('assistant.request') }}</div>
        <AntButton type="link" @click="copyToClipboard(t('assistant.request'))">
          <template #icon><CopyOutlined /></template>{{ t('assistant.copy') }}
        </AntButton>
      </div>
    </li>
  </ol>
  <p class="assistant-note"><SafetyOutlined /> {{ t('assistant.safety') }}</p>
</template>
