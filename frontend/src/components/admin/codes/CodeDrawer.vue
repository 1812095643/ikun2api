<script setup lang="ts">
import { CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import { useI18n } from 'vue-i18n'

defineProps<{ open: boolean; title: string; width?: number; busy?: boolean; dismissible?: boolean }>()
const emit = defineEmits<{ close: []; closed: [] }>()
const { t } = useI18n()
</script>

<template>
  <AntDrawer :open="open" :width="`min(100%, ${width ?? 560}px)`" root-class-name="admin-code-drawer"
    :closable="false" :keyboard="!busy" :mask-closable="!busy && dismissible" @close="!busy && emit('close')"
    @after-open-change="value => { if (!value) emit('closed') }">
    <template #title><h2 class="code-drawer-title">{{ title }}</h2></template>
    <template #extra>
      <AntButton type="text" shape="circle" :disabled="busy" :aria-label="t('common.close')" @click="emit('close')">
        <template #icon><CloseOutlined aria-hidden="true" /></template>
      </AntButton>
    </template>
    <slot />
    <template v-if="$slots.footer" #footer><div class="code-drawer-actions"><slot name="footer" /></div></template>
  </AntDrawer>
</template>
