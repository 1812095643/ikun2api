<script setup lang="ts">
import AppLayout from '@/components/layout/AppLayout.vue'
import '@/styles/workspace.css'
defineProps<{ wide?: boolean }>()
</script>

<template>
  <AppLayout class="native-workspace">
    <div
      class="workspace"
      :class="{ 'workspace-wide': wide }"
    >
      <slot />
    </div>
  </AppLayout>
</template>
