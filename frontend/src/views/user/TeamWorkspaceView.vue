<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import TeamActionDialog, { type TeamAction, type TeamField, type TeamForm } from '@/components/team/TeamActionDialog.vue'
import TeamInvitationsPanel from '@/components/team/TeamInvitationsPanel.vue'
import TeamKeysPanel from '@/components/team/TeamKeysPanel.vue'
import TeamMembersPanel from '@/components/team/TeamMembersPanel.vue'
import TeamTabs from '@/components/team/TeamTabs.vue'
import TeamUsagePanel from '@/components/team/TeamUsagePanel.vue'
import TeamWalletPanel from '@/components/team/TeamWalletPanel.vue'
import Icon from '@/components/icons/Icon.vue'
import { teamsAPI } from '@/api/teams'
import { userGroupsAPI } from '@/api/groups'
import { useAuthStore } from '@/stores'
import { useClipboard } from '@/composables/useClipboard'
import type { CreateApiKeyRequest } from '@/types'
import type { TeamDetail, TeamInvitation, TeamMember, TeamAPIKey, UpdateTeamMemberRequest } from '@/types/teams'
import { teamErrorText, teamMemberName } from '@/utils/teamFormat'

const route = useRoute(), router = useRouter(), auth = useAuthStore()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const tr = (key: string) => t('teams.ui.' + key)
const id = computed(() => Number(route.params.id))
const team = shallowRef<TeamDetail>()
const action = shallowRef<TeamAction>()
const revealed = shallowRef<{ title: string; value: string }>()
const pane = shallowRef('keys')
const error = shallowRef('')
const revision = shallowRef(0)
const isOwner = computed(() => team.value?.my_role === 'owner')
const manager = computed(() => isOwner.value || team.value?.my_role === 'admin')
const canCreateKey = computed(() => team.value?.status === 'active' && (manager.value || team.value.allow_member_key_creation))
const tabs = computed(() => manager.value
  ? ['keys', 'members', 'invitations', 'usage', 'wallet', 'settings']
  : ['keys', 'members', 'usage', 'wallet'])

const money = (amount?: number | null) => amount == null ? '—' : '$' + Number(amount).toLocaleString(locale.value, { maximumFractionDigits: 6, minimumFractionDigits: 2 })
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
  pane.value = 'keys'
}, { flush: 'sync' })
watch([id, revision], async ([target], _, onCleanup) => {
  error.value = ''
  if (!Number.isSafeInteger(target) || target <= 0) {
    error.value = t('teams.states.loadFailed')
    return
  }
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const current = await teamsAPI.getTeamDetail(target, controller.signal)
    if (controller.signal.aborted) return
    team.value = current
    if (!tabs.value.includes(pane.value)) pane.value = 'keys'
  } catch (e) {
    if (!controller.signal.aborted) {
      team.value = undefined
      error.value = teamErrorText(e, t)
    }
  }
}, { immediate: true })

function completed() { action.value = undefined; revision.value++ }
function confirm(key: string, run: () => Promise<unknown>, name?: string) {
  action.value = { title: tr(key), submitLabel: tr(key), danger: key === 'remove' || key === 'revoke' || key === 'leave', message: name || tr('confirmMutation'), submit: async () => { await run() } }
}

function leave() {
  const target = id.value
  confirm('leave', async () => { await teamsAPI.leaveTeam(target); await router.push('/teams') })
}

function revokeInvitation(row: TeamInvitation) {
  const target = id.value
  confirm('revoke', () => teamsAPI.revokeInvitation(target, row.id))
}

