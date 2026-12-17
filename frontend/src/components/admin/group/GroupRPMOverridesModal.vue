<template>
  <AntDrawer
    :open="show"
    :title="t('admin.groups.rpmOverridesTitle')"
    width="min(100vw, 1040px)"
    root-class-name="group-rpm-overrides-drawer"
    :body-style="{ padding: '0' }"
    :footer-style="{ padding: '12px 24px max(12px, env(safe-area-inset-bottom))' }"
    :mask-closable="false"
    :keyboard="!saving"
    :closable="!saving"
    @close="handleClose"
  >
    <div v-if="group" class="group-rpm-panel">
      <div class="group-rpm-context">
        <PlatformBrandIcon :platform="group.platform" :size="24" />
        <div class="group-rpm-context-copy">
          <strong>{{ group.name }}</strong>
          <span>
            {{ t('admin.groups.platforms.' + group.platform, platformLabel(group.platform)) }}
            <i aria-hidden="true">·</i>
            {{ t('admin.groups.groupRpmDefault') }} {{ group.rpm_limit || 0 }}
          </span>
        </div>
      </div>

      <!-- 操作区：添加用户 -->
      <section class="group-rpm-section">
        <h3 class="group-rpm-heading">{{ t('admin.groups.addUserRpm') }}</h3>
        <div class="group-rpm-add-form">
          <label class="group-rpm-field">
            <span>{{ t('admin.groups.columns.userEmail') }}</span>
            <div class="group-rpm-user-search">
              <AntInput
                v-model:value="searchQuery"
                :placeholder="t('admin.groups.searchUserPlaceholder')"
                @input="handleSearchUsers"
                @focus="showDropdown = true"
              />
              <div v-if="showDropdown && searchResults.length > 0" class="group-rpm-user-results">
                <button
                  v-for="user in searchResults"
                  :key="user.id"
                  type="button"
                  class="group-rpm-user-result"
                  @click="selectUser(user)"
                >
                  <span class="group-rpm-user-id">#{{ user.id }}</span>
                  <span class="group-rpm-user-name">{{ user.username || user.email }}</span>
                  <span v-if="user.username" class="group-rpm-user-email">{{ user.email }}</span>
                </button>
              </div>
            </div>
          </label>
          <label class="group-rpm-field">
            <span>{{ t('admin.groups.columns.rpmOverride') }}</span>
            <AntInputNumber
              :value="newRpm ?? undefined"
              :precision="0"
              :controls="false"
              placeholder="100"
              class="group-rpm-number"
              @update:value="newRpm = $event == null ? null : Number($event)"
            />
          </label>
          <AntButton
            type="primary"
            :disabled="!selectedUser || newRpm == null || !Number.isInteger(newRpm) || newRpm < 0"
            @click="handleAddLocal"
          >
            <template #icon><PlusOutlined aria-hidden="true" /></template>
            {{ t('common.add') }}
          </AntButton>
        </div>

        <div v-if="localEntries.length > 0" class="group-rpm-tools">
          <span class="group-rpm-count">{{ t('admin.groups.rpmOverrides') }} ({{ localEntries.length }})</span>
          <AntButton danger :loading="clearing" @click="clearAllLocal">
            <template #icon><DeleteOutlined aria-hidden="true" /></template>
            {{ t('admin.groups.clearAll') }}
          </AntButton>
        </div>
      </section>

      <!-- 加载状态 -->
      <div v-if="loading" class="flex justify-center py-6">
        <svg class="h-6 w-6 animate-spin text-primary-500" fill="none" viewBox="0 0 24 24">
          <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
        </svg>
      </div>

      <!-- 列表 -->
      <div v-else>
        <h3 v-if="localEntries.length === 0" class="group-rpm-list-heading">{{ t('admin.groups.rpmOverrides') }} (0)</h3>
        <div v-if="localEntries.length === 0" class="group-rpm-empty">
          {{ t('admin.groups.noRpmOverrides') }}
        </div>

        <div v-else>
          <div class="group-rpm-table-shell">
            <div class="group-rpm-table-scroll">
              <table class="group-rpm-table">
                <thead class="sticky top-0 z-[1]">
                  <tr class="border-b border-gray-200 bg-gray-50 dark:border-dark-600 dark:bg-dark-700">
                    <th class="px-3 py-2 text-left text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.groups.columns.userEmail') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium text-gray-500 dark:text-gray-400">ID</th>
                    <th class="px-3 py-2 text-left text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.groups.columns.userName') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.groups.columns.userNotes') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.groups.columns.userStatus') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium text-gray-500 dark:text-gray-400" :title="t('admin.groups.columns.rpmOverrideHint')">{{ t('admin.groups.columns.rpmOverride') }}</th>
                    <th class="w-10 px-2 py-2"></th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-600">
                  <tr
                    v-for="entry in paginatedLocalEntries"
                    :key="entry.user_id"
                    class="hover:bg-gray-50 dark:hover:bg-dark-700/50"
                  >
                    <td class="px-3 py-2 text-gray-600 dark:text-gray-400">{{ entry.user_email }}</td>
                    <td class="whitespace-nowrap px-3 py-2 text-gray-400 dark:text-gray-500">{{ entry.user_id }}</td>
                    <td class="whitespace-nowrap px-3 py-2 text-gray-900 dark:text-white">{{ entry.user_name || '-' }}</td>
                    <td class="max-w-[160px] truncate px-3 py-2 text-gray-500 dark:text-gray-400" :title="entry.user_notes">{{ entry.user_notes || '-' }}</td>
                    <td class="whitespace-nowrap px-3 py-2">
                      <span
                        :class="[
                          'inline-flex rounded-full px-2 py-0.5 text-xs font-medium',
                          entry.user_status === 'active'
                            ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400'
                            : 'bg-gray-100 text-gray-600 dark:bg-dark-600 dark:text-gray-400'
                        ]"
                      >
                        {{ entry.user_status }}
                      </span>
                    </td>
                    <td class="whitespace-nowrap px-3 py-2">
                      <AntInputNumber
                        :value="entry.rpm_override"
                        :min="0"
                        :precision="0"
                        :controls="false"
                        class="group-rpm-number"
                        @update:value="updateLocalRpm(entry.user_id, $event == null ? '' : String($event))"
                      />
                    </td>
                    <td class="px-2 py-2">
                      <AntButton type="text" danger :aria-label="t('common.delete')" @click="removeLocal(entry.user_id)">
                        <template #icon><DeleteOutlined aria-hidden="true" /></template>
                      </AntButton>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <Pagination
            :total="localEntries.length"
            :page="currentPage"
            :page-size="pageSize"
            @update:page="currentPage = $event"
            @update:pageSize="handlePageSizeChange"
          />
        </div>
      </div>

    </div>
    <template #footer>
      <div class="group-rpm-footer">
        <div class="group-rpm-footer-state" role="status">
          <span v-if="isDirty" class="group-rpm-dirty">{{ t('admin.groups.unsavedChanges') }}</span>
          <AntButton v-if="isDirty" type="link" :disabled="saving" @click="handleCancel">
            {{ t('admin.groups.revertChanges') }}
          </AntButton>
        </div>
        <div class="group-rpm-footer-actions">
          <AntButton :disabled="saving" @click="handleClose">{{ t('common.close') }}</AntButton>
          <AntButton v-if="isDirty" type="primary" :loading="saving" @click="handleSave">
            {{ t('common.save') }}
          </AntButton>
        </div>
      </div>
    </template>
  </AntDrawer>
