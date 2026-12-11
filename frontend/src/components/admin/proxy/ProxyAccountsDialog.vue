<template>
  <BaseDialog :show="true" :title="t('admin.proxies.accountsTitle', { name: proxy.name })" width="wide" @close="close">
    <div class="space-y-4">
      <div class="flex flex-wrap gap-2">
        <button type="button" class="btn" :class="mode === 'linked' ? 'btn-primary' : 'btn-secondary'" :disabled="saving" @click="changeMode('linked')">{{ t('admin.proxies.linkedAccounts') }}</button>
        <button type="button" class="btn" :class="mode === 'available' ? 'btn-primary' : 'btn-secondary'" :disabled="saving || proxy.status !== 'active'" @click="changeMode('available')">{{ t('admin.proxies.linkAccounts') }}</button>
      </div>
      <p class="text-sm text-gray-500">{{ t('admin.proxies.accountBindingHint') }}</p>
      <input v-model="search" class="input" :placeholder="t('admin.proxies.searchAccounts')" :aria-label="t('admin.proxies.searchAccounts')" :disabled="saving" @input="page = 1" />
      <div v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</div>
      <div v-if="resultMessage" role="status" class="text-sm">{{ resultMessage }}</div>
      <div v-if="loading" class="py-8 text-center">{{ t('common.loading') }}</div>
      <template v-else>
        <div class="flex flex-wrap items-center gap-3 text-sm">
          <button type="button" class="btn btn-secondary" :disabled="saving || !selectable.length" @click="selectFiltered">{{ t('admin.proxies.selectFilteredAccounts', { count: selectable.length }) }}</button>
          <button type="button" class="btn btn-secondary" :disabled="saving || !selected.size" @click="selected = new Set()">{{ t('admin.proxies.clearAccountSelection') }}</button>
          <span>{{ t('admin.proxies.selectedAccounts', { count: selected.size }) }}</span>
        </div>
        <div class="max-h-80 overflow-auto">
          <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
            <thead><tr>
              <th class="px-3 py-2"><input type="checkbox" :aria-label="t('admin.proxies.selectAccountPage')" :checked="pageSelected" :disabled="saving || !selectablePage.length" @change="togglePage" /></th>
              <th class="px-3 py-2 text-left">{{ t('admin.proxies.accountName') }}</th>
              <th class="px-3 py-2 text-left">{{ t('admin.proxies.accountPlatform') }}</th>
              <th class="px-3 py-2 text-left">{{ t('admin.proxies.currentProxy') }}</th>
            </tr></thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="account in visible" :key="account.id">
                <td class="px-3 py-2"><input type="checkbox" :aria-label="`${account.name} #${account.id}`" :checked="selected.has(account.id)" :disabled="saving || !!account.parent_account_id" @change="toggle(account.id)" /></td>
                <td class="px-3 py-2">{{ account.name }} <span class="text-gray-400">#{{ account.id }}</span><span v-if="account.parent_account_id" class="block text-xs text-gray-500">{{ t('admin.proxies.inheritedProxy') }}</span><span v-if="account.notes" class="block text-xs text-gray-500">{{ account.notes }}</span></td>
                <td class="px-3 py-2"><PlatformTypeBadge :platform="account.platform" :type="account.type" /></td>
                <td class="px-3 py-2">{{ account.proxy?.name || (account.proxy_id ? `#${account.proxy_id}` : t('admin.proxies.directConnection')) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-if="!filtered.length" class="py-6 text-center text-gray-500">{{ t('admin.proxies.noMatchingAccounts') }}</p>
        </div>
        <Pagination v-if="filtered.length" :page="page" :page-size="50" :total="filtered.length" :show-page-size-selector="false" @update:page="page = $event" />
      </template>
    </div>
    <template #footer>
      <div v-if="confirming" class="mb-3 text-sm" role="alert">{{ t(mode === 'linked' ? 'admin.proxies.unlinkAccountsConfirm' : 'admin.proxies.linkAccountsConfirm', { count: selected.size, name: proxy.name, replaced: replacedCount }) }}</div>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="saving" @click="confirming ? confirming = false : close()">{{ confirming ? t('common.cancel') : t('common.close') }}</button>
        <button type="button" class="btn" :class="mode === 'linked' ? 'btn-danger' : 'btn-primary'" :disabled="loading || saving || !selected.size" @click="confirming ? apply() : confirming = true">{{ saving ? t('common.loading') : confirming ? t('common.confirm') : t(mode === 'linked' ? 'admin.proxies.unlinkAccounts' : 'admin.proxies.linkAccounts') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AccountListItem, Proxy } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import PlatformTypeBadge from '@/components/common/PlatformTypeBadge.vue'

const props = defineProps<{ proxy: Proxy }>()
const emit = defineEmits<{ close: []; updated: [] }>()
const { t } = useI18n()
const accounts = ref<AccountListItem[]>([])
const mode = ref<'linked' | 'available'>('linked')
const search = ref('')
const page = ref(1)
const selected = ref(new Set<number>())
const loading = ref(true)
const saving = ref(false)
const confirming = ref(false)
const error = ref('')
const resultMessage = ref('')
const controller = new AbortController()
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase()
  return accounts.value.filter(account =>
    (mode.value === 'linked' ? account.proxy_id === props.proxy.id : account.proxy_id !== props.proxy.id) &&
    (!query || `${account.id} ${account.name} ${account.notes || ''}`.toLowerCase().includes(query)))
})
const visible = computed(() => filtered.value.slice((page.value - 1) * 50, page.value * 50))
const selectable = computed(() => filtered.value.filter(account => !account.parent_account_id))
const replacedCount = computed(() => accounts.value.filter(account => selected.value.has(account.id) && account.proxy_id != null && account.proxy_id !== props.proxy.id).length)
const selectablePage = computed(() => visible.value.filter(account => !account.parent_account_id))
const pageSelected = computed(() => selectablePage.value.length > 0 && selectablePage.value.every(account => selected.value.has(account.id)))
watch([selected, search], () => { confirming.value = false })
function toggle(id: number) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selected.value = next
}
function togglePage() {
  const next = new Set(selected.value)
  const remove = pageSelected.value
  for (const account of selectablePage.value) {
    if (remove) next.delete(account.id)
    else next.add(account.id)
  }
  selected.value = next
}
function selectFiltered() { selected.value = new Set([...selected.value, ...selectable.value.map(account => account.id)]) }
function changeMode(value: 'linked' | 'available') {
  mode.value = value
  selected.value = new Set()
  confirming.value = false
  page.value = 1
}
function close() { if (!saving.value) emit('close') }
async function load() {
  loading.value = true
  try {
    // 按稳定顺序读取精简列表，跨页选择作用于全部匹配项。
    const loaded = new Map<number, AccountListItem>()
    for (let current = 1; ; current++) {
      const result = await adminAPI.accounts.list(current, 100, { lite: '1', sort_by: 'id', sort_order: 'asc' }, { signal: controller.signal })
      for (const account of result.items) loaded.set(account.id, account)
      if (current >= result.pages || !result.items.length) break
    }
    if (!controller.signal.aborted) accounts.value = [...loaded.values()]
  } catch (cause) {
    if (!controller.signal.aborted) error.value = extractApiErrorMessage(cause, t('admin.proxies.accountsFailed'))
  } finally {
    loading.value = false
  }
}
async function apply() {
  if (saving.value || loading.value || !selected.value.size) return
  saving.value = true
  error.value = ''
  resultMessage.value = ''
  const ids = [...selected.value]
  const source = new Map(accounts.value.map(account => [account.id, account]))
  const changes = ids.flatMap(id => {
    const account = source.get(id)
    return account ? [{ account_id: id, expected_proxy_id: account.proxy_id ?? 0 }] : []
  })
  const failed: string[] = []
  let success = 0
  let interrupted = false
  try {
    for (let index = 0; index < changes.length; index += 200) {
      const chunk = changes.slice(index,index+200)
      const result = await adminAPI.proxies.changeAccountBindings(props.proxy.id, mode.value === 'linked' ? 'unbind' : 'bind', chunk)
      for (const row of result.results) {
        if (row.success) {
          selected.value.delete(row.account_id)
          success++
        } else {
          failed.push(`#${row.account_id} · ${row.error || t('admin.proxies.accountBindingFailed')}`)
        }
      }
    }
  } catch (cause) {
    interrupted = true
    failed.push(extractApiErrorMessage(cause, t('admin.proxies.accountBindingFailed')))
  } finally {
    if (!controller.signal.aborted) {
      resultMessage.value = t(interrupted ? 'admin.proxies.accountBindingUnknown' : 'admin.proxies.accountBindingResult', { success, failed: selected.value.size })
      error.value = failed.join(' · ')
      if (success) emit('updated')
      await load()
      const candidates = new Set(accounts.value.filter(account => !account.parent_account_id && (mode.value === 'linked' ? account.proxy_id === props.proxy.id : account.proxy_id !== props.proxy.id)).map(account => account.id))
      selected.value = new Set([...selected.value].filter(id => candidates.has(id)))
      page.value = Math.min(page.value, Math.max(1, Math.ceil(filtered.value.length / 50)))
    }
    saving.value = false
    confirming.value = false
  }
}
onMounted(load)
onUnmounted(() => controller.abort())
</script>
