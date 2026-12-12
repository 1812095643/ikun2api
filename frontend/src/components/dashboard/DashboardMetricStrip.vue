<script setup lang="ts">
import type { Component } from 'vue'

defineProps<{
  label: string
  items: {
    label: string
    value: string
    detail?: string
    fullValue?: string
    icon: Component
    tone?: 'accent' | 'balance'
    prefix?: string
    suffix?: string
  }[]
}>()
</script>

<template>
  <dl class="dash-metrics" :aria-label="label">
    <div v-for="item in items" :key="item.label" class="dash-metric ikun-metric-card"
      :class="item.tone && 'ikun-metric-card--' + item.tone">
      <dt class="ikun-metric-heading">
        <span>{{ item.label }}</span>
        <span class="ikun-metric-icon" aria-hidden="true"><component :is="item.icon" /></span>
      </dt>
      <dd class="dash-metric-value ikun-metric-number" :title="item.fullValue">
        <span v-if="item.prefix" class="ikun-metric-unit">{{ item.prefix }}</span>{{ item.value }}<span v-if="item.suffix" class="ikun-metric-unit">{{ item.suffix }}</span>
      </dd>
      <dd v-if="item.detail" class="dash-metric-detail">{{ item.detail }}</dd>
    </div>
    <slot name="append" />
  </dl>
</template>
