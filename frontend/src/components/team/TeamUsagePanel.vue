<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import type { Column } from '@/components/common/types'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import type { TeamMember, TeamUsageSummary } from '@/types/teams'
import { formatTeamDateTime, teamErrorText } from '@/utils/teamFormat'

const props = defineProps<{ teamId: number; manager: boolean; revision: number }>()
const { t, locale } = useI18n()
const from = shallowRef('')
const to = shallowRef('')
const userId = shallowRef<number | ''>('')
const members = shallowRef<TeamMember[]>([])
const memberError = shallowRef<unknown>()
const filter = computed(() => ({
  start_date: from.value || undefined,
  end_date: to.value || undefined,
  user_id: props.manager && userId.value ? userId.value : undefined,
}))
const memberOptions = computed(() => [
  { value: '', label: t('teams.usage.allMembers') },
  ...members.value.map(member => ({ value: member.user_id, label: member.username || member.email || '#' + member.user_id })),
])
const summary = shallowRef<TeamUsageSummary>()
const summaryError = shallowRef<unknown>()
const { rows, page, pageSize, total, pending, error, setPageSize } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.getTeamUsage(props.teamId, { page, page_size, ...filter.value }, signal),
  () => [props.teamId, props.revision, filter.value],
)
const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('teams.ui.date') },
  { key: 'model', label: t('usage.model') },
  { key: 'tokens', label: 'Tokens' },
  { key: 'actual_cost', label: t('teams.ui.spend') },
])
const number = (value: number) => value.toLocaleString(locale.value)
const currency = computed(() => new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', maximumFractionDigits: 6 }))
const money = (value?: number | null) => value == null ? '—' : currency.value.format(value)
watch(() => [props.teamId, props.manager, props.revision] as const, async ([teamId, manager], _, onCleanup) => {
  memberError.value = undefined
  if (!manager) {
    members.value = []
    userId.value = ''
    return
  }
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const result = await teamsAPI.listMembers(teamId, controller.signal)
    if (controller.signal.aborted) return
    members.value = result
    if (userId.value && !result.some(member => member.user_id === userId.value)) changeMember('')
  } catch (e) {
    if (!controller.signal.aborted) memberError.value = e
  }
}, { immediate: true })

watch(() => [props.teamId, props.revision, filter.value], async (_, __, onCleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  summary.value = undefined
  summaryError.value = undefined
  try {
    const result = await teamsAPI.getTeamUsageSummary(props.teamId, filter.value, signal)
    if (!signal.aborted) summary.value = result
  } catch (e) {
    if (!signal.aborted) summaryError.value = e
  }
}, { immediate: true })

function changeRange(next: { startDate: string; endDate: string }) {
  from.value = next.startDate
  to.value = next.endDate
  page.value = 1
}
function changeMember(value: unknown) {
  userId.value = typeof value === 'number' ? value : ''
  page.value = 1
}
</script>

<template>
  <section class="min-w-0 space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <DateRangePicker :start-date="from" :end-date="to" @change="changeRange" />
        <Select v-if="manager" :model-value="userId" :options="memberOptions" :aria-label="t('teams.ui.usageByMember')"
          class="w-48 max-w-full" searchable @update:model-value="changeMember" />
      </div>
      <div v-if="summary" class="flex flex-wrap gap-x-5 gap-y-1 text-sm text-gray-500 dark:text-dark-300">
        <span>{{ t('teams.ui.usageRequests') }} <strong class="tabular-nums text-gray-900 dark:text-white">{{ number(summary.requests) }}</strong></span>
        <span>{{ t('teams.ui.spend') }} <strong class="tabular-nums text-gray-900 dark:text-white">{{ money(summary.actual_cost) }}</strong></span>
      </div>
    </div>
    <p v-if="memberError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ teamErrorText(memberError, t) }}</p>
    <p v-if="summaryError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ teamErrorText(summaryError, t) }}</p>
    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ teamErrorText(error, t) }}</p>
    <DataTable class="md:card" :columns="columns" :data="rows" :loading="pending" row-key="id">
      <template #cell-created_at="{ value }"><span class="whitespace-nowrap">{{ formatTeamDateTime(value) }}</span></template>
      <template #cell-model="{ value }"><span class="font-medium">{{ value }}</span></template>
      <template #cell-tokens="{ row }">{{ number(row.input_tokens + row.output_tokens) }}</template>
      <template #cell-actual_cost="{ value }"><span class="tabular-nums">{{ money(value) }}</span></template>
      <template #empty><p class="px-4 py-7 text-center text-sm text-gray-500 dark:text-dark-300">{{ t('teams.ui.noRows') }}</p></template>
    </DataTable>
    <Pagination v-if="total > 0" v-model:page="page" :total="total" :page-size="pageSize" @update:page-size="setPageSize" />
  </section>
</template>
