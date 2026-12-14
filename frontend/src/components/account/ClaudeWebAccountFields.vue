<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import { useI18n } from 'vue-i18n'

export interface WebImportResult {
  line: number
  name: string
  id?: number
  state: 'pending' | 'checking' | 'added' | 'paused' | 'skipped' | 'failed'
  error?: string
}

const keys = defineModel<string>({ required: true })
const batch = defineModel<boolean>('batch', { required: true })
defineProps<{ results: WebImportResult[]; busy: boolean }>()
const { t } = useI18n()
</script>

<template>
  <div class="space-y-4" data-testid="claude-web-fields">
    <div class="flex gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-700" role="group" :aria-label="t('admin.accounts.web.addMode')">
      <AntButton v-for="mode in [false, true]" :key="String(mode)"
        :disabled="busy" :aria-pressed="batch === mode" @click="batch = mode" :class="batch === mode ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white' : 'text-gray-500'" class="flex-1">
        {{ t(mode ? 'admin.accounts.web.batch' : 'admin.accounts.web.single') }}
      </AntButton>
    </div>
    <div>
      <label class="input-label" for="claude-web-sk">{{ t('admin.accounts.web.sk') }}</label>
      <AntTextarea v-if="batch" id="claude-web-sk" v-model:value="keys" class="min-h-32 font-mono"
        :placeholder="t('admin.accounts.web.batchPlaceholder')" :disabled="busy" autocomplete="off" :spellcheck="false" />
      <AntInput v-else id="claude-web-sk" v-model:value="keys" type="password" class="font-mono"
        placeholder="sk-ant-sid01-…" :disabled="busy" autocomplete="new-password" :spellcheck="false" />
    </div>
    <div v-if="results.length" class="overflow-hidden rounded-lg border border-gray-200 dark:border-dark-600" aria-live="polite">
      <div v-for="row in results" :key="row.line" class="flex items-start gap-3 px-3 py-2.5 text-sm [&:not(:last-child)]:border-b [&:not(:last-child)]:border-gray-100 dark:[&:not(:last-child)]:border-dark-700">
        <span class="pt-0.5 font-mono text-xs text-gray-400">{{ row.line }}</span>
        <div class="min-w-0 flex-1">
          <div class="flex items-center justify-between gap-3">
            <span class="truncate text-gray-800 dark:text-gray-200">{{ row.name }}</span>
            <span class="shrink-0 text-xs" :class="row.state === 'added' ? 'text-emerald-600 dark:text-emerald-400' : row.state === 'paused' ? 'text-amber-600 dark:text-amber-400' : 'text-gray-500'">
              {{ t('admin.accounts.web.states.' + row.state) }}
            </span>
          </div>
          <p v-if="row.error" class="mt-1 break-words text-xs text-gray-500 dark:text-gray-400">{{ row.error }}</p>
        </div>
      </div>
    </div>
  </div>
</template>
