<script setup lang="ts">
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
  <div class="card space-y-3 p-5">
    <h3 class="text-sm font-semibold">{{ t('admin.accounts.automation.global') }}</h3>
    <div class="flex flex-wrap items-end gap-4">
      <label class="flex min-h-10 items-center gap-2 text-sm"><AntCheckbox v-model:checked="form.enabled" :disabled="busy || !ready" />{{ t('admin.accounts.automation.globalOn') }}</label>
      <label class="max-w-48"><span class="input-label">{{ t('admin.accounts.automation.defaultHours') }}</span><AntInput v-model:value.number="form.interval_hours" type="number" min="1" max="720" step="1" :disabled="busy || !ready" /></label>
      <AntButton :disabled="busy || !ready" @click="submit" class="ml-auto">{{ t('common.save') }}</AntButton>
    </div>
    <p v-if="message" class="text-sm" role="status">{{ message }}</p>
  </div>
</template>
