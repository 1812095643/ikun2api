<template>
  <AntDrawer
    :open="show"
    :title="t('admin.groups.rateMultipliersTitle')"
    width="min(100vw, 1040px)"
    root-class-name="group-rate-multipliers-drawer"
    :body-style="{ padding: '0' }"
    :footer-style="{ padding: '12px 24px max(12px, env(safe-area-inset-bottom))' }"
    :mask-closable="false"
    :keyboard="!saving"
    :closable="!saving"
    @close="handleClose"
  >
    <div class="group-override-panel">
      <template v-if="selectable">
        <AntAlert v-if="groupsError" type="error" show-icon :message="t('admin.groups.failedToLoad')">
          <template #action><AntButton type="link" @click="loadGroups">{{ t('business.refresh') }}</AntButton></template>
        </AntAlert>
        <AntSelect v-else v-model:value="selectedGroupID" show-search option-filter-prop="label" size="large"
          :placeholder="t('business.chooseGroup')" :aria-label="t('business.chooseGroup')" :options="groupOptions"
          :loading="groupsLoading" :disabled="saving || isDirty" class="group-selector">
          <template #optionLabel>
            <div v-if="group" class="group-option">
              <PlatformBrandIcon :platform="group.platform" :size="20" /><span>{{ group.name }}</span><span>{{ group.rate_multiplier }}×</span>
            </div>
          </template>
          <template #option="{ label, platform, rate }">
            <div class="group-option">
              <PlatformBrandIcon :platform="platform" :size="20" /><span>{{ label }}</span><span>{{ rate }}×</span>
            </div>
          </template>
        </AntSelect>
      </template>
      <div v-else-if="group" class="group-override-context">
        <PlatformBrandIcon :platform="group.platform" :size="24" />
        <div class="group-override-context-copy">
          <strong>{{ group.name }}</strong>
          <span>
            {{ t('admin.groups.platforms.' + group.platform, platformLabel(group.platform)) }}
            <i aria-hidden="true">·</i>
            {{ t('admin.groups.columns.rateMultiplier') }} {{ group.rate_multiplier }}×
          </span>
        </div>
      </div>

      <AntAlert v-if="entriesError" type="error" show-icon :message="t('admin.groups.failedToLoad')">
        <template #action><AntButton type="link" @click="loadEntries">{{ t('business.refresh') }}</AntButton></template>
      </AntAlert>
      <AntSpin v-else-if="loading || groupsLoading" class="py-6" />
      <AntEmpty v-else-if="selectable && !groupsError && !groups.length" :description="t('business.noPricingGroups')" />
      <template v-else-if="group">
        <section class="group-override-section">
          <h3 class="group-override-heading">{{ t('admin.groups.addUserRate') }}</h3>
          <div class="group-override-add-form">
            <label class="group-override-field">
              <span>{{ t('admin.groups.columns.userEmail') }}</span>
              <div class="group-override-user-search">
                <AntInput
                  v-model:value="searchQuery"
                  :placeholder="t('admin.groups.searchUserPlaceholder')"
                  @input="handleSearchUsers"
                  @focus="showDropdown = true"
                />
                <div
                  v-if="showDropdown && searchResults.length > 0"
                  class="group-override-user-results"
                >
                  <AntButton
                    v-for="user in searchResults"
                    :key="user.id"
                    type="text"
                    class="group-override-user-result"
                    @click="selectUser(user)"
                  >
                    <span class="group-override-user-id">#{{ user.id }}</span>
                    <span class="group-override-user-name">{{ user.username || user.email }}</span>
                    <span v-if="user.username" class="group-override-user-email">{{ user.email }}</span>
                  </AntButton>
                </div>
              </div>
            </label>
            <label class="group-override-field">
              <span>{{ t('admin.groups.columns.rateMultiplier') }}</span>
              <AntInputNumber
                :value="newRate ?? undefined"
                :step="0.1"
                :precision="4"
                :controls="false"
                placeholder="1.0"
                class="group-override-number"
                @update:value="newRate = $event == null ? null : Number($event)"
              />
            </label>
            <AntButton
              type="primary"
              :disabled="!selectedUser || newRate == null || newRate <= 0"
              @click="handleAddLocal"
            >
              <template #icon><PlusOutlined aria-hidden="true" /></template>
              {{ t('common.add') }}
            </AntButton>
          </div>

          <!-- 批量调整 + 全部清空 -->
          <div v-if="localEntries.length > 0" class="group-rate-batch-tools">
            <span class="group-rate-batch-label">{{ t('admin.groups.batchAdjust') }}</span>
            <span class="group-rate-batch-symbol" aria-hidden="true">×</span>
            <AntInputNumber
              :value="batchFactor ?? undefined"
              :step="0.1"
              :precision="4"
              :controls="false"
              placeholder="0.5"
              class="group-rate-batch-number"
              @update:value="batchFactor = $event == null ? null : Number($event)"
            />
            <AntButton
              type="primary"
              size="small"
              :disabled="!batchFactor || batchFactor <= 0"
              @click="applyBatchFactor"
            >
              {{ t('admin.groups.applyMultiplier') }}
            </AntButton>
            <AntButton class="group-rate-clear-all" danger @click="clearAllLocal">
              <template #icon><DeleteOutlined aria-hidden="true" /></template>
              {{ t('admin.groups.clearAll') }}
            </AntButton>
          </div>
        </section>

        <div>
          <h3 class="group-override-list-heading">{{ t('admin.groups.rateMultipliers') }} ({{ localEntries.length }})</h3>
          <AntEmpty v-if="!localEntries.length" :description="t('admin.groups.noRateMultipliers')" />
          <div v-else class="group-override-table-shell">
            <AntTable :data-source="paginatedLocalEntries" :columns="columns" :pagination="false" size="middle"
              row-key="user_id" :scroll="{ x: 880 }" table-layout="fixed">
              <template #bodyCell="{ column, record, text }">
                <AntTag v-if="column.key === 'user_status'" :color="text === 'active' ? 'success' : undefined">{{ text === 'active' || text === 'inactive' ? t(`common.${text}`) : text }}</AntTag>
                <AntInputNumber v-else-if="column.key === 'rate_multiplier'" :value="text ?? undefined"
                  :step="0.0001" :precision="4" :controls="false" :aria-label="`${record.user_email} ${column.title}`"
                  :placeholder="String(group.rate_multiplier)" class="group-override-number"
                  @update:value="updateLocalRate(record.user_id, $event == null ? '' : String($event))" />
                <span v-else-if="column.key === 'final'" class="group-final-rate">{{ computeFinalRate(record.rate_multiplier) }}</span>
                <AntButton v-else-if="column.key === 'action'" type="text" danger :aria-label="t('common.delete')" @click="removeLocal(record.user_id)">
                  <template #icon><DeleteOutlined /></template>
                </AntButton>
                <span v-else class="break-all">{{ text || '—' }}</span>
              </template>
            </AntTable>
            <Pagination :total="localEntries.length" :page="currentPage" :page-size="pageSize"
              @update:page="currentPage = $event" @update:page-size="handlePageSizeChange" />
          </div>
        </div>
      </template>
    </div>
    <template #footer>
      <div class="group-override-footer">
        <div class="group-override-footer-state" role="status">
          <span v-if="isDirty" class="group-override-dirty">{{ t('admin.groups.unsavedChanges') }}</span>
          <AntButton v-if="isDirty" type="link" :disabled="saving" @click="handleCancel">
            {{ t('admin.groups.revertChanges') }}
          </AntButton>
        </div>
        <div class="group-override-footer-actions">
          <AntButton :disabled="saving" @click="handleClose">{{ t('common.close') }}</AntButton>
          <AntButton v-if="isDirty" type="primary" :disabled="!canSave" :loading="saving" @click="handleSave">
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
import AntAlert from 'ant-design-vue/es/alert'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTable from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { GroupRateMultiplierEntry } from '@/api/admin/groups'
import type { AdminGroup, AdminUser } from '@/types'
import Pagination from '@/components/usage/UsagePagination.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { platformLabel } from '@/utils/platformColors'

