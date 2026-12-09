<script setup lang="ts">
import { computed } from 'vue'
import AntProgress from 'ant-design-vue/es/progress'

const props = withDefaults(defineProps<{
  label: string
  used: number
  limit: number
  precision?: number
}>(), { precision: 2 })

const percent = computed(() => props.limit > 0 ? Math.max(0, Math.min(props.used / props.limit * 100, 100)) : 0)
const tone = computed(() => percent.value >= 100 ? 'danger' : percent.value >= 80 ? 'warning' : 'normal')
</script>

<template>
  <div class="keys-limit-meter" :data-tone="tone">
    <div class="keys-limit-caption">
      <span>{{ label }}</span>
      <span class="keys-limit-value">${{ (used || 0).toFixed(precision) }} / ${{ limit.toFixed(2) }}</span>
    </div>
    <AntProgress :percent="percent" :show-info="false" :stroke-width="3" stroke-color="currentColor" />
  </div>
</template>

<style scoped>
.keys-limit-meter { display: grid; gap: 3px; min-width: 0; color: var(--ikun-accent); font-size: 12px; }
.keys-limit-meter[data-tone='warning'] { color: #ad6800; }
.keys-limit-meter[data-tone='danger'] { color: #cf1322; }
:global(.dark .keys-limit-meter[data-tone='warning']) { color: #ffc069; }
:global(.dark .keys-limit-meter[data-tone='danger']) { color: #ff7875; }
.keys-limit-caption { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 2px 8px; }
.keys-limit-caption > :first-child { color: var(--ikun-muted); }
.keys-limit-value { font-variant-numeric: tabular-nums; white-space: nowrap; }
.keys-limit-meter[data-tone='normal'] .keys-limit-value { color: var(--ikun-text); }
.keys-limit-meter :deep(.ant-progress) { display: block; line-height: 1; margin: 0; }
</style>
