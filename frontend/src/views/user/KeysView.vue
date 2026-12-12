<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, shallowRef } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { EditOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntModal from 'ant-design-vue/es/modal'
import AntPagination from 'ant-design-vue/es/pagination'
import AppLayout from '@/components/layout/AppLayout.vue'
import BulkEditKeysModal from '@/components/keys/BulkEditKeysModal.vue'
import KeyEditorDrawer from '@/components/keys/KeyEditorDrawer.vue'
import KeyGroupCatalogDrawer from '@/components/keys/KeyGroupCatalogDrawer.vue'
import KeyListTable from '@/components/keys/KeyListTable.vue'
import KeyListToolbar from '@/components/keys/KeyListToolbar.vue'
import KeyAccessDrawer from '@/components/keys/KeyAccessDrawer.vue'
import { authAPI, keysAPI, userGroupsAPI } from '@/api'
import { useKeyList } from '@/composables/useKeyList'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { useOnboardingStore } from '@/stores/onboarding'
import { getConfiguredTablePageSizeOptions } from '@/utils/tablePreferences'
import { DEFAULT_SITE_NAME } from '@/utils/branding'
import type { ApiKey, Group, PublicSettings } from '@/types'
import '@/styles/keys-page.css'

const { t } = useI18n()
const appStore = useAppStore()
const onboardingStore = useOnboardingStore()
const { copyToClipboard } = useClipboard()
const { columns, toggleableColumns, hiddenColumns, toggleColumn, rows, selectedIds, selectedKeys, select,
  loading, failed, usageLoading, usage, paging, search, group, status, filtered, load, filterChanged,
  changeGroup, changeStatus, clearFilters, changePage, changeSort, bulkUpdated, replaceKey } = useKeyList()
const mobile = useMediaQuery('(max-width: 767px)')
const groups = shallowRef<Group[]>([])
const userRates = shallowRef<Record<number, number>>({})
const groupsLoading = shallowRef(true)
const groupsFailed = shallowRef(false)
const ratesFailed = shallowRef(false)
const publicSettings = shallowRef<PublicSettings | null>(null)
const showGroupCatalog = shallowRef(false)
const showBulkEdit = shallowRef(false)
const editorOpen = shallowRef(false)
const editingKey = shallowRef<ApiKey | null>(null)
const accessKey = shallowRef<ApiKey | null>(null)
const copiedKeyId = shallowRef<number | null>(null)
const busyIds = reactive(new Set<number>())
const confirming = shallowRef<{ kind: 'delete' | 'rate'; key: ApiKey } | null>(null)
const confirmingBusy = shallowRef(false)
const pageSizes = computed(() => getConfiguredTablePageSizeOptions().map(String))
const baseUrl = computed(() => publicSettings.value?.api_base_url || window.location.origin)
const groupOptions = computed(() => [
  { value: '', label: t('keys.allGroups') },
  { value: 0, label: t('keys.noGroup') },
  ...groups.value.map(item => ({ value: item.id, label: item.name })),
])
const statusOptions = computed(() => [
  { value: '', label: t('keys.allStatus') },
  ...['active', 'inactive', 'quota_exhausted', 'expired'].map(value => ({ value, label: t(`keys.status.${value}`) })),
])
let tourOpenedEditor = false
let copyTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false

async function loadGroupCatalog() {
  if (groupsLoading.value && groups.value.length) return
  groupsLoading.value = true
  const results = await Promise.allSettled([userGroupsAPI.getAvailable(), userGroupsAPI.getUserGroupRates()])
  if (disposed) return
  groupsFailed.value = results[0].status === 'rejected'
  ratesFailed.value = results[1].status === 'rejected'
  if (results[0].status === 'fulfilled') groups.value = results[0].value
  if (results[1].status === 'fulfilled') userRates.value = results[1].value
  groupsLoading.value = false
}

function openGroupCatalog() {
  showGroupCatalog.value = true
  if (!groupsLoading.value) void loadGroupCatalog()
}

function createKey() {
  tourOpenedEditor = onboardingStore.isCurrentStep('[data-tour="key-form-submit"]')
  editingKey.value = null
  editorOpen.value = true
}

function editKey(key: ApiKey) {
  tourOpenedEditor = false
  editingKey.value = key
  editorOpen.value = true
}

function closeEditor() {
  editorOpen.value = false
  tourOpenedEditor = false
}

function updateEditedKey(key: ApiKey) {
  replaceKey(key)
  if (editingKey.value?.id === key.id) editingKey.value = key
}

function saved(createdKey?: ApiKey) {
  const guidedCreate = createdKey && tourOpenedEditor && onboardingStore.isCurrentStep('[data-tour="key-form-submit"]')
  closeEditor()
  void load()
  if (!guidedCreate) return
  // 创建响应可能只包含分组 ID，复用表单已加载的分组，直接接入刚创建的密钥。
  const group = createdKey.group ?? groups.value.find(item => item.id === createdKey.group_id)
  if (group) accessKey.value = { ...createdKey, group }
  void onboardingStore.nextStep()
}

async function copyKey(key: ApiKey) {
  if (!key.key || !await copyToClipboard(key.key, t('keys.copied'))) return
  if (disposed) return
  copiedKeyId.value = key.id
  clearTimeout(copyTimer)
  copyTimer = setTimeout(() => { copiedKeyId.value = null }, 1500)
}

async function toggleKey(key: ApiKey) {
  if (busyIds.has(key.id)) return
  busyIds.add(key.id)
  const next = key.status === 'active' ? 'inactive' : 'active'
  try {
    await keysAPI.toggleStatus(key.id, next)
    appStore.showSuccess(t(next === 'active' ? 'keys.keyEnabledSuccess' : 'keys.keyDisabledSuccess'))
    await load()
  } catch {
    appStore.showError(t('keys.failedToUpdateStatus'))
  } finally {
    busyIds.delete(key.id)
  }
}

async function changeKeyGroup(key: ApiKey, id: number) {
  if (key.group_id === id || busyIds.has(key.id)) return
  busyIds.add(key.id)
  try {
    // 旧数据的 disabled 同样保留停用状态，避免分组更新后被后端恢复为活跃。
    await keysAPI.update(key.id, { group_id: id, ...(String(key.status) === 'disabled' ? { status: 'inactive' as const } : {}) })
    appStore.showSuccess(t('keys.groupChangedSuccess'))
    await load()
  } catch {
    appStore.showError(t('keys.failedToChangeGroup'))
  } finally {
    busyIds.delete(key.id)
  }
}

async function confirmAction() {
  const action = confirming.value
  if (!action || confirmingBusy.value) return
  confirmingBusy.value = true
  try {
    if (action.kind === 'delete') await keysAPI.delete(action.key.id)
    else await keysAPI.update(action.key.id, { reset_rate_limit_usage: true })
    appStore.showSuccess(t(action.kind === 'delete' ? 'keys.keyDeletedSuccess' : 'keys.rateLimitResetSuccess'))
    confirming.value = null
    await load()
  } catch (error) {
    appStore.showError((error as { message?: string } | null)?.message || t(action.kind === 'delete' ? 'keys.failedToDelete' : 'keys.failedToResetRateLimit'))
  } finally {
    confirmingBusy.value = false
  }
}

onMounted(async () => {
  onboardingStore.setKeyDrawerCloseCallback(drawer => {
    if (drawer === 'create' && tourOpenedEditor) closeEditor()
    if (drawer === 'connect') accessKey.value = null
  })
  void load()
  void loadGroupCatalog()
  try {
    const settings = await authAPI.getPublicSettings()
    if (!disposed) publicSettings.value = settings
  } catch {
    // 设置暂不可用时继续使用当前站点地址。
  }
})
onUnmounted(() => {
  disposed = true
  clearTimeout(copyTimer)
  onboardingStore.setKeyDrawerCloseCallback(null)
})
</script>

<template>
  <AppLayout>
    <div class="keys-page">
      <section class="keys-surface" :aria-label="t('keys.title')">
        <KeyListToolbar
          v-model:search="search" :group-id="group" :status="status" :group-options="groupOptions"
          :status-options="statusOptions" :api-base-url="publicSettings?.api_base_url || ''"
          :custom-endpoints="publicSettings?.custom_endpoints || []" :columns="toggleableColumns"
          :hidden-columns="hiddenColumns" :loading="loading"
          @search="filterChanged" @change-group="changeGroup" @change-status="changeStatus"
          @view-groups="openGroupCatalog" @refresh="load" @toggle-column="toggleColumn" @create="createKey"
        />
        <div v-if="selectedIds.length" class="keys-bulk-bar">
          <span>{{ t('keys.bulkEdit.selectedCount', { count: selectedIds.length }) }}</span>
          <AntButton size="small" type="primary" :disabled="loading" data-test="bulk-edit-keys" @click="showBulkEdit = true">
            <template #icon><EditOutlined aria-hidden="true" /></template>
            {{ t('keys.bulkEdit.title') }}
          </AntButton>
          <AntButton type="text" size="small" @click="select([])">{{ t('keys.bulkEdit.clearSelection') }}</AntButton>
        </div>
        <KeyListTable
          :columns="columns" :data="rows" :loading="loading" :failed="failed" :filtered="filtered"
          :selected-ids="selectedIds" :usage="usage" :usage-loading="usageLoading" :copied-key-id="copiedKeyId"
          :groups="groups" :user-rates="userRates" :busy-ids="busyIds"
          @select="select" @sort="changeSort" @copy="copyKey" @change-group="changeKeyGroup"
          @reset-usage="confirming = { kind: 'rate', key: $event }" @use="accessKey = $event"
          @edit="editKey" @toggle="toggleKey" @delete="confirming = { kind: 'delete', key: $event }"
          @create="createKey" @clear="clearFilters" @refresh="load"
        />
        <footer v-if="paging.total > 0" class="keys-pagination">
          <span class="keys-result-count">{{ t('keys.resultCount', { count: paging.total }) }}</span>
          <AntPagination :current="paging.page" :page-size="paging.size" :total="paging.total"
            :page-size-options="pageSizes" :disabled="loading" :size="mobile ? 'small' : 'default'"
            :simple="mobile" :show-size-changer="!mobile" :show-quick-jumper="!mobile"
            show-less-items @change="changePage" />
        </footer>
      </section>
    </div>

    <KeyEditorDrawer v-if="editorOpen" :open="editorOpen" :api-key="editingKey" :groups="groups"
      :user-rates="userRates" :groups-loading="groupsLoading" @close="closeEditor" @saved="saved" @updated="updateEditedKey" />
    <KeyGroupCatalogDrawer v-if="showGroupCatalog" :groups="groups" :user-rates="userRates"
      :loading="groupsLoading" :failed="groupsFailed" :rates-failed="ratesFailed"
      :utc-offset="publicSettings?.server_utc_offset" @close="showGroupCatalog = false" @retry="loadGroupCatalog" />
    <BulkEditKeysModal :show="showBulkEdit" :selected-keys="selectedKeys" :groups="groups"
      @close="showBulkEdit = false" @updated="bulkUpdated" />
    <KeyAccessDrawer v-if="accessKey" :api-key="accessKey" :base-url="baseUrl"
      :hide-one-click="publicSettings?.hide_ccs_import_button ?? false"
      :site-name="publicSettings?.site_name || DEFAULT_SITE_NAME" @close="accessKey = null" />
    <AntModal :open="confirming !== null" :title="t(confirming?.kind === 'delete' ? 'keys.deleteKey' : 'keys.resetRateLimitTitle')"
      :confirm-loading="confirmingBusy" :ok-text="t(confirming?.kind === 'delete' ? 'common.delete' : 'keys.reset')"
      :cancel-text="t('common.cancel')" :cancel-button-props="{ disabled: confirmingBusy }"
      :ok-button-props="{ danger: true }" :keyboard="!confirmingBusy" :mask-closable="!confirmingBusy"
      :closable="!confirmingBusy" root-class-name="keys-overlay" @ok="confirmAction" @cancel="confirming = null">
      <p>{{ t(confirming?.kind === 'delete' ? 'keys.deleteConfirmMessage' : 'keys.resetRateLimitConfirmMessage', { name: confirming?.key.name }) }}</p>
    </AntModal>
  </AppLayout>
</template>
