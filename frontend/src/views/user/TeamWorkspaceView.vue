<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeftOutlined, CopyOutlined, SwapOutlined, TeamOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import AppLayout from '@/components/layout/AppLayout.vue'
import TeamActionDialog, { type TeamAction, type TeamField, type TeamForm } from '@/components/team/TeamActionDialog.vue'
import TeamInvitationsPanel from '@/components/team/TeamInvitationsPanel.vue'
import TeamKeysPanel from '@/components/team/TeamKeysPanel.vue'
import TeamMembersPanel from '@/components/team/TeamMembersPanel.vue'
import TeamTabs from '@/components/team/TeamTabs.vue'
import TeamTableEmpty from '@/components/team/TeamTableEmpty.vue'
import TeamSettingsPanel from '@/components/team/TeamSettingsPanel.vue'
import TeamUsagePanel from '@/components/team/TeamUsagePanel.vue'
import TeamWalletPanel from '@/components/team/TeamWalletPanel.vue'
import { teamsAPI } from '@/api/teams'
import { userGroupsAPI } from '@/api/groups'
import { useAppStore, useAuthStore } from '@/stores'
import { useClipboard } from '@/composables/useClipboard'
import type { CreateApiKeyRequest } from '@/types'
import type { TeamDetail, TeamInvitation, TeamMember, TeamAPIKey, TeamSummary, UpdateTeamMemberRequest } from '@/types/teams'
import { newBusinessOperationKey } from '@/utils/business'
import { teamErrorText, teamMemberName } from '@/utils/teamFormat'
import '@/styles/teams-page.css'

const route = useRoute(), router = useRouter(), auth = useAuthStore()
const app = useAppStore()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const tr = (key: string) => t('teams.ui.' + key)
const id = computed(() => Number(route.params.id))
const team = shallowRef<TeamDetail>()
const action = shallowRef<TeamAction>()
const revealed = shallowRef<{ title: string; value: string; invite?: boolean }>()
const choices = shallowRef<TeamSummary[]>([])
const controller = new AbortController()
const failed = shallowRef(false)
const loading = shallowRef(true)
const loadingGroups = shallowRef(false)
const revision = shallowRef(0)
const isOwner = computed(() => team.value?.my_role === 'owner')
const manager = computed(() => isOwner.value || team.value?.my_role === 'admin')
const enabled = computed(() => team.value?.status === 'active')
const canCreateKey = computed(() => !!team.value && enabled.value && (manager.value || team.value.allow_member_key_creation))
const tabs = computed(() => manager.value
  ? ['keys', 'members', 'usage', 'wallet', 'settings']
  : ['keys', 'members', 'usage', 'wallet'])
// 继续支持旧的邀请记录链接，在成员页上打开记录抽屉。
const invitationRecordsOpen = computed(() => manager.value && route.query.tab === 'invitations')
const pane = computed(() => {
  const tab = route.query.tab
  if (invitationRecordsOpen.value) return 'members'
  return typeof tab === 'string' && tabs.value.includes(tab) ? tab : 'keys'
})
const teamOptions = computed(() => choices.value.filter(item => item.id !== id.value)
  .map(item => ({ value: item.id, label: item.name })))

function pickTab(tab: string) {
  if ((tab !== pane.value || invitationRecordsOpen.value) && tabs.value.includes(tab)) {
    void router.replace({ query: { ...route.query, tab: tab === 'keys' ? undefined : tab } })
  }
}

function showInvitationRecords() {
  if (manager.value) void router.replace({ query: { ...route.query, tab: 'invitations' } })
}

function switchTeam(target: unknown) {
  if (typeof target === 'number' && target !== id.value) {
    void router.push({ name: 'TeamWorkspace', params: { id: target }, query: { tab: pane.value } })
  }
}

onMounted(async () => {
  try {
    choices.value = await teamsAPI.listMyTeams(controller.signal)
  } catch {
    // 单个团队仍可正常打开。
  }
})
onScopeDispose(() => controller.abort())

const money = (amount?: number | null) => amount == null ? '—' : '$' + amount.toLocaleString(locale.value, { maximumFractionDigits: 8, minimumFractionDigits: 2 })
const label = (key: string) => t('teams.fields.' + key)
const str = (form: TeamForm, key: string) => String(form[key] ?? '').trim()
const num = (form: TeamForm, key: string) => Number(form[key]) || 0
const verification = (form: TeamForm) => ({ password: String(form.password || ''), code: str(form, 'code') })
const amountField = (id: string, name: string, initial?: number): TeamField => ({
  id, label: name, type: 'number', inputMode: 'decimal', min: 0, step: '0.00000001', initial, unit: 'USD',
})

