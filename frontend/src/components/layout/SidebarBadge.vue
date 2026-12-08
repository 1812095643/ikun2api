<script setup lang="ts">
import { computed } from 'vue'
import type { NavigationBadge } from '@/api/navigation'

const props = defineProps<{ badge: NavigationBadge }>()
const text = computed(() => props.badge.count > 99 ? '99+' : String(props.badge.count))
</script>

<template>
  <span v-if="badge.count > 0 || badge.dot" class="sidebar-notice" :aria-label="badge.label" :title="badge.label">
    <span v-if="badge.count > 0" class="sidebar-notice-count" aria-hidden="true">{{ text }}</span>
    <span v-else class="sidebar-notice-dot" aria-hidden="true"></span>
  </span>
</template>

<style scoped>
.sidebar-notice {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  min-inline-size: 18px;
  margin-inline-start: auto;
}
.sidebar-notice-count {
  display: inline-flex;
  min-inline-size: 18px;
  block-size: 17px;
  align-items: center;
  justify-content: center;
  padding-inline: 5px;
  border-radius: 9px;
  background: var(--ikun-notice-bg, #fce8eb);
  color: var(--ikun-notice-text, #b42339);
  font-size: 10px;
  font-weight: 650;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}
.sidebar-notice-dot {
  inline-size: 6px;
  block-size: 6px;
  border-radius: 50%;
  background: var(--ikun-notice-dot, #d6344e);
}
</style>
