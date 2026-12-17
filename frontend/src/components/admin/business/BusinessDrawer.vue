<script setup lang="ts">
import AntDrawer from 'ant-design-vue/es/drawer'

defineProps<{ open: boolean; title: string; busy?: boolean; width?: number }>()
defineEmits<{ close: [] }>()
</script>

<template>
  <AntDrawer
    :open="open" :title="title" :width="`min(100vw, ${width ?? 880}px)`"
    root-class-name="downstream-drawer" destroy-on-close
    :mask-closable="!$slots.footer && !busy" :closable="!busy" :keyboard="!busy"
    @close="!busy && $emit('close')"
  >
    <slot />
    <template v-if="$slots.footer" #footer><div class="drawer-footer"><slot name="footer" /></div></template>
  </AntDrawer>
</template>

<style scoped>
:global(.downstream-drawer .ant-drawer-content) { background: var(--ikun-panel); color: var(--ikun-text); }
:global(.downstream-drawer .ant-drawer-header-title) { flex-direction: row-reverse; gap: 12px; }
:global(.downstream-drawer .ant-drawer-title) { overflow-wrap: anywhere; }
:global(.downstream-drawer .ant-drawer-close) { margin-inline-end: 0; }
:global(.downstream-drawer .ant-drawer-footer) { padding-block: 12px max(12px, env(safe-area-inset-bottom)); }
.drawer-footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 10px; }
.drawer-footer :deep(.ant-btn) { min-width: 80px; }
@media (max-width: 640px) {
  :global(.downstream-drawer .ant-drawer-body), :global(.downstream-drawer .ant-drawer-header), :global(.downstream-drawer .ant-drawer-footer) { padding-inline: 14px; }
}
</style>