</template>

<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { GroupRPMOverrideEntry } from '@/api/admin/groups'
import type { AdminGroup, AdminUser } from '@/types'
import Pagination from '@/components/common/Pagination.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { platformLabel } from '@/utils/platformColors'

interface LocalEntry extends GroupRPMOverrideEntry {}

const props = defineProps<{
  show: boolean
  group: AdminGroup | null
}>()

const emit = defineEmits<{
  close: []
  success: []
}>()

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const saving = ref(false)
const serverEntries = ref<GroupRPMOverrideEntry[]>([])
const localEntries = ref<LocalEntry[]>([])
const searchQuery = ref('')
const searchResults = ref<AdminUser[]>([])
const showDropdown = ref(false)
const selectedUser = ref<AdminUser | null>(null)
const newRpm = ref<number | null>(null)
const currentPage = ref(1)
const pageSize = ref(10)

let searchTimeout: ReturnType<typeof setTimeout>
let loadVersion = 0

const isDirty = computed(() => {
  if (localEntries.value.length !== serverEntries.value.length) return true
  const serverMap = new Map(serverEntries.value.map(e => [e.user_id, e.rpm_override]))
  return localEntries.value.some(e => serverMap.get(e.user_id) !== e.rpm_override)
})

const paginatedLocalEntries = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return localEntries.value.slice(start, start + pageSize.value)
})

