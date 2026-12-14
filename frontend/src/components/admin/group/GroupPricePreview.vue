<script setup lang="ts">
import AntTag from 'ant-design-vue/es/tag'

defineProps<{ title: string; prices: ReadonlyArray<{ label: string; value: string }> }>()
</script>

<template>
  <div class="group-price-preview">
    <span>{{ title }}</span>
    <dl>
      <div v-for="{ label, value } in prices" :key="label">
        <dt><AntTag>{{ label }}</AntTag></dt>
        <dd>{{ value }}</dd>
      </div>
    </dl>
  </div>
</template>

<style scoped>
.group-price-preview { display: flex; align-items: center; flex-wrap: wrap; gap: 5px 14px; padding-block: 8px 2px; color: var(--group-editor-muted); font-size: 12px; }
.group-price-preview dl { display: flex; flex-wrap: wrap; gap: 6px 14px; margin: 0; }
.group-price-preview dl > div { display: flex; align-items: center; gap: 6px; }
.group-price-preview .ant-tag { margin: 0; }
.group-price-preview dd { margin: 0; color: var(--group-editor-ink); font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
