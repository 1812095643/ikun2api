<script setup lang="ts">
defineProps<{ value?: number | null }>()
</script>

<template>
  <span class="api-key-concurrency" :class="{ 'is-busy': (value ?? 0) > 0 }">
    {{ value ?? 0 }}
  </span>
</template>

<style scoped>
.api-key-concurrency {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-inline-size: 34px;
  min-block-size: 24px;
  padding-inline: 8px;
  border-radius: 7px;
  background: #fff8e6;
  color: #80560d;
  font-size: 12px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  line-height: 1;
}
.api-key-concurrency.is-busy { background: #fff0c4; font-weight: 600; }
html.dark .api-key-concurrency { background: #332b1d; color: #f0ce87; }
html.dark .api-key-concurrency.is-busy { background: #46361b; }
</style>
