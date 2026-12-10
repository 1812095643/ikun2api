<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, EditOutlined, PlusOutlined, PoweroffOutlined, ReloadOutlined, RetweetOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { userGroupsAPI } from '@/api/groups'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import ApiKeyConcurrencyBadge from '@/components/keys/ApiKeyConcurrencyBadge.vue'
import ApiKeyCopyCell from '@/components/keys/ApiKeyCopyCell.vue'
import ApiKeyStatusBadge from '@/components/keys/ApiKeyStatusBadge.vue'
import ApiKeyTimeCell from '@/components/keys/ApiKeyTimeCell.vue'
import type { Column } from '@/components/common/types'
import { useClipboard } from '@/composables/useClipboard'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import { useAppStore } from '@/stores/app'
import type { Group } from '@/types'
import type { TeamAPIKey } from '@/types/teams'
import { formatTeamUsd } from '@/utils/teamFormat'
import TeamPagination from './TeamPagination.vue'
import TeamTableEmpty from './TeamTableEmpty.vue'

const props = defineProps<{ teamId: number; actorId?: number; canCreate: boolean; enabled: boolean; revision: number; opening: boolean }>()
const emit = defineEmits<{
  create: []
  edit: [key: TeamAPIKey]
  action: [key: TeamAPIKey, action: string]
  reveal: [key: string]
}>()
const { t } = useI18n()
const app = useAppStore()
const { copyToClipboard } = useClipboard()
const searchInput = shallowRef('')
const search = shallowRef('')
const groupId = shallowRef<number | ''>('')
const status = shallowRef('')
const sortBy = shallowRef<string>()
const sortOrder = shallowRef<'asc' | 'desc'>()
const groups = shallowRef<Group[]>([])
const copying = shallowRef<number>()
const copied = shallowRef<number>()
const copyController = new AbortController()
let copiedTimer: ReturnType<typeof setTimeout> | undefined

const statuses = ['active', 'inactive', 'expired', 'quota_exhausted'] as const
const groupOptions = computed(() => [
  { value: '', label: t('keys.allGroups') },
  ...groups.value.map(group => ({ value: group.id, label: group.name })),
])
const stateOptions = computed(() => [
  { value: '', label: t('keys.allStatus') },
  ...statuses.map(value => ({ value, label: t('teams.ui.keyState.' + value) })),
])
const columns = computed<Column[]>(() => [
  { key: 'name', label: t('common.name'), width: '10%', sortable: true },
  { key: 'key', label: t('keys.apiKey'), width: '14%' },
  { key: 'group', label: t('keys.group'), width: '20%', sortable: true },
  { key: 'current_concurrency', label: t('keys.currentConcurrency'), width: '8%', sortable: true },
  { key: 'status', label: t('common.status'), width: '8%' },
  { key: 'quota', label: t('teams.ui.keyQuota'), width: '13%' },
  { key: 'last_used_at', label: t('keys.lastUsedAt'), width: '14%' },
  ...(props.enabled ? [{ key: 'actions', label: t('common.actions'), width: '13%' }] : []),
])
const { rows, page, pageSize, total, pending, error, setPageSize, refresh } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.listTeamAPIKeys(props.teamId, {
    page, page_size, search: search.value, group_id: groupId.value || undefined, status: status.value,
    sort_by: sortBy.value, sort_order: sortOrder.value,
  }, signal),
  () => [props.teamId, props.revision, search.value, groupId.value, status.value, sortBy.value, sortOrder.value],
)
onMounted(async () => {
  try {
    const available = await userGroupsAPI.getAvailable()
    if (!copyController.signal.aborted) groups.value = available.filter(group => group.subscription_type !== 'subscription')
  } catch {
    // 分组列表不可用时仍可查询、复制已有密钥。
  }
})
onScopeDispose(() => { copyController.abort(); clearTimeout(copiedTimer) })

watchDebounced(searchInput, value => { search.value = value.trim(); page.value = 1 }, { debounce: 250 })
function filterGroup(value: unknown) { groupId.value = typeof value === 'number' ? value : ''; page.value = 1 }
function filterStatus(value: unknown) { status.value = typeof value === 'string' ? value : ''; page.value = 1 }
function sortKeys(key: string, order: 'asc' | 'desc') {
  sortBy.value = key
  sortOrder.value = order
  page.value = 1
}
function clearFilters() {
  searchInput.value = ''
  search.value = ''
  groupId.value = ''
  status.value = ''
  page.value = 1
}
async function copyKey(row: TeamAPIKey) {
  if (!props.enabled || row.user_id !== props.actorId || copying.value !== undefined) return
  copying.value = row.id
  const { signal } = copyController
  try {
    const key = teamsAPI.getOwnedTeamAPIKeySecret(props.teamId, row.id, signal).then(value => {
      if (signal.aborted || !value) throw new Error('Key not available')
      return value
    })
    if (await copyToClipboard(key, t('keys.copied'))) {
      if (signal.aborted) return
      copied.value = row.id
      clearTimeout(copiedTimer)
      copiedTimer = setTimeout(() => { copied.value = undefined }, 1500)
    } else {
      const value = await key
      if (!signal.aborted) emit('reveal', value)
    }
  } catch {
    if (!signal.aborted) app.showError(t('teams.ui.copyKeyUnavailable'))
  } finally {
    if (!signal.aborted) copying.value = undefined
  }
}
</script>

