<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { DownOutlined, SettingOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu, { MenuDivider as AntMenuDivider, MenuItem as AntMenuItem } from 'ant-design-vue/es/menu'
import AntSpin from 'ant-design-vue/es/spin'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import TeamPagination from '@/components/team/TeamPagination.vue'
import TeamTableEmpty from '@/components/team/TeamTableEmpty.vue'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import { adminTeamsAPI as api } from '@/api/admin/teams'
import { useAppStore } from '@/stores/app'
import type { Team, TeamAdminDetail, TeamAdminListItem, TeamMember, TeamUsageSummary } from '@/types/teams'
import { formatDateLocalInput } from '@/utils/dateInput'
import { normalizeTablePageSize } from '@/utils/tablePreferences'
import { extractTeamErrorMessage, formatAdminTeamUsd as money, formatTeamDateTime, teamMemberName } from '@/utils/teamFormat'

const props = defineProps<{ row: TeamAdminListItem; revision: number; covered: boolean }>()
const emit = defineEmits<{
  close: []
  edit: [team: Team]
  adjust: [team: Team]
  remove: [team: Team, member: TeamMember]
  toggle: [team: Team]
  dissolve: [team: Team]
}>()
const { t, locale } = useI18n()
const tr = (key: string) => t('admin.teams.' + key)
const app = useAppStore()
const pane = shallowRef('members')
const { data: detail, loading: detailLoading, error: detailError, load: loadDetail } = useBusinessRequest<TeamAdminDetail>()
const { data: summary, loading: summaryLoading, error: summaryError, load: loadSummary } = useBusinessRequest<TeamUsageSummary>()
const team = computed(() => detail.value?.team ?? props.row)
const owner = computed(() => {
  const username = detail.value?.owner_username ?? props.row.owner_username
  const email = detail.value?.owner_email ?? props.row.owner_email
  return username && email && username !== email ? `${username} · ${email}` : username || email || '#' + team.value.owner_user_id
})
const spend = computed(() => {
  const current = team.value
  const today = formatDateLocalInput(new Date(), app.cachedPublicSettings?.server_timezone)
  // 旧窗口的累计值会保留到下次扣费，展示时按站点日期判定是否已经跨期。
  const day = budgetDate(current.daily_window_start) === today ? current.daily_usage_usd : 0
  const month = budgetDate(current.monthly_window_start).slice(0, 7) === today.slice(0, 7) ? current.monthly_usage_usd : 0
  return { day, month }
})
const memberColumns = computed<Column[]>(() => [
  { key: 'name', label: tr('detail.columns.member') },
  { key: 'role', label: tr('detail.columns.role'), width: 106 },
  { key: 'status', label: tr('detail.columns.status'), width: 100 },
  { key: 'quota', label: tr('detail.columns.quota'), width: 178, align: 'right' },
  { key: 'actions', label: t('common.actions'), width: 86, align: 'center' },
])
const ledgerColumns = computed<Column[]>(() => [
  { key: 'created_at', label: tr('detail.columns.time'), width: 188 },
  { key: 'action', label: tr('detail.columns.action'), width: 112 },
  { key: 'amount', label: tr('detail.columns.amount'), width: 142, align: 'right' },
  { key: 'team_balance_after', label: tr('detail.columns.balanceAfter'), width: 142, align: 'right' },
  { key: 'note', label: tr('detail.columns.note') },
])
const usageColumns = computed<Column[]>(() => [
  { key: 'created_at', label: tr('detail.columns.time'), width: 188 },
  { key: 'model', label: t('usage.model') },
  { key: 'user', label: tr('detail.columns.member'), width: '26%' },
  { key: 'tokens', label: tr('detail.columns.tokens'), width: 96, align: 'right' },
  { key: 'actual_cost', label: tr('detail.actualCost'), width: 132, align: 'right' },
])

const memberPage = shallowRef(1)
const memberPageSize = shallowRef(normalizeTablePageSize(undefined))
const members = computed(() => detail.value?.members ?? [])
const memberRows = computed(() => members.value.slice((memberPage.value - 1) * memberPageSize.value, memberPage.value * memberPageSize.value))
watch(() => members.value.length, total => {
  memberPage.value = Math.min(memberPage.value, Math.max(1, Math.ceil(total / memberPageSize.value)))
})

const ledger = useTeamPagedTable(
  (page, pageSize, signal) => api.listLedger(props.row.id, { page, page_size: pageSize }, signal),
  () => props.row.id,
  () => !!detail.value && pane.value === 'ledger',
)
const usage = useTeamPagedTable(
  (page, pageSize, signal) => api.listUsage(props.row.id, { page, page_size: pageSize }, signal),
  () => props.row.id,
  () => !!detail.value && pane.value === 'usage',
)

function reloadDetail() { void loadDetail(signal => api.getById(props.row.id, signal)) }
function reloadSummary() { void loadSummary(signal => api.getUsageSummary(props.row.id, undefined, signal)) }
watch(() => props.revision, () => {
  reloadDetail()
  if (pane.value === 'ledger') ledger.refresh()
}, { immediate: true })
watch(() => !!detail.value && pane.value === 'usage', active => {
  if (active && !summary.value && !summaryLoading.value) reloadSummary()
})

function number(value: number) { return value.toLocaleString(locale.value) }
function quota(value: number | null | undefined) { return value == null ? tr('unlimited') : money(value) }
function budgetDate(value: string | null | undefined) { return value ? formatDateLocalInput(new Date(value), 'UTC') : '' }
</script>

<template>
  <AntDrawer open root-class-name="team-drawer" width="min(100%, 920px)" :closable="!covered" :mask-closable="!covered" :keyboard="!covered"
    @close="!covered && emit('close')">
    <template #title>
      <div class="detail-title">
        <span>{{ team.name }}</span>
        <AntTag class="team-tag" :color="!team.deleted_at && team.status === 'active' ? 'success' : 'default'">
          {{ tr(team.deleted_at ? 'badges.deleted' : 'status.' + team.status) }}
        </AntTag>
      </div>
    </template>
    <div class="team-detail">
      <header class="detail-header">
        <div class="detail-identity">
          <div class="detail-owner"><span class="team-number">#{{ team.id }}</span><span>{{ tr('detail.ownerLabel') }} {{ owner }}</span></div>
          <p v-if="team.description" class="team-description">{{ team.description }}</p>
        </div>
        <div v-if="!team.deleted_at" class="detail-actions">
          <AntButton :disabled="!detail || detailLoading" @click="emit('edit', team)">
            <template #icon><SettingOutlined aria-hidden="true" /></template>{{ tr('actions.configure') }}
          </AntButton>
          <AntButton type="primary" :disabled="!detail || detailLoading" @click="emit('adjust', team)">
            <template #icon><WalletOutlined aria-hidden="true" /></template>{{ tr('actions.adjustBalance') }}
          </AntButton>
          <AntDropdown :trigger="['click']" :disabled="!detail || detailLoading" placement="bottomRight">
            <AntButton :disabled="!detail || detailLoading">
              {{ t('teams.ui.more') }}<DownOutlined aria-hidden="true" />
            </AntButton>
            <template #overlay>
              <AntMenu>
                <AntMenuItem key="status" :danger="team.status === 'active'" @click="emit('toggle', team)">
                  {{ tr(team.status === 'active' ? 'actions.disable' : 'actions.enable') }}
                </AntMenuItem>
                <AntMenuDivider />
                <AntMenuItem key="dissolve" danger @click="emit('dissolve', team)">{{ tr('actions.dissolve') }}</AntMenuItem>
              </AntMenu>
            </template>
          </AntDropdown>
        </div>
      </header>

      <dl class="detail-totals">
        <div>
          <dt>{{ tr('detail.balanceLabel') }}</dt>
          <dd class="team-money">{{ money(team.balance) }}</dd>
          <small v-if="team.frozen_balance > 0">{{ t('admin.teams.frozenShort', { amount: money(team.frozen_balance) }) }}</small>
        </div>
        <div>
          <dt>{{ tr('detail.dailySpend') }}</dt>
          <dd>{{ money(spend.day) }} <span>/ {{ quota(team.daily_limit_usd) }}</span></dd>
        </div>
        <div>
          <dt>{{ tr('detail.monthlySpend') }}</dt>
          <dd>{{ money(spend.month) }} <span>/ {{ quota(team.monthly_limit_usd) }}</span></dd>
        </div>
      </dl>

      <AntAlert v-if="detailError" type="error" show-icon :message="detailError">
        <template #action><AntButton type="link" size="small" @click="reloadDetail">{{ tr('actions.retry') }}</AntButton></template>
      </AntAlert>
      <div v-else-if="!detail" class="detail-loading" role="status"><AntSpin /> {{ t('common.loading') }}</div>
      <template v-else>
        <AntAlert v-if="team.deleted_at" type="info" show-icon :message="tr('detail.deletedReadOnly')" />
        <AntTabs v-model:active-key="pane" class="detail-tabs">
          <AntTabPane key="members" :tab="tr('detail.tabs.members')">
            <DataTable class="team-table detail-table" fluid :columns="memberColumns" :data="memberRows" :loading="detailLoading"
              :sticky-first-column="false" :sticky-actions-column="false" row-key="id">
              <template #cell-name="{ row }">
                <div class="detail-member">
                  <span>{{ teamMemberName(row) }}</span>
                  <span v-if="row.email && row.email !== teamMemberName(row)" class="team-muted">{{ row.email }}</span>
                </div>
              </template>
              <template #cell-role="{ row }">
                <AntTag :color="row.role === 'owner' ? 'processing' : row.role === 'admin' ? 'blue' : 'default'" class="team-tag">{{ tr('roles.' + row.role) }}</AntTag>
              </template>
              <template #cell-status="{ row }">
                <AntTag :color="row.status === 'active' ? 'success' : row.status === 'suspended' ? 'warning' : 'default'" class="team-tag">{{ tr('memberStatus.' + row.status) }}</AntTag>
              </template>
              <template #cell-quota="{ row }">
                <span class="team-quota-values detail-quota"><span>{{ money(row.quota_used ?? 0) }}</span><span>/ {{ quota(row.quota_limit || null) }}</span></span>
              </template>
              <template #cell-actions="{ row }">
                <AntButton v-if="!team.deleted_at && row.role !== 'owner' && row.status !== 'removed'" type="text" danger size="small"
                  :disabled="detailLoading" @click="emit('remove', team, row)">{{ tr('detail.removeMember') }}</AntButton>
              </template>
              <template #empty><TeamTableEmpty :description="tr('detail.noMembers')" /></template>
            </DataTable>
            <TeamPagination v-if="members.length > memberPageSize || memberPageSize !== normalizeTablePageSize(undefined)"
              :page="memberPage" :page-size="memberPageSize" :total="members.length" :loading="detailLoading"
              @update:page="memberPage = $event" @update:page-size="memberPageSize = $event; memberPage = 1" />
          </AntTabPane>

          <AntTabPane key="usage" :tab="tr('detail.tabs.usage')">
            <AntAlert v-if="summaryError" class="detail-summary-feedback" type="warning" show-icon :message="summaryError">
              <template #action><AntButton type="link" size="small" @click="reloadSummary">{{ tr('actions.retry') }}</AntButton></template>
            </AntAlert>
            <div v-else-if="summaryLoading" class="detail-summary-feedback" role="status"><AntSpin size="small" /> {{ t('common.loading') }}</div>
            <div v-else-if="summary" class="detail-usage-summary">
              <dl class="detail-totals">
                <div><dt>{{ tr('detail.totalRequests') }}</dt><dd>{{ number(summary.requests) }}</dd></div>
                <div><dt>{{ tr('detail.totalTokens') }}</dt><dd>{{ number(summary.input_tokens + summary.output_tokens + summary.cache_tokens) }}</dd></div>
                <div><dt>{{ tr('detail.actualCost') }}</dt><dd class="team-money">{{ money(summary.actual_cost) }}</dd></div>
              </dl>
              <small class="team-muted">{{ summary.start_date }} — {{ summary.end_date }}</small>
            </div>
            <AntAlert v-if="usage.error.value" type="error" show-icon :message="extractTeamErrorMessage(usage.error.value, tr('detail.usageLoadFailed'))">
              <template #action><AntButton type="link" size="small" @click="usage.refresh">{{ tr('actions.retry') }}</AntButton></template>
            </AntAlert>
            <DataTable v-else class="team-table detail-table" fluid :columns="usageColumns" :data="usage.rows.value" :loading="usage.pending.value"
              :sticky-first-column="false" :sticky-actions-column="false" row-key="id">
              <template #cell-created_at="{ value }"><time :datetime="value">{{ formatTeamDateTime(value) }}</time></template>
              <template #cell-user="{ row }">{{ row.user?.username || row.user?.email || '#' + row.user_id }}</template>
              <template #cell-tokens="{ row }"><span class="team-number">{{ number(row.input_tokens + row.output_tokens + row.cache_creation_tokens + row.cache_read_tokens) }}</span></template>
              <template #cell-actual_cost="{ value }"><span class="team-money">{{ money(value) }}</span></template>
              <template #empty><TeamTableEmpty v-if="!usage.pending.value" :description="tr('detail.noUsage')" /></template>
            </DataTable>
            <TeamPagination :page="usage.page.value" :page-size="usage.pageSize.value" :total="usage.total.value"
              :item-count="usage.rows.value.length" :loading="usage.pending.value"
              @update:page="usage.page.value = $event" @update:page-size="usage.setPageSize" />
          </AntTabPane>

          <AntTabPane key="ledger" :tab="tr('detail.tabs.ledger')">
            <AntAlert v-if="ledger.error.value" type="error" show-icon :message="extractTeamErrorMessage(ledger.error.value, tr('detail.ledgerLoadFailed'))">
              <template #action><AntButton type="link" size="small" @click="ledger.refresh">{{ tr('actions.retry') }}</AntButton></template>
            </AntAlert>
            <DataTable v-else class="team-table detail-table" fluid :columns="ledgerColumns" :data="ledger.rows.value" :loading="ledger.pending.value"
              :sticky-first-column="false" :sticky-actions-column="false" row-key="id">
              <template #cell-created_at="{ value }"><time :datetime="value">{{ formatTeamDateTime(value) }}</time></template>
              <template #cell-action="{ value }">
                <span class="team-ledger-action" :data-action="value">{{ t('admin.teams.ledgerActions.' + value, value) }}</span>
              </template>
              <template #cell-amount="{ value }"><span class="team-ledger-amount" :data-positive="value > 0">{{ value > 0 ? '+' : '' }}{{ money(value) }}</span></template>
              <template #cell-team_balance_after="{ value }"><span class="team-number">{{ money(value) }}</span></template>
              <template #cell-note="{ value }"><span class="team-ledger-note">{{ value || '—' }}</span></template>
              <template #empty><TeamTableEmpty v-if="!ledger.pending.value" :description="tr('detail.noLedger')" /></template>
            </DataTable>
            <TeamPagination :page="ledger.page.value" :page-size="ledger.pageSize.value" :total="ledger.total.value" :loading="ledger.pending.value"
              @update:page="ledger.page.value = $event" @update:page-size="ledger.setPageSize" />
          </AntTabPane>
        </AntTabs>
      </template>
    </div>
  </AntDrawer>
</template>

<style scoped>
.team-detail { display: grid; gap: 16px; min-width: 0; color: var(--ikun-text); }
.detail-title, .detail-header, .detail-actions, .detail-owner { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-width: 0; }
.detail-title > span:first-child { overflow-wrap: anywhere; min-width: 0; }
.detail-header { justify-content: space-between; gap: 12px; }
.detail-identity { display: grid; gap: 4px; min-width: 0; flex: 1 1 235px; }
.detail-owner { align-items: baseline; color: var(--ikun-muted); font-size: 13px; overflow-wrap: anywhere; }
.detail-owner > span { min-width: 0; }
.detail-actions > .ant-btn { white-space: nowrap; }
.detail-totals {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin: 0;
  padding: 12px 0;
  border: 1px solid var(--ikun-line);
  border-radius: var(--ikun-radius);
  background: color-mix(in srgb, var(--ikun-panel) 95%, var(--ikun-text));
}
.detail-totals > div { display: grid; align-content: start; gap: 4px; min-width: 0; padding-inline: 14px; }
.detail-totals > div + div { border-inline-start: 1px solid var(--ikun-line); }
.detail-totals dt, .detail-totals dd > span, .detail-totals small, .detail-usage-summary > small { color: var(--ikun-muted); font-size: 13px; }
.detail-totals dd { margin: 0; font-size: 15px; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.detail-totals dd.team-money { white-space: normal; }
.detail-loading { display: grid; justify-items: center; gap: 8px; padding-block: 34px; color: var(--ikun-muted); }
.detail-tabs { min-width: 0; }
.detail-tabs :deep(.ant-tabs-nav) { margin-block-end: 10px; }
.detail-tabs :deep(.ant-tabs-tabpane) { min-width: 0; }
.detail-table { border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); overflow: hidden; }
.detail-table :deep(.ant-table-tbody > tr > td) { padding: 9px 12px; }
.detail-table time { font-variant-numeric: tabular-nums; white-space: nowrap; }
.detail-member { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
.detail-quota { justify-content: flex-end; }
.detail-usage-summary { display: grid; gap: 4px; margin-block-end: 12px; }
.detail-usage-summary > small { justify-self: end; }
.detail-summary-feedback { margin-block-end: 12px; }
.detail-tabs :deep(.team-pagination) { border: 0; padding-inline: 0; }
@media (max-width: 767px) {
  .team-detail { gap: 14px; }
  .detail-actions { flex: 1 1 100%; }
  .detail-totals > div { padding-inline: 8px; }
  .detail-totals dt, .detail-totals dd > span { font-size: 12px; }
  .detail-totals dd > span { display: block; }
  .detail-table { border: 0; }
  .detail-table :deep(.data-table-mobile) { padding-inline: 0; }
}
</style>
