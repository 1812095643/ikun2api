<template>
  <AppLayout>
    <TablePageLayout class="user-list">
      <template #table>
        <header class="user-toolbar">
          <AntInput v-model:value="searchQuery" allow-clear :placeholder="t('admin.users.searchUsers')" :aria-label="t('admin.users.searchUsers')" @input="handleSearch" @press-enter="applyFilter">
            <template #prefix><SearchOutlined /></template>
          </AntInput>
          <AntSelect v-model:value="filters.status" :aria-label="t('admin.users.columns.status')" :options="[{value:'',label:t('admin.users.allStatus')},{value:'active',label:t('common.active')},{value:'disabled',label:t('admin.users.disabled')}]" @change="applyFilter" />
          <AntSelect v-model:value="filters.downstream" :aria-label="t('admin.users.allKinds')" :options="[{value:'',label:t('admin.users.allKinds')},{value:'true',label:t('business.downstream')},{value:'false',label:t('business.regularUser')}]" @change="applyFilter" />
          <AntPopover v-model:open="advancedOpen" trigger="click" placement="bottomRight" @open-change="prepareFilters">
            <template #content>
              <div class="user-filters">
                <label>{{ t('admin.users.columns.role') }}<AntSelect v-model:value="filters.role" :options="[{value:'',label:t('admin.users.allRoles')},{value:'admin',label:t('admin.users.admin')},{value:'user',label:t('admin.users.user')}]" @change="applyFilter" /></label>
                <label>{{ t('admin.users.authorizedGroupFilter') }}<AntAutoComplete v-model:value="filters.group" allow-clear :options="groupFilterOptions.slice(1)" :filter-option="true" :placeholder="t('admin.users.searchAuthorizedGroups')" @change="handleSearch" @select="applyFilter" /></label>
                <label>{{ t('admin.users.apiKeyGroupFilter') }}<AntSelect :value="filters.apiKeyGroup ?? undefined" show-search allow-clear option-filter-prop="label" :placeholder="t('admin.users.allApiKeyGroups')" :options="apiKeyGroupFilterOptions" @change="value => { filters.apiKeyGroup = typeof value === 'number' ? value : null; applyFilter() }" /></label>
                <label v-for="def in enabledAttributes" :key="def.id">{{ def.name }}
                  <AntSelect v-if="['select','multi_select'].includes(def.type)" allow-clear :options="def.options ?? []" :value="activeAttributeFilters[def.id] || undefined" @change="v => { activeAttributeFilters[def.id] = String(v ?? ''); applyFilter() }" />
                  <AntInput v-else v-model:value="activeAttributeFilters[def.id]" allow-clear :type="def.type === 'number' ? 'number' : 'text'" @input="handleSearch" @press-enter="applyFilter" />
                </label>
                <AntButton @click="resetFilters">{{ t('common.reset') }}</AntButton>
              </div>
            </template>
            <AntButton class="more-filters" :type="activeFilters.length ? 'primary' : 'default'"><template #icon><FilterOutlined /></template>{{ t('admin.users.moreFilters') }}{{ activeFilters.length || '' }}</AntButton>
          </AntPopover>
          <div v-if="!selectedCount" class="user-tools">
            <AntButton :loading="loading" :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="loadUsers"><template #icon><ReloadOutlined /></template></AntButton>
            <AntPopover trigger="click" placement="bottomRight">
              <template #content>
                <div class="user-columns">
                  <AntCheckbox v-for="col in toggleableColumns" :key="col.key" :checked="isColumnVisible(col.key)" :disabled="isForcedVisibleColumn(col.key)" @change="toggleColumn(col.key)">{{ col.label }}</AntCheckbox>
                </div>
              </template>
              <AntButton><template #icon><TableOutlined /></template>{{ t('admin.users.columnSettings') }}</AntButton>
            </AntPopover>
            <AntButton :aria-label="t('admin.users.attributes.configButton')" :title="t('admin.users.attributes.configButton')" @click="showAttributesModal = true"><template #icon><SettingOutlined /></template><span class="user-field-label">{{ t('admin.users.attributes.configButton') }}</span></AntButton>
            <AntButton type="primary" @click="showCreateModal = true"><template #icon><PlusOutlined /></template>{{ t('admin.users.createUser') }}</AntButton>
          </div>
          <div v-else class="user-tools">
            <AntButton type="link" data-test="bulk-edit-limits" @click="showBulkEditModal = true">{{ t('admin.users.bulkLimits.action', { count: selectedCount }) }}</AntButton>
            <AntButton v-if="regularSelected.length" type="link" data-test="bulk-set-downstream" @click="openDownstreamSetup(undefined, 'enable')">{{ t('business.enableDownstreamBatch', { count: regularSelected.length }) }}</AntButton>
            <AntButton v-if="downstreamSelected.length" type="link" data-test="bulk-downstream-settings" @click="openDownstreamSetup(undefined, 'manage')">{{ t('business.downstreamSettingsBatch', { count: downstreamSelected.length }) }}</AntButton>
            <AntButton danger type="text" data-test="bulk-delete-users" :disabled="!deletable.length || bulkDeleting" @click="bulkDeleteIds = [...deletable]">{{ t('admin.users.bulkDelete.action', { count: deletable.length }) }}</AntButton>
            <AntButton @click="clearSelection">{{ t('common.cancel') }}</AntButton>
          </div>
        </header>
        <div v-if="activeFilters.length" class="user-active-filters">
          <AntTag v-for="item in activeFilters" :key="item.label" closable @close.prevent="item.clear(); applyFilter()">{{ item.label }}</AntTag>
          <AntButton size="small" type="link" @click="resetFilters">{{ t('common.reset') }}</AntButton>
        </div>
        <div ref="tableHost" class="user-table">
        <DataTable
          :columns="columns"
          :data="users"
          :loading="loading"
          row-key="id"
          selectable
          :selected-keys="selectedIds"
          :selection-label="getUserSelectionLabel"
          :actions-count="5"
          :server-side-sort="true"
          default-sort-key="created_at"
          default-sort-order="desc"
          :sort-storage-key="USER_SORT_STORAGE_KEY"
          @sort="handleSort"
          @update:selected-keys="handleSelectedKeysUpdate"
        >
          <template #cell-email="{ row }">
            <div class="user-identity">
              <div class="user-address">
                <button class="user-text" :title="row.email" @click="handleEdit(row)">{{ row.email }}</button>
                <AntButton size="small" type="text" :title="t('common.copy')" :aria-label="t('common.copy')" @click="copyText(row.email)"><template #icon><CopyOutlined /></template></AntButton>
              </div>
              <div class="user-meta">
                <button v-if="!isColumnVisible('id')" @click="copyText(String(row.id))">#{{ row.id }}</button>
                <span v-if="!isColumnVisible('username') && row.username" :title="row.username">{{ row.username }}</span>
                <AntButton v-if="row.is_downstream" type="link" size="small" @click="openDownstreamSetup(row, 'manage')">{{ t('business.downstream') }}</AntButton>
              </div>
            </div>
          </template>
          <template #cell-id="{ value }"><button @click="copyText(String(value))">#{{ value }}</button></template>
          <template #cell-username="{ value }"><span class="user-text" :title="value">{{ value || '—' }}</span></template>
          <template #cell-notes="{ value }"><span class="user-text" :title="value">{{ value || '—' }}</span></template>
          <template v-for="def in enabledAttributes" :key="def.id" #[`cell-attr_${def.id}`]="{ row }">
            <span class="user-text" :title="getAttributeValue(row.id, def.id)">{{ getAttributeValue(row.id, def.id) }}</span>
          </template>
          <template #cell-role="{ value }"><AntTag :color="value === 'admin' ? 'purple' : undefined">{{ t('admin.users.roles.' + value) }}</AntTag></template>
          <template #cell-groups="{ row }">
            <AntButton size="small" type="link" :title="[...getUserGroups(row).exclusive, ...getUserGroups(row).publicGroups].map(g => g.name).join(' / ')" @click="handleAllowedGroups(row)">
              {{ t('admin.users.exclusiveLabel') }} {{ getUserGroups(row).exclusive.length }} · {{ t('admin.users.publicLabel') }} {{ getUserGroups(row).publicGroups.length }}
            </AntButton>
          </template>
          <template #cell-subscriptions="{ row }"><RouterLink :to="{path:'/admin/subscriptions',query:{user_id:String(row.id)}}" @click="rememberPosition">{{ t('admin.users.columns.subscriptions') }}</RouterLink></template>
          <template #cell-balance="{ value, row }">
            <div class="user-money"><button :title="t('admin.users.balanceHistoryTip')" @click="handleBalanceHistory(row)">${{ value.toFixed(2) }}</button>
              <AntButton type="link" size="small" :title="t('admin.users.deposit')" @click="handleBalanceHistory(row, 'add')">{{ t('admin.users.deposit') }}</AntButton>
            </div>
          </template>
          <template #cell-balance_platform_quota="{ row }"><button :title="t('admin.users.platformQuota.cellColumnTooltip')" @click="handlePlatformQuota(row)"><UserPlatformQuotaCell :quotas="platformQuotaStats[row.id]" /></button></template>
          <template v-for="key in USAGE_COLUMN_KEYS" :key="key" #[`header-${key}`]="{ column }">
            <AntPopover trigger="click" :open="openUsageSortMenu === key" @open-change="open => openUsageSortMenu = open ? key : null">
              <template #content><div class="user-columns">
                <AntButton v-for="metric in (['today','total'] as const)" :key="metric" :data-test="`usage-sort-${key}-${metric}`" type="text" @click="toggleUsageSort(key,metric)">{{ t('admin.users.'+metric) }} {{ getUsageSortOrder(key,metric) === 'asc' ? '↑' : isUsageSortActive(key,metric) ? '↓' : '' }}</AntButton>
                <small>{{ t('admin.users.sortAllMatchingUsers') }}</small>
              </div></template>
              <button :data-test="`usage-sort-trigger-${key}`" @click.stop>{{ column.label }} {{ usageSort?.key === key ? t('admin.users.' + usageSort.metric) + (usageSort.order === 'desc' ? ' ↓' : ' ↑') : '↕' }}</button>
            </AntPopover>
          </template>
          <template #cell-usage="{ row }">
            <PlatformUsageBreakdown
              :today="usageStats[row.id]?.today_actual_cost ?? 0"
              :total="usageStats[row.id]?.total_actual_cost ?? 0"
              :by-platform="usageStats[row.id]?.by_platform"
            />
          </template>

          <template #cell-usage_anthropic="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'anthropic')" />
          </template>

          <template #cell-usage_openai="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'openai')" />
          </template>

          <template #cell-usage_gemini="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'gemini')" />
          </template>

          <template #cell-usage_antigravity="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'antigravity')" />
          </template>

          <template #cell-concurrency="{ row }">
            <UserConcurrencyCell
              :current="row.current_concurrency ?? 0"
              :max="row.concurrency"
            />
          </template>

          <template #cell-status="{ value }">
            <div class="flex items-center gap-1.5">
              <span
                :class="[
                  'inline-block h-2 w-2 rounded-full',
                  value === 'active' ? 'bg-green-500' : 'bg-red-500'
                ]"
              ></span>
              <span class="text-sm text-gray-700 dark:text-gray-300">
                {{ value === 'active' ? t('common.active') : t('admin.users.disabled') }}
              </span>
            </div>
          </template>

          <template #cell-created_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">{{ formatDateTime(value) }}</span>
          </template>

          <template #cell-last_used_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">
              {{ value ? formatDateTime(value) : '-' }}
            </span>
          </template>

          <template #cell-last_active_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">
              {{ value ? formatDateTime(value) : '-' }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <div class="user-actions">
              <AntButton type="text" @click="handleEdit(row)"><EditOutlined aria-hidden="true" /><span>{{ t('common.edit') }}</span></AntButton>
              <AntButton type="text" @click="handleAllowedGroups(row)"><ApartmentOutlined aria-hidden="true" /><span>{{ t('admin.users.groups') }}</span></AntButton>
              <AntButton type="text" data-test="log-usage" @click="openUserLogs(row.id, 'usage')"><FileTextOutlined aria-hidden="true" /><span>{{ t('admin.users.openUsage') }}</span></AntButton>
              <AntButton type="text" data-test="log-errors" @click="openUserLogs(row.id, 'errors')"><WarningOutlined aria-hidden="true" /><span>{{ t('admin.users.openErrors') }}</span></AntButton>
              <AntDropdown :trigger="['click']" placement="bottomRight" overlay-class-name="user-action-dropdown">
                <AntButton type="text"><MoreOutlined aria-hidden="true" /><span>{{ t('common.more') }}</span></AntButton>
                <template #overlay>
                  <AntMenu>
                    <AntMenu.Item key="api-keys" @click="handleViewApiKeys(row)">
                      <template #icon><KeyOutlined aria-hidden="true" /></template>API Key
                    </AntMenu.Item>
                    <AntMenu.Item v-if="row.role !== 'admin' && !row.is_downstream" data-test="set-downstream" key="set-downstream" @click="openDownstreamSetup(row)">
                      <template #icon><UserAddOutlined aria-hidden="true" /></template>{{ t('business.enableDownstream') }}
                    </AntMenu.Item>
                    <AntMenu.Item v-if="row.role !== 'admin' && row.is_downstream" data-test="downstream-settings" key="downstream-settings" @click="openDownstreamSetup(row, 'manage')">
                      <template #icon><SettingOutlined aria-hidden="true" /></template>{{ t('business.downstreamSettings') }}
                    </AntMenu.Item>
                    <AntMenu.Item v-if="row.role !== 'admin' && row.is_downstream" key="downstream-detail" @click="downstreamDetailId = row.id">
                      <template #icon><ProfileOutlined aria-hidden="true" /></template>{{ t('business.downstreamDetails') }}
                    </AntMenu.Item>
                    <AntMenu.Item v-if="row.role !== 'admin' && row.is_downstream" key="downstream-pricing" @click="openPricing(row)">
                      <template #icon><PercentageOutlined aria-hidden="true" /></template>{{ t('business.pricing') }}
                    </AntMenu.Item>
                    <AntMenu.Item key="platform" @click="handlePlatformQuota(row)">
                      <template #icon><DashboardOutlined aria-hidden="true" /></template>{{ t('admin.users.platformQuota.menuItem') }}
                    </AntMenu.Item>
                    <AntMenu.Item v-if="!isColumnVisible('balance')" key="balance" @click="handleBalanceHistory(row)">
                      <template #icon><HistoryOutlined aria-hidden="true" /></template>{{ t('admin.users.balanceHistory') }}
                    </AntMenu.Item>
                    <AntMenu.Item v-if="row.role !== 'admin'" data-test="status-toggle" key="status" :disabled="changingStatus.has(row.id)" @click="handleToggleStatus(row)">
                      <template #icon>
                        <StopOutlined v-if="row.status === 'active'" aria-hidden="true" />
                        <CheckCircleOutlined v-else aria-hidden="true" />
                      </template>
                      {{ t(row.status === 'active' ? 'admin.users.disable' : 'admin.users.enable') }}
                    </AntMenu.Item>
                    <AntMenu.Divider v-if="row.role !== 'admin'" />
                    <AntMenu.Item v-if="row.role !== 'admin'" key="delete" danger @click="handleDelete(row)">
                      <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('common.delete') }}
                    </AntMenu.Item>
                  </AntMenu>
                </template>
              </AntDropdown>
            </div>
          </template>
          <template #empty><AntEmpty :description="t('admin.users.noUsersYet')">
            <AntButton v-if="searchQuery || filters.status || filters.downstream || activeFilters.length" @click="resetFilters">{{ t('common.reset') }}</AntButton>
            <AntButton v-else type="primary" @click="showCreateModal = true">{{ t('admin.users.createUser') }}</AntButton>
          </AntEmpty></template>
        </DataTable>
        </div>
      </template>
      <template #pagination>
        <Pagination :page="pagination.page" :total="pagination.total" :page-size="pagination.page_size" :loading="loading" @update:page="handlePageChange" @update:page-size="handlePageSizeChange" />
      </template>
    </TablePageLayout>
    <ConfirmDialog :show="showDeleteDialog" :busy="deleting" :title="t('admin.users.deleteUser')" :message="t('admin.users.deleteConfirm', { email: deletingUser?.email })" :danger="true" @confirm="confirmDelete" @cancel="showDeleteDialog = false" />
    <ConfirmDialog
      :show="bulkDeleteIds.length > 0"
      :title="t('admin.users.bulkDelete.title')"
      :message="t('admin.users.bulkDelete.confirm', { count: bulkDeleteIds.length })"
      :confirm-text="t('common.delete')"
      danger
      @confirm="confirmBulkDelete"
      @cancel="bulkDeleteIds = []"
    />
    <UserCreateModal :show="showCreateModal" @close="showCreateModal = false" @success="loadUsers" />
    <UserEditModal :show="showEditModal" :user="editingUser" @close="closeEditModal" @success="loadUsers" />
    <BulkEditUserModal
      :show="showBulkEditModal"
      :selected-ids="selectedIds"
      @close="showBulkEditModal = false"
      @success="handleBulkLimitsSuccess"
    />
    <UserPlatformQuotaModal
      :show="showPlatformQuotaModal"
      :user="platformQuotaUser"
      @close="closePlatformQuotaModal"
      @success="loadUsers"
    />
    <UserApiKeysModal :show="showApiKeysModal" :user="viewingUser" @close="closeApiKeysModal" @changed="loadUsers" />
    <UserAllowedGroupsModal :show="showAllowedGroupsModal" :user="allowedGroupsUser" @close="closeAllowedGroupsModal" @pricing="openPricing" @success="loadUsers" />
    <UserBalanceHistoryModal :show="showBalanceHistoryModal" :user="balanceHistoryUser" :operation="initialOperation" editable @close="closeBalanceHistoryModal" @updated="syncBalance" />
    <DownstreamDetailDrawer v-if="downstreamDetailId" :user-id="downstreamDetailId" @close="downstreamDetailId = null" @pricing="openPricing" />
    <DownstreamActionDialog v-if="pricingUsers.length" mode="price" :user-ids="pricingUsers.map(user => user.id)" :target-email="pricingUsers[0].email" @close="pricingUsers = []" @saved="loadUsers" />
    <DownstreamStatusDrawer v-if="showDownstreamSetup" :mode="downstreamSetupMode" :users="downstreamSetupUsers" @close="closeDownstreamSetup" @saved="handleDownstreamSaved" @pricing="continuePricing" />
    <UserAttributesConfigModal :show="showAttributesModal" @close="handleAttributesModalClose" />
  </AppLayout>
