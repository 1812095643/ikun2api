<script setup lang="ts">
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSpin from 'ant-design-vue/es/spin'
import AntInput from 'ant-design-vue/es/input'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import { computed, onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import SettingsSectionCard from '@/views/admin/settings/SettingsSectionCard.vue'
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
  <SettingsSectionCard :title="t('supportContacts.settingsTitle')" :description="t('supportContacts.settingsHint')">
    <template v-if="loaded" #actions>
      <AntButton size="small" class="settings-icon-button" :disabled="saving || contacts.length >= 10" @click="addContact">
        <template #icon><Icon name="plus" size="sm" /></template>{{ t('supportContacts.addChannel') }}
      </AntButton>
    </template>
    <AntSpin v-if="loading" size="small" :tip="t('common.loading')" />
    <fieldset v-for="(contact, index) in contacts" :key="contact.id" :disabled="saving"
      class="settings-subpanel mb-3 space-y-3">
      <div class="flex items-start gap-2">
        <label class="min-w-0 flex-1 text-xs font-medium text-gray-600 dark:text-dark-300">
          {{ t('supportContacts.channelName') }}
          <AntInput v-model:value="contact.name" :placeholder="t('supportContacts.channelPlaceholder')" class="mt-1" :maxlength="40" type="text" />
        </label>
        <AntButton
          type="text"
          size="small"
          danger
          class="settings-icon-button"
          :disabled="uploading > 0"
          :aria-label="t('supportContacts.removeChannel', { number: index + 1 })"
          @click="contacts.splice(index, 1)"
        ><template #icon><Icon name="trash" size="sm" /></template></AntButton>
      </div>
      <label class="block text-xs font-medium text-gray-600 dark:text-dark-300">
        {{ t('supportContacts.contactText') }}
        <AntTextarea v-model:value="contact.text" :placeholder="t('supportContacts.textPlaceholder')" class="mt-1" :rows="2" :maxlength="500" />
      </label>
      <div class="grid gap-4 sm:grid-cols-2">
        <SupportQRCodesEditor v-model="contact.support_qrs" :label="t('supportContacts.support_qrs')" @busy="uploading += $event ? 1 : -1" />
        <SupportQRCodesEditor v-model="contact.group_qrs" :label="t('supportContacts.group_qrs')" @busy="uploading += $event ? 1 : -1" />
      </div>
    </fieldset>
    <AntAlert v-if="error" class="mt-3" type="error" show-icon :message="error" />
    <p v-if="loaded" class="settings-hint">{{ t('supportContacts.uploadHint') }}</p>
    <template v-if="loaded || (!loading && error)" #footer>
      <AntButton v-if="loaded" type="primary" :loading="saving" :disabled="!changed || uploading > 0" @click="save">
        {{ t('supportContacts.save') }}
      </AntButton>
      <AntButton v-else @click="load">{{ t('common.refresh') }}</AntButton>
    </template>
  </SettingsSectionCard>
</template>
