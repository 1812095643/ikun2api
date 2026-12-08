<script setup lang="ts">
import type { Component } from 'vue'

defineProps<{
  label: string
  items: { label: string; value: string; detail?: string; fullValue?: string; icon: Component; primary?: boolean }[]
}>()
</script>

<template>
  <dl class="dash-metrics dash-panel" :aria-label="label">
    <div v-for="item in items" :key="item.label" class="dash-metric" :class="{ 'dash-metric--primary': item.primary }">
      <dt><component :is="item.icon" aria-hidden="true" /> {{ item.label }}</dt>
      <dd class="dash-metric-value" :title="item.fullValue">{{ item.value }}</dd>
      <dd v-if="item.detail" class="dash-metric-detail">{{ item.detail }}</dd>
    </div>
    <slot name="append" />
  </dl>
</template>
