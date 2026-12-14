<script setup lang="ts">
import { computed } from 'vue'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ value?: string | null; expired?: boolean }>()
const date = computed(() => props.value
  ? formatDateTime(props.value, { year: 'numeric', month: '2-digit', day: '2-digit' })
  : '')
const time = computed(() => props.value
  ? formatDateTime(props.value, { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
  : '')
</script>

<template>
  <time v-if="value" :datetime="value" class="keys-date-parts" :class="{ 'keys-date-expired': expired }">
    <span>{{ date }}</span>
    <span>{{ time }}</span>
  </time>
  <span v-else class="keys-date-empty">—</span>
</template>

<style scoped>
.keys-date-parts { display: inline-grid; gap: 1px; line-height: 1.2; white-space: nowrap; }
.keys-date-empty { white-space: nowrap; }
</style>