function wallet(out: boolean) {
  const target = id.value
  const refId = crypto.randomUUID()
  action.value = {
    title: tr(out ? 'withdraw' : 'deposit'),
    submitLabel: tr(out ? 'withdrawShort' : 'depositShort'),
    verify: out,
    message: t('teams.ui.availableBalance', { value: money(out ? team.value?.balance : auth.user?.balance) }),
    fields: [
    { ...amountField('amount', tr('transferAmount')), wide: true, placeholder: '0.00', required: true, min: 0.00000001 },
    { id: 'note', label: tr('noteOptional'), wide: true, maxLength: 500 },
  ], submit: async form => {
    const payload = { amount: num(form, 'amount'), note: str(form, 'note'), ref_id: refId }
    if (out) await teamsAPI.withdrawFromTeam(target, { ...payload, verification: verification(form) })
    else await teamsAPI.depositToTeam(target, payload)
    void auth.refreshUser().catch(() => {})
  } }
}
function editTeam() {
  if (!team.value) return
  const current = team.value
  action.value = { title: tr('settings'), submitLabel: t('common.save'), fields: [
    { id: 'name', label: label('name'), initial: current.name, required: true, wide: true, maxLength: 100 },
    { id: 'description', label: label('description'), initial: current.description, type: 'textarea', maxLength: 1000 },
    { ...amountField('daily', tr('dailyBudget')), initial: current.daily_limit_usd ?? '', placeholder: t('teams.common.unlimited') },
    { ...amountField('monthly', tr('monthlyBudget')), initial: current.monthly_limit_usd ?? '', placeholder: t('teams.common.unlimited') },
    { id: 'max_members', advanced: true, label: label('maxMembers'), type: 'number', initial: current.max_members, min: current.member_count, max: 10000, required: true },
    { id: 'max_api_keys', advanced: true, label: label('maxApiKeys'), type: 'number', initial: current.max_api_keys, min: 1, max: 10000, required: true },
    { id: 'member_keys', advanced: true, label: label('allowMemberKeyCreation'), type: 'checkbox', initial: current.allow_member_key_creation },
  ], submit: async form => {
    await teamsAPI.updateTeam(current.id, { name: str(form, 'name'), description: str(form, 'description'),
      daily_limit_usd: str(form, 'daily') ? num(form, 'daily') : undefined, clear_daily_limit: !str(form, 'daily'),
      monthly_limit_usd: str(form, 'monthly') ? num(form, 'monthly') : undefined, clear_monthly_limit: !str(form, 'monthly'),
      max_members: num(form, 'max_members'), max_api_keys: num(form, 'max_api_keys'), allow_member_key_creation: !!form.member_keys })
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
  action.value = { title: tr(row ? 'transfer' : 'dissolve'), message: row ? teamMemberName(row) : tr('confirmMutation'), danger: true, verify: true, submitLabel: tr(row ? 'transfer' : 'dissolve'),
    submit: async form => {
      if (row) await teamsAPI.transferOwnership(target, { target_user_id: row.user_id, verification: verification(form) })
      else { await teamsAPI.dissolveTeam(target, { verification: verification(form) }); await router.push('/teams') }
    } }
}
function invite() {
  const target = id.value
  action.value = {
    title: tr('newInvite'),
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
      if (id.value === target && !direct && result.token) revealed.value = { title: tr('inviteLink'), value: location.origin + '/teams/invite#' + result.token }
    },
  }
}
const parseList = (s: string) => s.split(/[,，\n]+/).map(v => v.trim()).filter(Boolean)
async function editKey(row?: TeamAPIKey) {
  const target = id.value
  try {
    const groups = await userGroupsAPI.getAvailable()
    if (id.value !== target) return
    // 折叠的文本框仍可能被密码管理器当作用户名填写，只有启用 IP 限制时才挂载和读取名单。
    const ipEnabled = !!(row?.ip_whitelist?.length || row?.ip_blacklist?.length)
    const ipField = { advanced: true, type: 'textarea', when: { field: 'restrictIp', value: true } } as const
    action.value = { title: row ? tr('editKey') : tr('newKey'), verify: !row, submitLabel: row ? t('common.save') : tr('newKey'), fields: [
      { id: 'name', label: t('common.name'), required: true, initial: row?.name, maxLength: 100 },
      { id: 'group', label: tr('availableGroup'), type: 'select', required: true, initial: row?.group_id ?? '',
        choices: [{ value: '', label: '—' }, ...groups.filter(group => group.subscription_type !== 'subscription').map(group => ({ value: group.id, label: group.name }))] },
      { ...amountField('quota', tr('quota'), row?.quota || undefined), advanced: true, placeholder: t('teams.common.unlimited') },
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
      if (row) await teamsAPI.updateTeamAPIKey(target, row.id, payload)
      else {
        const key = await teamsAPI.createTeamAPIKey(target, { ...payload, verification: verification(form) })
        if (id.value === target) revealed.value = { title: tr('keySecretTitle'), value: key.key }
      }
    } }
  } catch (e) { error.value = teamErrorText(e, t) }
}
function rotate(row: TeamAPIKey) {
  const target = id.value
  action.value = { title: tr('rotate'), message: row.name, verify: true, submitLabel: tr('rotate'), danger: true, submit: async form => {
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
  if (act === 'revoke') confirm(act, () => teamsAPI.deleteTeamAPIKey(target, row.id), row.name)
}
</script>

<template>
  <AppLayout>
    <div class="min-w-0 space-y-4">
      <div v-if="team" class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
        <RouterLink to="/teams" :aria-label="tr('backToTeams')" :title="tr('backToTeams')"
          class="btn btn-secondary btn-sm shrink-0 gap-1 px-2.5">
          <Icon name="chevronLeft" size="sm" />
          {{ t('common.back') }}
        </RouterLink>
        <h2 class="min-w-0 break-all text-lg font-semibold tracking-tight">{{ team.name }}</h2>
      </div>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
      <p v-else-if="!team" role="status" class="text-sm text-gray-500 dark:text-dark-300">{{ t('common.loading') }}</p>

      <template v-if="team">
        <TeamTabs :items="tabs" :active="pane" @select="pane = $event" />
        <TeamKeysPanel v-if="pane === 'keys'" :team-id="team.id" :actor-id="auth.user?.id" :can-create="canCreateKey"
          :enabled="team.status === 'active'" :revision="revision" @create="editKey()" @edit="editKey" @action="selectKeyAction"
          @reveal="revealed = { title: tr('keySecretTitle'), value: $event }" />
        <TeamMembersPanel v-else-if="pane === 'members'" :team-id="team.id" :owner="isOwner" :manager="manager" :revision="revision"
          @leave="leave" @edit="editMember" @action="selectMemberAction" />
        <TeamInvitationsPanel v-else-if="pane === 'invitations' && manager" :team-id="team.id" :revision="revision"
          @invite="invite" @revoke="revokeInvitation" />
        <TeamUsagePanel v-else-if="pane === 'usage'" :team-id="team.id" :manager="manager" :revision="revision" />
        <TeamWalletPanel v-else-if="pane === 'wallet'" :team="team" :manager="manager" :owner="isOwner" :revision="revision"
          @deposit="wallet(false)" @withdraw="wallet(true)" />

        <section v-else-if="manager" class="card divide-y divide-gray-100 px-4 dark:divide-dark-700">
          <div class="flex flex-wrap items-center justify-between gap-3 py-4">
            <div class="min-w-0">
              <h3 class="text-sm font-semibold">{{ t('teams.fields.name') }}</h3>
              <p class="mt-1 break-words text-sm text-gray-500 dark:text-dark-300">{{ team.name }}</p>
              <p v-if="team.description" class="mt-1 break-words text-sm text-gray-500 dark:text-dark-300">{{ team.description }}</p>
            </div>
            <button type="button" class="btn btn-secondary" @click="editTeam">{{ t('common.edit') }}</button>
          </div>
          <div v-if="isOwner" class="flex flex-wrap items-center justify-between gap-3 py-4">
            <h3 class="text-sm font-semibold">{{ tr('dissolve') }}</h3>
            <button type="button" class="btn btn-ghost text-red-600 dark:text-red-400" @click="ownership()">{{ tr('dissolve') }}</button>
          </div>
        </section>
      </template>

      <TeamActionDialog v-if="action" :action="action" @close="action = undefined" @completed="completed" />
      <BaseDialog v-if="revealed && !action" show :title="revealed.title" @close="revealed = undefined">
        <code class="block select-all break-all rounded-lg bg-gray-100 p-3 dark:bg-dark-700">{{ revealed.value }}</code>
        <template #footer><button type="button" class="btn btn-primary" @click="copyToClipboard(revealed.value)">{{ tr('copy') }}</button></template>
      </BaseDialog>
    </div>
  </AppLayout>
</template>
