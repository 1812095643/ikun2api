<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'

withDefaults(defineProps<{ open: boolean; title: string; width?: string; busy?: boolean }>(), { width: 'min(720px, 100vw)' })
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
</script>

<template>
  <AntDrawer :open="open" :width="width" :title="title" :closable="false"
    :mask-closable="!busy" :keyboard="!busy" root-class-name="usage-drawer" destroy-on-close
    @close="emit('close')">
    <template #extra>
      <AntButton type="text" :disabled="busy" :aria-label="t('common.close')" @click="emit('close')">
        <template #icon><CloseOutlined /></template>
      </AntButton>
    </template>
    <slot />
    <template v-if="$slots.footer" #footer><slot name="footer" /></template>
  </AntDrawer>
</template>
