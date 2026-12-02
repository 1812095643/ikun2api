<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import type { TeamInvitation } from '@/types/teams'
import { formatTeamDateTime, teamErrorText } from '@/utils/teamFormat'

const props = defineProps<{ teamId: number; revision: number }>()
const emit = defineEmits<{ invite: []; revoke: [invitation: TeamInvitation] }>()
const { t } = useI18n()
const { rows, page, pageSize, total, pending, error, setPageSize } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.listTeamInvitations(props.teamId, { page, page_size }, signal),
  () => [props.teamId, props.revision],
)
const columns = computed<Column[]>(() => [
  { key: 'invitee_email', label: t('teams.invitations.columns.target') },
  { key: 'status', label: t('common.status') },
  { key: 'used_count', label: t('teams.ui.uses') },
  { key: 'expires_at', label: t('teams.invitations.columns.expiresAt') },
  { key: 'actions', label: t('common.actions') },
])
</script>

<template>
  <section class="min-w-0 space-y-4">
    <div class="flex justify-end">
      <button type="button" class="btn btn-primary gap-2" @click="emit('invite')">
        <Icon name="plus" size="sm" />{{ t('teams.ui.newInvite') }}
      </button>
    </div>
    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ teamErrorText(error, t) }}</p>
    <DataTable class="md:card" :columns="columns" :data="rows" :loading="pending" :expandable-actions="false" row-key="id">
      <template #cell-invitee_email="{ row }"><span class="break-all font-medium">{{ row.invitee_email || t('teams.inviteTypes.' + row.invite_type) }}</span></template>
      <template #cell-status="{ row }">
        <span class="badge whitespace-nowrap" :class="row.status === 'pending' ? 'badge-info' : 'badge-gray'">{{ t('teams.inviteStatus.' + row.status) }}</span>
      </template>
      <template #cell-used_count="{ row }"><span class="whitespace-nowrap tabular-nums">{{ row.used_count }} / {{ row.max_uses }}</span></template>
      <template #cell-expires_at="{ row }"><span class="whitespace-nowrap">{{ formatTeamDateTime(row.expires_at) }}</span></template>
      <template #cell-actions="{ row }">
        <button v-if="row.status === 'pending'" type="button" class="btn btn-ghost btn-sm" @click="emit('revoke', row)">{{ t('teams.ui.revoke') }}</button>
      </template>
      <template #empty><p class="px-4 py-7 text-center text-sm text-gray-500 dark:text-dark-300">{{ t('teams.invitations.empty') }}</p></template>
    </DataTable>
    <Pagination v-if="total > 0" v-model:page="page" :total="total" :page-size="pageSize" @update:page-size="setPageSize" />
  </section>
</template>
