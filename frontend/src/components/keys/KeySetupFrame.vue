<script setup lang="ts">
import BaseDialog from '@/components/common/BaseDialog.vue'

withDefaults(defineProps<{
  embedded?: boolean
  show: boolean
  title: string
  width?: 'normal' | 'wide'
}>(), { embedded: false, width: 'normal' })
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <div v-if="embedded" class="keys-setup-pane">
    <slot />
    <div v-if="$slots.footer" class="keys-setup-footer"><slot name="footer" /></div>
  </div>
  <BaseDialog v-else :show="show" :title="title" :width="width" @close="emit('close')">
    <slot />
    <template v-if="$slots.footer" #footer><slot name="footer" /></template>
  </BaseDialog>
</template>

<style scoped>
.keys-setup-footer { margin-block-start: 16px; padding-block-start: 14px; border-block-start: 1px solid var(--ikun-line); }
</style>