</template>
<script lang="ts">
// 仅在内存中保留一次返回位置，搜索词可能包含密钥。
let returnPosition: { search: string; page: number; top: number; left: number } | undefined
</script>
<script setup lang="ts">
import { ref, reactive, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useTableSelection } from '@/composables/useTableSelection'
import { formatDateTime } from '@/utils/format'

import { adminAPI } from '@/api/admin'
import type { AdminUser, AdminGroup, UserAttributeDefinition } from '@/types'
import type { BatchUserUsageStats } from '@/api/admin/dashboard'
import type { PlatformQuotaItem } from '@/api/admin/users'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import { buildApiKeyGroupFilterOptions } from './apiKeyGroupFilterOptions'
import UserAttributesConfigModal from '@/components/user/UserAttributesConfigModal.vue'
import UserConcurrencyCell from '@/components/user/UserConcurrencyCell.vue'
import PlatformUsageBreakdown from '@/components/user/PlatformUsageBreakdown.vue'
import PlatformCostCell from '@/components/user/PlatformCostCell.vue'
import UserPlatformQuotaCell from '@/components/user/UserPlatformQuotaCell.vue'
import UserCreateModal from '@/components/admin/user/UserCreateModal.vue'
import UserEditModal from '@/components/admin/user/UserEditModal.vue'
import BulkEditUserModal from '@/components/admin/user/BulkEditUserModal.vue'
import UserPlatformQuotaModal from '@/components/admin/user/UserPlatformQuotaModal.vue'
import UserApiKeysModal from '@/components/admin/user/UserApiKeysModal.vue'
import UserAllowedGroupsModal from '@/components/admin/user/UserAllowedGroupsModal.vue'
import UserBalanceHistoryModal from '@/components/admin/user/UserBalanceHistoryModal.vue'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntInput from 'ant-design-vue/es/input'
import AntTag from 'ant-design-vue/es/tag'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPopover from 'ant-design-vue/es/popover'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu from 'ant-design-vue/es/menu'
import {
  ApartmentOutlined, CheckCircleOutlined, CopyOutlined, DashboardOutlined, DeleteOutlined, EditOutlined,
  FileTextOutlined, FilterOutlined, HistoryOutlined, KeyOutlined, MoreOutlined, PercentageOutlined, PlusOutlined,
  ProfileOutlined, ReloadOutlined, SearchOutlined, SettingOutlined, StopOutlined, TableOutlined, UserAddOutlined, WarningOutlined,
} from '@ant-design/icons-vue'
import DownstreamDetailDrawer from '@/components/admin/business/DownstreamDetailDrawer.vue'
import DownstreamActionDialog from '@/components/admin/business/DownstreamActionDialog.vue'
import DownstreamStatusDrawer from '@/components/admin/business/DownstreamStatusDrawer.vue'
import Pagination from '@/components/usage/UsagePagination.vue'
import ConfirmDialog from '@/components/admin/user/UserConfirm.vue'
const { t } = useI18n()
const appStore = useAppStore()
const router = useRouter()
function openUserLogs(userId: number, tab: string) {
  if (tab !== 'usage' && tab !== 'errors') return
  rememberPosition()
  void router.push({ path: '/admin/usage', query: { user_id: String(userId), tab } })
}

