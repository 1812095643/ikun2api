<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { OpenAIRequestCompression } from '@/utils/openaiRequestCompression'

const mode = defineModel<OpenAIRequestCompression>({ required: true })
const { t } = useI18n()
</script>

<template>
  <label class="mt-3 block">
    <span class="input-label">{{ t('admin.accounts.openai.requestCompression') }}</span>
    <select v-model="mode" class="input" data-testid="openai-request-compression">
      <option value="">{{ t('admin.accounts.openai.requestCompressionDefault') }}</option>
      <option value="auto">{{ t('admin.accounts.openai.requestCompressionAuto') }}</option>
      <option value="off">{{ t('admin.accounts.openai.requestCompressionOff') }}</option>
      <option value="gzip">gzip</option>
      <option value="zstd">zstd</option>
    </select>
    <span class="input-hint">{{ t(mode === 'auto' ? 'admin.accounts.openai.requestCompressionAutoHint' : 'admin.accounts.openai.requestCompressionHint') }}</span>
  </label>
</template>
