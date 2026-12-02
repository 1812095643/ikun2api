<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { getSupportContacts, updateSupportContacts, type SupportContact } from '@/api/supportContacts'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import SupportQRCodesEditor from './SupportQRCodesEditor.vue'

type DraftContact = SupportContact & { id: number }
const { t } = useI18n()
const app = useAppStore()
const contacts = ref<DraftContact[]>([])
const loading = shallowRef(true)
const loaded = shallowRef(false)
const saving = shallowRef(false)
const error = shallowRef('')
const baseline = shallowRef('')
const uploading = shallowRef(0)
const controller = new AbortController()
let nextId = 0

const payload = computed(() => contacts.value.map(({ name, text, support_qrs, group_qrs }) => ({ name, text, support_qrs, group_qrs })))
const changed = computed(() => JSON.stringify(payload.value) !== baseline.value)

function setContacts(value: SupportContact[]) {
  contacts.value = value.map(contact => ({ ...contact, id: ++nextId }))
  baseline.value = JSON.stringify(payload.value)
}

function addContact() {
  if (contacts.value.length < 10) contacts.value.push({ id: ++nextId, name: '', text: '', support_qrs: [], group_qrs: [] })
}

async function load() {
  error.value = ''
  loading.value = true
  try {
    setContacts(await getSupportContacts(controller.signal))
    loaded.value = true
  } catch {
    if (!controller.signal.aborted) error.value = t('supportContacts.loadFailed')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!changed.value || !loaded.value || saving.value || uploading.value) return
  error.value = ''
  const invalid = payload.value.findIndex(contact => !contact.name.trim() ||
    (!contact.text.trim() && !contact.support_qrs.length && !contact.group_qrs.length))
  if (invalid >= 0) {
    error.value = t('supportContacts.completeChannel', { number: invalid + 1 })
    return
  }
  saving.value = true
  try {
    setContacts(await updateSupportContacts(payload.value))
    app.showSuccess(t('supportContacts.saved'))
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('supportContacts.saveFailed'))
  } finally {
    saving.value = false
  }
}
onMounted(load)
onScopeDispose(() => controller.abort())
</script>

<template>
  <section class="space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600" aria-labelledby="support-settings-title">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h3 id="support-settings-title" class="text-sm font-semibold text-gray-900 dark:text-dark-100">{{ t('supportContacts.settingsTitle') }}</h3>
        <p class="mt-1 text-xs text-gray-500 dark:text-dark-300">{{ t('supportContacts.settingsHint') }}</p>
      </div>
      <button v-if="loaded" type="button" class="btn btn-secondary btn-sm" :disabled="saving || contacts.length >= 10" @click="addContact">
        <Icon name="plus" size="sm" />{{ t('supportContacts.addChannel') }}
      </button>
    </div>
    <p v-if="loading" role="status" class="py-2 text-sm text-gray-500 dark:text-dark-300">{{ t('common.loading') }}</p>
    <fieldset v-for="(contact, index) in contacts" :key="contact.id" :disabled="saving"
      class="min-w-0 space-y-3 border-t border-gray-100 pt-3 dark:border-dark-700">
      <div class="flex items-start gap-2">
        <label class="min-w-0 flex-1 text-xs font-medium text-gray-600 dark:text-dark-300">
          {{ t('supportContacts.channelName') }}
          <input v-model="contact.name" :placeholder="t('supportContacts.channelPlaceholder')" class="input mt-1" maxlength="40" type="text" />
        </label>
        <button type="button" class="btn btn-ghost p-2 text-gray-500 hover:text-red-600" :disabled="uploading > 0"
          :aria-label="t('supportContacts.removeChannel', { number: index + 1 })" @click="contacts.splice(index, 1)"><Icon name="trash" size="sm" /></button>
      </div>
      <label class="block text-xs font-medium text-gray-600 dark:text-dark-300">
        {{ t('supportContacts.contactText') }}
        <textarea v-model="contact.text" :placeholder="t('supportContacts.textPlaceholder')" class="input mt-1" rows="2" maxlength="500" />
      </label>
      <div class="grid gap-4 sm:grid-cols-2">
        <SupportQRCodesEditor v-model="contact.support_qrs" :label="t('supportContacts.support_qrs')" @busy="uploading += $event ? 1 : -1" />
        <SupportQRCodesEditor v-model="contact.group_qrs" :label="t('supportContacts.group_qrs')" @busy="uploading += $event ? 1 : -1" />
      </div>
    </fieldset>
    <p v-if="error" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ error }}</p>
    <div v-if="loaded" class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-xs text-gray-500 dark:text-dark-300">{{ t('supportContacts.uploadHint') }}</p>
      <button type="button" class="btn btn-primary btn-sm" :disabled="!changed || saving || uploading > 0" @click="save">
        {{ saving ? t('common.saving') : t('supportContacts.save') }}
      </button>
    </div>
    <button v-else-if="!loading" type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('common.refresh') }}</button>
  </section>
</template>
