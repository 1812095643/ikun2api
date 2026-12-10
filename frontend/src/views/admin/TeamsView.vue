<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import TeamActionDialog, { type TeamAction } from '@/components/team/TeamActionDialog.vue'
import TeamRecords from '@/components/team/TeamRecords.vue'
import TeamRowActions from '@/components/team/TeamRowActions.vue'
import TeamTabs from '@/components/team/TeamTabs.vue'
import Icon from '@/components/icons/Icon.vue'
import { useStepUp } from '@/composables/useStepUp'
import { adminTeamsAPI as api } from '@/api/admin/teams'
import type { AdminTeamUsageLog, TeamAdminDetail, TeamAdminListItem, TeamMember, TeamStatus, TeamUsageSummary, TeamWalletLedgerEntry } from '@/types/teams'
import { teamErrorText } from '@/utils/teamFormat'

const { t, locale } = useI18n()
const tr = (key: string) => t('teams.ui.' + key)
const stepUp = useStepUp()
const items = shallowRef<TeamAdminListItem[]>([])
const detail = shallowRef<TeamAdminDetail>()
const action = shallowRef<TeamAction>()
const ledger = shallowRef<TeamWalletLedgerEntry[]>([])
const usage = shallowRef<AdminTeamUsageLog[]>([])
const summary = shallowRef<TeamUsageSummary>()
const pane = shallowRef('members')
const search = shallowRef('')
const status = shallowRef<'' | TeamStatus>('')
const page = shallowRef(1), pages = shallowRef(1)
const recordPage = shallowRef(1), recordPages = shallowRef(1)
const pending = shallowRef(false)
const error = shallowRef('')
const detailError = shallowRef('')
const money = (value: number) => '$' + Number(value).toLocaleString(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 6 })
const time = (value: string) => new Date(value).toLocaleString(locale.value)
let detailSeq = 0
async function load() {
  pending.value = true
  error.value = ''
  try {
    const res = await api.list({ search: search.value.trim(), status: status.value, page: page.value, page_size: 20 })
    items.value = res.items; pages.value = res.pages
  } catch (e) { error.value = teamErrorText(e, t) }
  finally { pending.value = false }
}
async function view(id: number, tab = 'members', p = 1) {
  const seq = ++detailSeq
  detailError.value = ''
  recordPage.value = p
  pane.value = tab
  try {
    const team = await api.getById(id)
    if (seq !== detailSeq) return
    detail.value = team
    const params = { page: p, page_size: 20 }
    if (tab === 'wallet') {
      const res = await api.listLedger(id, params)
      if (seq === detailSeq) { ledger.value = res.items; recordPages.value = res.pages }
    } else if (tab === 'usage') {
      const [res, totals] = await Promise.all([api.listUsage(id, params), api.getUsageSummary(id)])
      if (seq === detailSeq) { usage.value = res.items; summary.value = totals; recordPages.value = res.pages }
    } else recordPages.value = 1
  } catch (e) { if (seq === detailSeq) detailError.value = teamErrorText(e, t) }
}
function close() {
  ++detailSeq
  detail.value = undefined; summary.value = undefined; ledger.value = []; usage.value = []
}
function edit(row: TeamAdminDetail) {
  const team = row.team
  action.value = { title: tr('settings'), submitLabel: t('common.save'), fields: [
    { id: 'name', label: t('teams.fields.name'), initial: team.name, required: true, wide: true, maxLength: 100 },
    { id: 'description', label: t('teams.fields.description'), initial: team.description, type: 'textarea' },
    { id: 'members', advanced: true, label: t('teams.fields.maxMembers'), type: 'number', min: 1, max: 10000, initial: team.max_members, required: true },
    { id: 'keys', advanced: true, label: t('teams.fields.maxApiKeys'), type: 'number', min: 1, max: 10000, initial: team.max_api_keys, required: true },
    { id: 'daily', label: tr('dailyBudget'), unit: 'USD', type: 'number', min: 0, step: '0.00000001', initial: team.daily_limit_usd ?? '', placeholder: t('teams.common.unlimited') },
    { id: 'monthly', label: tr('monthlyBudget'), unit: 'USD', type: 'number', min: 0, step: '0.00000001', initial: team.monthly_limit_usd ?? '', placeholder: t('teams.common.unlimited') },
    { id: 'allowed', advanced: true, label: t('teams.fields.allowMemberKeyCreation'), type: 'checkbox', initial: team.allow_member_key_creation },
  ], submit: async form => { await stepUp.run(() => api.update(team.id, {
    name: String(form.name), description: String(form.description), max_members: Number(form.members), max_api_keys: Number(form.keys), allow_member_key_creation: !!form.allowed,
    daily_limit_usd: form.daily === '' ? undefined : Number(form.daily), clear_daily_limit: form.daily === '',
    monthly_limit_usd: form.monthly === '' ? undefined : Number(form.monthly), clear_monthly_limit: form.monthly === '',
  })) } }
}
function adjust(row: TeamAdminDetail) {
  const refId = crypto.randomUUID()
  action.value = { title: tr('setBalance'), message: t('teams.ui.availableBalance', { value: money(row.team.balance) }), submitLabel: t('common.save'), fields: [
    { id: 'amount', label: tr('transferAmount'), unit: 'USD', type: 'number', step: '0.00000001', required: true, wide: true },
    { id: 'note', label: tr('note'), required: true, wide: true, maxLength: 500 },
  ], submit: async form => { await stepUp.run(() => api.adjustBalance(row.team.id, { amount: Number(form.amount), note: String(form.note), ref_id: refId })) } }
}
function member(row: TeamAdminDetail, entry: TeamMember) {
  action.value = { title: tr('remove'), message: entry.username, danger: true, submit: async () => {
    await stepUp.run(() => api.removeMember(row.team.id, entry.user_id))
  } }
}
function toggle(row: TeamAdminDetail) {
  const next = row.team.status === 'active' ? 'disabled' : 'active'
  action.value = { title: tr(next === 'disabled' ? 'suspend' : 'resume'), message: row.team.name, danger: true,
    submit: async () => { await stepUp.run(() => api.setStatus(row.team.id, next)) } }
}
function dissolve(row: TeamAdminDetail) {
  action.value = { title: tr('dissolve'), message: row.team.name, danger: true, submit: async () => {
    await stepUp.run(() => api.dissolve(row.team.id)); close()
  } }
}
function complete() { action.value = undefined; void load(); if (detail.value) void view(detail.value.team.id, pane.value, recordPage.value) }
function goto(p: number) { page.value = p; void load() }
onMounted(load)
</script>

