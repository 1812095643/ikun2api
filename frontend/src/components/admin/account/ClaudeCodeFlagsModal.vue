<template>
  <AccountDrawer :show="show && !!account" :title="t('admin.accounts.claudeCodeFlags.title')" width="wide" :busy="saving" @close="close">
    <div class="space-y-4">
      <p class="break-words font-medium text-gray-900 dark:text-white">{{ account?.name }}</p>
      <AntAlert type="warning" show-icon :message="t('admin.accounts.claudeCodeFlags.notice')" />
      <label class="inline-flex items-center gap-2 text-sm">
        <AntCheckbox :checked="monitorEnabled" :disabled="saving" @change="saveMonitor($event.target.checked)" />
        {{ t('admin.accounts.claudeCodeFlags.autoCheck') }}
      </label>
      <p v-if="saveFailed" role="alert" class="text-sm text-red-600">{{ t('admin.accounts.claudeCodeFlags.saveError') }}</p>
      <div class="flex flex-wrap items-center gap-3">
        <AntInput v-if="view === 'list'" v-model:value="search" type="search" class="min-w-0 flex-1" :placeholder="t('admin.accounts.claudeCodeFlags.search')" :aria-label="t('admin.accounts.claudeCodeFlags.search')" />
        <AntButton :disabled="loading" @click="load">{{ t('admin.accounts.claudeCodeFlags.refresh') }}</AntButton>
      </div>
      <p v-if="loading" role="status" class="py-8 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.loading') }}</p>
      <p v-else-if="failed" role="alert" class="rounded-lg bg-red-50 p-4 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">{{ t('admin.accounts.claudeCodeFlags.error') }}</p>
      <template v-if="result">
        <div class="flex flex-wrap items-center gap-2">
          <AntButton :aria-pressed="view === 'list'" @click="view = 'list'" class="account-choice">{{ t('admin.accounts.claudeCodeFlags.listView') }}</AntButton>
          <AntButton :aria-pressed="view === 'json'" @click="view = 'json'" class="account-choice">JSON</AntButton>
          <AntButton @click="copyToClipboard(jsonText)">{{ t('admin.accounts.claudeCodeFlags.copyJson') }}</AntButton>
          <AntButton @click="copyToClipboard(aiText)">{{ t('admin.accounts.claudeCodeFlags.copyAi') }}</AntButton>
        </div>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.exportNotice') }}</p>
        <dl class="grid gap-3 text-xs sm:grid-cols-3">
          <div><dt class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.fetchedAt') }}</dt><dd class="mt-1 break-all">{{ result.fetched_at }}</dd></div>
          <div><dt class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.source') }}</dt><dd class="mt-1 break-all">{{ result.source }}</dd></div>
          <div><dt class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.clientVersion') }}</dt><dd class="mt-1 break-all">{{ result.client_version }}</dd></div>
        </dl>
        <pre v-if="view === 'json'" class="max-h-[50vh] overflow-auto whitespace-pre-wrap break-words rounded-lg border border-gray-200 p-3 font-mono text-xs dark:border-dark-700 [overflow-wrap:anywhere]" :aria-label="t('admin.accounts.claudeCodeFlags.jsonView')">{{ jsonText }}</pre>
        <p v-if="view === 'list'" role="status" class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.count', { shown: filteredFlags.length, total: flags.length }) }}</p>
        <template v-if="view === 'list'">
          <p v-if="!flags.length" class="py-8 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.empty') }}</p>
          <p v-else-if="!filteredFlags.length" class="py-8 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('admin.accounts.claudeCodeFlags.noMatches') }}</p>
          <div v-else class="max-h-[50vh] overflow-auto rounded-lg border border-gray-200 dark:border-dark-700">
            <table class="w-full table-fixed text-left text-sm">
              <thead class="bg-gray-50 dark:bg-dark-800"><tr><th scope="col" class="w-2/5 p-3">{{ t('admin.accounts.claudeCodeFlags.name') }}</th><th scope="col" class="p-3">{{ t('admin.accounts.claudeCodeFlags.value') }}</th></tr></thead>
              <tbody class="divide-y divide-gray-200 dark:divide-dark-700">
                <tr v-for="flag in filteredFlags" :key="flag.name"><th scope="row" class="break-all p-3 align-top font-mono text-xs font-normal">{{ flag.name }}</th><td class="p-3 align-top"><pre class="whitespace-pre-wrap break-words font-mono text-xs [overflow-wrap:anywhere]">{{ flag.value }}</pre></td></tr>
              </tbody>
            </table>
          </div>
        </template>
      </template>
    </div>
    <template #footer><AntButton :disabled="saving" @click="close">{{ t('admin.accounts.claudeCodeFlags.close') }}</AntButton></template>
  </AccountDrawer>
