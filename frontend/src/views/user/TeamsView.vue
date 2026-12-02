<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import type { Column } from '@/components/common/types'
import TeamActionDialog, { type TeamAction } from '@/components/team/TeamActionDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { teamsAPI } from '@/api/teams'
import type { TeamInvitation, TeamSummary } from '@/types/teams'
import { formatTeamUsd, teamErrorText } from '@/utils/teamFormat'

const { t } = useI18n()
const router = useRouter()
const teams = shallowRef<TeamSummary[]>([])
const invitations = shallowRef<TeamInvitation[]>([])
const action = shallowRef<TeamAction>()
const pending = shallowRef(false)
const error = shallowRef('')
const search = shallowRef('')
const visibleTeams = computed(() => {
  const term = search.value.trim().toLocaleLowerCase()
  return !term ? teams.value : teams.value.filter(team => team.name.toLocaleLowerCase().includes(term))
})
const columns = computed<Column[]>(() => [
  { key: 'name', label: t('teams.fields.name') },
  { key: 'my_role', label: t('teams.ui.memberRole') },
  { key: 'member_count', label: t('teams.cards.members') },
  { key: 'balance', label: t('teams.cards.balance') },
  { key: 'status', label: t('common.status') },
  { key: 'actions', label: t('common.actions') },
])
const invitationColumns = computed<Column[]>(() => [
  { key: 'team_name', label: t('teams.fields.name') },
  { key: 'role', label: t('teams.ui.memberRole') },
  { key: 'actions', label: t('common.actions') },
])

async function load() {
  pending.value = true
  error.value = ''
  try {
    const [listing, inbox] = await Promise.all([teamsAPI.listMyTeams(), teamsAPI.listMyInvitations()])
    teams.value = listing
    invitations.value = inbox.filter(item => item.status === 'pending')
  } catch (e) { error.value = teamErrorText(e, t) }
  finally { pending.value = false }
}
function create() {
  action.value = { title: t('teams.actions.createTeam'), submitLabel: t('teams.actions.createTeam'), fields: [
    { id: 'name', label: t('teams.fields.name'), required: true, wide: true, maxLength: 100, placeholder: t('teams.createDialog.namePlaceholder') },
    { id: 'description', label: t('teams.fields.description'), type: 'textarea', maxLength: 1000, placeholder: t('teams.createDialog.descriptionPlaceholder') },
  ], submit: async form => { const team = await teamsAPI.createTeam({ name: String(form.name).trim(), description: String(form.description).trim() }); await router.push('/teams/' + team.id) } }
}
function respond(invite: TeamInvitation, accept: boolean) {
  action.value = { title: t(accept ? 'teams.invitationsInbox.accept' : 'teams.ui.decline'), message: invite.team_name,
    submit: async () => { if (accept) { await teamsAPI.acceptInvitationById(invite.id); await router.push('/teams/' + invite.team_id) } else await teamsAPI.declineInvitation(invite.id) } }
}
function completed() { action.value = undefined; void load() }
onMounted(load)
</script>

<template>
  <AppLayout>
    <div class="min-w-0 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <SearchInput v-model="search" :placeholder="t('teams.ui.searchTeam')" class="w-full sm:max-w-64" />
        <div class="ml-auto flex flex-wrap items-center justify-end gap-2">
          <button type="button" class="btn btn-secondary gap-2" :disabled="pending" @click="load">
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': pending }" />{{ t('common.refresh') }}
          </button>
          <button type="button" class="btn btn-primary gap-2" @click="create">
            <Icon name="plus" size="sm" />{{ t('teams.actions.createTeam') }}
          </button>
        </div>
      </div>
      <p v-if="error" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ error }}</p>
      <DataTable class="md:card" :columns="columns" :data="visibleTeams" row-key="id" :loading="pending" :expandable-actions="false">
        <template #cell-name="{ row }">
          <RouterLink :to="'/teams/' + row.id" class="block max-w-md break-all font-semibold hover:text-primary-600 dark:hover:text-primary-300">{{ row.name }}</RouterLink>
          <p v-if="row.description" class="mt-1 max-w-md truncate text-xs text-gray-500 dark:text-dark-300" :title="row.description">{{ row.description }}</p>
        </template>
        <template #cell-my_role="{ value }">{{ t('teams.roles.' + value) }}</template>
        <template #cell-status="{ value }">
          <span class="badge whitespace-nowrap" :class="value === 'active' ? 'badge-success' : 'badge-gray'">{{ t('teams.status.' + value) }}</span>
        </template>
        <template #cell-balance="{ value }"><span class="whitespace-nowrap tabular-nums">{{ value == null ? '—' : formatTeamUsd(value) }}</span></template>
        <template #cell-actions="{ row }">
          <RouterLink :to="'/teams/' + row.id" class="btn btn-ghost btn-sm gap-1 whitespace-nowrap">
            {{ t('teams.actions.openWorkspace') }}<Icon name="chevronRight" size="sm" />
          </RouterLink>
        </template>
        <template #empty>
          <p class="px-4 py-10 text-center text-sm text-gray-500 dark:text-dark-300">{{ search.trim() && teams.length ? t('common.noData') : t('teams.empty.title') }}</p>
        </template>
      </DataTable>
      <section v-if="invitations.length" class="space-y-3 pt-2">
        <h3 class="font-semibold">{{ t('teams.invitationsInbox.title') }}</h3>
        <DataTable class="md:card" :columns="invitationColumns" :data="invitations" row-key="id" :expandable-actions="false">
          <template #cell-team_name="{ value }"><span class="break-words font-medium">{{ value }}</span></template>
          <template #cell-role="{ value }">{{ t('teams.roles.' + value) }}</template>
          <template #cell-actions="{ row }">
            <div class="flex justify-end gap-2">
              <button type="button" class="btn btn-primary btn-sm" @click="respond(row, true)">{{ t('teams.invitationsInbox.accept') }}</button>
              <button type="button" class="btn btn-secondary btn-sm" @click="respond(row, false)">{{ t('teams.ui.decline') }}</button>
            </div>
          </template>
        </DataTable>
      </section>
      <TeamActionDialog v-if="action" :action="action" @close="action = undefined" @completed="completed" />
    </div>
  </AppLayout>
</template>
