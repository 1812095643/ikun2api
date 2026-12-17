<template>
  <AccountDrawer :show="true" :title="t('admin.proxies.accountsDrawer', { name: proxy.name })" width="wide" :busy="saving" @close="close">
    <div class="binding-panel">
      <div class="binding-filters">
        <AntSegmented :value="mode" :disabled="saving" :options="[
          { value: 'linked', label: t('admin.proxies.linkedAccounts') },
          { value: 'available', label: t('admin.proxies.linkAccounts'), disabled: proxy.status !== 'active' }
        ]" @change="value => changeMode(value === 'available' ? 'available' : 'linked')" />
        <AntInput v-model:value="search" allow-clear :placeholder="t('admin.proxies.searchAccounts')"
          :aria-label="t('admin.proxies.searchAccounts')" :disabled="saving">
          <template #prefix><SearchOutlined /></template>
        </AntInput>
      </div>
      <p class="hint">{{ t('admin.proxies.accountBindingHint') }}</p>
      <AntAlert v-if="error" role="alert" show-icon type="error" :message="error" />
      <AntAlert v-if="resultMessage" role="status" show-icon :type="error ? 'warning' : 'success'" :message="resultMessage" />
      <div class="selection-bar">
        <span>{{ t('admin.proxies.selectedAccounts', { count: selected.size }) }}</span>
        <AntButton type="link" size="small" :disabled="saving || loading || !selectable.length" @click="selectFiltered">
          {{ t('admin.proxies.selectFilteredAccounts', { count: selectable.length }) }}
        </AntButton>
        <AntButton v-if="selected.size" type="text" size="small" :disabled="saving" @click="selected = new Set()">
          {{ t('admin.proxies.clearAccountSelection') }}
        </AntButton>
      </div>
      <AntTable size="small" row-key="id" :columns="columns" :data-source="visible" :pagination="false" :loading="loading"
        table-layout="fixed" :scroll="{ x: 520 }">
        <template #headerCell="{ column }">
          <AntCheckbox v-if="column.key === 'select'" :aria-label="t('admin.proxies.selectAccountPage')" :checked="pageSelected"
            :indeterminate="!pageSelected && selectablePage.some(row => selected.has(row.id))"
            :disabled="saving || !selectablePage.length" @change="togglePage" />
        </template>
        <template #bodyCell="{ column, record }">
          <AntCheckbox v-if="column.key === 'select'" :aria-label="`${record.name} #${record.id}`" :checked="selected.has(record.id)"
            :disabled="saving || !!record.parent_account_id" @change="toggle(record.id)" />
          <div v-else-if="column.key === 'name'" class="account-name">
            {{ record.name }} <span class="hint">#{{ record.id }}</span>
            <div v-if="record.parent_account_id" class="hint">{{ t('admin.proxies.inheritedProxy') }}</div>
            <div v-if="record.notes" class="hint">{{ record.notes }}</div>
          </div>
          <PlatformTypeBadge v-else-if="column.key === 'platform'" :platform="record.platform" :type="record.type" />
          <span v-else>{{ record.proxy?.name || (record.proxy_id ? `#${record.proxy_id}` : t('admin.proxies.directConnection')) }}</span>
        </template>
        <template #emptyText>
          <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t(!search && mode === 'linked' ? 'admin.proxies.accountsEmpty' : 'admin.proxies.noMatchingAccounts')" />
        </template>
      </AntTable>
      <UsagePagination :page="page" :page-size="50" fixed-size :loading="saving" :total="filtered.length" @update:page="page = $event" />
    </div>
    <template #footer>
      <AntAlert v-if="confirming" class="confirm-binding" show-icon type="warning" role="alert"
        :message="t(mode === 'linked' ? 'admin.proxies.unlinkAccountsConfirm' : 'admin.proxies.linkAccountsConfirm', { count: selected.size, name: proxy.name, replaced: replacedCount })" />
      <AntButton :disabled="saving" @click="confirming ? confirming = false : close()">{{ confirming ? t('common.cancel') : t('common.close') }}</AntButton>
      <AntButton type="primary" :danger="mode === 'linked'" :disabled="loading || !selected.size" :loading="saving"
        @click="confirming ? apply() : confirming = true">
        {{ confirming ? t('common.confirm') : t(mode === 'linked' ? 'admin.proxies.unlinkAccounts' : 'admin.proxies.linkAccounts') }}
      </AntButton>
    </template>
  </AccountDrawer>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AccountListItem, Proxy } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import AntButton from 'ant-design-vue/es/button'
import AntAlert from 'ant-design-vue/es/alert'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTable from 'ant-design-vue/es/table'
import { SearchOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import PlatformTypeBadge from '@/components/common/PlatformTypeBadge.vue'

const props = defineProps<{ proxy: Proxy }>()
const emit = defineEmits<{ close: []; updated: [] }>()
const { t } = useI18n()
const accounts = ref<AccountListItem[]>([])
const mode = ref<'linked' | 'available'>(props.proxy.account_count === 0 && props.proxy.status === 'active' ? 'available' : 'linked')
const columns = computed(() => [
  { key: 'select', width: 40 },
  { key: 'name', title: t('admin.proxies.accountName') },
  { key: 'platform', title: t('admin.proxies.accountPlatform'), width: 172 },
  { key: 'proxy', title: t('admin.proxies.currentProxy'), width: 138 }
])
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
watch(search, () => { page.value = 1 })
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
  resultMessage.value = ''
  if (accounts.value.length) error.value = ''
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

<style scoped>
.binding-panel { display: grid; gap: 12px; min-width: 0; }
.binding-filters, .selection-bar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.binding-filters .ant-input-affix-wrapper { flex: 1 1 200px; min-width: 0; }
.binding-filters :deep(.ant-input-prefix) { color: var(--ikun-muted); margin-inline-end: 6px; }
.hint { font-size: var(--ikun-text-xs, 13px); color: var(--ikun-muted); }
.selection-bar { gap: 4px; }
.selection-bar .ant-btn-text { margin-inline-start: auto; }
.confirm-binding { width: 100%; }
.binding-panel :deep(.ant-table-cell) { overflow-wrap: anywhere; }
.binding-panel :deep(.ant-table-wrapper) { min-width: 0; }
.binding-panel .usage-pagination { padding-inline: 0; border: 0; }
@media (max-width: 540px) {
  .binding-filters .ant-segmented { width: 100%; }
  .binding-filters :deep(.ant-segmented-item) { flex: 1; }
}
</style>
