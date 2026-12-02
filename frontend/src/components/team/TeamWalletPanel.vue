<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import type { Column } from '@/components/common/types'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import type { TeamDetail } from '@/types/teams'
import { formatTeamDateTime, teamErrorText } from '@/utils/teamFormat'

const props = defineProps<{ team: TeamDetail; manager: boolean; owner: boolean; revision: number }>()
const emit = defineEmits<{ deposit: []; withdraw: [] }>()
const { t, locale } = useI18n()
const { rows, page, pageSize, total, pending, error, setPageSize } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.listWalletLedger(props.team.id, { page, page_size }, signal),
  () => [props.team.id, props.revision],
  () => props.manager,
)
const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('teams.ui.date') },
  { key: 'action', label: t('teams.ui.activity') },
  { key: 'amount', label: t('teams.ui.amount') },
  { key: 'team_balance_after', label: t('teams.cards.balance') },
  { key: 'note', label: t('teams.ui.note') },
])
const currency = computed(() => new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', maximumFractionDigits: 6 }))
const money = (value?: number | null) => value == null ? '—' : currency.value.format(value)
const limit = (used?: number | null, max?: number | null) => money(used) + ' / ' + (max == null ? t('teams.common.unlimited') : money(max))
</script>

<template>
  <div class="min-w-0 space-y-5">
    <div class="card flex flex-wrap items-center justify-between gap-4 px-4 py-3">
      <dl class="flex flex-wrap items-center gap-x-7 gap-y-2 text-sm">
        <div v-if="manager">
          <dt class="text-gray-500 dark:text-dark-300">{{ t('teams.cards.balance') }}</dt>
          <dd class="font-semibold tabular-nums">{{ money(team.balance) }}</dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-dark-300">{{ t('teams.cards.mySpend') }}</dt>
          <dd class="font-medium tabular-nums">{{ team.my_quota_limit ? limit(team.my_quota_used, team.my_quota_limit) : money(team.my_quota_used) }}</dd>
        </div>
        <div v-if="manager">
          <dt class="text-gray-500 dark:text-dark-300">{{ t('teams.ui.dailyBudget') }}</dt>
          <dd class="font-medium tabular-nums">{{ limit(team.daily_usage_usd, team.daily_limit_usd) }}</dd>
        </div>
        <div v-if="manager">
          <dt class="text-gray-500 dark:text-dark-300">{{ t('teams.ui.monthlyBudget') }}</dt>
          <dd class="font-medium tabular-nums">{{ limit(team.monthly_usage_usd, team.monthly_limit_usd) }}</dd>
        </div>
      </dl>
      <div v-if="manager" class="ml-auto flex items-center gap-2">
        <button type="button" class="btn btn-primary" @click="emit('deposit')">{{ t('teams.ui.depositShort') }}</button>
        <button v-if="owner" type="button" class="btn btn-secondary" @click="emit('withdraw')">{{ t('teams.ui.withdrawShort') }}</button>
      </div>
    </div>
    <section v-if="manager" class="min-w-0 space-y-3">
      <h3 class="font-semibold">{{ t('teams.ui.ledger') }}</h3>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ teamErrorText(error, t) }}</p>
      <DataTable class="md:card" :columns="columns" :data="rows" :loading="pending" row-key="id">
        <template #cell-created_at="{ value }"><span class="whitespace-nowrap">{{ formatTeamDateTime(value) }}</span></template>
        <template #cell-action="{ value }">{{ t('teams.ledgerActions.' + value, value) }}</template>
        <template #cell-amount="{ value }"><span class="whitespace-nowrap tabular-nums">{{ money(value) }}</span></template>
        <template #cell-team_balance_after="{ value }"><span class="whitespace-nowrap tabular-nums">{{ money(value) }}</span></template>
        <template #cell-note="{ value }"><span class="block max-w-72 break-words">{{ value || '—' }}</span></template>
        <template #empty><p class="px-4 py-7 text-center text-sm text-gray-500 dark:text-dark-300">{{ t('teams.billing.emptyLedger') }}</p></template>
      </DataTable>
      <Pagination v-if="total > 0" v-model:page="page" :total="total" :page-size="pageSize" @update:page-size="setPageSize" />
    </section>
  </div>
</template>
