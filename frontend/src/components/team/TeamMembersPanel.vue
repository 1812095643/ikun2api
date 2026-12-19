<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { DownOutlined, EditOutlined, HistoryOutlined, LogoutOutlined, ReloadOutlined, SearchOutlined, UserAddOutlined, UserOutlined } from '@ant-design/icons-vue'
import AntAvatar from 'ant-design-vue/es/avatar'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntInput from 'ant-design-vue/es/input'
import AntMenu, { MenuItem as AntMenuItem } from 'ant-design-vue/es/menu'
import AntTag from 'ant-design-vue/es/tag'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import type { TeamMember } from '@/types/teams'
import { formatTeamDateTime, formatTeamUsd, teamMemberName } from '@/utils/teamFormat'
import { normalizeTablePageSize } from '@/utils/tablePreferences'
import TeamPagination from './TeamPagination.vue'
import TeamTableEmpty from './TeamTableEmpty.vue'

const props = defineProps<{
  teamId: number; actorId?: number; owner: boolean; manager: boolean; canInvite: boolean; revision: number; memberCount: number; maxMembers: number
}>()
const emit = defineEmits<{
  leave: []
  invite: []
  records: []
  edit: [member: TeamMember]
  action: [member: TeamMember, action: string]
}>()
const { t, locale } = useI18n()
const search = shallowRef('')
const members = shallowRef<TeamMember[]>([])
const page = shallowRef(1)
const pageSize = shallowRef(normalizeTablePageSize(undefined))
const memberSort = shallowRef<{ key: string; order: 'asc' | 'desc' }>()
const pending = shallowRef(false)
const error = shallowRef<unknown>()
const refreshId = shallowRef(0)
const visibleMembers = computed(() => {
  const query = search.value.trim().toLocaleLowerCase()
  return !query ? members.value : members.value.filter(row =>
    [row.nickname, row.username, row.email, String(row.user_id)].some(value => value?.toLocaleLowerCase().includes(query)),
  )
})
const memberCollator = computed(() => new Intl.Collator(locale.value, { numeric: true, sensitivity: 'base' }))
const sortedMembers = computed(() => {
  const state = memberSort.value
  if (!state) return visibleMembers.value
  const direction = state.order === 'asc' ? 1 : -1
  return visibleMembers.value.map((row, index) => ({ row, index })).sort((a, b) => {
    const left = memberSortValue(a.row, state.key)
    const right = memberSortValue(b.row, state.key)
    const comparison = typeof left === 'number' && typeof right === 'number'
      ? left - right
      : memberCollator.value.compare(String(left), String(right))
    return comparison ? comparison * direction : a.index - b.index
  }).map(item => item.row)
})
const pagedMembers = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return sortedMembers.value.slice(start, start + pageSize.value)
})
watch(search, () => { page.value = 1 })
watch(() => visibleMembers.value.length, total => {
  page.value = Math.min(page.value, Math.max(1, Math.ceil(total / pageSize.value)))
})

