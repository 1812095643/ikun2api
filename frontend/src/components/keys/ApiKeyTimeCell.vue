<script setup lang="ts">
import { formatDateTime } from '@/utils/format'
defineProps<{ value?: string | null }>()
</script>

<template>
  <time v-if="value" :datetime="value" class="text-sm tabular-nums text-gray-500 dark:text-dark-400">{{ formatDateTime(value) }}</time>
  <span v-else class="text-sm text-gray-400 dark:text-dark-500">—</span>
</template>
