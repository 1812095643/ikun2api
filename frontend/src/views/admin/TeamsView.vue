<script setup lang="ts">
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined, SearchOutlined, SettingOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import AdminTeamDetailDrawer from '@/components/admin/team/AdminTeamDetailDrawer.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import TeamActionDialog, { type TeamAction } from '@/components/team/TeamActionDialog.vue'
import TeamPagination from '@/components/team/TeamPagination.vue'
import TeamTableEmpty from '@/components/team/TeamTableEmpty.vue'
import { useStepUp } from '@/composables/useStepUp'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import { adminTeamsAPI as api } from '@/api/admin/teams'
import { useAppStore } from '@/stores/app'
import type { Team, TeamAdminListItem, TeamMember, TeamStatus, UpdateTeamRequest } from '@/types/teams'
import { newBusinessOperationKey } from '@/utils/business'
import { extractTeamErrorMessage, formatAdminTeamUsd, teamMemberName } from '@/utils/teamFormat'
import '@/styles/teams-page.css'

const { t } = useI18n()
const tr = (key: string) => t('admin.teams.' + key)
const app = useAppStore()
const stepUp = useStepUp()
const openedTeam = shallowRef<TeamAdminListItem>()
const action = shallowRef<TeamAction>()
const detailRevision = shallowRef(0)
const search = shallowRef('')
const searchTerm = shallowRef('')
const status = shallowRef<'' | TeamStatus>('')
const { page, pageSize, total, rows, pending, error, setPageSize, refresh } = useTeamPagedTable(
  (page, pageSize, signal) => api.list({ search: searchTerm.value, status: status.value, page, page_size: pageSize }, signal),
  () => searchTerm.value,
)

const statusOptions = computed(() => [
  { value: '', label: tr('filters.allStatus') },
  { value: 'active', label: tr('status.active') },
  { value: 'disabled', label: tr('status.disabled') },
])
const columns = computed<Column[]>(() => [
  { key: 'name', label: tr('columns.team') },
  { key: 'owner', label: tr('columns.owner'), width: 232 },
  { key: 'member_count', label: tr('columns.members'), width: 84, align: 'center' },
  { key: 'api_key_count', label: tr('columns.keys'), width: 84, align: 'center' },
  { key: 'balance', label: tr('columns.balance'), width: 154, align: 'right' },
  { key: 'status', label: tr('columns.status'), width: 86, align: 'center' },
  { key: 'actions', label: t('common.actions'), width: 152, align: 'center' },
])

