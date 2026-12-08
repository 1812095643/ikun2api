<template>
  <section class="card" data-testid="claude-web-setting" aria-labelledby="web-accounts-title">
    <div class="flex items-center justify-between gap-4 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <div class="min-w-0">
        <h2 id="web-accounts-title" class="text-lg font-semibold text-gray-900 dark:text-white">{{ t(label + 'title') }}</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t(label + 'hint') }}</p>
      </div>
      <Toggle v-model="enabled" :aria-label="t(label + 'title')" />
    </div>
    <div class="mx-6 my-4 divide-y divide-gray-100 border-l-2 border-gray-200 pl-4 dark:divide-dark-700 dark:border-dark-600">
      <div class="grid grid-cols-[1fr_auto] items-center gap-x-3 gap-y-2 pb-3 sm:grid-cols-[minmax(0,1fr)_auto_auto]" data-testid="claude-web-cache-setting">
        <div class="min-w-0">
          <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t(label + 'simulateCache') }}</h3>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t(label + 'simulateCacheHint') }}</p>
        </div>
        <label v-if="simulateCache" class="col-span-2 row-start-2 flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300 sm:col-span-1 sm:col-start-2 sm:row-start-1">
          <span class="sr-only">{{ t(label + 'cachePercent') }}</span>
          <input :value="Number.isFinite(percent) ? percent : ''" data-testid="claude-web-cache-percent" type="number" min="0" max="100" step="0.1" required class="input w-24 tabular-nums" @input="percent = inputNumber($event)" /><span aria-hidden="true">%</span>
        </label>
        <Toggle v-model="simulateCache" class="col-start-2 row-start-1 sm:col-start-3" :aria-label="t(label + 'simulateCache')" />
      </div>
      <div class="grid grid-cols-[1fr_auto] items-center gap-x-3 gap-y-2 pt-3 sm:grid-cols-[minmax(0,1fr)_auto_auto]" data-testid="claude-web-cleanup-setting">
        <div class="min-w-0">
          <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t(label + 'idleCleanup') }}</h3>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t(label + 'idleHint') }}</p>
        </div>
        <label v-if="cleanup" class="col-span-2 row-start-2 flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300 sm:col-span-1 sm:col-start-2 sm:row-start-1">
          <span class="sr-only">{{ t(label + 'idleMinutes') }}</span>
          <input :value="Number.isFinite(minutes) ? minutes : ''" data-testid="claude-web-idle-minutes" type="number" min="1" max="43200" step="1" required class="input w-24 tabular-nums" @input="minutes = inputNumber($event)" />{{ t(label + 'minuteUnit') }}
        </label>
        <Toggle v-model="cleanup" class="col-start-2 row-start-1 sm:col-start-3" :aria-label="t(label + 'idleCleanup')" />
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'

const { t } = useI18n()
const label = 'admin.settings.claudeWeb.'
const enabled = defineModel<boolean>('enabled', { required: true })
const simulateCache = defineModel<boolean>('simulateCache', { required: true })
const percent = defineModel<number>('percent', { required: true })
const cleanup = defineModel<boolean>('cleanup', { required: true })
const minutes = defineModel<number>('minutes', { required: true })
const inputNumber = (event: Event) => (event.target as HTMLInputElement).valueAsNumber
// 尚未输完数字时关闭子项，保留最近一次有效值，避免隐藏字段阻止整个设置页保存。
function keepValidWhenOff(value: typeof minutes, enabled: typeof cleanup, valid: (n: number) => boolean, fallback: number) {
  let last = fallback
  watch(value, n => { if (valid(n)) last = n }, { immediate: true, flush: 'sync' })
  watch(enabled, on => { if (!on && !valid(value.value)) value.value = last }, { flush: 'sync' })
}
keepValidWhenOff(minutes, cleanup, n => Number.isInteger(n) && n >= 1 && n <= 43200, 20)
keepValidWhenOff(percent, simulateCache, n => Number.isFinite(n) && n >= 0 && n <= 100, 90)
</script>