// Generate dynamic attribute columns from enabled definitions
const attributeColumns = computed<Column[]>(() =>
  attributeDefinitions.value
    .filter(def => def.enabled)
    .map(def => ({
      key: `attr_${def.id}`,
      label: def.name,
      sortable: false
    }))
)

// Get formatted attribute value for display in table
const getAttributeValue = (userId: number, attrId: number): string => {
  const userAttrs = userAttributeValues.value[userId]
  if (!userAttrs) return '-'
  const value = userAttrs[attrId]
  if (!value) return '-'

  // Find definition for this attribute
  const def = attributeDefinitions.value.find(d => d.id === attrId)
  if (!def) return value

  // Format based on type
  if (def.type === 'multi_select' && value) {
    try {
      const arr = JSON.parse(value)
      if (Array.isArray(arr)) {
        // Map values to labels
        return arr.map(v => {
          const opt = def.options?.find(o => o.value === v)
          return opt?.label || v
        }).join(', ')
      }
    } catch {
      return value
    }
  }

  if (def.type === 'select' && value && def.options) {
    const opt = def.options.find(o => o.value === value)
    return opt?.label || value
  }

  return value
}

// All possible columns (for column settings)
const allColumns = computed<Column[]>(() => [
  { key: 'email', label: t('admin.users.columns.user'), sortable: true },
  { key: 'id', label: t('admin.users.columns.id'), sortable: true },
  { key: 'username', label: t('admin.users.columns.username'), sortable: true },
  { key: 'notes', label: t('admin.users.columns.notes'), sortable: false },
  // Dynamic attribute columns
  ...attributeColumns.value,
  { key: 'role', label: t('admin.users.columns.role'), sortable: true },
  { key: 'groups', label: t('admin.users.columns.groups'), sortable: false },
  { key: 'subscriptions', label: t('admin.users.columns.subscriptions'), sortable: false },
  { key: 'balance', label: t('admin.users.columns.balance'), sortable: true },
  { key: 'balance_platform_quota', label: t('admin.users.columns.balancePlatformQuota'), sortable: false },
  { key: 'usage', label: t('admin.users.columns.usage'), sortable: false },
  { key: 'usage_anthropic', label: t('admin.users.columns.usageAnthropic'), sortable: false },
  { key: 'usage_openai', label: t('admin.users.columns.usageOpenAI'), sortable: false },
  { key: 'usage_gemini', label: t('admin.users.columns.usageGemini'), sortable: false },
  { key: 'usage_antigravity', label: t('admin.users.columns.usageAntigravity'), sortable: false },
  { key: 'concurrency', label: t('admin.users.columns.concurrency'), sortable: true },
  { key: 'status', label: t('admin.users.columns.status'), sortable: true },
  { key: 'last_active_at', label: t('admin.users.columns.lastActive'), sortable: true },
  { key: 'last_used_at', label: t('admin.users.columns.lastUsed'), sortable: true },
  { key: 'created_at', label: t('admin.users.columns.created'), sortable: true },
  { key: 'actions', label: t('admin.users.columns.actions'), sortable: false }
])

