<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { CodeOutlined, DeleteOutlined, EditOutlined, PoweroffOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import type { ApiKey } from '@/types'

defineProps<{ apiKey: ApiKey; busy?: boolean }>()
const emit = defineEmits<{ edit: []; use: []; toggle: []; delete: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="keys-row-actions">
    <AntButton type="link" size="small" :disabled="busy" @click="emit('edit')">
      <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('common.edit') }}
    </AntButton>
    <AntButton type="link" size="small" data-test="use-key"
      :data-tour="apiKey.status === 'active' && apiKey.group ? 'keys-connect-button' : undefined" @click="emit('use')">
      <template #icon><CodeOutlined aria-hidden="true" /></template>{{ t('keys.access.action') }}
    </AntButton>
    <AntButton type="link" size="small" class="keys-action-status" :loading="busy" @click="emit('toggle')">
      <template #icon><PoweroffOutlined aria-hidden="true" /></template>{{ t(apiKey.status === 'active' ? 'keys.disable' : 'keys.enable') }}
    </AntButton>
    <AntButton type="link" size="small" danger :disabled="busy" @click="emit('delete')">
      <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('common.delete') }}
    </AntButton>
  </div>
</template>

<style scoped>
.keys-row-actions { display: grid; grid-template-columns: max-content max-content; align-items: center; justify-content: start; gap: 5px 6px; }
.keys-row-actions .ant-btn { justify-self: start; padding-inline: 4px; font-size: 12px; }
:global(html.dark .keys-row-actions .ant-btn-link) { border-color: transparent; background: #23456e; color: #d4e7ff; }
:global(html.dark .keys-row-actions .ant-btn-link:hover:not(:disabled)) { background: #2d598c; color: #fff; }
:global(html.dark .keys-row-actions .keys-action-status) { background: #234a3e; color: #b7ebd8; }
:global(html.dark .keys-row-actions .keys-action-status:hover:not(:disabled)) { background: #2b6350; color: #fff; }
:global(html.dark .keys-row-actions .ant-btn-dangerous) { background: #652e37; color: #ffd8dc; }
:global(html.dark .keys-row-actions .ant-btn-dangerous:hover:not(:disabled)) { background: #853b47; color: #fff; }
:global(html.dark .keys-row-actions .ant-btn-link:disabled) { background: #2a2a2a; color: #777; }
@media (max-width: 767px) {
  .keys-row-actions { display: flex; flex-wrap: wrap; justify-content: flex-start; gap: 4px 8px; }
  .keys-row-actions .ant-btn { min-height: 40px; padding-inline: 6px; font-size: 13px; }
}
@media (max-width: 359px) {
  .keys-row-actions { display: grid; width: 100%; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .keys-row-actions .ant-btn { justify-self: stretch; }
}
</style>
