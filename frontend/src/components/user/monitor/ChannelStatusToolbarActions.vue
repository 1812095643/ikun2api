<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import { useI18n } from 'vue-i18n'
import OfficialVendorStatusButton from './OfficialVendorStatusButton.vue'

defineProps<{ loading?: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="channel-toolbar-actions">
    <slot />
    <AntButton :loading="loading" @click="emit('refresh')">
      <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
    </AntButton>
    <OfficialVendorStatusButton />
  </div>
</template>