// Columns that can be toggled (exclude email and actions which are always visible)
const toggleableColumns = computed(() =>
  allColumns.value.filter(col => col.key !== 'email' && col.key !== 'actions')
)

// Hidden columns (stored in Set - columns NOT in this set are visible)
// This way, new columns are visible by default
const hiddenColumns = reactive<Set<string>>(new Set())

// Default hidden columns (columns hidden by default on first load)
const DEFAULT_HIDDEN_COLUMNS = [
  'id', 'username', 'last_used_at', 'created_at', 'notes', 'groups', 'subscriptions', 'usage', 'concurrency',
  'usage_anthropic', 'usage_openai', 'usage_gemini', 'usage_antigravity',
  'balance_platform_quota'
]
const REMOVED_COLUMNS = new Set(['last_login_at'])
// 强制可见列：加载时会被强制移出 hiddenColumns，并在列设置 UI 上 disabled。
// 当前没有列需要强制可见 —— last_active_at 已改为可被用户隐藏。
const FORCED_VISIBLE_COLUMNS = new Set<string>()

// localStorage keys for column settings
const HIDDEN_COLUMNS_KEY = 'user-hidden-columns'
// 列设置 schema 版本号。每次给 DEFAULT_HIDDEN_COLUMNS 新增列时 bump 一次，
// 并在 VERSION_NEW_HIDDEN_COLUMNS 中登记该版本新增的 key。
// 这样老用户升级后这些新列会被自动隐藏一次，而不会影响他们对其它老列的偏好。
const COLUMN_SETTINGS_VERSION_KEY = 'user-column-settings-version'
const COLUMN_SETTINGS_VERSION = 3
const VERSION_NEW_HIDDEN_COLUMNS: Record<number, string[]> = {
  2: ['usage_anthropic', 'usage_openai', 'usage_gemini', 'usage_antigravity'],
  3: ['balance_platform_quota']
}

// Load saved column settings
const loadSavedColumns = () => {
  try {
    const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
    if (saved) {
      const parsed = JSON.parse(saved) as string[]
      parsed
        .filter(key => !REMOVED_COLUMNS.has(key) && !FORCED_VISIBLE_COLUMNS.has(key))
        .forEach(key => hiddenColumns.add(key))

      // 老用户升级：把每个未应用过的版本里新增的默认隐藏列自动追加到 hiddenColumns。
      const storedVersion = Number(localStorage.getItem(COLUMN_SETTINGS_VERSION_KEY) ?? '1')
      if (storedVersion < COLUMN_SETTINGS_VERSION) {
        let mutated = false
        for (let v = storedVersion + 1; v <= COLUMN_SETTINGS_VERSION; v++) {
          for (const key of VERSION_NEW_HIDDEN_COLUMNS[v] ?? []) {
            if (REMOVED_COLUMNS.has(key) || FORCED_VISIBLE_COLUMNS.has(key)) continue
            if (!hiddenColumns.has(key)) {
              hiddenColumns.add(key)
              mutated = true
            }
          }
        }
        if (mutated) saveColumnsToStorage()
        else localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
      }
    } else {
      // Use default hidden columns on first load
      DEFAULT_HIDDEN_COLUMNS.forEach(key => hiddenColumns.add(key))
      attributeColumns.value.forEach(col => hiddenColumns.add(col.key))
      localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
    }
  } catch (e) {
    console.error('Failed to load saved columns:', e)
    DEFAULT_HIDDEN_COLUMNS.forEach(key => hiddenColumns.add(key))
      attributeColumns.value.forEach(col => hiddenColumns.add(col.key))
  }
}

// Save column settings to localStorage
const saveColumnsToStorage = () => {
  try {
    localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
    localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
  } catch (e) {
    console.error('Failed to save columns:', e)
  }
}

// Toggle column visibility
const isForcedVisibleColumn = (key: string) => FORCED_VISIBLE_COLUMNS.has(key)
const toggleColumn = (key: string) => {
  // 强制可见列(如 last_active_at)在加载时会被恢复成可见，
  // 这里阻止用户在当前会话隐藏它，避免"取消勾选 → 刷新又恢复"的反直觉行为。
  if (FORCED_VISIBLE_COLUMNS.has(key)) return
  const wasHidden = hiddenColumns.has(key)
  if (hiddenColumns.has(key)) {
    hiddenColumns.delete(key)
  } else {
    hiddenColumns.add(key)
  }
  saveColumnsToStorage()
  if (wasHidden && (key === 'usage' || key.startsWith('usage_') || key.startsWith('attr_') || key === 'balance_platform_quota')) {
    refreshCurrentPageSecondaryData()
  }
  if (key === 'subscriptions') {
    loadUsers()
  }
  if (wasHidden && key === 'groups') {
    loadAllGroups()
  }
}

// Check if column is visible (not in hidden set)
const isColumnVisible = (key: string) => !hiddenColumns.has(key)
// usage 主列或任意 usage_<platform> 子列可见时都需要批量拉取用量数据
// 列 key → 平台名（'usage' 主列汇总所有平台时为 null）
// 显式数组取代 Object.keys()：保证迭代顺序（决定列头排序按钮渲染顺序）
// 不会因 JS 引擎差异或对象属性顺序调整而静默变化。
const USAGE_COLUMN_KEYS: readonly string[] = ['usage', 'usage_anthropic', 'usage_openai', 'usage_gemini', 'usage_antigravity']
const PLATFORM_USAGE_COLUMNS = USAGE_COLUMN_KEYS.filter((k) => k !== 'usage')
const hasVisibleUsageColumn = computed(
  () => !hiddenColumns.has('usage') || PLATFORM_USAGE_COLUMNS.some((k) => !hiddenColumns.has(k))
)
const hasVisibleGroupsColumn = computed(() => !hiddenColumns.has('groups'))
const hasVisiblePlatformQuotaColumn = computed(() => !hiddenColumns.has('balance_platform_quota'))
const hasVisibleAttributeColumns = computed(() =>
  attributeDefinitions.value.some((def) => def.enabled && !hiddenColumns.has(`attr_${def.id}`))
)

// Filtered columns based on visibility
const columns = computed<Column[]>(() =>
  allColumns.value.filter(col =>
    col.key === 'email' || col.key === 'actions' || !hiddenColumns.has(col.key)
  ).map(col => ({ ...col, width: columnSizes[col.key] ?? 150 }))
)

