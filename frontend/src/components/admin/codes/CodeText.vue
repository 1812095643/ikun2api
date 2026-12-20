<script setup lang="ts">
import { CopyOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntTooltip from 'ant-design-vue/es/tooltip'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'

defineProps<{ value: string }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
</script>

<template>
  <div class="code-text">
    <code>{{ value }}</code>
    <AntTooltip :title="t('admin.codes.copyCode')">
      <AntButton type="text" size="small" :aria-label="t('admin.codes.copyCode')" @click="copyToClipboard(value)">
        <template #icon><CopyOutlined aria-hidden="true" /></template>
      </AntButton>
    </AntTooltip>
  </div>
</template>
