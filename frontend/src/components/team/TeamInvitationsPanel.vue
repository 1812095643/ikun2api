<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { LinkOutlined, MailOutlined, PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import type { TeamInvitation } from '@/types/teams'
import { formatTeamDateTime } from '@/utils/teamFormat'
import TeamPagination from './TeamPagination.vue'
import TeamTableEmpty from './TeamTableEmpty.vue'

const props = defineProps<{ teamId: number; revision: number; enabled: boolean }>()
const emit = defineEmits<{ invite: []; revoke: [invitation: TeamInvitation] }>()
const { t } = useI18n()
const { rows, page, pageSize, total, pending, error, setPageSize, refresh } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.listTeamInvitations(props.teamId, { page, page_size }, signal),
  () => [props.teamId, props.revision],
)
const columns = computed<Column[]>(() => [
  { key: 'invitee_email', label: t('teams.invitations.columns.target') },
  { key: 'role', label: t('teams.invitations.columns.role'), width: 110 },
  { key: 'status', label: t('common.status'), width: 103 },
  { key: 'used_count', label: t('teams.ui.uses'), width: 106 },
  { key: 'expires_at', label: t('teams.invitations.columns.expiresAt'), width: 158 },
  { key: 'actions', label: t('common.actions'), width: 104 },
])
const statusColors = { pending: 'processing', accepted: 'success', declined: 'default', revoked: 'default', expired: 'warning' }
</script>

<template>
  <section class="team-invitation-records">
    <header class="team-invitation-toolbar">
      <div class="team-actions">
        <AntButton :loading="pending" @click="refresh"><template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}</AntButton>
        <AntButton v-if="enabled" type="primary" @click="emit('invite')">
          <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('teams.ui.inviteMember') }}
        </AntButton>
      </div>
    </header>
    <DataTable class="team-table team-invitations-table" fluid :columns="columns" :data="rows" :loading="pending"
      :sticky-first-column="false" :sticky-actions-column="false" row-key="id">
      <template #cell-invitee_email="{ row }">
        <div class="team-identity">
          <component :is="row.invite_type === 'link' ? LinkOutlined : MailOutlined" class="team-muted" aria-hidden="true" />
          <div class="team-identity-text">
            <span class="team-primary-text" :title="row.invitee_email">{{ row.invitee_email || t('teams.inviteTypes.' + row.invite_type) }}</span>
            <span v-if="row.invite_type === 'link' && row.token_prefix" class="team-caption team-number">{{ row.token_prefix }}…</span>
          </div>
        </div>
      </template>
      <template #cell-role="{ value }">{{ t('teams.roles.' + value) }}</template>
      <template #cell-status="{ value }">
        <AntTag class="team-tag" :color="statusColors[value as TeamInvitation['status']]">{{ t('teams.inviteStatus.' + value) }}</AntTag>
      </template>
      <template #cell-used_count="{ row }"><span class="team-number">{{ row.used_count }} / {{ row.max_uses }}</span></template>
      <template #cell-expires_at="{ value }"><time class="team-caption team-number" :datetime="value">{{ formatTeamDateTime(value) }}</time></template>
      <template #cell-actions="{ row }">
        <AntButton v-if="row.status === 'pending'" type="link" size="small" danger @click="emit('revoke', row)">{{ t('teams.ui.revoke') }}</AntButton>
        <span v-else class="team-muted">—</span>
      </template>
      <template #empty><TeamTableEmpty :description="t('teams.invitations.empty')" :loading="pending" :failed="!!error" @retry="refresh" /></template>
    </DataTable>
    <TeamPagination v-model:page="page" :total="total" :page-size="pageSize" :loading="pending" @update:page-size="setPageSize" />
  </section>
</template>

<style scoped>
.team-invitation-records { display: grid; gap: 12px; min-width: 0; }
.team-invitation-toolbar { display: flex; }
.team-invitations-table { border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); overflow: hidden; }
.team-invitations-table :deep(.ant-table-content > table) { min-width: max(100%, 750px); }
.team-invitation-records :deep(.team-pagination) { border: 0; padding: 0; }
@media (max-width: 767px) {
  .team-invitations-table { border: 0; }
  .team-invitations-table :deep(.data-table-mobile) { padding-inline: 0; }
}
</style>