const columnSizes: Record<string, number | string> = {
  email: 246, id: 84, username: 136, notes: 180, role: 84, groups: 155, subscriptions: 142,
  balance: 128, balance_platform_quota: 210, usage: 154, concurrency: 108, status: 80,
  last_active_at: 160, last_used_at: 164, created_at: 164, actions: 'var(--user-actions-width)'
}
const users = ref<AdminUser[]>([])
const loading = ref(false)
const searchQuery = ref('')
const USER_SORT_STORAGE_KEY = 'admin-users-table-sort'
const loadInitialSortState = (): { sort_by: string; sort_order: 'asc' | 'desc' } => {
  const fallback = { sort_by: 'created_at', sort_order: 'desc' as 'asc' | 'desc' }
  const sortable = new Set(['email', 'id', 'username', 'role', 'balance', 'concurrency', 'status', 'last_used_at', 'last_active_at', 'created_at'])
  try {
    const raw = localStorage.getItem(USER_SORT_STORAGE_KEY)
    if (!raw) return fallback
    const parsed = JSON.parse(raw) as { key?: string; order?: string }
    const key = typeof parsed.key === 'string' ? parsed.key : ''
    if (!sortable.has(key)) return fallback
    return {
      sort_by: key,
      sort_order: parsed.order === 'asc' ? 'asc' : 'desc'
    }
  } catch {
    return fallback
  }
}
const sortState = reactive(loadInitialSortState())

// Groups data for the groups column and the existing "authorised group" filter (active only)
const allGroups = ref<AdminGroup[]>([])
const loadAllGroups = async () => {
  if (allGroups.value.length > 0) return
  try {
    allGroups.value = await adminAPI.groups.getAll()
  } catch (e) {
    console.error('Failed to load groups:', e)
  }
}

// Groups for the API Key group filter — includes disabled groups so admins can
// filter users whose keys are still bound to a now-disabled group.
const allGroupsForApiKeyFilter = ref<AdminGroup[]>([])
const loadAllGroupsForApiKeyFilter = async () => {
  if (allGroupsForApiKeyFilter.value.length > 0) return
  try {
    allGroupsForApiKeyFilter.value = await adminAPI.groups.getAllIncludingInactive()
  } catch (e) {
    console.error('Failed to load groups for API key filter:', e)
  }
}
// Resolve user's accessible groups: exclusive groups first, then public groups
const getUserGroups = (user: AdminUser) => {
  const exclusive: AdminGroup[] = []
  const publicGroups: AdminGroup[] = []
  for (const g of allGroups.value) {
    if (g.status !== 'active' || g.subscription_type !== 'standard') continue
    if (g.is_exclusive) {
      if (user.allowed_groups?.includes(g.id)) {
        exclusive.push(g)
      }
    } else if (!user.restrict_public_groups || user.allowed_groups?.includes(g.id)) {
      publicGroups.push(g)
    }
  }
  return { exclusive, publicGroups }
}

// Group filter options: "All Groups" + active exclusive groups (value = group name for fuzzy match)
const groupFilterOptions = computed(() => {
  const options: { value: string; label: string }[] = [
    { value: '', label: t('admin.users.allAuthorizedGroups') }
  ]
  for (const g of allGroups.value) {
    if (g.status !== 'active' || !g.is_exclusive || g.subscription_type !== 'standard') continue
    options.push({ value: g.name, label: g.name })
  }
  return options
})

// API Key group filter options: "All" + groups partitioned by type (value = group id).
// Uses allGroupsForApiKeyFilter which includes disabled groups.
const apiKeyGroupFilterOptions = computed(() =>
  buildApiKeyGroupFilterOptions(allGroupsForApiKeyFilter.value, {
    all: t('admin.users.allApiKeyGroups'),
    exclusive: t('admin.users.apiKeyGroupExclusive'),
    public: t('admin.users.apiKeyGroupPublic'),
    subscription: t('admin.users.apiKeyGroupSubscription'),
    disabled: t('admin.users.apiKeyGroupDisabled'),
  }).filter(opt => opt.value !== null)
)

// Filter values (role, status, and custom attributes)
const filters = reactive({
  downstream: '',
  role: '',
  status: '',
  group: '',  // group name for fuzzy match, '' = all
  apiKeyGroup: null as number | null  // group id bound to the user's API keys, null = all
})
const activeAttributeFilters = reactive<Record<number, string>>({})


// localStorage keys
const FILTER_VALUES_KEY = 'user-filter-values'
const loadSavedFilters = () => {
  try {
    // Load visible filters
    const savedValues = localStorage.getItem(FILTER_VALUES_KEY)
    if (savedValues) {
      const parsed = JSON.parse(savedValues)
      if (parsed.downstream === 'true' || parsed.downstream === 'false') filters.downstream = parsed.downstream
      if (parsed.role) filters.role = parsed.role
      if (parsed.status) filters.status = parsed.status
      if (parsed.group) filters.group = parsed.group
      if (typeof parsed.apiKeyGroup === 'number') filters.apiKeyGroup = parsed.apiKeyGroup
      if (parsed.attributes) {
        Object.assign(activeAttributeFilters, parsed.attributes)
      }
    }
  } catch (e) {
    console.error('Failed to load saved filters:', e)
  }
}

// Save filters to localStorage
const saveFiltersToStorage = () => {
  try {
    // Save visible filters
    // Save filter values
    const values = {
      downstream: filters.downstream,
      role: filters.role,
      status: filters.status,
      group: filters.group,
      apiKeyGroup: filters.apiKeyGroup,
      attributes: activeAttributeFilters
    }
    localStorage.setItem(FILTER_VALUES_KEY, JSON.stringify(values))
  } catch (e) {
    console.error('Failed to save filters:', e)
  }
}

const usageStats = ref<Record<string, BatchUserUsageStats>>({})
const platformQuotaStats = ref<Record<number, PlatformQuotaItem[]>>({})

const getPlatformUsage = (userId: number, platform: string) =>
  usageStats.value[userId]?.by_platform?.find((p) => p.platform === platform)

// Usage ordering is applied by the server before pagination.
type UsageMetric = 'today' | 'total'
type UsageSortState = { key: string; metric: UsageMetric; order: 'asc' | 'desc' } | null
const USAGE_SORT_STORAGE_KEY = 'admin-users-usage-sort'
// 列头排序按钮点击后弹出的"今日/近30天"选择菜单，同时只允许一个列展开。
const openUsageSortMenu = ref<string | null>(null)

const loadInitialUsageSort = (): UsageSortState => {
  try {
    const raw = localStorage.getItem(USAGE_SORT_STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<{ key: string; metric: string; order: string }>
    if (!parsed.key || !USAGE_COLUMN_KEYS.includes(parsed.key)) return null
    const metric: UsageMetric = parsed.metric === 'total' ? 'total' : 'today'
    const order: 'asc' | 'desc' = parsed.order === 'asc' ? 'asc' : 'desc'
    return { key: parsed.key, metric, order }
  } catch {
    return null
  }
}
const usageSort = ref<UsageSortState>(loadInitialUsageSort())
const persistUsageSort = () => {
  try {
    if (usageSort.value) {
      localStorage.setItem(USAGE_SORT_STORAGE_KEY, JSON.stringify(usageSort.value))
    } else {
      localStorage.removeItem(USAGE_SORT_STORAGE_KEY)
    }
  } catch (e) {
    console.error('Failed to persist usage sort:', e)
  }
}
const clearUsageSort = () => {
  if (!usageSort.value) return
  usageSort.value = null
  openUsageSortMenu.value = null
  persistUsageSort()
}

const isUsageSortActive = (key: string, metric: UsageMetric) =>
  !!usageSort.value && usageSort.value.key === key && usageSort.value.metric === metric
const getUsageSortOrder = (key: string, metric: UsageMetric): 'asc' | 'desc' | null =>
  isUsageSortActive(key, metric) ? usageSort.value!.order : null

// 三态循环：desc → asc → off。选完即关闭菜单（用户大多希望"选中即应用"，
// 想再切换 order 时重新打开菜单点同一项即可）。
const toggleUsageSort = (key: string, metric: UsageMetric) => {
  const cur = usageSort.value
  if (cur && cur.key === key && cur.metric === metric) {
    usageSort.value = cur.order === 'desc' ? { key, metric, order: 'asc' } : null
  } else {
    usageSort.value = { key, metric, order: 'desc' }
  }
  persistUsageSort()
  openUsageSortMenu.value = null
  pagination.page = 1
  void loadUsers()
}

// 点击图标本身不触发排序，仅开关菜单；首次排序由用户在菜单内选择 metric 触发（默认 desc，详见 toggleUsageSort）。
const {
  selectedIds,
  selectedCount,
  setSelectedIds,
  clear: clearSelection,
  removeMany: removeSelectedIds
} = useTableSelection<AdminUser>({
  rows: users,
  getId: (user) => user.id
})

// 表格发出跨页选中的完整 ID。仅缓存已勾选的行，刷新后以服务端的新身份为准。
const selectedRows = reactive(new Map<number, AdminUser>())
const handleSelectedKeysUpdate = (keys: Array<string | number>) => {
  setSelectedIds(keys.filter((key): key is number => typeof key === 'number'))
}
watch([selectedIds, users], ([ids, page]) => {
  const selected = new Set(ids)
  for (const id of selectedRows.keys()) if (!selected.has(id)) selectedRows.delete(id)
  for (const row of page) if (selected.has(row.id)) selectedRows.set(row.id, row)
})
const selectedUsers = computed(() => [...selectedRows.values()].filter(user => user.role === 'user'))
const regularSelected = computed(() => selectedUsers.value.filter(user => !user.is_downstream))
const downstreamSelected = computed(() => selectedUsers.value.filter(user => user.is_downstream))

const getUserSelectionLabel = (user: AdminUser) =>
  t('admin.users.bulkLimits.selectUser', { email: user.email })

// User attribute definitions and values
const attributeDefinitions = ref<UserAttributeDefinition[]>([])
const userAttributeValues = ref<Record<number, Record<number, string>>>({})
const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
  pages: 0
})

