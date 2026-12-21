<script setup lang="ts">
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import SettingsSectionCard from '@/views/admin/settings/SettingsSectionCard.vue'
import { getClaudeTelemetrySettings, updateClaudeTelemetrySettings } from '@/api/admin/claudeTelemetry'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const form = reactive({ enabled: true, flush_interval_seconds: 10, min_send_gap_seconds: 2, timeout_seconds: 10 })
const loading = ref(true)
const loaded = ref(false)
const saving = ref(false)
const error = ref('')
const notice = ref('')
const fields = computed(() => [
  { key: 'flush_interval_seconds' as const, label: t('admin.settings.telemetry.flushInterval'), min: 5, max: 300 },
  { key: 'min_send_gap_seconds' as const, label: t('admin.settings.telemetry.minSendGap'), min: 2, max: 60 },
  { key: 'timeout_seconds' as const, label: t('admin.settings.telemetry.timeout'), min: 3, max: 60 },
])

async function load() {
  loading.value = true
  loaded.value = false
  error.value = ''
  try {
    Object.assign(form, await getClaudeTelemetrySettings())
    loaded.value = true
  } catch (cause) {
    error.value = extractApiErrorMessage(cause, t('admin.settings.telemetry.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!loaded.value || saving.value) return
  error.value = ''
  notice.value = ''
  if (fields.value.some(field => !Number.isInteger(form[field.key]) || form[field.key] < field.min || form[field.key] > field.max)) {
    error.value = t('admin.settings.telemetry.invalid')
    return
  }
  saving.value = true
  try {
    Object.assign(form, await updateClaudeTelemetrySettings({ ...form }))
    notice.value = t('admin.settings.telemetry.saved')
  } catch (cause) {
    error.value = extractApiErrorMessage(cause, t('admin.settings.telemetry.saveFailed'))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <SettingsSectionCard :title="t('admin.settings.telemetry.title')" :description="t('admin.settings.telemetry.description')" data-testid="claude-telemetry-settings">
    <div class="space-y-4">
      <AntSpin v-if="loading" :tip="t('common.loading')" size="small" />
      <fieldset :disabled="!loaded || saving" class="space-y-5">
        <div class="flex items-center justify-between gap-4">
          <div>
            <label id="claude-telemetry-enabled" class="font-medium text-gray-900 dark:text-white">{{ t('admin.settings.telemetry.enabled') }}</label>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.settings.telemetry.privacyHint') }}</p>
          </div>
          <AntSwitch v-model:checked="form.enabled" :disabled="!loaded || saving" aria-labelledby="claude-telemetry-enabled" />
        </div>
        <div class="grid gap-4 sm:grid-cols-3">
          <label v-for="field in fields" :key="field.key" class="block text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ field.label }}
            <AntInput v-model:value.number="form[field.key]" :data-testid="field.key" type="number" :min="field.min" :max="field.max" step="1" class="mt-2 w-full" />
            <span class="mt-1 block text-xs font-normal text-gray-500 dark:text-gray-400">{{ field.min }}–{{ field.max }}</span>
          </label>
        </div>
      </fieldset>
      <AntAlert v-if="error" type="error" show-icon :message="error" />
      <p v-if="notice" role="status" class="text-sm text-gray-600 dark:text-gray-300">{{ notice }}</p>
      </div>
    <template #footer>
        <AntButton v-if="!loaded && !loading" data-testid="retry-telemetry" @click="load">{{ t('admin.settings.telemetry.retry') }}</AntButton>
        <AntButton type="primary" :loading="saving" :disabled="!loaded || loading" data-testid="save-telemetry" @click="save">{{ saving ? t('common.saving') : t('admin.settings.telemetry.save') }}</AntButton>
    </template>
  </SettingsSectionCard>
</template>