const props = defineProps<{
  show: boolean
  group: AdminGroup | null
  selectable?: boolean
}>()

const emit = defineEmits<{
  close: []
  success: []
}>()

const { t } = useI18n()
const appStore = useAppStore()

const groups = ref<AdminGroup[]>([])
const groupsLoading = ref(false)
const groupsError = ref(false)
const entriesError = ref(false)
const selectedGroupID = ref<number>()
const group = computed(() => props.group ?? groups.value.find(item => item.id === selectedGroupID.value))
const groupOptions = computed(() => groups.value.map(item => ({
  value: item.id, label: item.name, platform: item.platform, rate: item.rate_multiplier
})))

async function loadGroups() {
  groupsLoading.value = true
  groupsError.value = false
  try {
    groups.value = await adminAPI.groups.getAllIncludingInactive()
    selectedGroupID.value = groups.value[0]?.id
  } catch {
    groupsError.value = true
  } finally {
    groupsLoading.value = false
  }
}

const loading = ref(false)
const saving = ref(false)
const serverEntries = ref<GroupRateMultiplierEntry[]>([])
const localEntries = ref<GroupRateMultiplierEntry[]>([])
const searchQuery = ref('')
const searchResults = ref<AdminUser[]>([])
const showDropdown = ref(false)
const selectedUser = ref<AdminUser | null>(null)
const newRate = ref<number | null>(null)
const currentPage = ref(1)
const pageSize = ref(10)
const batchFactor = ref<number | null>(null)

