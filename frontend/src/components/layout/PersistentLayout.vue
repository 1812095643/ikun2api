<script setup lang="ts">
import '@/styles/onboarding.css'
import { provide } from 'vue'
import ConsoleFrame from './ConsoleFrame.vue'
import { LAYOUT_SHELL, createLayoutShell } from './layoutShell'

const shell = createLayoutShell()
provide(LAYOUT_SHELL, shell)
</script>

<template>
  <!-- 路由内容始终在同一节点；公开页面不显示控制台导航。 -->
  <ConsoleFrame
    :active="shell.active"
    :class="shell.active ? shell.rootClass : undefined"
    :style="shell.active ? shell.rootStyle : undefined"
  >
    <slot />
  </ConsoleFrame>
</template>
