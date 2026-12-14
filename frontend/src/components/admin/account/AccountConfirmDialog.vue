<script setup lang="ts">
import AntModal from 'ant-design-vue/es/modal'
import { useI18n } from 'vue-i18n'

defineProps<{
  show: boolean
  title: string
  message: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}>()
const emit = defineEmits<{ confirm: []; cancel: [] }>()
const { t } = useI18n()
</script>

<template>
  <AntModal :open="show" :title="title" :ok-text="confirmText || t('common.confirm')"
    :cancel-text="cancelText || t('common.cancel')" :ok-button-props="{ danger }"
    :mask-closable="false" centered destroy-on-close @ok="emit('confirm')" @cancel="emit('cancel')">
    <p class="whitespace-pre-line break-words">{{ message }}</p>
    <div v-if="$slots.default" class="mt-3"><slot /></div>
  </AntModal>
</template>
