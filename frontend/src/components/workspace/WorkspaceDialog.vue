<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
const props = defineProps<{ open: boolean; title: string; wide?: boolean; busy?: boolean; drawer?: boolean }>()
const emit = defineEmits<{ 'update:open': [open: boolean] }>()
const dialog = ref<HTMLDialogElement | null>(null)
watch(
  () => props.open,
  async (open) => {
    await nextTick()
    if (open && !dialog.value?.open) dialog.value?.showModal()
    else if (!open) dialog.value?.close()
  },
  { immediate: true }
)
onBeforeUnmount(() => dialog.value?.close())
</script>

<template>
  <dialog
    ref="dialog"
    class="workspace-dialog"
    :class="{ 'workspace-dialog-wide': wide, 'workspace-dialog-drawer': drawer }"
    :aria-label="title"
    @cancel.prevent="!busy && emit('update:open', false)"
    @click="
      (event) => {
        if (!busy && event.target === dialog) emit('update:open', false)
      }
    "
  >
    <div class="workspace-dialog-body">
      <header class="workspace-dialog-header">
        <h2>{{ title }}</h2>
        <button
          class="ws-icon-btn"
          type="button"
          aria-label="关闭"
          :disabled="busy"
          @click="emit('update:open', false)"
        >
          <Icon
            name="x"
            size="sm"
          />
        </button>
      </header>
      <slot />
      <footer
        v-if="$slots.footer"
        class="workspace-dialog-footer"
      >
        <slot name="footer" />
      </footer>
    </div>
  </dialog>
</template>

<style scoped>
.workspace-dialog.workspace-dialog-drawer {
  position: fixed;
  inset: 0 0 0 auto;
  width: min(41rem, 100%);
  max-width: 100%;
  height: 100dvh;
  max-height: 100dvh;
  margin: 0 0 0 auto;
  border-radius: 16px 0 0 16px;
  overflow-y: auto;
  overscroll-behavior: contain;
}
.workspace-dialog-drawer .workspace-dialog-header {
  align-items: flex-start;
  border-bottom: 1px solid var(--ws-line);
  padding-bottom: 11px;
}
.workspace-dialog-drawer .workspace-dialog-header h2 { overflow-wrap: anywhere; }
.workspace-dialog-drawer[open] { animation: detail-drawer-enter .18s ease-out; }
@keyframes detail-drawer-enter { from { transform: translateX(18px); opacity: .8; } }
@media (max-width: 650px) { .workspace-dialog.workspace-dialog-drawer { border-radius: 0; } }
@media (prefers-reduced-motion: reduce) { .workspace-dialog-drawer[open] { animation: none; } }
</style>
