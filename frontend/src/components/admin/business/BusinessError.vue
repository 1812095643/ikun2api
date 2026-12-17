<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
defineProps<{ message: string }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>
<template>
  <AntAlert type="error" show-icon :message="message">
    <template #action><AntButton type="link" size="small" @click="$emit('retry')">{{ t('business.refresh') }}</AntButton></template>
  </AntAlert>
</template>
