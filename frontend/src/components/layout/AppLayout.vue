<script setup lang="ts">
import '@/styles/onboarding.css'
import { inject, onBeforeUpdate, onUnmounted, useAttrs } from 'vue'
import ConsoleFrame from './ConsoleFrame.vue'
import { LAYOUT_SHELL, type LayoutAttrs } from './layoutShell'

defineOptions({ inheritAttrs: false })

const attrs = useAttrs()
const shell = inject(LAYOUT_SHELL, null)
const layoutAttrs = (): LayoutAttrs => ({ class: attrs.class, style: attrs.style as LayoutAttrs['style'] })

if (shell) {
  const id = shell.register(layoutAttrs())
  onBeforeUpdate(() => shell.update(id, layoutAttrs()))
  onUnmounted(() => shell.unregister(id))
}
</script>

<template>
  <slot v-if="shell" />
  <ConsoleFrame v-else v-bind="$attrs" standalone>
    <slot />
  </ConsoleFrame>
</template>