const showCreateModal = ref(false)
const showEditModal = ref(false)
const showBulkEditModal = ref(false)
const showDownstreamSetup = ref(false)
const downstreamSetupMode = ref<'enable' | 'manage'>('enable')
const showDeleteDialog = ref(false)
const bulkDeleteIds = ref<number[]>([])
const bulkDeleting = ref(false)
const showApiKeysModal = ref(false)
const showAttributesModal = ref(false)
const showPlatformQuotaModal = ref(false)
const editingUser = ref<AdminUser | null>(null)
const deletingUser = ref<AdminUser | null>(null)
const downstreamSetupUsers = ref<AdminUser[]>([])
const viewingUser = ref<AdminUser | null>(null)
const platformQuotaUser = ref<AdminUser | null>(null)

function openDownstreamSetup(user?: AdminUser, mode: 'enable' | 'manage' = 'enable') {
  const candidates = user ? [user] : mode === 'manage' ? downstreamSelected.value : regularSelected.value
  if (!candidates.length || candidates.some(item => item.role !== 'user')) return
  if (candidates.length > 200) return appStore.showError(t('business.downstreamSelectionLimit'))
  downstreamSetupUsers.value = [...candidates]
  downstreamSetupMode.value = mode
  showDownstreamSetup.value = true
}
function closeDownstreamSetup() {
  showDownstreamSetup.value = false
  downstreamSetupUsers.value = []
}
function continuePricing() {
  pricingUsers.value = downstreamSetupUsers.value.map(user => ({ id: user.id, email: user.email }))
  closeDownstreamSetup()
}
function handleDownstreamSaved(price: boolean) {
  removeSelectedIds(downstreamSetupUsers.value.map(user => user.id))
  if (price) continuePricing()
  else closeDownstreamSetup()
  void loadUsers()
}

const handlePlatformQuota = (user: AdminUser) => {
  platformQuotaUser.value = user
  showPlatformQuotaModal.value = true
}

const closePlatformQuotaModal = () => {
  showPlatformQuotaModal.value = false
  platformQuotaUser.value = null
}
let abortController: AbortController | null = null
let secondaryDataSeq = 0

const loadUsersSecondaryData = async (
  userIds: number[],
  signal?: AbortSignal,
  expectedSeq?: number
) => {
  if (userIds.length === 0) return

  const tasks: Promise<void>[] = []

  if (hasVisibleUsageColumn.value) {
    tasks.push(
      (async () => {
        try {
          const usageResponse = await adminAPI.dashboard.getBatchUsersUsage(userIds)
          if (signal?.aborted) return
          if (typeof expectedSeq === 'number' && expectedSeq !== secondaryDataSeq) return
          usageStats.value = usageResponse.stats
        } catch (e) {
          if (signal?.aborted) return
          console.error('Failed to load usage stats:', e)
        }
      })()
    )
  }

  if (attributeDefinitions.value.length > 0 && hasVisibleAttributeColumns.value) {
    tasks.push(
      (async () => {
        try {
          const attrResponse = await adminAPI.userAttributes.getBatchUserAttributes(userIds)
          if (signal?.aborted) return
          if (typeof expectedSeq === 'number' && expectedSeq !== secondaryDataSeq) return
          userAttributeValues.value = attrResponse.attributes
        } catch (e) {
          if (signal?.aborted) return
          console.error('Failed to load user attribute values:', e)
        }
      })()
    )
  }

  if (hasVisiblePlatformQuotaColumn.value) {
    tasks.push(
      (async () => {
        try {
          // 无批量端点：对当前页用户逐个拉取，分块并发（每批 6），批间检查中止条件，避免大 pageSize 时请求洪峰
          const CHUNK = 6
          for (let i = 0; i < userIds.length; i += CHUNK) {
            if (signal?.aborted) return
            if (typeof expectedSeq === 'number' && expectedSeq !== secondaryDataSeq) return
            const chunk = userIds.slice(i, i + CHUNK)
            const results = await Promise.allSettled(
              chunk.map((id) => adminAPI.users.getPlatformQuotas(id))
            )
            if (signal?.aborted) return
            if (typeof expectedSeq === 'number' && expectedSeq !== secondaryDataSeq) return
            const merged = { ...platformQuotaStats.value }
            results.forEach((r, idx) => {
              if (r.status === 'fulfilled') {
                merged[chunk[idx]] = r.value.platform_quotas || []
              }
            })
            platformQuotaStats.value = merged
          }
        } catch (e) {
          if (signal?.aborted) return
          console.error('Failed to load platform quotas:', e)
        }
      })()
    )
  }

  if (tasks.length > 0) {
    await Promise.allSettled(tasks)
  }
}

const refreshCurrentPageSecondaryData = () => {
  const userIds = users.value.map((u) => u.id)
  if (userIds.length === 0) return
  const seq = ++secondaryDataSeq
  void loadUsersSecondaryData(userIds, undefined, seq)
}

const showAllowedGroupsModal = ref(false)
const allowedGroupsUser = ref<AdminUser | null>(null)
// Balance History modal state
const showBalanceHistoryModal = ref(false)
const balanceHistoryUser = ref<AdminUser | null>(null)



const loadAttributeDefinitions = async () => {
  try {
    attributeDefinitions.value = await adminAPI.userAttributes.listEnabledDefinitions()
  } catch (e) {
    console.error('Failed to load attribute definitions:', e)
  }
}

// Handle attributes modal close - reload definitions and users
const handleAttributesModalClose = async () => {
  showAttributesModal.value = false
  await loadAttributeDefinitions()
  pruneAttributes()
  applyFilter()
}

