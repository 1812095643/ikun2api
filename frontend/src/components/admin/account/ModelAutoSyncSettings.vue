<script setup lang="ts">
import SettingsSectionCard from '@/views/admin/settings/SettingsSectionCard.vue'

import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { onMounted, reactive, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { getModelSyncSettings, saveModelSyncSettings } from '@/api/admin/accountAutomation'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const form = reactive({ enabled: false, interval_hours: 24 })
const busy = shallowRef(true)
const ready = shallowRef(false)
const message = shallowRef('')
onMounted(async () => {
  try {
    Object.assign(form, await getModelSyncSettings())
    ready.value = true
  } catch (err) { message.value = extractApiErrorMessage(err, t('admin.accounts.automation.failed')) }
  finally { busy.value = false }
})
async function submit() {
  busy.value = true
  message.value = ''
  try {
    Object.assign(form, await saveModelSyncSettings({ ...form }))
    message.value = t('admin.accounts.automation.saved')
  } catch (err) { message.value = extractApiErrorMessage(err, t('admin.accounts.automation.failed')) }
  finally { busy.value = false }
}
</script>

<template>
  <SettingsSectionCard :title="t('admin.accounts.automation.global')">
    <div class="settings-control-row">
      <AntCheckbox v-model:checked="form.enabled" :disabled="busy || !ready">{{ t('admin.accounts.automation.globalOn') }}</AntCheckbox>
      <label class="max-w-48"><span class="input-label">{{ t('admin.accounts.automation.defaultHours') }}</span><AntInput v-model:value.number="form.interval_hours" type="number" min="1" max="720" step="1" :disabled="busy || !ready" /></label>
    </div>
    <p v-if="message" class="text-sm" role="status">{{ message }}</p>
    <template #footer><AntButton type="primary" :loading="busy" :disabled="!ready" @click="submit">{{ t('common.save') }}</AntButton></template>
  </SettingsSectionCard>
</template>
