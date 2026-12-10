<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDownOutlined, ArrowUpOutlined, EditOutlined, ReloadOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntProgress from 'ant-design-vue/es/progress'
import AntTag from 'ant-design-vue/es/tag'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import { useAppStore } from '@/stores/app'
import type { TeamDetail } from '@/types/teams'
import { formatDateLocalInput } from '@/utils/dateInput'
import { formatTeamDateTime } from '@/utils/teamFormat'
import TeamPagination from './TeamPagination.vue'
import TeamTableEmpty from './TeamTableEmpty.vue'

const props = defineProps<{ team: TeamDetail; manager: boolean; owner: boolean; revision: number; refreshing: boolean }>()
const emit = defineEmits<{ deposit: []; withdraw: []; edit: []; refresh: [] }>()
const { t, locale } = useI18n()
const app = useAppStore()
const { rows, page, pageSize, total, pending, error, setPageSize, refresh } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.listWalletLedger(props.team.id, { page, page_size }, signal),
  () => [props.team.id, props.revision],
  () => props.manager,
)
const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('teams.ui.date'), width: 160 },
  { key: 'actor_username', label: t('teams.billing.columns.actor') },
  { key: 'action', label: t('teams.ui.activity'), width: 120 },
  { key: 'amount', label: t('teams.billing.columns.amount'), width: 128 },
  { key: 'team_balance_after', label: t('teams.billing.columns.balanceAfter'), width: 128 },
  { key: 'note', label: t('teams.ui.note') },
])
const currency = computed(() => new Intl.NumberFormat(locale.value, {
  minimumFractionDigits: 2, maximumFractionDigits: 8,
}))
const balanceCurrency = computed(() => new Intl.NumberFormat(locale.value, {
  minimumFractionDigits: 2, maximumFractionDigits: 2,
}))
function money(value?: number | null, compact = false) {
  if (value == null) return '—'
  const formatter = compact && Math.abs(value) >= 0.01 ? balanceCurrency.value : currency.value
  return (value < 0 ? '-$' : '$') + formatter.format(Math.abs(value))
}
const totalBalance = computed(() => props.team.balance == null ? undefined : props.team.balance + (props.team.frozen_balance ?? 0))
const budgets = computed(() => {
  const today = formatDateLocalInput(new Date(), app.cachedPublicSettings?.server_timezone)
  // 预算窗口以站点日期写入，过期窗口保留数值直到下一次扣费。
  return [
    {
      key: 'dailyBudget',
      used: windowDate(props.team.daily_window_start) === today ? props.team.daily_usage_usd ?? 0 : 0,
      limit: props.team.daily_limit_usd,
    },
    {
      key: 'monthlyBudget',
      used: windowDate(props.team.monthly_window_start).slice(0, 7) === today.slice(0, 7) ? props.team.monthly_usage_usd ?? 0 : 0,
      limit: props.team.monthly_limit_usd,
    },
  ]
})

function windowDate(value?: string | null) {
  const time = Date.parse(value ?? '')
  return Number.isFinite(time) ? new Date(time).toISOString().slice(0, 10) : ''
}

function budgetText(used: number, limit?: number | null) {
  return money(used) + ' / ' + (limit == null ? t('teams.common.unlimited') : money(limit))
}
function progress(used: number, limit?: number | null) {
  return limit ? Math.min(100, Math.max(0, used / limit * 100)) : 0
}
</script>