function applySearch() {
  const term = search.value.trim().replace(/^#(?=\d+$)/, '')
  if (term === searchTerm.value) return
  page.value = 1
  searchTerm.value = term
}

watch(search, (_, __, onCleanup) => {
  const timer = setTimeout(applySearch, 260)
  onCleanup(() => clearTimeout(timer))
})
watch(status, () => {
  page.value = 1
  applySearch()
  refresh()
})
onScopeDispose(() => stepUp.onCancel())

function reload() {
  applySearch()
  refresh()
}

function edit(team: Team) {
  action.value = {
    title: `${tr('actions.configure')} · ${team.name}`,
    submitLabel: t('common.save'),
    fields: [
      { id: 'name', label: tr('fields.name'), initial: team.name, required: true, wide: true, maxLength: 100 },
      { id: 'description', label: tr('fields.description'), initial: team.description, type: 'textarea', maxLength: 1000 },
      { id: 'members', label: tr('fields.maxMembers'), type: 'number', min: 1, max: 10000, initial: team.max_members, required: true },
      { id: 'keys', label: tr('fields.maxApiKeys'), type: 'number', min: 1, max: 10000, initial: team.max_api_keys, required: true },
      { id: 'daily', label: t('teams.ui.dailyBudget'), unit: 'USD', type: 'number', min: 0, step: '0.00000001', initial: team.daily_limit_usd ?? '', placeholder: tr('fields.noLimitPlaceholder') },
      { id: 'monthly', label: t('teams.ui.monthlyBudget'), unit: 'USD', type: 'number', min: 0, step: '0.00000001', initial: team.monthly_limit_usd ?? '', placeholder: tr('fields.noLimitPlaceholder') },
      { id: 'allowed', label: tr('fields.allowMemberKeyCreation'), type: 'checkbox', initial: team.allow_member_key_creation },
    ],
    submit: async form => {
      const payload: UpdateTeamRequest = {}
      const name = String(form.name).trim()
      const description = String(form.description).trim()
      const maxMembers = Number(form.members)
      const maxKeys = Number(form.keys)
      const allowMemberKeyCreation = Boolean(form.allowed)
      const daily = form.daily === '' ? null : Number(form.daily)
      const monthly = form.monthly === '' ? null : Number(form.monthly)
      // 只提交改过的字段，保留其他管理员在列表加载后修改的配置。
      if (name !== team.name) payload.name = name
      if (description !== team.description) payload.description = description
      if (maxMembers !== team.max_members) payload.max_members = maxMembers
      if (maxKeys !== team.max_api_keys) payload.max_api_keys = maxKeys
      if (allowMemberKeyCreation !== team.allow_member_key_creation) payload.allow_member_key_creation = allowMemberKeyCreation
      if (daily !== (team.daily_limit_usd ?? null)) {
        if (daily === null) payload.clear_daily_limit = true
        else payload.daily_limit_usd = daily
      }
      if (monthly !== (team.monthly_limit_usd ?? null)) {
        if (monthly === null) payload.clear_monthly_limit = true
        else payload.monthly_limit_usd = monthly
      }
      if (!Object.keys(payload).length) return
      await stepUp.run(() => api.update(team.id, payload))
      app.showSuccess(tr('messages.settingsSaved'))
    },
  }
}

function adjust(team: Team) {
  // 同一笔调账在二次验证或网络重试时沿用参考号，防止重复入账。
  const refId = newBusinessOperationKey()
  const amount = formatAdminTeamUsd(team.balance)
  const frozen = team.frozen_balance > 0 ? ' · ' + t('admin.teams.frozenShort', { amount: formatAdminTeamUsd(team.frozen_balance) }) : ''
  action.value = {
    title: `${tr('balanceDialog.title')} · ${team.name}`,
    message: tr('balanceDialog.currentBalance') + ' ' + amount + frozen,
    submitLabel: tr('balanceDialog.submit'),
    fields: [
      { id: 'amount', label: t('teams.ui.transferAmount'), unit: 'USD', type: 'number', min: -1e9, max: 1e9, step: '0.00000001', required: true, wide: true,
        placeholder: tr('balanceDialog.amountPlaceholder'), hint: tr('balanceDialog.amountHint') },
      { id: 'note', label: tr('balanceDialog.noteLabel'), type: 'textarea', required: true, maxLength: 500, placeholder: tr('balanceDialog.notePlaceholder') },
    ],
    submit: async form => {
      const amount = Number(form.amount)
      const note = String(form.note).trim()
      if (amount === 0) throw new Error(tr('validation.amountNonZero'))
      await stepUp.run(() => api.adjustBalance(team.id, { amount, note, ref_id: refId }))
      app.showSuccess(tr('messages.balanceAdjusted'))
    },
  }
}

function removeMember(team: Team, entry: TeamMember) {
  action.value = {
    title: tr('removeMemberDialog.title'),
    message: t('admin.teams.removeMemberDialog.message', { name: teamMemberName(entry) }),
    submitLabel: tr('detail.removeMember'),
    danger: true,
    submit: async () => {
      await stepUp.run(() => api.removeMember(team.id, entry.user_id))
      app.showSuccess(tr('messages.memberRemoved'))
    },
  }
}

function toggleStatus(team: Team) {
  const disable = team.status === 'active'
  action.value = {
    title: tr(disable ? 'statusDialog.disableTitle' : 'statusDialog.enableTitle'),
    message: t(disable ? 'admin.teams.statusDialog.disableMessage' : 'admin.teams.statusDialog.enableMessage', { name: team.name }),
    submitLabel: tr(disable ? 'actions.disable' : 'actions.enable'),
    danger: disable,
    submit: async () => {
      await stepUp.run(() => api.setStatus(team.id, disable ? 'disabled' : 'active'))
      app.showSuccess(tr('messages.statusUpdated'))
    },
  }
}

function dissolve(team: Team) {
  action.value = {
    title: tr('dissolveDialog.title'),
    message: t('admin.teams.dissolveDialog.message', { name: team.name, balance: formatAdminTeamUsd(team.balance) }),
    submitLabel: tr('actions.dissolve'),
    danger: true,
    submit: async () => {
      const result = await stepUp.run(() => api.dissolve(team.id))
      openedTeam.value = undefined
      app.showSuccess(t('admin.teams.messages.dissolved', { refunded: formatAdminTeamUsd(result.refunded_amount) }))
    },
  }
}

function completeAction() {
  action.value = undefined
  detailRevision.value++
  refresh()
}
</script>

<template>
  <AppLayout>
    <TablePageLayout class="teams-page admin-teams">
      <template #table>
        <div class="team-toolbar admin-team-toolbar">
          <AntInput v-model:value="search" allow-clear :placeholder="tr('filters.searchPlaceholder')"
            :aria-label="tr('filters.searchPlaceholder')" @press-enter="applySearch">
            <template #prefix><SearchOutlined class="team-muted" aria-hidden="true" /></template>
          </AntInput>
          <AntSelect v-model:value="status" :options="statusOptions" :aria-label="tr('fields.status')" />
          <AntButton :loading="pending" @click="reload">
            <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
          </AntButton>
        </div>
        <AntAlert v-if="error" class="admin-team-error" type="error" show-icon
          :message="extractTeamErrorMessage(error, tr('states.loadFailed'))">
          <template #action><AntButton type="link" size="small" @click="reload">{{ tr('actions.retry') }}</AntButton></template>
        </AntAlert>
        <DataTable v-else class="team-table admin-team-table" fluid :columns="columns" :data="rows" :loading="pending"
          :sticky-first-column="false" :sticky-actions-column="false" row-key="id">
          <template #cell-name="{ row }">
            <div class="admin-team-identity">
              <button type="button" class="team-text-link" :title="tr('actions.viewDetail')" @click="openedTeam = row">{{ row.name }}</button>
              <span class="team-number team-muted">#{{ row.id }}</span>
            </div>
          </template>
          <template #cell-owner="{ row }">
            <div class="admin-team-identity">
              <span>{{ row.owner_username || row.owner_email || '#' + row.owner_user_id }}</span>
              <span v-if="row.owner_username && row.owner_email && row.owner_email !== row.owner_username" class="team-muted">{{ row.owner_email }}</span>
            </div>
          </template>
          <template #cell-member_count="{ row }"><span class="team-number admin-team-count">{{ row.member_count }} <span class="team-muted">/ {{ row.max_members }}</span></span></template>
          <template #cell-api_key_count="{ row }"><span class="team-number admin-team-count">{{ row.api_key_count }} <span class="team-muted">/ {{ row.max_api_keys }}</span></span></template>
          <template #cell-balance="{ row }"><span class="team-money">{{ formatAdminTeamUsd(row.balance) }}</span></template>
          <template #cell-status="{ row }">
            <AntTag class="team-tag" :color="!row.deleted_at && row.status === 'active' ? 'success' : 'default'">
              {{ tr(row.deleted_at ? 'badges.deleted' : 'status.' + row.status) }}
            </AntTag>
          </template>
          <template #cell-actions="{ row }">
            <div v-if="!row.deleted_at" class="admin-team-row-actions">
              <AntButton type="text" size="small" @click="edit(row)">
                <template #icon><SettingOutlined aria-hidden="true" /></template>{{ tr('actions.configure') }}
              </AntButton>
              <AntButton type="text" size="small" @click="adjust(row)">
                <template #icon><WalletOutlined aria-hidden="true" /></template>{{ tr('actions.adjustShort') }}
              </AntButton>
            </div>
          </template>
          <template #empty>
            <TeamTableEmpty v-if="!pending" :description="tr(searchTerm || status ? 'empty.description' : 'empty.title')">
              <AntButton v-if="searchTerm || status" size="small" @click="search = ''; status = ''; applySearch()">{{ tr('filters.clear') }}</AntButton>
            </TeamTableEmpty>
          </template>
        </DataTable>
        <TeamPagination :page="page" :page-size="pageSize" :total="total" :loading="pending"
          @update:page="page = $event" @update:page-size="setPageSize" />
      </template>
    </TablePageLayout>

    <AdminTeamDetailDrawer v-if="openedTeam" :key="openedTeam.id" :row="openedTeam" :revision="detailRevision" :covered="!!action"
      @close="openedTeam = undefined" @edit="edit" @adjust="adjust" @remove="removeMember" @toggle="toggleStatus" @dissolve="dissolve" />
    <TeamActionDialog v-if="action" :action="action" :z-index="1050" lock-mask @close="action = undefined" @completed="completeAction" />
    <TotpStepUpDialog :controller="stepUp" drawer />
  </AppLayout>
</template>

<style scoped>
.admin-team-toolbar { justify-content: flex-start; padding: 12px 14px; border-block-end: 1px solid var(--ikun-line); }
.admin-team-toolbar > .ant-input-affix-wrapper { flex: 1 1 240px; min-width: 180px; }
.admin-team-toolbar > .ant-select { width: 136px; }
.admin-team-toolbar > .ant-btn { flex: none; }
.admin-team-error { margin: 14px; }
.admin-team-table :deep(.ant-table-content > table) { min-width: max(100%, 830px); }
.admin-team-identity { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
.admin-team-identity > .team-muted { font-size: 13px; }
.admin-team-count { white-space: nowrap; }
.admin-team-row-actions { display: flex; justify-content: center; gap: 3px; }
.admin-team-row-actions .ant-btn { flex-direction: column; min-width: 58px; height: auto; padding: 5px 6px; gap: 3px; line-height: 1.25; color: var(--ikun-muted); }
.admin-team-row-actions .ant-btn.ant-btn-text { border-color: transparent; background: transparent !important; box-shadow: none; }
.admin-team-row-actions .ant-btn :deep(.anticon) { justify-content: center; font-size: 15px; }
.admin-team-row-actions .ant-btn.ant-btn-text:hover { color: var(--ikun-accent); background: var(--ikun-hover, rgba(22, 119, 255, .09)) !important; }
@media (max-width: 767px) {
  .admin-team-toolbar { gap: 8px; padding: 0 0 12px; border: 0; }
  .admin-team-toolbar > .ant-input-affix-wrapper { flex-basis: 100%; }
  .admin-team-toolbar > .ant-select { flex: 1; }
  .admin-team-table :deep(.data-table-mobile) { padding-inline: 0; }
  .admin-team-row-actions { justify-content: flex-start; }
}
</style>
