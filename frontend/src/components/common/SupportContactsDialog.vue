<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { getSupportContacts, type SupportContact } from '@/api/supportContacts'
import { useAppStore } from '@/stores/app'
import BaseDialog from './BaseDialog.vue'

defineProps<{ zIndex?: number }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const contacts = shallowRef<SupportContact[]>([])
const pending = shallowRef(true)
const failed = shallowRef(false)
const controller = new AbortController()
const legacyText = computed(() => app.contactInfo.trim())
const types = ['support_qrs', 'group_qrs'] as const

async function load() {
  pending.value = true
  failed.value = false
  try {
    contacts.value = await getSupportContacts(controller.signal)
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    pending.value = false
  }
}

onMounted(load)
onScopeDispose(() => controller.abort())
</script>

<template>
  <BaseDialog show :title="t('common.contactSupport')" width="wide" :z-index="zIndex" @close="emit('close')">
    <p v-if="legacyText" class="mb-4 whitespace-pre-wrap break-words rounded-lg bg-gray-50 px-3 py-2.5 text-sm text-gray-700 [overflow-wrap:anywhere] dark:bg-dark-700 dark:text-dark-200">{{ legacyText }}</p>
    <p v-if="pending" class="py-6 text-center text-sm text-gray-500 dark:text-dark-300" role="status">{{ t('common.loading') }}</p>
    <div v-else-if="failed" class="flex flex-wrap items-center justify-between gap-3 py-3" role="alert">
      <p class="text-sm text-gray-500 dark:text-dark-300">{{ t('supportContacts.loadFailed') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('common.refresh') }}</button>
    </div>
    <p v-else-if="!contacts.length && !legacyText" class="py-6 text-center text-sm text-gray-500 dark:text-dark-300">{{ t('supportContacts.empty') }}</p>
    <ul v-else class="divide-y divide-gray-100 dark:divide-dark-700">
      <li v-for="(contact, index) in contacts" :key="index" class="space-y-3 py-4 first:pt-0 last:pb-0">
        <div class="space-y-1">
          <h3 class="break-words text-sm font-semibold text-gray-900 dark:text-dark-100">{{ contact.name }}</h3>
          <p v-if="contact.text" class="whitespace-pre-wrap break-words text-sm text-gray-600 [overflow-wrap:anywhere] dark:text-dark-300">{{ contact.text }}</p>
        </div>
        <div v-for="type in types" :key="type">
          <section v-if="contact[type]?.length" class="space-y-2">
            <h4 class="text-xs font-medium text-gray-500 dark:text-dark-300">{{ t('supportContacts.' + type) }}</h4>
            <div class="grid grid-cols-[repeat(auto-fill,minmax(8.5rem,1fr))] gap-3">
              <img v-for="(url, number) in contact[type]" :key="number" :src="url"
                :alt="t('supportContacts.codeAlt', { name: contact.name, type: t('supportContacts.' + type), number: number + 1 })"
                class="aspect-square w-full rounded-lg border border-gray-200 bg-white p-2 object-contain dark:border-dark-600"
                loading="lazy" decoding="async" />
            </div>
          </section>
        </div>
      </li>
    </ul>
  </BaseDialog>
</template>
