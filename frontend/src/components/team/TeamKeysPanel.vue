<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { userGroupsAPI } from '@/api/groups'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import Pagination from '@/components/common/Pagination.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Select from '@/components/common/Select.vue'
import ApiKeyConcurrencyBadge from '@/components/keys/ApiKeyConcurrencyBadge.vue'
import ApiKeyCopyCell from '@/components/keys/ApiKeyCopyCell.vue'
import ApiKeyStatusBadge from '@/components/keys/ApiKeyStatusBadge.vue'
import ApiKeyTimeCell from '@/components/keys/ApiKeyTimeCell.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import { useAppStore } from '@/stores/app'
import type { Group } from '@/types'
import type { TeamAPIKey } from '@/types/teams'
import { teamErrorText, formatTeamUsd } from '@/utils/teamFormat'
import TeamRowActions from './TeamRowActions.vue'

const props = defineProps<{ teamId: number; actorId?: number; canCreate: boolean; enabled: boolean; revision: number }>()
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
  { key: 'name', label: t('common.name'), class: 'team-key-name' },
  { key: 'key', label: t('keys.apiKey'), class: 'team-key-value' },
  { key: 'group', label: t('keys.group'), class: 'team-key-group' },
  { key: 'current_concurrency', label: t('keys.currentConcurrency'), class: 'team-key-concurrency' },
  { key: 'status', label: t('common.status'), class: 'team-key-status' },
  { key: 'quota', label: t('teams.ui.quota'), class: 'team-key-quota' },
  { key: 'last_used_at', label: t('keys.lastUsedAt'), class: 'team-key-last-used' },
  { key: 'actions', label: t('common.actions'), class: 'team-key-actions' },
])
const { rows, page, pageSize, total, pending, error, setPageSize, refresh } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.listTeamAPIKeys(props.teamId, {
    page, page_size, search: search.value, group_id: groupId.value || undefined, status: status.value,
  }, signal),
  () => [props.teamId, props.revision, search.value, groupId.value, status.value],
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

function filterSearch(value: string) { search.value = value.trim(); page.value = 1 }
function filterGroup(value: unknown) { groupId.value = typeof value === 'number' ? value : ''; page.value = 1 }
function filterStatus(value: unknown) { status.value = typeof value === 'string' ? value : ''; page.value = 1 }
function rowActions(row: TeamAPIKey) {
  return [
    ...(row.user_id === props.actorId ? [{ id: 'rotate', label: t('teams.ui.rotate') }] : []),
    { id: 'status', label: t(row.status === 'active' ? 'teams.ui.suspend' : 'teams.ui.resume') },
    { id: 'revoke', label: t('teams.ui.revoke'), danger: true },
  ]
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
  <section class="min-w-0 space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
        <SearchInput v-model="searchInput" class="w-full sm:max-w-56" :placeholder="t('teams.keys.searchPlaceholder')" @search="filterSearch" />
        <Select :model-value="groupId" :options="groupOptions" :aria-label="t('keys.group')" class="w-36 max-w-full" @update:model-value="filterGroup" />
        <Select :model-value="status" :options="stateOptions" :aria-label="t('common.status')" class="w-32 max-w-full" @update:model-value="filterStatus" />
      </div>
      <div class="ml-auto flex items-center gap-2">
        <button type="button" :disabled="pending" class="btn btn-secondary gap-2" @click="refresh">
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': pending }" />{{ t('common.refresh') }}
        </button>
        <button v-if="canCreate" type="button" class="btn btn-primary gap-2" @click="emit('create')">
          <Icon name="plus" size="sm" />{{ t('teams.ui.newKey') }}
        </button>
      </div>
    </div>
    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ teamErrorText(error, t) }}</p>
    <DataTable class="team-keys-table md:card" :columns="columns" :data="rows" row-key="id" :loading="pending"
      :sticky-first-column="false" :sticky-actions-column="false" :expandable-actions="false">
      <template #cell-name="{ row }">
        <span class="block break-all font-medium text-gray-900 dark:text-white md:truncate" :title="row.name">{{ row.name }}</span>
      </template>
      <template #cell-key="{ row }">
        <ApiKeyCopyCell class="justify-end lg:justify-start"
          :preview="row.user_id === actorId ? row.key_preview : undefined"
          :show-copy="row.user_id === actorId && enabled"
          :copied="copied === row.id" :disabled="copying !== undefined" @copy="copyKey(row)" />
      </template>
      <template #cell-group="{ row }">
        <GroupBadge v-if="row.group" :name="row.group.name" :platform="row.group.platform" :subscription-type="row.group.subscription_type"
          :show-rate="false" class="max-w-full" :title="row.group.name" />
        <span v-else class="text-gray-400">—</span>
      </template>
      <template #cell-current_concurrency="{ value }">
        <ApiKeyConcurrencyBadge :value="value" />
      </template>
      <template #cell-status="{ value }">
        <ApiKeyStatusBadge :value="value" />
      </template>
      <template #cell-quota="{ row }">
        <span class="flex flex-wrap gap-x-1 text-xs tabular-nums">
          <span>{{ formatTeamUsd(row.quota_used) }} /</span><span>{{ row.quota ? formatTeamUsd(row.quota) : t('teams.common.unlimited') }}</span>
        </span>
      </template>
      <template #cell-last_used_at="{ value }">
        <ApiKeyTimeCell :value="value" class="whitespace-normal" />
      </template>
      <template #cell-actions="{ row }">
        <div class="flex items-center justify-end gap-1">
          <button type="button" class="btn btn-ghost btn-sm px-2" :aria-label="t('common.edit')" :title="t('common.edit')" @click="emit('edit', row)">
            <Icon name="edit" size="sm" />
          </button>
          <TeamRowActions :items="rowActions(row)" @select="emit('action', row, $event)" />
        </div>
      </template>
      <template #empty>
        <p class="px-4 py-10 text-center text-sm text-gray-500 dark:text-dark-300">{{ search || groupId || status ? t('teams.ui.noKeys') : t('keys.noKeysYet') }}</p>
      </template>
    </DataTable>
    <Pagination v-if="total > 0" v-model:page="page" :total="total" :page-size="pageSize" @update:page-size="setPageSize" />
  </section>
</template>

<style scoped>
.team-keys-table :deep(table) {
  min-width: 44rem;
  table-layout: fixed;
}
.team-keys-table :deep(th),
.team-keys-table :deep(td) { padding-inline: 0.75rem; }
.team-keys-table :deep(.team-key-name) { width: 14%; }
.team-keys-table :deep(.team-key-value) { width: 18%; }
.team-keys-table :deep(.team-key-group) { width: 13%; }
.team-keys-table :deep(.team-key-concurrency) { width: 10%; }
.team-keys-table :deep(.team-key-status) { width: 10%; }
.team-keys-table :deep(.team-key-quota) { width: 12%; }
.team-keys-table :deep(.team-key-last-used) { width: 14%; }
.team-keys-table :deep(.team-key-actions) { width: 9%; }
.team-keys-table :deep(.team-key-actions button) { padding-inline: 0.5rem; }
</style>