const loadUsers = async () => {
  abortController?.abort()
  const currentAbortController = new AbortController()
  abortController = currentAbortController
  const { signal } = currentAbortController
  loading.value = true
  try {
    // Build attribute filters from active filters
    const attrFilters: Record<number, string> = {}
    for (const [attrId, value] of Object.entries(activeAttributeFilters)) {
      if (value) {
        attrFilters[Number(attrId)] = value
      }
    }

    const response = await adminAPI.users.list(
      pagination.page,
      pagination.page_size,
      {
        is_downstream: filters.downstream === '' ? undefined : filters.downstream === 'true',
        role: filters.role as any,
        status: filters.status as any,
        search: searchQuery.value || undefined,
        group_name: filters.group || undefined,
        api_key_group_id: filters.apiKeyGroup ?? undefined,
        attributes: Object.keys(attrFilters).length > 0 ? attrFilters : undefined,
        // 始终请求 subscriptions：列隐藏时仍需用于 UserPlatformQuotaModal 的 active-subscription 警示 banner
        include_subscriptions: true,
        sort_by: usageSort.value ? `${usageSort.value.key}_${usageSort.value.metric}` : sortState.sort_by,
        sort_order: usageSort.value?.order ?? sortState.sort_order
      },
      { signal }
    )
    if (signal.aborted) {
      return
    }
    if (!response.items.length && pagination.page > Math.max(1, response.pages)) {
      pagination.page = Math.max(1, response.pages)
      void loadUsers()
      return
    }
    users.value = response.items
    pagination.total = response.total
    pagination.pages = response.pages
    usageStats.value = {}
    userAttributeValues.value = {}
    platformQuotaStats.value = {}

    // Defer heavy secondary data so table can render first.
    if (response.items.length > 0) {
      const userIds = response.items.map((u) => u.id)
      const seq = ++secondaryDataSeq
      window.setTimeout(() => {
        if (signal.aborted || seq !== secondaryDataSeq) return
        void loadUsersSecondaryData(userIds, signal, seq)
      }, 50)
    }
  } catch (error: any) {
    const errorInfo = error as { name?: string; code?: string }
    if (errorInfo?.name === 'AbortError' || errorInfo?.name === 'CanceledError' || errorInfo?.code === 'ERR_CANCELED') {
      return
    }
    const message = error.response?.data?.detail || error.message || t('admin.users.failedToLoad')
    appStore.showError(message)
    console.error('Error loading users:', error)
  } finally {
    if (abortController === currentAbortController) {
      loading.value = false
    }
  }
}

const handleBulkLimitsSuccess = async () => {
  clearSelection()
  await loadUsers()
}

let searchTimeout: ReturnType<typeof setTimeout>
const handleSearch = () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(applyFilter, 300)
}

const handlePageChange = (page: number) => {
  // 确保页码在有效范围内
  const validPage = Math.max(1, Math.min(page, pagination.pages || 1))
  pagination.page = validPage
  loadUsers()
}

const handlePageSizeChange = (pageSize: number) => {
  pagination.page_size = pageSize
  pagination.page = 1
  loadUsers()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  clearUsageSort()
  sortState.sort_by = key
  sortState.sort_order = order
  pagination.page = 1
  loadUsers()
}

// Filter helpers
const handleEdit = (user: AdminUser) => {
  editingUser.value = user
  showEditModal.value = true
}

const closeEditModal = () => {
  showEditModal.value = false
  editingUser.value = null
}

const handleToggleStatus = async (user: AdminUser) => {
  if (user.role === 'admin' || changingStatus.has(user.id)) return
  changingStatus.add(user.id)
  const newStatus = user.status === 'active' ? 'disabled' : 'active'
  try {
    const updated = await adminAPI.users.toggleStatus(user.id, newStatus)
    appStore.showSuccess(
      newStatus === 'active' ? t('admin.users.userEnabled') : t('admin.users.userDisabled')
    )
    if (loading.value || filters.status || sortState.sort_by === 'status') {
      // 与本次更新并发的列表请求可能读到更新前的状态，重新拉取保证一致。
      loadUsers()
      return
    }
    // 更新接口的响应不含 current_concurrency、subscriptions 等列表专属字段，只回写状态相关字段。
    const row = users.value.find((u) => u.id === user.id)
    if (row) {
      row.status = updated.status
      row.updated_at = updated.updated_at
    }
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.users.failedToToggle'))
    console.error('Error toggling user status:', error)
  } finally {
    changingStatus.delete(user.id)
  }
}

const handleViewApiKeys = (user: AdminUser) => {
  viewingUser.value = user
  showApiKeysModal.value = true
}

const closeApiKeysModal = () => {
  showApiKeysModal.value = false
  viewingUser.value = null
}

const handleAllowedGroups = (user: AdminUser) => {
  allowedGroupsUser.value = user
  showAllowedGroupsModal.value = true
}

const closeAllowedGroupsModal = () => {
  showAllowedGroupsModal.value = false
  allowedGroupsUser.value = null
}

const handleDelete = (user: AdminUser) => {
  deletingUser.value = user
  showDeleteDialog.value = true
}

const deleting = ref(false)
const confirmDelete = async () => {
  if (!deletingUser.value || deletingUser.value.role === 'admin' || deleting.value) return
  deleting.value = true
  try {
    await adminAPI.users.delete(deletingUser.value.id)
    removeSelectedIds([deletingUser.value.id])
    appStore.showSuccess(t('common.success'))
    showDeleteDialog.value = false
    deletingUser.value = null
    loadUsers()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.users.failedToDelete'))
    console.error('Error deleting user:', error)
  } finally { deleting.value = false }
}

const confirmBulkDelete = async () => {
  const ids = bulkDeleteIds.value
  if (!ids.length || bulkDeleting.value) return
  const failures: number[] = []
  bulkDeleteIds.value = []
  bulkDeleting.value = true
  const deletedIds: number[] = []
  for (const id of ids) {
    try {
      await adminAPI.users.delete(id)
      deletedIds.push(id)
    } catch (error) {
      failures.push(id)
      console.error('Error deleting user:', error)
    }
  }
  removeSelectedIds(deletedIds)
  if (deletedIds.length > 0) {
    appStore.showSuccess(t('admin.users.bulkDelete.success', { count: deletedIds.length }))
    }
  const failed = ids.length - deletedIds.length
  if (failed > 0) {
    const failedUsers = failures.slice(0, 8).map(id => `#${id}`).join(', ')
    appStore.showError(`${t('admin.users.bulkDelete.failed', { count: failed })} · ${failedUsers}${failed > 8 ? '…' : ''}`)
  }
  await loadUsers()
  bulkDeleting.value = false
}

const handleBalanceHistory = (user: AdminUser, operation?: 'add' | 'subtract') => {
  initialOperation.value = operation
  balanceHistoryUser.value = user
  showBalanceHistoryModal.value = true
}

const closeBalanceHistoryModal = () => {
  showBalanceHistoryModal.value = false
  balanceHistoryUser.value = null
}

// Handle deposit from balance history modal

const initialOperation = ref<'add' | 'subtract'>()
const pricingUsers = ref<Pick<AdminUser, 'id' | 'email'>[]>([])
const downstreamDetailId = ref<number | null>(null)
const changingStatus = reactive(new Set<number>())
const deletable = computed(() => selectedUsers.value.map(user => user.id))
const advancedOpen = ref(false)
const tableHost = ref<HTMLElement>()
const enabledAttributes = computed(() => attributeDefinitions.value.filter(def => def.enabled))
const activeFilters = computed(() => {
  const items: { label: string; clear: () => void }[] = []
  if (filters.role) items.push({ label: t('admin.users.roles.' + filters.role), clear: () => { filters.role = '' } })
  if (filters.group) items.push({ label: t('admin.users.authorizedGroupFilter') + ' · ' + filters.group, clear: () => { filters.group = '' } })
  if (filters.apiKeyGroup != null) items.push({ label: t('admin.users.apiKeyGroupFilter') + ' · ' + (apiKeyGroupFilterOptions.value.find(opt => opt.value === filters.apiKeyGroup)?.label ?? ('#' + filters.apiKeyGroup)), clear: () => { filters.apiKeyGroup = null } })
  for (const def of enabledAttributes.value) {
    const value = activeAttributeFilters[def.id]
    if (value) items.push({ label: def.name + ' · ' + (def.options?.find(opt => opt.value === value)?.label ?? value), clear: () => { delete activeAttributeFilters[def.id] } })
  }
  return items
})
function applyFilter() {
  clearTimeout(searchTimeout)
  pagination.page = 1
  saveFiltersToStorage()
  void loadUsers()
}
function resetFilters() {
  searchQuery.value = ''
  Object.assign(filters, { downstream: '', status: '', role: '', group: '', apiKeyGroup: null })
  for (const id of Object.keys(activeAttributeFilters)) delete activeAttributeFilters[Number(id)]
  applyFilter()
}
function prepareFilters(open: boolean) {
  if (!open) return
  void loadAllGroups()
  void loadAllGroupsForApiKeyFilter()
}
function pruneAttributes() {
  for (const id of Object.keys(activeAttributeFilters)) {
    if (!enabledAttributes.value.some(def => def.id === Number(id))) delete activeAttributeFilters[Number(id)]
  }
}
const { copyToClipboard: copyText } = useClipboard()
function rememberPosition() {
  const scroll = tableHost.value?.querySelector('.ant-table-body, .ant-table-content') ?? document.scrollingElement
  returnPosition = { search: searchQuery.value, page: pagination.page, top: scroll?.scrollTop ?? 0, left: scroll?.scrollLeft ?? 0 }
}
function openPricing(user: Pick<AdminUser, 'id' | 'email'>) {
  downstreamDetailId.value = null
  closeAllowedGroupsModal()
  pricingUsers.value = [user]
}
function syncBalance(updated: AdminUser) {
  const row = users.value.find(user => user.id === updated.id)
  if (row) row.balance = updated.balance
  if (balanceHistoryUser.value?.id === updated.id) balanceHistoryUser.value.balance = updated.balance
  if (loading.value || sortState.sort_by === 'balance') void loadUsers()
}
onMounted(async () => {
  const saved = returnPosition
  returnPosition = undefined
  if (saved) { searchQuery.value = saved.search; pagination.page = saved.page }
  loadSavedFilters()
  if (filters.apiKeyGroup != null) void loadAllGroupsForApiKeyFilter()
  await loadAttributeDefinitions()
  loadSavedColumns()
  if (hasVisibleGroupsColumn.value || filters.group) void loadAllGroups()
  await loadUsers()
  if (saved) {
    await nextTick()
    const scroll = tableHost.value?.querySelector('.ant-table-body, .ant-table-content') ?? document.scrollingElement
    if (scroll) { scroll.scrollTop = saved.top; scroll.scrollLeft = saved.left }
  }
})
onUnmounted(() => { clearTimeout(searchTimeout); abortController?.abort() })
</script>