<template>
  <section class="team-surface" :aria-label="t('teams.ui.keys')">
    <div class="team-toolbar">
      <div class="team-filters">
        <AntInput v-model:value="searchInput" class="team-search" :maxlength="100" allow-clear
          :placeholder="t('teams.keys.searchPlaceholder')" :aria-label="t('teams.keys.searchPlaceholder')">
          <template #prefix><SearchOutlined class="team-muted" aria-hidden="true" /></template>
        </AntInput>
        <AntSelect :value="groupId" :options="groupOptions" :aria-label="t('keys.group')"
          class="team-select" show-search option-filter-prop="label" @change="filterGroup" />
        <AntSelect :value="status" :options="stateOptions" :aria-label="t('common.status')"
          class="team-select" @change="filterStatus" />
      </div>
      <div class="team-actions">
        <AntButton :loading="pending" @click="refresh">
          <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
        </AntButton>
        <AntButton v-if="canCreate" type="primary" :loading="opening" @click="emit('create')">
          <template #icon><PlusOutlined /></template>{{ t('teams.ui.newKey') }}
        </AntButton>
      </div>
    </div>
    <DataTable class="team-table team-keys-table" fluid :columns="columns" :data="rows" row-key="id" :loading="pending"
      :sticky-first-column="false" :sticky-actions-column="false" :server-side-sort="true" @sort="sortKeys">
      <template #cell-name="{ row }">
        <span class="team-key-name team-primary-text team-ellipsis" :title="row.name">{{ row.name }}</span>
      </template>
      <template #cell-key="{ row }">
        <ApiKeyCopyCell class="team-key-copy" :title="row.user_id === actorId ? row.key_preview : undefined"
          :preview="row.user_id === actorId ? row.key_preview : undefined"
          :show-copy="row.user_id === actorId && enabled"
          :copied="copied === row.id" :disabled="copying !== undefined" @copy="copyKey(row)" />
      </template>
      <template #cell-group="{ row }">
        <span v-if="row.group" class="team-key-group" :title="row.group.name">
          <PlatformBrandIcon :platform="row.group.platform" />
          <span class="team-ellipsis">{{ row.group.name }}</span>
          <small class="team-key-rate team-caption team-number">{{ row.group.rate_multiplier }}×</small>
        </span>
        <span v-else class="team-muted">—</span>
      </template>
      <template #cell-current_concurrency="{ value }">
        <ApiKeyConcurrencyBadge :value="value" />
      </template>
      <template #cell-status="{ value }">
        <ApiKeyStatusBadge :value="value" />
      </template>
      <template #cell-quota="{ row }">
        <span class="team-quota-values">
          <span>{{ formatTeamUsd(row.quota_used) }}</span><span>/ {{ row.quota ? formatTeamUsd(row.quota) : t('teams.common.unlimited') }}</span>
        </span>
      </template>
      <template #cell-last_used_at="{ value }">
        <ApiKeyTimeCell :value="value" class="team-key-time" />
      </template>
      <template #cell-actions="{ row }">
        <div v-if="enabled" class="team-key-actions">
          <AntButton type="link" size="small" :disabled="opening" @click="emit('edit', row)">
            <template #icon><EditOutlined /></template>{{ t('common.edit') }}
          </AntButton>
          <AntButton v-if="row.user_id === actorId" type="link" size="small" :title="t('teams.ui.rotate')"
            :aria-label="t('teams.ui.rotate')" @click="emit('action', row, 'rotate')">
            <template #icon><RetweetOutlined /></template>{{ t('teams.ui.rotateShort') }}
          </AntButton>
          <AntButton type="link" size="small" class="team-key-toggle" @click="emit('action', row, 'status')">
            <template #icon><PoweroffOutlined /></template>{{ t(row.status === 'active' ? 'keys.disable' : 'keys.enable') }}
          </AntButton>
          <AntButton type="link" size="small" danger @click="emit('action', row, 'revoke')">
            <template #icon><DeleteOutlined /></template>{{ t('teams.ui.revoke') }}
          </AntButton>
        </div>
      </template>
      <template #empty>
        <TeamTableEmpty :description="t(search || groupId || status ? 'teams.ui.noKeys' : 'teams.keys.emptyTitle')"
          :loading="pending" :failed="!!error" @retry="refresh">
          <AntButton v-if="search || groupId || status" size="small" @click="clearFilters">{{ t('keys.clearFilters') }}</AntButton>
        </TeamTableEmpty>
      </template>
    </DataTable>
    <TeamPagination v-model:page="page" :total="total" :page-size="pageSize" :loading="pending" @update:page-size="setPageSize" />
  </section>
</template>

<style scoped>
.team-keys-table :deep(.ant-table-content > table) { min-width: max(100%, 850px); }
.team-keys-table :deep(th), .team-keys-table :deep(td) { padding-inline: 10px; }
.team-keys-table :deep(th) { white-space: normal; }
.team-key-name { display: block; }
.team-key-copy { flex-wrap: nowrap; gap: 6px; }
.team-key-copy :deep(code) { overflow: hidden; text-overflow: ellipsis; }
.team-key-copy :deep(button) { display: inline-grid; min-width: 26px; min-height: 26px; place-items: center; }
.team-key-time { color: var(--ikun-muted); font-size: 12px; overflow-wrap: normal; }
.team-keys-table :deep(.keys-status) { white-space: normal; }
@container teams (max-width: 920px) {
  .team-key-actions { gap: 4px; }
  .team-key-actions .ant-btn { padding-inline: 3px; }
}
@media (max-width: 767px) {
  .team-key-name { white-space: normal; overflow-wrap: anywhere; }
  .team-key-copy :deep(button) { min-width: 36px; min-height: 36px; }
}
</style>