<template>
  <AppLayout>
    <div class="mx-auto max-w-6xl space-y-4">
      <template v-if="!detail">
        <h2 class="text-xl font-semibold">{{ t('admin.teams.title') }}</h2>
        <form class="flex flex-wrap gap-2" @submit.prevent="goto(1)">
          <input v-model="search" :aria-label="t('common.search')" :placeholder="t('common.search')" class="input max-w-72" />
          <select v-model="status" :aria-label="t('teams.fields.status')" class="input w-auto">
            <option value="">{{ t('common.all') }}</option><option value="active">{{ t('teams.status.active') }}</option><option value="disabled">{{ t('teams.status.disabled') }}</option>
          </select>
          <button type="submit" class="btn btn-secondary">{{ tr('filter') }}</button>
        </form>
        <p v-if="error || detailError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error || detailError }}</p>
        <div class="overflow-hidden rounded-xl border border-gray-200 dark:border-dark-700">
          <div class="grid grid-cols-[minmax(0,2fr)_1fr_1fr_auto] items-center gap-3 bg-gray-50 px-4 py-2.5 text-xs font-medium text-gray-500 dark:bg-dark-800 dark:text-dark-300 max-sm:grid-cols-[minmax(0,1fr)_auto]">
            <span>{{ t('teams.fields.name') }}</span><span class="max-sm:hidden">{{ tr('members') }}</span><span class="max-sm:hidden">{{ t('teams.cards.balance') }}</span>
            <span class="text-right">{{ t('admin.settings.menuTree.actions') }}</span>
          </div>
          <div v-for="row in items" :key="row.id" class="grid grid-cols-[minmax(0,2fr)_1fr_1fr_auto] items-center gap-3 border-t border-gray-100 px-4 py-3 text-sm dark:border-dark-700 max-sm:grid-cols-[minmax(0,1fr)_auto]">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5"><span class="break-words font-semibold">{{ row.name }}</span><span v-if="row.status !== 'active'" class="badge badge-gray">{{ t('teams.status.' + row.status) }}</span></div>
              <p class="mt-0.5 truncate text-xs text-gray-500 dark:text-dark-300">{{ row.owner_username || row.owner_email || '#' + row.owner_user_id }}</p>
            </div>
            <span class="tabular-nums max-sm:hidden">{{ row.member_count }}</span>
            <span class="tabular-nums max-sm:hidden">{{ money(row.balance) }}</span>
            <button type="button" class="btn btn-secondary btn-sm" @click="view(row.id)">{{ tr('inspect') }}</button>
          </div>
          <p v-if="!items.length && !pending" class="px-4 py-4 text-sm text-gray-500">{{ tr('noRows') }}</p>
        </div>
        <div v-if="pages > 1" class="flex items-center justify-end gap-2 text-sm tabular-nums">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="page <= 1" @click="goto(page - 1)">‹</button>{{ page }} / {{ pages }}
          <button type="button" class="btn btn-secondary btn-sm" :disabled="page >= pages" @click="goto(page + 1)">›</button>
        </div>
      </template>
      <template v-else>
        <button type="button" class="inline-flex items-center gap-1.5 text-sm text-gray-500 hover:text-primary-600 dark:text-dark-300" @click="close">
          <Icon name="chevronRight" size="xs" class="rotate-180" />{{ tr('backToTeams') }}
        </button>
        <header class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 class="break-words text-2xl font-semibold">{{ detail.team.name }}</h2>
            <p class="mt-1 text-sm tabular-nums text-gray-500 dark:text-dark-300">{{ t('teams.cards.balance') }} <strong class="text-gray-800 dark:text-dark-100">{{ money(detail.team.balance) }}</strong></p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn btn-secondary btn-sm" @click="edit(detail)">{{ tr('settings') }}</button>
            <button type="button" class="btn btn-primary btn-sm" @click="adjust(detail)">{{ tr('setBalance') }}</button>
            <TeamRowActions :items="[{ id: 'status', label: tr(detail.team.status === 'active' ? 'suspend' : 'resume') }, { id: 'dissolve', label: tr('dissolve'), danger: true }]"
              @select="$event === 'status' ? toggle(detail) : dissolve(detail)" />
          </div>
        </header>
        <TeamTabs :items="['members', 'wallet', 'usage']" :active="pane" @select="view(detail.team.id, $event)" />
        <p v-if="detailError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ detailError }}</p>
        <div v-if="pane === 'members'" class="divide-y divide-gray-100 border-y border-gray-200 dark:divide-dark-800 dark:border-dark-700">
          <div v-for="entry in detail.members" :key="entry.id" class="flex items-center justify-between gap-2 py-3 text-sm">
            <div class="min-w-0">
              <span class="break-words font-medium">{{ entry.username || entry.email || '#' + entry.user_id }}</span>
              <span class="badge badge-gray ml-2">{{ t('teams.roles.' + entry.role) }}</span>
              <p class="mt-1 text-xs tabular-nums text-gray-500 dark:text-dark-300">{{ money(entry.quota_used || 0) }}</p>
            </div>
            <button v-if="entry.role !== 'owner'" type="button" class="btn btn-ghost btn-sm text-red-600 dark:text-red-400" @click="member(detail, entry)">{{ tr('remove') }}</button>
          </div>
        </div>
        <TeamRecords v-else-if="pane === 'wallet'" :headings="[tr('date'), tr('amount'), t('teams.cards.balance'), tr('note')]" :numeric="[1, 2]"
          :rows="ledger.map(row => [time(row.created_at), money(row.amount), money(row.team_balance_after), row.note || '—'])" />
        <div v-else class="space-y-2">
          <p v-if="summary" class="text-sm tabular-nums">{{ tr('usageRequests') }} {{ summary.requests }} · {{ tr('spend') }} {{ money(summary.actual_cost) }}</p>
          <TeamRecords :headings="[tr('date'), t('usage.model'), tr('spend')]" :numeric="[2]" :rows="usage.map(row => [time(row.created_at), row.model, money(row.actual_cost)])" />
        </div>
        <div v-if="recordPages > 1 && pane !== 'members'" class="flex items-center justify-end gap-2 text-sm tabular-nums">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="recordPage <= 1" @click="view(detail.team.id, pane, recordPage - 1)">‹</button>
          {{ recordPage }} / {{ recordPages }}
          <button type="button" class="btn btn-secondary btn-sm" :disabled="recordPage >= recordPages" @click="view(detail.team.id, pane, recordPage + 1)">›</button>
        </div>
      </template>
      <TeamActionDialog v-if="action" :action="action" :z-index="55" @close="action = undefined" @completed="complete" />
      <TotpStepUpDialog :controller="stepUp" />
    </div>
  </AppLayout>
</template>