watch(id, () => {
  team.value = undefined
  action.value = undefined
  revealed.value = undefined
  loadingGroups.value = false
}, { flush: 'sync' })
watch([id, revision], async ([target], _, onCleanup) => {
  failed.value = false
  if (!Number.isSafeInteger(target) || target <= 0) {
    failed.value = true
    loading.value = false
    return
  }
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  loading.value = true
  try {
    const current = await teamsAPI.getTeamDetail(target, controller.signal)
    if (controller.signal.aborted) return
    team.value = current
  } catch {
    if (!controller.signal.aborted) {
      team.value = undefined
      failed.value = true
    }
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}, { immediate: true })

function completed() {
  action.value = undefined
  revision.value++
}
function confirm(key: string, run: () => Promise<unknown>, name?: string) {
  action.value = { title: tr(key), submitLabel: tr(key), danger: key === 'remove' || key === 'revoke' || key === 'leave', message: name || tr('confirmMutation'), submit: async () => { await run() } }
}

function leave() {
  const target = id.value
  confirm('leave', async () => {
    await teamsAPI.leaveTeam(target)
    if (id.value === target) await router.push({ name: 'Teams' })
  }, t('teams.settings.leaveConfirmMessage'))
}

function revokeInvitation(row: TeamInvitation) {
  const target = id.value
  confirm('revoke', () => teamsAPI.revokeInvitation(target, row.id), t('teams.invitations.revokeConfirmMessage'))
}

function wallet(out: boolean) {
  if (!team.value || (out ? !isOwner.value : !manager.value || team.value.status !== 'active')) return
  const target = id.value
  const refId = newBusinessOperationKey()
  action.value = {
    title: tr(out ? 'withdraw' : 'deposit'),
    submitLabel: tr(out ? 'withdrawShort' : 'depositShort'),
    verify: out,
    message: t('teams.ui.availableBalance', { value: money(out ? team.value?.balance : auth.user?.balance) }),
    fields: [
      { ...amountField('amount', tr('transferAmount')), wide: true, placeholder: '0.00', required: true, min: 0.00000001 },
      { id: 'note', label: tr('noteOptional'), wide: true, maxLength: 500 },
    ],
    submit: async form => {
      const payload = { amount: num(form, 'amount'), note: str(form, 'note'), ref_id: refId }
      if (out) await teamsAPI.withdrawFromTeam(target, { ...payload, verification: verification(form) })
      else await teamsAPI.depositToTeam(target, payload)
      app.showSuccess(t(out ? 'teams.billing.withdrawSuccess' : 'teams.billing.depositSuccess'))
      void auth.refreshUser().catch(() => {})
    },
  }
}
function editTeam(budgetsOnly = false) {
  if (!team.value) return
  const current = team.value
  const budgetFields = [
    { ...amountField('daily', tr('dailyBudget')), initial: current.daily_limit_usd ?? '', placeholder: t('teams.common.unlimited') },
    { ...amountField('monthly', tr('monthlyBudget')), initial: current.monthly_limit_usd ?? '', placeholder: t('teams.common.unlimited') },
  ]
  action.value = { title: tr(budgetsOnly ? 'budget' : 'settings'), submitLabel: t('common.save'),
    message: budgetsOnly ? tr('limitHelp') : undefined,
    fields: budgetsOnly ? budgetFields : [
      { id: 'name', label: label('name'), initial: current.name, required: true, wide: true, maxLength: 100 },
      { id: 'description', label: label('description'), initial: current.description, type: 'textarea', maxLength: 1000 },
      { id: 'max_members', label: label('maxMembers'), type: 'number' as const, initial: current.max_members, min: current.member_count, max: 10000, required: true },
      { id: 'max_api_keys', label: label('maxApiKeys'), type: 'number' as const, initial: current.max_api_keys, min: 1, max: 10000, required: true },
      { id: 'member_keys', label: label('allowMemberKeyCreation'), type: 'checkbox' as const, initial: current.allow_member_key_creation },
    ], submit: async form => {
    await teamsAPI.updateTeam(current.id, {
      ...(!budgetsOnly ? { name: str(form, 'name'), description: str(form, 'description'), max_members: num(form, 'max_members'),
        max_api_keys: num(form, 'max_api_keys'), allow_member_key_creation: !!form.member_keys } : {}),
      ...(budgetsOnly ? {
        daily_limit_usd: str(form, 'daily') ? num(form, 'daily') : undefined, clear_daily_limit: !str(form, 'daily'),
        monthly_limit_usd: str(form, 'monthly') ? num(form, 'monthly') : undefined, clear_monthly_limit: !str(form, 'monthly'),
      } : {}),
    })
    app.showSuccess(t('teams.settings.saved'))
  } }
}
function editMember(row: TeamMember) {
  const target = id.value
  const owner = isOwner.value
  action.value = { title: tr('editMember'), message: row.email || row.username || teamMemberName(row), fields: [
    ...(owner ? [{ id: 'nickname', label: t('teams.ui.memberNickname'), initial: row.nickname,
      placeholder: t('teams.ui.memberNicknamePlaceholder'), maxLength: 64, wide: true }] : []),
    amountField('limit', tr('quota'), row.quota_limit ?? 0),
    ...(owner ? [{ id: 'role', label: tr('memberRole'), type: 'select' as const, initial: row.role,
      choices: ['admin', 'member'].map(role => ({ value: role, label: t('teams.roles.' + role) })) }] : []),
  ], submit: async form => {
    const update: UpdateTeamMemberRequest = {}
    const quota = num(form, 'limit')
    if (quota !== (row.quota_limit ?? 0)) update.quota_limit = quota
    if (owner) {
      const role = str(form, 'role') as 'admin' | 'member'
      const nickname = str(form, 'nickname')
      if (role !== row.role) update.role = role
      if (nickname !== (row.nickname ?? '')) update.nickname = nickname
    }
    if (Object.keys(update).length) await teamsAPI.updateMember(target, row.user_id, update)
  } }
}
function ownership(row?: TeamMember) {
  const target = id.value
  action.value = { title: tr(row ? 'transfer' : 'dissolve'), message: row ? teamMemberName(row) : t('teams.settings.dissolveWarning'), danger: true, verify: true, submitLabel: tr(row ? 'transfer' : 'dissolve'),
    submit: async form => {
      if (row) await teamsAPI.transferOwnership(target, { target_user_id: row.user_id, verification: verification(form) })
      else {
        await teamsAPI.dissolveTeam(target, { verification: verification(form) })
        if (id.value === target) await router.push({ name: 'Teams' })
      }
    } }
}
function invite() {
  if (!manager.value || !enabled.value) return
  const target = id.value
  action.value = {
    title: tr('inviteMember'),
    submitLabel: tr('newInvite'),
    fields: [
      { id: 'method', label: tr('invitationMethod'), type: 'choice', initial: 'direct',
        choices: [{ value: 'direct', label: tr('directMode') }, { value: 'link', label: tr('linkMode') }] },
      { id: 'email', label: tr('recipientEmail'), type: 'email', required: true, wide: true, maxLength: 254,
        placeholder: 'name@example.com', when: { field: 'method', value: 'direct' } },
      { id: 'hours', label: tr('validHours'), type: 'number', required: true, initial: 24, min: 1, max: 168 },
      { id: 'uses', label: tr('uses'), type: 'number', required: true, initial: 1, min: 1, max: 100,
        when: { field: 'method', value: 'link' } },
      ...(isOwner.value ? [{ id: 'role', label: tr('memberRole'), type: 'select' as const, initial: 'member',
        choices: ['member', 'admin'].map(role => ({ value: role, label: t('teams.roles.' + role) })) }] : []),
    ],
    submit: async form => {
      const direct = form.method === 'direct'
      const result = await teamsAPI.createInvitation(target, { invite_type: direct ? 'direct' : 'link',
        invitee_email: direct ? str(form, 'email') : undefined, role: (form.role || 'member') as 'member' | 'admin',
        expires_in_hours: num(form, 'hours'), max_uses: direct ? 1 : num(form, 'uses') })
      if (id.value === target && !direct && result.token) {
        revealed.value = { title: tr('inviteLink'), value: location.origin + '/teams/invite#' + result.token, invite: true }
      } else {
        app.showSuccess(t('teams.invitations.createdSuccess'))
      }
    },
  }
}
const parseList = (s: string) => s.split(/[,，\n]+/).map(v => v.trim()).filter(Boolean)
async function editKey(row?: TeamAPIKey) {
  if (loadingGroups.value) return
  const target = id.value
  loadingGroups.value = true
  try {
    const groups = await userGroupsAPI.getAvailable()
    if (id.value !== target || controller.signal.aborted || pane.value !== 'keys') return
    // 折叠的文本框仍可能被密码管理器当作用户名填写，只有启用 IP 限制时才挂载和读取名单。
    const ipEnabled = !!(row?.ip_whitelist?.length || row?.ip_blacklist?.length)
    const ipField = { advanced: true, type: 'textarea', when: { field: 'restrictIp', value: true } } as const
    action.value = { title: row ? tr('editKey') : tr('newKey'), verify: !row, submitLabel: row ? t('common.save') : tr('newKey'), fields: [
      { id: 'name', label: t('common.name'), required: true, wide: true, initial: row?.name, maxLength: 100 },
      { id: 'group', label: tr('availableGroup'), type: 'group', required: true, wide: true, initial: row?.group_id ?? '',
        placeholder: t('keys.selectGroup'), groups: groups.filter(group => group.subscription_type !== 'subscription'), currentGroup: row?.group },
      { ...amountField('quota', tr('quota'), row?.quota || undefined), wide: true, placeholder: t('teams.common.unlimited') },
      { ...amountField('rate5h', tr('limit5h'), row?.rate_limit_5h || undefined), advanced: true, placeholder: t('teams.common.unlimited') },
      { ...amountField('rate1d', tr('limit1d'), row?.rate_limit_1d || undefined), advanced: true, placeholder: t('teams.common.unlimited') },
      { ...amountField('rate7d', tr('limit7d'), row?.rate_limit_7d || undefined), advanced: true, placeholder: t('teams.common.unlimited') },
      { id: 'restrictIp', advanced: true, type: 'checkbox', label: t('keys.ipRestriction'), initial: ipEnabled },
      { ...ipField, id: 'allow', label: tr('keyAddress'), initial: row?.ip_whitelist?.join('\n'), placeholder: t('keys.ipWhitelistPlaceholder') },
      { ...ipField, id: 'deny', label: tr('keyDenied'), initial: row?.ip_blacklist?.join('\n'), placeholder: t('keys.ipBlacklistPlaceholder') },
    ], submit: async form => {
      const payload: CreateApiKeyRequest = { name: str(form, 'name'), group_id: num(form, 'group'), quota: num(form, 'quota'),
        ip_whitelist: form.restrictIp ? parseList(str(form, 'allow')) : [],
        ip_blacklist: form.restrictIp ? parseList(str(form, 'deny')) : [],
        rate_limit_5h: num(form, 'rate5h'), rate_limit_1d: num(form, 'rate1d'), rate_limit_7d: num(form, 'rate7d') }
      if (row) {
        await teamsAPI.updateTeamAPIKey(target, row.id, payload)
        app.showSuccess(t('teams.keys.updated'))
      }
      else {
        const key = await teamsAPI.createTeamAPIKey(target, { ...payload, verification: verification(form) })
        if (id.value === target) revealed.value = { title: tr('keySecretTitle'), value: key.key }
      }
    } }
  } catch (e) {
    if (id.value === target) app.showError(teamErrorText(e, t))
  } finally {
    if (id.value === target) loadingGroups.value = false
  }
}
function rotate(row: TeamAPIKey) {
  const target = id.value
  action.value = { title: tr('rotate'), message: t('teams.keys.regenerateHint', { name: row.name }), verify: true, submitLabel: tr('rotate'), danger: true, submit: async form => {
    const key = await teamsAPI.updateTeamAPIKey(target, row.id, { regenerate_key: true, verification: verification(form) })
    if (id.value === target) revealed.value = { title: tr('keySecretTitle'), value: key.key }
  } }
}

function selectMemberAction(row: TeamMember, act: string) {
  const target = id.value
  if (act === 'transfer') ownership(row)
  if (act === 'resetQuota') confirm(act, () => teamsAPI.resetMemberQuota(target, row.user_id), teamMemberName(row))
  if (act === 'status') {
    const active = row.status === 'active'
    confirm(active ? 'suspend' : 'resume', () => teamsAPI.updateMember(target, row.user_id, { status: active ? 'suspended' : 'active' }), teamMemberName(row))
  }
  if (act === 'remove') confirm(act, () => teamsAPI.removeMember(target, row.user_id), teamMemberName(row))
}
function selectKeyAction(row: TeamAPIKey, act: string) {
  const target = id.value
  if (act === 'rotate') rotate(row)
  if (act === 'status') {
    const active = row.status === 'active'
    confirm(active ? 'suspend' : 'resume', () => teamsAPI.updateTeamAPIKey(target, row.id, { status: active ? 'inactive' : 'active' }), row.name)
  }
  if (act === 'revoke') confirm(act, () => teamsAPI.deleteTeamAPIKey(target, row.id), t('teams.keys.deleteConfirmMessage', { name: row.name }))
}
</script>

<template>
  <AppLayout>
    <div class="teams-page">
      <header class="team-header">
        <div v-if="team" class="team-header-identity">
          <div class="team-heading-line">
            <span class="team-mark"><TeamOutlined aria-hidden="true" /></span>
            <h2>{{ team.name }}</h2>
            <AntTag class="team-tag" color="blue">{{ t('teams.roles.' + team.my_role) }}</AntTag>
            <AntTag v-if="team.status === 'disabled'" class="team-tag" color="warning">{{ t('teams.status.disabled') }}</AntTag>
          </div>
          <p v-if="team.description" class="team-description">{{ team.description }}</p>
        </div>
        <div class="team-actions">
          <AntSelect v-if="team && teamOptions.length" class="team-switch" :options="teamOptions"
            :placeholder="t('teams.workspace.switchTeam')" :aria-label="t('teams.workspace.switchTeam')"
            show-search option-filter-prop="label" :dropdown-match-select-width="240" @change="switchTeam">
            <template #suffixIcon><SwapOutlined aria-hidden="true" /></template>
          </AntSelect>
          <RouterLink :to="{ name: 'Teams' }" custom v-slot="{ href, navigate }">
            <AntButton :href="href" @click="navigate">
              <template #icon><ArrowLeftOutlined aria-hidden="true" /></template>{{ t('teams.workspace.backToList') }}
            </AntButton>
          </RouterLink>
        </div>
      </header>

      <TeamTableEmpty v-if="!team" class="team-surface" :description="t('teams.empty.title')"
        :failed="failed" :loading="loading" @retry="revision++" />

      <div v-else :key="team.id" class="team-section-stack">
        <TeamTabs :items="tabs" :active="pane" @select="pickTab" />
        <TeamKeysPanel v-if="pane === 'keys'" :team-id="team.id" :actor-id="auth.user?.id"
          :can-create="canCreateKey" :enabled="enabled" :revision="revision" :opening="loadingGroups"
          @create="editKey()" @edit="editKey" @action="selectKeyAction"
          @reveal="revealed = { title: tr('keySecretTitle'), value: $event }" />
        <TeamMembersPanel v-else-if="pane === 'members'" :team-id="team.id" :actor-id="auth.user?.id"
          :owner="isOwner" :manager="manager" :revision="revision" :member-count="team.member_count" :max-members="team.max_members"
          :can-invite="manager && enabled" @invite="invite" @records="showInvitationRecords"
          @leave="leave" @edit="editMember" @action="selectMemberAction" />
        <TeamUsagePanel v-else-if="pane === 'usage'" :team-id="team.id" :manager="manager" :revision="revision" />
        <TeamWalletPanel v-else-if="pane === 'wallet'" :team="team" :manager="manager" :owner="isOwner" :revision="revision"
          :refreshing="loading" @refresh="revision++" @deposit="wallet(false)" @withdraw="wallet(true)" @edit="editTeam(true)" />
        <TeamSettingsPanel v-else-if="manager" :team="team" :owner="isOwner" @edit="editTeam()" @dissolve="ownership()" />
      </div>
    </div>

    <AntDrawer v-if="team && invitationRecordsOpen" open :title="tr('invitationRecords')" width="min(100%, 880px)"
      root-class-name="team-drawer" :closable="!action && !revealed" :keyboard="!action && !revealed"
      :mask-closable="!action && !revealed" @close="!action && !revealed && pickTab('members')">
      <TeamInvitationsPanel :team-id="team.id" :revision="revision" :enabled="enabled"
        @invite="invite" @revoke="revokeInvitation" />
    </AntDrawer>
    <TeamActionDialog v-if="action" :action="action" :z-index="1050" lock-mask @close="action = undefined" @completed="completed" />
    <AntDrawer v-if="revealed && !action" open :title="revealed.title" width="min(100%, 520px)"
      :z-index="1050" root-class-name="team-drawer" @close="revealed = undefined">
      <div class="team-secret">
        <AntAlert v-if="revealed.invite" type="info" show-icon :message="tr('inviteLinkSave')" />
        <code>{{ revealed.value }}</code>
        <AntButton type="primary" @click="copyToClipboard(revealed.value)">
          <template #icon><CopyOutlined aria-hidden="true" /></template>{{ tr('copy') }}
        </AntButton>
      </div>
    </AntDrawer>
  </AppLayout>
</template>
