<script setup lang="ts">
import AntSelect from 'ant-design-vue/es/select'
import { useI18n } from 'vue-i18n'
import type { OpenAIRequestCompression } from '@/utils/openaiRequestCompression'

const mode = defineModel<OpenAIRequestCompression>({ required: true })
const { t } = useI18n()
</script>

<template>
  <label class="mt-3 block">
    <span class="input-label">{{ t('admin.accounts.openai.requestCompression') }}</span>
    <AntSelect v-model:value="mode" data-testid="openai-request-compression" class="w-full" :options="[
      { value: '', label: t('admin.accounts.openai.requestCompressionDefault') },
      { value: 'auto', label: t('admin.accounts.openai.requestCompressionAuto') },
      { value: 'off', label: t('admin.accounts.openai.requestCompressionOff') },
      { value: 'gzip', label: 'gzip' }, { value: 'zstd', label: 'zstd' }
    ]" />
    <span class="input-hint">{{ t(mode === 'auto' ? 'admin.accounts.openai.requestCompressionAutoHint' : 'admin.accounts.openai.requestCompressionHint') }}</span>
  </label>
</template>