</template>

<script setup lang="ts">
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { getClaudeCodeFlags, setClaudeCodeMonitor, type ClaudeCodeFlagsResponse } from '@/api/admin/accounts'
import { useClipboard } from '@/composables/useClipboard'
import type { Account } from '@/types'

const props = defineProps<{ show: boolean; account: Account | null }>()
const emit = defineEmits<{ (event: 'close'): void }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const view = ref<'list' | 'json'>('list')
const search = ref('')
const result = ref<ClaudeCodeFlagsResponse | null>(null)
const loading = ref(false)
const failed = ref(false)
const monitorEnabled = ref(false)
const saving = ref(false)
const saveFailed = ref(false)
async function saveMonitor(enabled: boolean) {
  const account = props.account
  if (!account || saving.value) return
  saving.value = true
  saveFailed.value = false
  try {
    await setClaudeCodeMonitor(account.id, enabled)
    if (props.account?.id === account.id) monitorEnabled.value = enabled
  } catch {
    if (props.account?.id === account.id) saveFailed.value = true
  } finally {
    saving.value = false
  }
}
let controller: AbortController | null = null
let requestSequence = 0
const flags = computed(() => Object.entries(result.value?.features ?? {})
  .map(([name, value]) => ({ name, value: JSON.stringify(value, null, 2) }))
  .sort((left, right) => left.name.localeCompare(right.name)))
const filteredFlags = computed(() => {
  const query = search.value.trim().toLowerCase()
  return flags.value.filter(flag => flag.name.toLowerCase().includes(query))
})
const jsonText = computed(() => result.value ? JSON.stringify({
  fetched_at: result.value.fetched_at,
  source: result.value.source,
  client_version: result.value.client_version,
  context: t('admin.accounts.claudeCodeFlags.notice'),
  features: result.value.features
}, null, 2) : '')
const aiText = computed(() => `${t('admin.accounts.claudeCodeFlags.aiPrompt')}\n\n\`\`\`json\n${jsonText.value}\n\`\`\``)

function cancel() {
  requestSequence++
  controller?.abort()
  controller = null
  loading.value = false
}

async function load() {
  cancel()
  failed.value = false
  const account = props.account
  if (!props.show || !account || account.platform !== 'anthropic' || account.type !== 'oauth') return
  const sequence = requestSequence
  controller = new AbortController()
  loading.value = true
  try {
    const response = await getClaudeCodeFlags(account.id, controller.signal)
    if (sequence === requestSequence) result.value = response
  } catch {
    if (sequence === requestSequence) failed.value = true
  } finally {
    if (sequence === requestSequence) {
      loading.value = false
      controller = null
    }
  }
}

function close() {
  cancel()
  result.value = null
  emit('close')
}

watch(() => [props.show, props.account?.id] as const, () => {
  result.value = null
  failed.value = false
  monitorEnabled.value = props.account?.extra?.claude_code_monitor_enabled === true
  saveFailed.value = false
  search.value = ''
  view.value = 'list'
  void load()
}, { immediate: true, flush: 'sync' })
onUnmounted(cancel)
</script>
