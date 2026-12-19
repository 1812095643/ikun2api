<script setup lang="ts">
import AntModal from 'ant-design-vue/es/modal'
import { useI18n } from 'vue-i18n'
defineProps<{ show: boolean; title: string; message: string; danger?: boolean; confirmText?: string; busy?: boolean }>()
defineEmits<{ confirm: []; cancel: [] }>()
const { t } = useI18n()
</script>
<template>
  <AntModal :open="show" :title="title" :confirm-loading="busy" :mask-closable="false" :keyboard="!busy" :closable="!busy" :ok-button-props="{ danger }" :ok-text="confirmText || t('common.confirm')" :cancel-text="t('common.cancel')" :cancel-button-props="{ disabled:busy }" :z-index="1100" @ok="!busy && $emit('confirm')" @cancel="!busy && $emit('cancel')">
    <p style="white-space:pre-line;overflow-wrap:anywhere">{{ message }}</p>
  </AntModal>
</template>
