<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { PlusOutlined, ReloadOutlined, RightOutlined, SearchOutlined, TeamOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntTag from 'ant-design-vue/es/tag'
import AppLayout from '@/components/layout/AppLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import TeamActionDialog, { type TeamAction } from '@/components/team/TeamActionDialog.vue'
import TeamTableEmpty from '@/components/team/TeamTableEmpty.vue'
import { teamsAPI } from '@/api/teams'
import { useAppStore } from '@/stores/app'
import type { TeamInvitation, TeamSummary } from '@/types/teams'
import { formatTeamDateTime, formatTeamUsd } from '@/utils/teamFormat'
import '@/styles/teams-page.css'

const { t } = useI18n()
const router = useRouter()
const app = useAppStore()
const teams = shallowRef<TeamSummary[]>([])
const invitations = shallowRef<TeamInvitation[]>([])
const action = shallowRef<TeamAction>()
const pending = shallowRef(true)
const failed = shallowRef(false)
const search = shallowRef('')
const controller = new AbortController()

const visibleTeams = computed(() => {
  const term = search.value.trim().toLocaleLowerCase()
  return term ? teams.value.filter(team => team.name.toLocaleLowerCase().includes(term)) : teams.value
})
const invitationColumns = computed<Column[]>(() => [
  { key: 'team_name', label: t('teams.fields.name') },
  { key: 'inviter_name', label: t('teams.invitePage.inviterLabel') },
  { key: 'role', label: t('teams.ui.memberRole') },
  { key: 'expires_at', label: t('teams.invitations.columns.expiresAt') },
  { key: 'actions', label: t('common.actions') },
])
const teamRoute = (id: number) => ({ name: 'TeamWorkspace', params: { id } })

async function load() {
  pending.value = true
  failed.value = false
  const [listing, inbox] = await Promise.allSettled([
    teamsAPI.listMyTeams(controller.signal),
    teamsAPI.listMyInvitations(),
  ])
  if (controller.signal.aborted) return
  if (listing.status === 'fulfilled') teams.value = listing.value
  else { teams.value = []; failed.value = true }
  if (inbox.status === 'fulfilled') invitations.value = inbox.value.filter(item => item.status === 'pending')
  else app.showError(t('teams.invitations.loadFailed'))
  pending.value = false
}

function create() {
  action.value = {
    title: t('teams.actions.createTeam'),
    submitLabel: t('teams.actions.createTeam'),
    fields: [
      { id: 'name', label: t('teams.fields.name'), required: true, wide: true, maxLength: 100, placeholder: t('teams.createDialog.namePlaceholder') },
      { id: 'description', label: t('teams.fields.description'), type: 'textarea', maxLength: 1000, placeholder: t('teams.createDialog.descriptionPlaceholder') },
    ],
    submit: async form => {
      const team = await teamsAPI.createTeam({ name: String(form.name).trim(), description: String(form.description).trim() })
      app.showSuccess(t('teams.messages.created'))
      if (!controller.signal.aborted) await router.push(teamRoute(team.id))
    },
  }
}

function respond(invite: TeamInvitation, accept: boolean) {
  const title = t(accept ? 'teams.invitationsInbox.accept' : 'teams.ui.decline')
  action.value = {
    title, submitLabel: title, message: invite.team_name,
    submit: async () => {
      if (accept) {
        await teamsAPI.acceptInvitationById(invite.id)
        app.showSuccess(t('teams.invitationsInbox.accepted'))
        if (!controller.signal.aborted) await router.push(teamRoute(invite.team_id))
      } else {
        await teamsAPI.declineInvitation(invite.id)
        app.showSuccess(t('teams.invitationsInbox.declined'))
      }
    },
  }
}

function completed() {
  action.value = undefined
  if (!controller.signal.aborted) void load()
}

onMounted(load)
onScopeDispose(() => controller.abort())
</script>

<template>
  <AppLayout>
    <div class="teams-page">
      <section v-if="invitations.length" class="team-surface">
        <header class="team-panel-heading">
          <h3>{{ t('teams.invitationsInbox.title') }} <AntTag color="processing" class="team-tag">{{ invitations.length }}</AntTag></h3>
        </header>
        <DataTable class="team-table" fluid :columns="invitationColumns" :data="invitations" row-key="id"
          :sticky-first-column="false" :sticky-actions-column="false">
          <template #cell-team_name="{ row }">{{ row.team_name || t('teams.fallbackName', { id: row.team_id }) }}</template>
          <template #cell-inviter_name="{ value }">{{ value || '—' }}</template>
          <template #cell-role="{ value }">{{ t('teams.roles.' + value) }}</template>
          <template #cell-expires_at="{ value }"><time :datetime="value" class="team-caption team-number">{{ formatTeamDateTime(value) }}</time></template>
          <template #cell-actions="{ row }">
            <div class="team-row-actions">
              <AntButton type="primary" size="small" @click="respond(row, true)">{{ t('teams.invitationsInbox.accept') }}</AntButton>
              <AntButton size="small" @click="respond(row, false)">{{ t('teams.ui.decline') }}</AntButton>
            </div>
          </template>
        </DataTable>
      </section>

      <div class="team-list-controls">
        <div class="team-filters">
          <AntInput v-model:value="search" class="team-search" :placeholder="t('teams.ui.searchTeam')" :aria-label="t('teams.ui.searchTeam')" allow-clear>
            <template #prefix><SearchOutlined class="team-muted" /></template>
          </AntInput>
          <span v-if="!pending && !failed" class="team-caption">{{ t('teams.ui.teamCount', { count: visibleTeams.length }) }}</span>
        </div>
        <div class="team-actions">
          <AntButton :loading="pending" @click="load">
            <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
          </AntButton>
          <AntButton type="primary" @click="create">
            <template #icon><PlusOutlined /></template>{{ t('teams.actions.createTeam') }}
          </AntButton>
        </div>
      </div>

      <div v-if="visibleTeams.length" class="team-list-grid">
        <article v-for="team in visibleTeams" :key="team.id" class="team-space-card ikun-metric-card">
          <div>
            <div class="team-space-card-top">
              <span class="team-mark"><TeamOutlined aria-hidden="true" /></span>
              <AntTag class="team-tag" :color="team.status === 'active' ? 'success' : 'default'">{{ t('teams.status.' + team.status) }}</AntTag>
            </div>
            <RouterLink class="team-space-card-name" :to="teamRoute(team.id)">{{ team.name }}</RouterLink>
            <p v-if="team.description" class="team-space-card-description" :title="team.description">{{ team.description }}</p>
          </div>
          <dl class="team-space-card-values">
            <div>
              <dt>{{ t('teams.cards.members') }}</dt><dd>{{ team.member_count }}</dd>
            </div>
            <div v-if="team.balance != null">
              <dt>{{ t('teams.cards.balance') }}</dt><dd class="team-money">{{ formatTeamUsd(team.balance) }}</dd>
            </div>
            <div v-else>
              <dt>{{ t('teams.cards.mySpend') }}</dt><dd>{{ formatTeamUsd(team.my_quota_used) }}</dd>
            </div>
          </dl>
          <footer class="team-space-card-bottom">
            <AntTag class="team-tag" :color="team.my_role === 'owner' ? 'blue' : team.my_role === 'admin' ? 'geekblue' : 'default'">{{ t('teams.roles.' + team.my_role) }}</AntTag>
          <RouterLink class="team-enter-link" :to="teamRoute(team.id)"><span>{{ t('teams.actions.openWorkspace') }}</span><RightOutlined aria-hidden="true" /></RouterLink>
          </footer>
        </article>
      </div>
      <TeamTableEmpty v-else class="team-surface" :loading="pending" :failed="failed"
        :description="search.trim() ? t('common.noData') : t('teams.empty.title')" @retry="load">
        <AntButton v-if="search.trim()" size="small" @click="search = ''">{{ t('keys.clearFilters') }}</AntButton>
      </TeamTableEmpty>
    </div>
    <TeamActionDialog v-if="action" :action="action" @close="action = undefined" @completed="completed" />
  </AppLayout>
</template>