<template>
  <section class="team-section-stack" :aria-label="t('teams.ui.wallet')">
    <div v-if="manager" class="team-wallet-grid">
      <section class="team-surface team-wallet-account">
        <div class="team-wallet-title">
          <span>{{ t('teams.billing.availableBalance') }}</span>
          <span class="team-wallet-mark"><WalletOutlined aria-hidden="true" /></span>
        </div>
        <div class="team-wallet-main">
          <strong class="team-wallet-value" :title="money(team.balance)">{{ money(team.balance, true) }}</strong>
          <div class="team-actions">
            <AntButton type="primary" :disabled="team.status !== 'active' || refreshing" @click="emit('deposit')">
              <template #icon><ArrowDownOutlined /></template>{{ t('teams.ui.depositShort') }}
            </AntButton>
            <AntButton v-if="owner" :disabled="!team.balance || team.balance <= 0 || refreshing" @click="emit('withdraw')">
              <template #icon><ArrowUpOutlined /></template>{{ t('teams.ui.withdrawShort') }}
            </AntButton>
          </div>
        </div>
        <dl class="team-wallet-funds">
          <div><dt>{{ t('teams.billing.frozenBalance') }}</dt><dd :title="money(team.frozen_balance)">{{ money(team.frozen_balance, true) }}</dd></div>
          <div><dt>{{ t('common.totalBalance') }}</dt><dd :title="money(totalBalance)">{{ money(totalBalance, true) }}</dd></div>
          <div>
            <dt>{{ t('teams.cards.mySpend') }}</dt>
            <dd :title="money(team.my_quota_used)">{{ money(team.my_quota_used, true) }}<template v-if="team.my_quota_limit"> / {{ money(team.my_quota_limit, true) }}</template></dd>
          </div>
        </dl>
      </section>
      <section class="team-surface team-wallet-budget">
        <div class="team-budget-heading">
          <h3>{{ t('teams.ui.budget') }}</h3>
          <AntButton type="link" size="small" @click="emit('edit')">
            <template #icon><EditOutlined /></template>{{ t('common.edit') }}
          </AntButton>
        </div>
        <div v-for="budget in budgets" :key="budget.key" class="team-budget">
          <div class="team-budget-head">
            <span>{{ t('teams.ui.' + budget.key) }}</span>
            <strong>{{ budgetText(budget.used, budget.limit) }}</strong>
          </div>
          <AntProgress v-if="budget.limit && budget.limit > 0" :percent="progress(budget.used, budget.limit)"
            :show-info="false" :stroke-color="progress(budget.used, budget.limit) >= 90 ? 'var(--team-budget-warning)' : 'var(--ikun-accent)'"
            :stroke-width="4" />
          <AntTag v-else-if="budget.limit === 0" color="warning" class="team-tag team-budget-state">{{ t('teams.ui.budgetPaused') }}</AntTag>
        </div>
      </section>
    </div>
    <section v-else class="team-wallet-member team-surface">
      <div class="team-wallet-title"><span>{{ t('teams.cards.mySpend') }}</span><WalletOutlined /></div>
      <strong class="team-wallet-value" :title="money(team.my_quota_used)">{{ money(team.my_quota_used, true) }}</strong>
      <p class="team-caption">{{ t('teams.cards.myQuota') }} · {{ team.my_quota_limit ? money(team.my_quota_limit) : t('teams.common.unlimited') }}</p>
      <p class="team-caption">{{ t('teams.ui.myWalletVisibility') }}</p>
    </section>

    <section v-if="manager" class="team-surface">
      <header class="team-panel-heading">
        <h3>{{ t('teams.ui.ledger') }}</h3>
        <AntButton :loading="pending || refreshing" @click="emit('refresh')">
          <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
        </AntButton>
      </header>
      <DataTable class="team-table team-wallet-table" fluid :columns="columns" :data="rows" :loading="pending"
        :sticky-first-column="false" :sticky-actions-column="false" row-key="id">
        <template #cell-created_at="{ value }"><time class="team-caption team-number" :datetime="value">{{ formatTeamDateTime(value) }}</time></template>
        <template #cell-actor_username="{ row }">
          <div class="team-identity-text">
            <span class="team-primary-text team-ellipsis">{{ row.actor_username || row.actor_email || '#' + row.actor_user_id }}</span>
            <span v-if="row.actor_email && row.actor_username" class="team-caption team-ellipsis">{{ row.actor_email }}</span>
          </div>
        </template>
        <template #cell-action="{ value }"><span class="team-ledger-action" :data-action="value">{{ t('teams.ledgerActions.' + value, value) }}</span></template>
        <template #cell-amount="{ value }"><span class="team-ledger-amount" :data-positive="value >= 0">{{ value > 0 ? '+' : '' }}{{ money(value) }}</span></template>
        <template #cell-team_balance_after="{ value }"><span class="team-number">{{ money(value) }}</span></template>
        <template #cell-note="{ value }"><span class="team-ledger-note">{{ value || '—' }}</span></template>
        <template #empty><TeamTableEmpty :description="t('teams.billing.emptyLedger')" :loading="pending" :failed="!!error" @retry="refresh" /></template>
      </DataTable>
      <TeamPagination v-model:page="page" :page-size="pageSize" :total="total" :loading="pending" @update:page-size="setPageSize" />
    </section>
  </section>
</template>

<style scoped>
.team-wallet-table :deep(.ant-table-content > table) { min-width: max(100%, 790px); }
</style>