function setPageSize(size: number) {
  pageSize.value = size
  page.value = 1
}
function memberSortValue(row: TeamMember, key: string): string | number {
  if (key === 'display_name') return teamMemberName(row)
  if (key === 'quota') return Number(row.quota_used ?? 0)
  if (key === 'joined_at') {
    const timestamp = Date.parse(row.joined_at || '')
    return Number.isFinite(timestamp) ? timestamp : Number.NEGATIVE_INFINITY
  }
  const value = row[key as keyof TeamMember]
  return value == null ? '' : String(value)
}
function sortMembers(key: string, order: 'asc' | 'desc') {
  memberSort.value = { key, order }
  page.value = 1
}
const memberColumns = computed<Column[]>(() => [
  { key: 'display_name', label: t('teams.ui.members'), sortable: true },
  { key: 'role', label: t('teams.ui.memberRole'), width: 105, sortable: true },
  { key: 'status', label: t('common.status'), width: 100, sortable: true },
  ...(props.manager ? [{ key: 'quota', label: t('teams.members.columns.quota'), width: 153, sortable: true }] : []),
  { key: 'joined_at', label: t('teams.members.columns.joinedAt'), width: 176, sortable: true },
  ...(props.manager ? [{ key: 'actions', label: t('common.actions'), width: 155 }] : []),
])
watch(() => [props.teamId, props.revision, refreshId.value], async (_, __, onCleanup) => {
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
  <section class="team-surface" :aria-label="t('teams.members.title')">
    <div class="team-toolbar">
      <div class="team-filters">
        <AntInput v-model:value="search" class="team-search" :placeholder="t('teams.ui.searchMember')"
          :aria-label="t('teams.ui.searchMember')" allow-clear>
          <template #prefix><SearchOutlined class="team-muted" aria-hidden="true" /></template>
        </AntInput>
        <span class="team-caption">{{ t('teams.members.subtitle', { count: memberCount, max: maxMembers }) }}</span>
      </div>
      <div class="team-actions">
        <AntButton :loading="pending" @click="refreshId++">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
        </AntButton>
        <AntButton v-if="!owner" type="text" @click="emit('leave')">
          <template #icon><LogoutOutlined aria-hidden="true" /></template>{{ t('teams.ui.leave') }}
        </AntButton>
        <AntButton v-if="manager" @click="emit('records')">
          <template #icon><HistoryOutlined aria-hidden="true" /></template>{{ t('teams.ui.invitationRecords') }}
        </AntButton>
        <AntButton v-if="canInvite" type="primary" @click="emit('invite')">
          <template #icon><UserAddOutlined aria-hidden="true" /></template>{{ t('teams.ui.inviteMember') }}
        </AntButton>
      </div>
    </div>
    <DataTable class="team-table team-members-table" fluid :columns="memberColumns" :data="pagedMembers" :loading="pending"
      :sticky-first-column="false" :sticky-actions-column="false" :server-side-sort="true" row-key="id" @sort="sortMembers">
      <template #cell-display_name="{ row }">
        <div class="team-identity">
          <AntAvatar :size="30" class="team-avatar" aria-hidden="true"><template #icon><UserOutlined /></template></AntAvatar>
          <span class="team-identity-text">
            <span class="team-primary-text">{{ teamMemberName(row) }}</span>
            <span v-if="row.email && row.email !== teamMemberName(row)" class="team-caption team-ellipsis" :title="row.email">{{ row.email }}</span>
          </span>
        </div>
      </template>
      <template #cell-role="{ row }">
        <span class="team-row-actions">
          <AntTag class="team-tag" :color="row.role === 'owner' ? 'blue' : row.role === 'admin' ? 'geekblue' : 'default'">{{ t('teams.roles.' + row.role) }}</AntTag>
          <span v-if="row.user_id === actorId" class="team-caption">{{ t('teams.members.youBadge') }}</span>
        </span>
      </template>
      <template #cell-status="{ row }">
        <AntTag class="team-tag" :color="row.status === 'active' ? 'success' : row.status === 'suspended' ? 'warning' : 'default'">{{ t('teams.memberStatus.' + row.status) }}</AntTag>
      </template>
      <template #cell-quota="{ row }">
        <span class="team-quota-values">
          <span>{{ row.quota_used == null ? '—' : formatTeamUsd(row.quota_used) }}</span>
          <span>/ {{ row.quota_limit ? formatTeamUsd(row.quota_limit) : t('teams.common.unlimited') }}</span>
        </span>
      </template>
      <template #cell-joined_at="{ value }"><time class="team-caption team-number" :datetime="value">{{ formatTeamDateTime(value) }}</time></template>
      <template #cell-actions="{ row }">
        <div v-if="canManage(row)" class="team-member-actions">
          <AntButton type="link" size="small" @click="emit('edit', row)">
            <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('common.edit') }}
          </AntButton>
          <AntDropdown :trigger="['click']" placement="bottomRight">
            <AntButton type="text" size="small">{{ t('teams.ui.more') }}<DownOutlined aria-hidden="true" /></AntButton>
            <template #overlay>
              <AntMenu>
                <AntMenuItem v-for="item in rowActions(row)" :key="item.id" :danger="item.danger" @click="emit('action', row, item.id)">{{ item.label }}</AntMenuItem>
              </AntMenu>
            </template>
          </AntDropdown>
        </div>
        <span v-else class="team-muted">—</span>
      </template>
      <template #empty>
        <TeamTableEmpty :description="t(search ? 'common.noData' : 'teams.members.empty')"
          :loading="pending" :failed="!!error" @retry="refreshId++">
          <AntButton v-if="search" size="small" @click="search = ''">{{ t('keys.clearFilters') }}</AntButton>
        </TeamTableEmpty>
      </template>
    </DataTable>
    <TeamPagination v-model:page="page" :total="visibleMembers.length" :page-size="pageSize" :loading="pending" @update:page-size="setPageSize" />
  </section>
</template>

<style scoped>
.team-members-table :deep(.ant-table-content > table) { min-width: max(100%, 835px); }
.team-member-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 3px; }
.team-member-actions .ant-btn { padding-inline: 5px; border-color: transparent; box-shadow: none; }
</style>