<style scoped>
.user-toolbar,.user-tools,.user-active-filters,.user-actions,.user-meta,.user-address,.user-money { display:flex; align-items:center; gap:8px; min-width:0; }
.user-toolbar { flex-wrap:wrap; padding:12px 14px; border-bottom:1px solid var(--ikun-line); }
.user-toolbar > .ant-input-affix-wrapper { flex:1 1 190px; min-width:160px; }
.user-toolbar > .ant-select { min-width:108px; }
.user-tools { margin-left:auto; flex-wrap:wrap; }
.user-active-filters { padding:8px 14px; flex-wrap:wrap; }
.user-active-filters .ant-tag { white-space:normal; overflow-wrap:anywhere; margin:0; }
.user-columns,.user-filters,.user-filters label { display:grid; gap:8px; }
.user-columns,.user-filters { overflow:auto; max-height:60vh; max-width:calc(100vw - 56px); padding:3px; }
.user-columns :deep(.ant-checkbox-wrapper) { margin-inline-start:0; }
.user-filters { width:310px; gap:14px; }
.user-filters label { grid-template-columns:minmax(0,1fr); gap:4px; }
.user-table { --user-actions-width:268px; min-height:0; flex:1; display:flex; flex-direction:column; }
.user-address,.user-meta { gap:5px; }
.user-text { overflow-wrap:anywhere; white-space:normal; display:-webkit-box; -webkit-box-orient:vertical; -webkit-line-clamp:2; overflow:hidden; text-align:start; }
.user-meta { font-size:13px; color:var(--ikun-muted); }
.user-meta span { white-space:nowrap; text-overflow:ellipsis; overflow:hidden; }
.user-address button:hover,.user-meta button:hover,.user-money button:first-child { color:var(--ikun-accent); }
.user-money { font-variant-numeric:tabular-nums; white-space:nowrap; gap:2px; }
.user-address .ant-btn,.user-meta .ant-btn { flex:none; }
.user-actions { justify-content:space-between; gap:3px; }
.user-actions .ant-btn { display:inline-flex; flex-direction:column; align-items:center; justify-content:center; min-width:0; height:44px; gap:3px; padding:2px; border-width:0; line-height:1.1; font-size:13px; }
.user-actions .ant-btn :deep(.anticon) { font-size:16px; }
.user-actions .ant-btn :deep(span) { margin:0; }
.user-toolbar :deep(.ant-btn),.user-address .ant-btn { display:inline-flex; align-items:center; justify-content:center; }
.user-list :deep(.table-scroll-container) { container-type:inline-size; }
@container (max-width:1040px) { .user-field-label { display:none; } }
@container (max-width:1020px) {
  .user-table { --user-actions-width:218px; }
  .user-actions { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); }
}
@media (max-width:767px) {
  .user-actions { display:flex; width:100%; }
}
@container (max-width:800px) { .user-toolbar > .ant-input-affix-wrapper { flex-basis:100%; } .user-toolbar > .ant-select { flex:1; min-width:0; } .user-tools { width:100%; justify-content:flex-end; } }
.user-table :is(.user-actions, .user-address, .user-meta, .user-money) .ant-btn:is(.ant-btn-text, .ant-btn-link) {
  border-color:transparent !important;
  background:transparent !important;
  box-shadow:none !important;
}
.user-table .user-actions .ant-btn.ant-btn-text { color:var(--ikun-muted); }
.user-table :is(.user-actions,.user-address) .ant-btn.ant-btn-text:hover { color:var(--ikun-accent); background:var(--ikun-hover,rgba(22,119,255,.09)) !important; }
.user-table .user-actions .ant-btn :deep(span) { font-size:13px; line-height:16px; margin:0; }
.user-table .user-actions .ant-btn :deep(.anticon) { display:inline-flex; justify-content:center; align-items:center; font-size:16px; }
:global(.user-action-dropdown .ant-dropdown-menu) { min-inline-size:156px; }
:global(.user-action-dropdown .ant-dropdown-menu-item-icon) {
  display:inline-grid; place-items:center; flex:0 0 16px; block-size:16px; margin-inline-end:8px; font-size:15px;
}
.user-meta .ant-btn { height:20px; padding:0 3px; }
.user-meta button,.user-meta span { font-size:13px; }
.user-money button:first-child { font-variant-numeric:tabular-nums; }
.user-text { max-width:100%; }
@container (max-width:440px) {
  .user-toolbar {
    display:grid;
    grid-template-columns:repeat(2,minmax(0,1fr)) max-content;
    align-items:center;
    padding:10px 8px;
    gap:8px 6px;
  }
  .user-toolbar > .ant-input-affix-wrapper,.user-toolbar > .user-tools { grid-column:1/-1; }
  .user-toolbar > .ant-select { width:100%; min-width:0 !important; }
  .user-list .user-toolbar > .more-filters.ant-btn {
    min-width:96px;
    padding-inline:8px !important;
    gap:0 !important;
    justify-content:center;
  }
  .user-list .user-toolbar > .more-filters.ant-btn :deep(span) { margin-inline:0 !important; }
  .user-toolbar > .ant-select :deep(.ant-select-selector) { padding-inline:8px !important; }
  .user-toolbar > .ant-select :deep(.ant-select-selection-item) { padding-inline-end:16px !important; }
  .user-toolbar > .ant-select :deep(.ant-select-arrow) { inset-inline-end:7px; }
  .user-toolbar .more-filters :deep(.anticon) { display:none; }
  .user-tools { gap:6px; justify-content:space-between; }
  .user-tools .ant-btn { padding-inline:9px !important; }
  .user-table :deep(.data-table-mobile-actions) { padding-top:6px; }
}
@container (max-width:337px) {
  .user-list .user-toolbar > .more-filters.ant-btn { min-width:80px; padding-inline:5px !important; }
  .user-toolbar > .ant-select :deep(.ant-select-selector) { padding-inline:4px !important; }
  .user-toolbar > .ant-select :deep(.ant-select-selection-item) { padding-inline-end:14px !important; }
  .user-tools .ant-btn { padding-inline:6px !important; }
}
@media (max-width:767px) {
  @container (max-width:330px) {
    .user-actions { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); }
  }
}
</style>
