<script setup lang="ts">
import { computed, reactive, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import { saveAccountAutomation, syncAccountModelsNow } from '@/api/admin/accountAutomation'
import type { AccountAutomationConfig, AccountAutomationState } from '@/api/admin/accountAutomation'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ id: number; extra?: Record<string, unknown> }>()
const { t, locale } = useI18n()
const initial = props.extra?.account_automation as Partial<AccountAutomationConfig> | undefined
const form = reactive<AccountAutomationConfig>({
  rate_guard: initial?.rate_guard || 'off', max_rate: initial?.max_rate ?? 1, auto_resume: initial?.auto_resume ?? false,
  model_sync: initial?.model_sync ?? false, interval_hours: initial?.interval_hours ?? 0,
})
const state = shallowRef(props.extra?.account_automation_state as AccountAutomationState | undefined)
const busy = shallowRef(false)
const message = shallowRef('')
const failed = shallowRef(false)
const saved = shallowRef(JSON.stringify(form))
const reasonKeys = {
  custom: 'admin.accounts.automation.reason_custom',
  selling_price: 'admin.accounts.automation.reason_selling_price',
  manual_resume: 'admin.accounts.automation.reason_manual_resume',
} as const
const canSync = computed(() => form.model_sync && JSON.stringify(form) === saved.value)
const modes = computed(() => ['off', 'selling_price', 'custom', 'both'].map(value => ({ value, label: t('admin.accounts.automation.' + value) })))

async function apply(sync: boolean) {
  busy.value = true
  message.value = ''
  failed.value = false
  try {
    const data = sync ? await syncAccountModelsNow(props.id) : await saveAccountAutomation(props.id, { ...form })
    state.value = data
    if (!sync) saved.value = JSON.stringify(form)
    failed.value = sync && data.last_status === 'failed'
    message.value = t(sync ? failed.value ? 'admin.accounts.automation.failed' : 'admin.accounts.automation.syncOK' : 'admin.accounts.automation.saved')
  } catch (err) {
    failed.value = true
    message.value = extractApiErrorMessage(err, t('admin.accounts.automation.failed'))
  } finally {
    busy.value = false
  }
}
function time(stamp: number) {
  return new Date(stamp * 1000).toLocaleString(locale.value, { dateStyle: 'short', timeStyle: 'short' })
}
</script>

<template>
  <section class="space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600">
    <div class="flex items-center justify-between gap-2">
      <h3 class="text-sm font-semibold">{{ t('admin.accounts.automation.title') }}</h3>
      <span v-if="state?.rate_paused" class="badge badge-warning">{{ t('admin.accounts.automation.paused') }}</span>
    </div>
    <p v-if="state?.rate_paused" class="text-xs text-amber-700 dark:text-amber-300">{{ t(reasonKeys[state.reason ?? 'manual_resume'], { rate: state.rate, threshold: state.threshold }) }}</p>
    <div class="grid gap-3 sm:grid-cols-2">
      <label><span class="input-label">{{ t('admin.accounts.automation.rateGuard') }}</span>
        <Select v-model="form.rate_guard" :options="modes" :disabled="busy" />
      </label>
      <label v-if="form.rate_guard === 'custom' || form.rate_guard === 'both'">
        <span class="input-label">{{ t('admin.accounts.automation.maximum') }}</span>
        <input v-model.number="form.max_rate" type="number" min="0.0001" max="1000000" step="any" class="input" :disabled="busy" />
      </label>
    </div>
    <label v-if="form.rate_guard !== 'off'" class="flex items-center gap-2 text-sm">
      <input v-model="form.auto_resume" type="checkbox" :disabled="busy" />{{ t('admin.accounts.automation.autoResume') }}
    </label>
    <div class="grid gap-3 border-t border-gray-100 pt-3 sm:grid-cols-2 dark:border-dark-700">
      <label class="flex items-center gap-2 text-sm"><input v-model="form.model_sync" type="checkbox" :disabled="busy" />{{ t('admin.accounts.automation.modelSync') }}</label>
      <label v-if="form.model_sync">
        <span class="input-label">{{ t('admin.accounts.automation.hours') }}</span>
        <input v-model.number="form.interval_hours" type="number" min="0" max="720" step="1" class="input" :disabled="busy" />
      </label>
    </div>
    <p v-if="form.model_sync" class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.automation.syncHint') }}</p>
    <div v-if="state?.last_sync" class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
      <span>{{ t('admin.accounts.automation.last', { time: time(state.last_sync) }) }}</span>
      <span v-if="state.next_sync && form.model_sync">{{ t('admin.accounts.automation.next', { time: time(state.next_sync) }) }}</span>
      <span>{{ t(state.last_status === 'failed' ? 'admin.accounts.automation.status_failed' : 'admin.accounts.automation.status_ok') }}</span>
    </div>
    <div class="flex flex-wrap items-center justify-end gap-2">
      <p v-if="message" role="status" class="mr-auto text-xs" :class="failed ? 'text-red-600 dark:text-red-300' : 'text-primary-700 dark:text-primary-300'">{{ message }}</p>
      <button v-if="form.model_sync" type="button" class="btn btn-secondary btn-sm" :disabled="busy || !canSync" @click="apply(true)">{{ t('admin.accounts.automation.syncNow') }}</button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="apply(false)">{{ t('admin.accounts.automation.save') }}</button>
    </div>
  </section>
</template>