const cloneEntries = (entries: GroupRPMOverrideEntry[]): LocalEntry[] => {
  return entries.map(e => ({ ...e }))
}

const loadEntries = async () => {
  if (!props.group) return
  const version = loadVersion
  loading.value = true
  serverEntries.value = []
  localEntries.value = []
  try {
    const entries = await adminAPI.groups.getGroupRPMOverrides(props.group.id)
    if (version !== loadVersion) return
    serverEntries.value = entries
    localEntries.value = cloneEntries(serverEntries.value)
    adjustPage()
  } catch (error) {
    if (version !== loadVersion) return
    appStore.showError(t('admin.groups.failedToLoad'))
    console.error('Error loading RPM overrides:', error)
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

const adjustPage = () => {
  const totalPages = Math.max(1, Math.ceil(localEntries.value.length / pageSize.value))
  if (currentPage.value > totalPages) currentPage.value = totalPages
}

watch([() => props.show, () => props.group?.id], ([show]) => {
  loadVersion++
  if (show && props.group) {
    currentPage.value = 1
    searchQuery.value = ''
    searchResults.value = []
    selectedUser.value = null
    newRpm.value = null
    loadEntries()
  }
})

const handlePageSizeChange = (newSize: number) => {
  pageSize.value = newSize
  currentPage.value = 1
}

const handleSearchUsers = () => {
  clearTimeout(searchTimeout)
  selectedUser.value = null
  if (!searchQuery.value.trim()) {
    searchResults.value = []
    showDropdown.value = false
    return
  }
  searchTimeout = setTimeout(async () => {
    try {
      const res = await adminAPI.users.list(1, 10, { search: searchQuery.value.trim() })
      searchResults.value = res.items
      showDropdown.value = true
    } catch {
      searchResults.value = []
    }
  }, 300)
}

const selectUser = (user: AdminUser) => {
  selectedUser.value = user
  searchQuery.value = user.email
  showDropdown.value = false
  searchResults.value = []
}

const handleAddLocal = () => {
  if (!selectedUser.value || newRpm.value == null || !Number.isInteger(newRpm.value) || newRpm.value < 0) return
  const user = selectedUser.value
  const idx = localEntries.value.findIndex(e => e.user_id === user.id)
  const entry: LocalEntry = {
    user_id: user.id,
    user_name: user.username || '',
    user_email: user.email,
    user_notes: user.notes || '',
    user_status: user.status || 'active',
    rpm_override: newRpm.value
  }
  if (idx >= 0) {
    localEntries.value[idx] = entry
  } else {
    localEntries.value.push(entry)
  }
  searchQuery.value = ''
  selectedUser.value = null
  newRpm.value = null
  adjustPage()
}

const updateLocalRpm = (userId: number, value: string) => {
  if (!value.trim()) return
  const num = Number(value)
  if (!Number.isInteger(num) || num < 0) return
  const entry = localEntries.value.find(e => e.user_id === userId)
  if (entry) entry.rpm_override = num
}

const removeLocal = (userId: number) => {
  localEntries.value = localEntries.value.filter(e => e.user_id !== userId)
  adjustPage()
}

const clearing = ref(false)
const clearAllLocal = async () => {
  if (!props.group || clearing.value) return
  clearing.value = true
  try {
    await adminAPI.groups.clearGroupRPMOverrides(props.group.id)
    localEntries.value = []
    serverEntries.value = []
    appStore.showSuccess(t('admin.groups.rpmSaved'))
  } catch (error) {
    appStore.showError(t('admin.groups.failedToSave'))
    console.error('Error clearing RPM overrides:', error)
  } finally {
    clearing.value = false
  }
}

const handleCancel = () => {
  localEntries.value = cloneEntries(serverEntries.value)
  adjustPage()
}

const handleSave = async () => {
  if (!props.group) return
  saving.value = true
  try {
    const entries = localEntries.value.map(e => ({
      user_id: e.user_id,
      rpm_override: e.rpm_override
    }))
    await adminAPI.groups.batchSetGroupRPMOverrides(props.group.id, entries)
    appStore.showSuccess(t('admin.groups.rpmSaved'))
    emit('success')
    emit('close')
  } catch (error) {
    appStore.showError(t('admin.groups.failedToSave'))
    console.error('Error saving RPM overrides:', error)
  } finally {
    saving.value = false
  }
}

const handleClose = () => {
  if (isDirty.value) {
    localEntries.value = cloneEntries(serverEntries.value)
  }
  emit('close')
}

const handleClickOutside = () => { showDropdown.value = false }
if (typeof document !== 'undefined') {
  document.addEventListener('click', handleClickOutside)
}
onUnmounted(() => {
  loadVersion++
  clearTimeout(searchTimeout)
  document.removeEventListener('click', handleClickOutside)
})
</script>

<style scoped>
:global(.group-rpm-overrides-drawer .ant-drawer-content) {
  background: var(--ikun-panel);
  color: var(--ikun-text);
}
:global(.group-rpm-overrides-drawer .ant-drawer-header),
:global(.group-rpm-overrides-drawer .ant-drawer-footer) {
  border-color: var(--ikun-line);
}
:global(.group-rpm-overrides-drawer .ant-drawer-header) { padding: 16px 24px; }
:global(.group-rpm-overrides-drawer .ant-drawer-header-title) {
  flex-direction: row-reverse;
  gap: 12px;
}
:global(.group-rpm-overrides-drawer .ant-drawer-close) { margin: 0; }
:global(.group-rpm-overrides-drawer .ant-drawer-body) { overscroll-behavior: contain; }
:global(.group-rpm-overrides-drawer .ant-drawer-footer) { background: var(--ikun-panel); }
:global(.group-rpm-overrides-drawer .ant-btn) { font-family: var(--ikun-font-ui); }

.group-rpm-panel {
  display: flex;
  flex-direction: column;
  gap: 22px;
  min-width: 0;
  padding: 20px 24px 24px;
  color: var(--ikun-text);
  font-family: var(--ikun-font-ui);
}
.group-rpm-context {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 14px 16px;
  border-radius: 8px;
  background: var(--ikun-nav-hover);
}
.group-rpm-context-copy { display: grid; gap: 4px; min-width: 0; }
.group-rpm-context-copy strong {
  color: var(--ikun-text);
  font-size: 16px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.group-rpm-context-copy > span {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
  color: var(--ikun-muted);
  font-size: 13px;
}
.group-rpm-context-copy i { font-style: normal; }
.group-rpm-section { padding: 18px; border: 1px solid var(--ikun-line); border-radius: 8px; }
.group-rpm-heading,
.group-rpm-list-heading {
  margin: 0;
  color: var(--ikun-text);
  font-size: 15px;
  font-weight: 600;
}
.group-rpm-heading { margin-block-end: 14px; }
.group-rpm-add-form {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 180px auto;
  align-items: end;
  gap: 14px;
}
.group-rpm-field {
  display: grid;
  gap: 6px;
  min-width: 0;
  color: var(--ikun-text);
  font-size: 13px;
  font-weight: 500;
}
.group-rpm-user-search { position: relative; min-width: 0; }
.group-rpm-user-search :deep(.ant-input),
.group-rpm-number :deep(.ant-input-number-input) { font-family: inherit; }
.group-rpm-number { width: 100%; }
.group-rpm-user-results {
  position: absolute;
  inset: calc(100% + 4px) 0 auto;
  z-index: 20;
  max-height: 280px;
  overflow: auto;
  border: 1px solid var(--ikun-line);
  border-radius: 7px;
  background: var(--ikun-panel);
  box-shadow: 0 8px 24px rgb(0 0 0 / 18%);
}
.group-rpm-user-result {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) minmax(0, 1fr);
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  color: var(--ikun-text);
  text-align: left;
  cursor: pointer;
}
.group-rpm-user-result + .group-rpm-user-result { border-block-start: 1px solid var(--ikun-line); }
.group-rpm-user-result:hover,
.group-rpm-user-result:focus-visible { background: var(--ikun-nav-hover); }
.group-rpm-user-id,
.group-rpm-user-email { color: var(--ikun-muted); font-size: 12px; }
.group-rpm-user-name {
  min-width: 0;
  overflow: hidden;
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.group-rpm-tools {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  margin-block-start: 18px;
  padding-block-start: 16px;
  border-block-start: 1px solid var(--ikun-line);
}
.group-rpm-count { color: var(--ikun-muted); font-size: 13px; }
.group-rpm-list-heading { margin-block-end: 12px; }
.group-rpm-empty {
  padding: 36px 16px;
  border: 1px dashed var(--ikun-line);
  border-radius: 8px;
  color: var(--ikun-muted);
  font-size: 14px;
  text-align: center;
}
.group-rpm-table-shell { overflow: hidden; border: 1px solid var(--ikun-line); border-radius: 8px; }
.group-rpm-table-scroll { max-height: min(56vh, 620px); overflow: auto; }
.group-rpm-table {
  width: 100%;
  min-width: 920px;
  border-collapse: separate;
  border-spacing: 0;
  color: var(--ikun-text);
  font-size: 13px;
}
.group-rpm-table thead { position: sticky; inset-block-start: 0; z-index: 1; background: var(--ikun-nav-hover); }
.group-rpm-table th {
  padding: 11px 12px;
  border-block-end: 1px solid var(--ikun-line);
  color: var(--ikun-muted);
  font-size: 12px;
  font-weight: 500;
  text-align: left;
  white-space: nowrap;
}
.group-rpm-table td { padding: 9px 12px; border-block-end: 1px solid var(--ikun-line); }
.group-rpm-table tbody tr:last-child td { border-block-end: 0; }
.group-rpm-table tbody tr:hover { background: color-mix(in srgb, var(--ikun-nav-hover) 55%, transparent); }
.group-rpm-table td:first-child,
.group-rpm-table td:nth-child(4) { overflow-wrap: anywhere; }
.group-rpm-table td:first-child { max-width: 240px; }
.group-rpm-table td:nth-child(4) { max-width: 180px; }
.group-rpm-table :deep(.ant-input-number) { width: 112px; }
.group-rpm-table :deep(.ant-btn) { width: 32px; height: 32px; }
.group-rpm-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 36px;
  font-family: var(--ikun-font-ui);
}
.group-rpm-footer-state,
.group-rpm-footer-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.group-rpm-dirty { color: var(--ikun-vendor-warning); font-size: 13px; }

@media (max-width: 720px) {
  .group-rpm-panel { gap: 16px; padding: 16px 14px 20px; }
  .group-rpm-section { padding: 14px; }
  .group-rpm-add-form {
    grid-template-columns: minmax(0, 1fr) minmax(120px, 0.55fr);
    gap: 12px;
  }
  .group-rpm-add-form > .ant-btn { grid-column: 1 / -1; justify-self: end; }
  .group-rpm-footer { align-items: flex-start; flex-direction: column; }
  .group-rpm-footer-actions { width: 100%; justify-content: flex-end; }
  :global(.group-rpm-overrides-drawer .ant-drawer-header) { padding: 14px; }
  :global(.group-rpm-overrides-drawer .ant-drawer-footer) { padding-inline: 14px !important; }
}
</style>
