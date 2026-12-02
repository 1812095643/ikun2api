<script setup lang="ts">
defineProps<{ value?: number | null }>()
</script>

<template>
  <span
    class="inline-flex min-w-8 items-center justify-center rounded px-2 py-1 text-sm font-semibold tabular-nums"
    :class="(value ?? 0) > 0
      ? 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200 dark:bg-emerald-900/25 dark:text-emerald-300 dark:ring-emerald-800'
      : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-dark-400'"
  >
    {{ value ?? 0 }}
  </span>
</template>
