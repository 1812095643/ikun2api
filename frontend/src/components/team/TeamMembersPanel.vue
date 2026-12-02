<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import type { Column } from '@/components/common/types'
import type { TeamMember } from '@/types/teams'
import { formatTeamUsd, teamErrorText } from '@/utils/teamFormat'
import { normalizeTablePageSize } from '@/utils/tablePreferences'
import TeamRowActions from './TeamRowActions.vue'

const props = defineProps<{ teamId: number; owner: boolean; manager: boolean; revision: number }>()
const emit = defineEmits<{
  leave: []
  edit: [member: TeamMember]
  action: [member: TeamMember, action: string]
}>()
const { t } = useI18n()
const search = shallowRef('')
const members = shallowRef<TeamMember[]>([])
const page = shallowRef(1)
const pageSize = shallowRef(normalizeTablePageSize(undefined))
const pending = shallowRef(false)
const error = shallowRef<unknown>()
const visibleMembers = computed(() => {
  const query = search.value.trim().toLocaleLowerCase()
  return !query ? members.value : members.value.filter(row =>
    [row.username, row.email, String(row.user_id)].some(value => value?.toLocaleLowerCase().includes(query)),
  )
})
const pagedMembers = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return visibleMembers.value.slice(start, start + pageSize.value)
})
watch(search, () => { page.value = 1 })
watch(() => visibleMembers.value.length, total => {
  page.value = Math.min(page.value, Math.max(1, Math.ceil(total / pageSize.value)))
})

function setPageSize(size: number) {
  pageSize.value = size
  page.value = 1
}
const memberColumns = computed<Column[]>(() => [
  { key: 'username', label: t('teams.ui.members') },
  { key: 'role', label: t('teams.ui.memberRole') },
  { key: 'status', label: t('common.status') },
  ...(props.manager ? [
    { key: 'quota', label: t('teams.ui.quota') },
    { key: 'actions', label: t('common.actions') },
  ] : []),
])
watch(() => [props.teamId, props.revision], async (_, __, onCleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  pending.value = true
  error.value = undefined
  try {
    const result = await teamsAPI.listMembers(props.teamId, signal)
    if (!signal.aborted) members.value = result
  } catch (e) {
    if (!signal.aborted) { members.value = []; error.value = e }
  } finally {
    if (!signal.aborted) pending.value = false
  }
}, { immediate: true })

function canManage(row: TeamMember) {
  return props.manager && row.role !== 'owner' && (props.owner || row.role === 'member') && row.status !== 'removed'
}
function rowActions(row: TeamMember) {
  return [
    { id: 'resetQuota', label: t('teams.ui.resetQuota') },
    { id: 'status', label: t(row.status === 'active' ? 'teams.ui.suspend' : 'teams.ui.resume') },
    ...(props.owner && row.status === 'active' ? [{ id: 'transfer', label: t('teams.ui.transfer') }] : []),
    { id: 'remove', label: t('teams.ui.remove'), danger: true },
  ]
}
</script>

<template>
  <section class="min-w-0 space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <SearchInput v-model="search" class="w-full sm:max-w-72" :placeholder="t('teams.ui.searchMember')" />
      <button v-if="!owner" type="button" class="btn btn-secondary ml-auto" @click="emit('leave')">{{ t('teams.ui.leave') }}</button>
    </div>
    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ teamErrorText(error, t) }}</p>
    <DataTable class="md:card" :columns="memberColumns" :data="pagedMembers" :loading="pending" :expandable-actions="false" row-key="id">
      <template #cell-username="{ row }">
        <span class="block break-all font-medium">{{ row.username || row.email || '#' + row.user_id }}</span>
        <span v-if="row.email && row.username && row.email !== row.username" class="block break-all text-xs text-gray-500 dark:text-dark-300">{{ row.email }}</span>
      </template>
      <template #cell-role="{ row }">{{ t('teams.roles.' + row.role) }}</template>
      <template #cell-status="{ row }">
        <span class="badge whitespace-nowrap" :class="row.status === 'active' ? 'badge-success' : 'badge-gray'">{{ t('teams.memberStatus.' + row.status) }}</span>
      </template>
      <template #cell-quota="{ row }">
        <span class="whitespace-nowrap text-xs tabular-nums">{{ row.quota_used == null ? '—' : formatTeamUsd(row.quota_used) }} / {{ row.quota_limit ? formatTeamUsd(row.quota_limit) : t('teams.common.unlimited') }}</span>
      </template>
      <template #cell-actions="{ row }">
        <div v-if="canManage(row)" class="flex items-center justify-end gap-1.5">
          <button type="button" class="btn btn-ghost btn-sm" @click="emit('edit', row)">{{ t('common.edit') }}</button>
          <TeamRowActions :items="rowActions(row)" @select="emit('action', row, $event)" />
        </div>
      </template>
    </DataTable>
    <Pagination v-if="visibleMembers.length > 0" v-model:page="page" :total="visibleMembers.length" :page-size="pageSize" @update:page-size="setPageSize" />
  </section>
</template>