let searchTimeout: ReturnType<typeof setTimeout>
let loadVersion = 0

// 是否显示"最终倍率"预览列
const showFinalRate = computed(() => {
  return batchFactor.value != null && batchFactor.value > 0 && batchFactor.value !== 1
})

// 计算最终倍率预览
const computeFinalRate = (rate: number | null | undefined) => {
  const base = rate ?? group.value?.rate_multiplier ?? 1
  if (!batchFactor.value) return base
  return parseFloat((base * batchFactor.value).toFixed(4))
}

// 检测是否有未保存的修改
const isDirty = computed(() => {
  if (localEntries.value.length !== serverEntries.value.length) return true
  const serverMap = new Map(serverEntries.value.map(e => [e.user_id, e.rate_multiplier ?? null]))
  return localEntries.value.some(e => serverMap.get(e.user_id) !== (e.rate_multiplier ?? null))
})

const canSave = computed(() => !!group.value && !entriesError.value && !loading.value && !saving.value && isDirty.value &&
  localEntries.value.every(entry => entry.rate_multiplier == null || entry.rate_multiplier > 0))
const columns = computed(() => [
  { key: 'user_email', title: t('admin.groups.columns.userEmail') },
  { key: 'user_id', title: 'ID', width: 76 },
  { key: 'user_name', title: t('admin.groups.columns.userName'), width: 128 },
  { key: 'user_notes', title: t('admin.groups.columns.userNotes'), width: 130, ellipsis: true },
  { key: 'user_status', title: t('admin.groups.columns.userStatus'), width: 94 },
  { key: 'rate_multiplier', title: t('admin.groups.columns.rateMultiplier'), width: 134 },
  ...(showFinalRate.value ? [{ key: 'final', title: t('admin.groups.finalRate'), width: 104 }] : []),
  { key: 'action', title: '', width: 58 }
].map(item => ({ ...item, dataIndex: item.key })))

const paginatedLocalEntries = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return localEntries.value.slice(start, start + pageSize.value)
})

const cloneEntries = (entries: GroupRateMultiplierEntry[]): GroupRateMultiplierEntry[] => {
  return entries.map(e => ({ ...e }))
}

