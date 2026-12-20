<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import BusinessDrawer from './BusinessDrawer.vue'

defineProps<{ open: boolean; title: string; message: string; confirmText: string; busy?: boolean }>()
defineEmits<{ close: []; confirm: [] }>()
const { t } = useI18n()
</script>

<template>
  <BusinessDrawer :open="open" :title="title" :busy="busy" :width="440" class="audit-drawer" @close="$emit('close')">
    <AntAlert type="warning" show-icon :message="message" />
    <template #footer>
      <AntButton :disabled="busy" @click="$emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" danger :loading="busy" @click="$emit('confirm')">{{ confirmText }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
