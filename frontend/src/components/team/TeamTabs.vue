<script setup lang="ts">
import { useI18n } from 'vue-i18n'
defineProps<{ items: string[]; active: string }>()
const emit = defineEmits<{ select: [item: string] }>()
const { t } = useI18n()
</script>

<template>
  <nav class="flex flex-wrap gap-x-4 gap-y-1 border-b border-gray-200 dark:border-dark-700" :aria-label="t('teams.title')">
    <button v-for="item in items" :key="item" type="button" class="-mb-px rounded-t-sm border-b-2 px-1 py-2.5 text-sm font-medium outline-offset-2 transition-colors"
      :class="item === active ? 'border-primary-500 text-primary-700 dark:text-primary-300' : 'border-transparent text-gray-500 hover:text-gray-800 dark:text-dark-300 dark:hover:text-dark-100'"
      :aria-current="item === active ? 'page' : undefined" @click="emit('select', item)">{{ t('teams.ui.' + item) }}</button>
  </nav>
</template>