const loadEntries = async () => {
  if (!group.value) return
  const version = ++loadVersion
  entriesError.value = false
  loading.value = true
  serverEntries.value = []
  localEntries.value = []
  try {
    const raw = await adminAPI.groups.getGroupRateMultipliers(group.value.id)
    if (version !== loadVersion) return
    // 仅显示已设置 rate_multiplier 的条目；rpm_override 在另一个弹窗管理，保留不动
    serverEntries.value = raw.filter(e => e.rate_multiplier != null)
    localEntries.value = cloneEntries(serverEntries.value)
    adjustPage()
  } catch {
    if (version !== loadVersion) return
    entriesError.value = true
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

const adjustPage = () => {
  const totalPages = Math.max(1, Math.ceil(localEntries.value.length / pageSize.value))
  if (currentPage.value > totalPages) {
    currentPage.value = totalPages
  }
}

watch(() => props.show, show => {
  if (show && props.selectable) void loadGroups()
}, { immediate: true })

watch([() => props.show, () => group.value?.id], ([show]) => {
  loadVersion++
  clearTimeout(searchTimeout)
  showDropdown.value = false
  if (show && group.value) {
    currentPage.value = 1
    batchFactor.value = null
    searchQuery.value = ''
    searchResults.value = []
    selectedUser.value = null
    newRate.value = null
    void loadEntries()
  }
}, { immediate: true })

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
  searchResults.value = []
  const version = loadVersion
  const query = searchQuery.value.trim()
  searchTimeout = setTimeout(async () => {
    try {
      const res = await adminAPI.users.list(1, 10, { search: query })
      if (version !== loadVersion || searchQuery.value.trim() !== query) return
      searchResults.value = res.items
      showDropdown.value = true
    } catch {
      if (version !== loadVersion || searchQuery.value.trim() !== query) return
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

// 本地添加（或覆盖已有用户）
const handleAddLocal = () => {
  if (!selectedUser.value || newRate.value == null || newRate.value <= 0) return
  const user = selectedUser.value
  const idx = localEntries.value.findIndex(e => e.user_id === user.id)
  const entry: GroupRateMultiplierEntry = {
    user_id: user.id,
    user_name: user.username || '',
    user_email: user.email,
    user_notes: user.notes || '',
    user_status: user.status || 'active',
    rate_multiplier: newRate.value,
    rpm_override: null
  }
  if (idx >= 0) {
    localEntries.value[idx] = entry
  } else {
    localEntries.value.push(entry)
  }
  searchQuery.value = ''
  selectedUser.value = null
  newRate.value = null
  adjustPage()
}

// 本地修改倍率
const updateLocalRate = (userId: number, value: string) => {
  const entry = localEntries.value.find(e => e.user_id === userId)
  if (!entry) return
  if (value.trim() === '') {
    entry.rate_multiplier = null
    return
  }
  const num = parseFloat(value)
  if (!Number.isFinite(num)) return
  entry.rate_multiplier = num
}

// 本地删除
const removeLocal = (userId: number) => {
  localEntries.value = localEntries.value.filter(e => e.user_id !== userId)
  adjustPage()
}

// 批量乘数应用到本地
const applyBatchFactor = () => {
  if (!batchFactor.value || batchFactor.value <= 0) return
  for (const entry of localEntries.value) {
    if (entry.rate_multiplier != null) {
      entry.rate_multiplier = parseFloat((entry.rate_multiplier * batchFactor.value).toFixed(4))
    }
  }
  batchFactor.value = null
}

// 本地清空
const clearAllLocal = () => {
  localEntries.value = []
  currentPage.value = 1
}

// 取消：恢复到服务器数据
const handleCancel = () => {
  localEntries.value = cloneEntries(serverEntries.value)
  batchFactor.value = null
  adjustPage()
}

// 保存：一次性提交所有数据（只提交 rate_multiplier；rpm_override 由独立弹窗管理）
const handleSave = async () => {
  if (!group.value || !canSave.value) return
  saving.value = true
  try {
    const entries = localEntries.value
      .filter(e => e.rate_multiplier != null)
      .map(e => ({
        user_id: e.user_id,
        rate_multiplier: e.rate_multiplier as number
      }))
    await adminAPI.groups.batchSetGroupRateMultipliers(group.value.id, entries)
    appStore.showSuccess(t('admin.groups.rateSaved'))
    emit('success')
    emit('close')
  } catch (error) {
    appStore.showError(t('admin.groups.failedToSave'))
    console.error('Error saving rate multipliers:', error)
  } finally {
    saving.value = false
  }
}

// 关闭时如果有未保存修改，先恢复
const handleClose = () => {
  if (isDirty.value) {
    localEntries.value = cloneEntries(serverEntries.value)
  }
  emit('close')
}

// 点击外部关闭下拉
const handleClickOutside = () => {
  showDropdown.value = false
}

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
:global(.group-rate-multipliers-drawer .ant-drawer-content) {
  background: var(--ikun-panel);
  color: var(--ikun-text);
}
:global(.group-rate-multipliers-drawer .ant-drawer-header),
:global(.group-rate-multipliers-drawer .ant-drawer-footer) {
  border-color: var(--ikun-line);
}
:global(.group-rate-multipliers-drawer .ant-drawer-header) { padding: 16px 24px; }
:global(.group-rate-multipliers-drawer .ant-drawer-header-title) {
  flex-direction: row-reverse;
  gap: 12px;
}
:global(.group-rate-multipliers-drawer .ant-drawer-close) { margin: 0; }
:global(.group-rate-multipliers-drawer .ant-drawer-body) { overscroll-behavior: contain; }
:global(.group-rate-multipliers-drawer .ant-drawer-footer) { background: var(--ikun-panel); }
:global(.group-rate-multipliers-drawer .ant-btn) { font-family: var(--ikun-font-ui); }

.group-override-panel {
  display: flex;
  flex-direction: column;
  gap: 22px;
  min-width: 0;
  padding: 20px 24px 24px;
  color: var(--ikun-text);
  font-family: var(--ikun-font-ui);
}
.group-override-context {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 14px 16px;
  border-radius: 8px;
  background: var(--ikun-nav-hover);
}
.group-override-context-copy { display: grid; gap: 4px; min-width: 0; }
.group-override-context-copy strong {
  color: var(--ikun-text);
  font-size: 16px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.group-override-context-copy > span {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
  color: var(--ikun-muted);
  font-size: 13px;
}
.group-override-context-copy i { font-style: normal; }
.group-override-section { padding: 18px; border: 1px solid var(--ikun-line); border-radius: 8px; }
.group-override-heading,
.group-override-list-heading {
  margin: 0;
  color: var(--ikun-text);
  font-size: 15px;
  font-weight: 600;
}
.group-override-heading { margin-block-end: 14px; }
.group-override-add-form {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 180px auto;
  align-items: end;
  gap: 14px;
}
.group-override-field {
  display: grid;
  gap: 6px;
  min-width: 0;
  color: var(--ikun-text);
  font-size: 13px;
  font-weight: 500;
}
.group-override-user-search { position: relative; min-width: 0; }
.group-override-user-search :deep(.ant-input),
.group-override-number :deep(.ant-input-number-input) { font-family: inherit; }
.group-override-number { width: 100%; }
.group-override-user-results {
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
.group-override-user-result {
  display: grid;
  height: auto;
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
.group-override-user-result + .group-override-user-result { border-block-start: 1px solid var(--ikun-line); }
.group-override-user-result:hover,
.group-override-user-result:focus-visible { background: var(--ikun-nav-hover); }
.group-override-user-id,
.group-override-user-email { color: var(--ikun-muted); font-size: 12px; }
.group-override-user-name {
  min-width: 0;
  overflow: hidden;
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.group-rate-batch-tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 9px;
  margin-block-start: 18px;
  padding-block-start: 16px;
  border-block-start: 1px solid var(--ikun-line);
}
.group-rate-batch-label { margin-inline-end: 2px; color: var(--ikun-muted); font-size: 13px; }
.group-rate-batch-symbol { color: var(--ikun-muted); font-size: 15px; }
.group-rate-batch-number { width: 140px; }
.group-rate-clear-all { margin-inline-start: auto; }
.group-override-list-heading { margin-block-end: 12px; }
.group-selector { width: 100%; }
.group-option { display: flex; align-items: center; gap: 10px; }
.group-option > span:nth-last-child(2) { flex: 1; overflow: hidden; text-overflow: ellipsis; }
.group-final-rate { color: var(--ikun-accent); }
.group-override-table-shell { overflow: hidden; border: 1px solid var(--ikun-line); border-radius: 8px; }
.group-override-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 36px;
  font-family: var(--ikun-font-ui);
}
.group-override-footer-state,
.group-override-footer-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.group-override-dirty { color: var(--ikun-vendor-warning); font-size: 13px; }

@media (max-width: 720px) {
  .group-override-panel { gap: 16px; padding: 16px 14px 20px; }
  .group-override-section { padding: 14px; }
  .group-override-add-form {
    grid-template-columns: minmax(0, 1fr) minmax(120px, 0.55fr);
    gap: 12px;
  }
  .group-override-add-form > .ant-btn { grid-column: 1 / -1; justify-self: end; }
  .group-rate-clear-all { margin-inline-start: 0; }
  .group-override-footer { align-items: flex-start; flex-direction: column; }
  .group-override-footer-actions { width: 100%; justify-content: flex-end; }
  :global(.group-rate-multipliers-drawer .ant-drawer-header) { padding: 14px; }
  :global(.group-rate-multipliers-drawer .ant-drawer-footer) { padding-inline: 14px !important; }
}
</style>
