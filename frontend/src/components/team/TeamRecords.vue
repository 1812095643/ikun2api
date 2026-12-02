<script setup lang="ts">
import { useI18n } from 'vue-i18n'
defineProps<{ headings: string[]; rows: string[][]; numeric?: number[] }>()
const { t } = useI18n()
</script>
<template>
  <div class="overflow-x-auto rounded-xl border border-gray-200 dark:border-dark-700">
    <table class="w-full text-left text-sm">
      <thead class="bg-gray-50 text-gray-500 dark:bg-dark-800 dark:text-dark-300">
        <tr><th v-for="(heading, index) in headings" :key="heading" scope="col" :class="{ 'text-right': numeric?.includes(index) }" class="whitespace-nowrap px-3 py-2 font-medium">{{ heading }}</th></tr>
      </thead>
      <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
        <tr v-for="(row, i) in rows" :key="i">
          <td v-for="(cell, j) in row" :key="j" :class="{ 'text-right tabular-nums whitespace-nowrap': numeric?.includes(j) }" class="max-w-80 break-words px-3 py-2">{{ cell }}</td>
        </tr>
        <tr v-if="!rows.length"><td :colspan="headings.length" class="px-3 py-5 text-gray-500">{{ t('teams.ui.noRows') }}</td></tr>
      </tbody>
    </table>
  </div>
</template>
