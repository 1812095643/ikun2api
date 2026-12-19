<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { BarChartOutlined, KeyOutlined, LoginOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, TeamOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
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
const inboxPending = shallowRef(false)
const inboxFailed = shallowRef(false)
const search = shallowRef('')
const joinOpen = shallowRef(false)
const joinLink = shallowRef('')
const joinError = shallowRef(false)
const joinForm = useId()
const controller = new AbortController()
let inboxSequence = 0
const shortcuts = [
  { tab: 'keys', icon: KeyOutlined, label: 'teams.ui.keyPreview' },
  { tab: 'members', icon: TeamOutlined, label: 'teams.ui.members' },
  { tab: 'usage', icon: BarChartOutlined, label: 'teams.ui.usage' },
  { tab: 'wallet', icon: WalletOutlined, label: 'teams.ui.wallet' },
] as const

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
const teamRoute = (id: number, tab = 'keys') => ({ name: 'TeamWorkspace', params: { id }, query: tab === 'keys' ? {} : { tab } })

async function loadTeams() {
  pending.value = true
  failed.value = false
  const { signal } = controller
  try {
    const listing = await teamsAPI.listMyTeams(signal)
    if (!signal.aborted) teams.value = listing
  } catch {
    if (!signal.aborted) failed.value = true
  } finally {
    if (!signal.aborted) pending.value = false
  }
}

async function loadInbox() {
  const sequence = ++inboxSequence
  inboxPending.value = true
  inboxFailed.value = false
  const { signal } = controller
  try {
    const listing = await teamsAPI.listMyInvitations(signal)
    if (!signal.aborted && sequence === inboxSequence) invitations.value = listing.filter(item => item.status === 'pending')
  } catch {
    if (!signal.aborted && sequence === inboxSequence) inboxFailed.value = true
  } finally {
    if (!signal.aborted && sequence === inboxSequence) inboxPending.value = false
  }
}

function load() {
  void loadTeams()
  void loadInbox()
}

function closeJoin() {
  joinOpen.value = false
  joinLink.value = ''
  joinError.value = false
}

function previewInvitation() {
  try {
    const base = window.location.origin
    const url = new URL(joinLink.value.trim(), base)
    const invitePage = new URL(router.resolve({ name: 'TeamInvite' }).href, base)
    // 仅打开本站的邀请预览，由用户在预览页再次确认加入。
    if (url.origin !== invitePage.origin || url.pathname !== invitePage.pathname || url.hash.length <= 1) {
      joinError.value = true
      return
    }
    void router.push({ name: 'TeamInvite', hash: url.hash })
    closeJoin()
  } catch {
    joinError.value = true
  }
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
  if (!controller.signal.aborted) void loadInbox()
}

onMounted(load)
onScopeDispose(() => controller.abort())
</script>

<template>
  <AppLayout>
    <div class="teams-page">
      <div class="team-list-controls">
        <div class="team-filters">
          <AntInput v-model:value="search" class="team-search" :placeholder="t('teams.ui.searchTeam')" :aria-label="t('teams.ui.searchTeam')" allow-clear>
            <template #prefix><SearchOutlined class="team-muted" aria-hidden="true" /></template>
          </AntInput>
          <span v-if="!pending && !failed && teams.length" class="team-caption">{{ t('teams.ui.teamCount', { count: visibleTeams.length }) }}</span>
        </div>
        <div class="team-actions">
          <AntButton :loading="pending || inboxPending" @click="load">
            <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
          </AntButton>
          <AntButton @click="joinOpen = true">
            <template #icon><LoginOutlined aria-hidden="true" /></template>{{ t('teams.actions.joinTeam') }}
          </AntButton>
          <AntButton type="primary" @click="create">
            <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('teams.actions.createTeam') }}
          </AntButton>
        </div>
      </div>
      <AntAlert v-if="inboxFailed" type="warning" show-icon :message="t('teams.invitationsInbox.loadRetry')">
        <template #action><AntButton type="link" size="small" @click="loadInbox">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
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

      <div v-if="visibleTeams.length && !failed" class="team-list-grid">
        <article v-for="team in visibleTeams" :key="team.id" class="team-space-card team-surface">
          <header class="team-space-card-top">
            <div class="team-identity">
              <span class="team-mark"><TeamOutlined aria-hidden="true" /></span>
              <div class="team-identity-text">
                <RouterLink class="team-space-card-name" :to="teamRoute(team.id)">{{ team.name }}</RouterLink>
                <p v-if="team.description" class="team-space-card-description" :title="team.description">{{ team.description }}</p>
              </div>
            </div>
            <div class="team-space-card-tags">
              <AntTag class="team-tag" :color="team.my_role === 'owner' ? 'blue' : team.my_role === 'admin' ? 'geekblue' : 'default'">{{ t('teams.roles.' + team.my_role) }}</AntTag>
              <AntTag v-if="team.status !== 'active'" class="team-tag" color="warning">{{ t('teams.status.' + team.status) }}</AntTag>
            </div>
          </header>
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
          <footer class="team-space-card-shortcuts">
            <RouterLink v-for="item in shortcuts" :key="item.tab" :to="teamRoute(team.id, item.tab)" custom v-slot="{ href, navigate }">
              <AntButton type="text" :href="href" @click="navigate">
                <template #icon><component :is="item.icon" aria-hidden="true" /></template>{{ t(item.label) }}
              </AntButton>
            </RouterLink>
          </footer>
        </article>
      </div>
      <TeamTableEmpty v-else class="team-surface" :loading="pending" :failed="failed"
        :description="t(search.trim() ? 'teams.empty.noMatches' : 'teams.empty.title')" @retry="loadTeams">
        <AntButton v-if="search.trim()" size="small" @click="search = ''">{{ t('keys.clearFilters') }}</AntButton>
      </TeamTableEmpty>
    </div>
    <AntDrawer v-if="joinOpen" open root-class-name="team-drawer" width="min(100%, 460px)"
      :title="t('teams.actions.joinTeam')" :mask-closable="false" @close="closeJoin">
      <form :id="joinForm" class="team-form-field" @submit.prevent="previewInvitation">
        <label :for="joinForm + '-link'" class="team-form-label">{{ t('teams.ui.inviteLink') }}</label>
        <AntInput :id="joinForm + '-link'" v-model:value="joinLink" allow-clear :maxlength="2048"
          :placeholder="t('teams.join.linkPlaceholder')" :status="joinError ? 'error' : undefined"
          @update:value="joinError = false" />
        <AntAlert v-if="joinError" type="warning" show-icon :message="t('teams.join.checkLink')" role="alert" />
      </form>
      <template #footer>
        <div class="team-actions justify-end">
          <AntButton @click="closeJoin">{{ t('common.cancel') }}</AntButton>
          <AntButton type="primary" html-type="submit" :form="joinForm" :disabled="!joinLink.trim()">{{ t('teams.join.preview') }}</AntButton>
        </div>
      </template>
    </AntDrawer>
    <TeamActionDialog v-if="action" :action="action" lock-mask @close="action = undefined" @completed="completed" />
  </AppLayout>
</template>
