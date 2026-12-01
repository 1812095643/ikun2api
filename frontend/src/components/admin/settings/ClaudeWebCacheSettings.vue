<template>
  <section class="card flex flex-col items-start justify-between gap-4 px-6 py-4 sm:flex-row sm:items-center" data-testid="claude-web-cache-setting">
    <div>
      <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.claudeWeb.simulateCache') }}</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.settings.claudeWeb.simulateCacheHint') }}</p>
    </div>
    <div class="flex shrink-0 items-center gap-3">
      <label v-if="enabled" class="flex items-center gap-2">
        <input v-model.number="percent" data-testid="claude-web-cache-percent" type="number" min="0" max="100" step="0.1"
          class="input w-24" :aria-label="t('admin.settings.claudeWeb.cachePercent')" />
        <span class="text-sm">%</span>
      </label>
      <Toggle v-model="enabled" :aria-label="t('admin.settings.claudeWeb.simulateCache')" />
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'

const { t } = useI18n()
const enabled = defineModel<boolean>('enabled', { default: false })
const percent = defineModel<number>('percent', { default: 90 })
</script>
