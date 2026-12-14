<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { ApiOutlined, BarChartOutlined, ReloadOutlined, SearchOutlined, WalletOutlined } from '@ant-design/icons-vue'
import { ArcElement, Chart as ChartJS, Legend, Tooltip } from '@/utils/siteChart'
import { Pie } from 'vue-chartjs'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { teamsAPI } from '@/api/teams'
import DataTable from '@/components/common/DataTable.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import type { Column } from '@/components/common/types'
import { useTeamPagedTable } from '@/composables/useTeamPagedTable'
import { useAppStore } from '@/stores/app'
import type { TeamMember, TeamUsageLog, TeamUsageSummary } from '@/types/teams'
import { formatDateLocalInput } from '@/utils/dateInput'
import { formatTeamDateTime, teamMemberName } from '@/utils/teamFormat'
import TeamPagination from './TeamPagination.vue'
import TeamTableEmpty from './TeamTableEmpty.vue'

ChartJS.register(ArcElement, Tooltip, Legend)

const props = defineProps<{ teamId: number; manager: boolean; revision: number }>()
const { t, locale } = useI18n()
const app = useAppStore()
const ALL_MEMBERS = 0
const timeZone = computed(() => app.cachedPublicSettings?.server_timezone)
const today = formatDateLocalInput(new Date(), timeZone.value)
const start = new Date(today + 'T00:00:00Z')
start.setUTCDate(start.getUTCDate() - 29)
const range = shallowRef({ startDate: start.toISOString().slice(0, 10), endDate: today })
const userId = shallowRef<number>()
const members = shallowRef<TeamMember[]>([])
const membersPending = shallowRef(false)
const modelInput = shallowRef('')
const model = shallowRef('')
const summary = shallowRef<TeamUsageSummary>()
const summaryPending = shallowRef(false)
const summaryFailed = shallowRef(false)
const reload = shallowRef(0)
const filter = computed(() => ({
  start_date: range.value.startDate,
  end_date: range.value.endDate,
  user_id: props.manager ? userId.value : undefined,
}))
const names = computed(() => new Map(members.value.map(member => [member.user_id, teamMemberName(member)])))
const memberOptions = computed(() => members.value.filter(member => member.status !== 'removed').map(member => ({
  value: member.user_id, label: teamMemberName(member),
})))
const filterableMembers = computed(() => new Set(memberOptions.value.map(member => member.value)))
const breakdown = computed(() => props.manager && userId.value == null ? summary.value?.members ?? [] : [])
const usageByCost = computed(() => breakdown.value.some(member => member.actual_cost > 0))
const memberUsageColors = ['#3b82f6', '#10b981', '#f59e0b', '#ef4444', '#8b5cf6', '#ec4899', '#14b8a6', '#f97316']
const memberUsageEntries = computed(() => [...breakdown.value].map(member => ({
  userId: member.user_id,
  name: names.value.get(member.user_id) || member.username || member.email || '#' + member.user_id,
  value: usageByCost.value ? member.actual_cost : member.requests,
})).sort((left, right) => right.value - left.value))
const memberUsageTotal = computed(() => memberUsageEntries.value.reduce((total, member) => total + member.value, 0))
const memberUsagePieData = computed(() => ({
  labels: memberUsageEntries.value.map(member => member.name),
  datasets: [{
    data: memberUsageEntries.value.map(member => member.value),
    backgroundColor: memberUsageEntries.value.map((_, index) => memberUsageColors[index % memberUsageColors.length]),
    borderWidth: 0,
  }],
}))
const memberUsagePieOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  plugins: {
    legend: { display: false },
    tooltip: {
      callbacks: {
        label: (context: { label: string; parsed: number }) => {
          const value = context.parsed
          const share = memberUsageTotal.value > 0 ? (value / memberUsageTotal.value * 100).toFixed(1) : '0.0'
          const amount = usageByCost.value ? money(value) : number(value)
          return `${context.label}: ${amount} (${share}%)`
        },
      },
    },
  },
}))
const memberUsageMetricLabel = computed(() => t(usageByCost.value ? 'teams.usage.memberUsageByCost' : 'teams.usage.memberUsageByRequests'))
function memberUsageShare(value: number) {
  return memberUsageTotal.value > 0 ? `${(value / memberUsageTotal.value * 100).toFixed(1)}%` : '0%'
}
function memberUsageValue(value: number) {
  return usageByCost.value ? money(value) : number(value)
}
const { rows, page, pageSize, total, pending, error, setPageSize, refresh } = useTeamPagedTable(
  (page, page_size, signal) => teamsAPI.getTeamUsage(props.teamId, {
    page, page_size, ...filter.value, model: model.value || undefined,
  }, signal),
  () => [props.teamId, props.revision, filter.value, model.value],
)
const logColumns = computed<Column[]>(() => [
  { key: 'model', label: t('usage.model') },
  ...(props.manager && userId.value == null ? [{ key: 'user_id', label: t('teams.ui.usageMember'), width: '20%' }] : []),
  { key: 'tokens', label: 'Token', width: '20%' },
  { key: 'actual_cost', label: t('teams.usage.actualCost'), width: '16%' },
  { key: 'created_at', label: t('teams.ui.date'), width: 132 },
])
const memberColumns = computed<Column[]>(() => [
  { key: 'username', label: t('teams.ui.members') },
  { key: 'requests', label: t('teams.ui.usageRequests') },
  { key: 'actual_cost', label: t('teams.usage.actualCost') },
])
const number = (value: number | undefined) => value == null ? '—' : value.toLocaleString(locale.value)
const currency = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 8, minimumFractionDigits: 2 }))
const money = (value: number | undefined) => value == null ? '—' : (value < 0 ? '-$' : '$') + currency.value.format(Math.abs(value))
const tokenTotal = computed(() => summary.value
  ? summary.value.input_tokens + summary.value.output_tokens + summary.value.cache_tokens
  : undefined)

watchDebounced(modelInput, value => {
  model.value = value.trim()
  page.value = 1
}, { debounce: 250 })

watch(() => [props.teamId, props.manager, props.revision, reload.value] as const, async ([teamId, manager], _, onCleanup) => {
  if (!manager) {
    members.value = []
    membersPending.value = false
    userId.value = undefined
    return
  }
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  membersPending.value = true
  try {
    const result = await teamsAPI.listMembers(teamId, signal)
    if (!signal.aborted) {
      members.value = result
      if (userId.value != null && !filterableMembers.value.has(userId.value)) changeMember(ALL_MEMBERS)
    }
  } catch {
    if (!signal.aborted) app.showError(t('teams.members.loadFailed'))
  } finally {
    if (!signal.aborted) membersPending.value = false
  }
}, { immediate: true })

watch(() => [props.teamId, props.revision, filter.value, reload.value], async (_, __, onCleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  summary.value = undefined
  summaryFailed.value = false
  summaryPending.value = true
  try {
    const result = await teamsAPI.getTeamUsageSummary(props.teamId, filter.value, signal)
    if (!signal.aborted) summary.value = result
  } catch {
    if (!signal.aborted) summaryFailed.value = true
  } finally {
    if (!signal.aborted) summaryPending.value = false
  }
}, { immediate: true })

function changeRange(next: { startDate: string; endDate: string }) {
  const span = Date.parse(next.endDate) - Date.parse(next.startDate)
  if (!Number.isFinite(span) || span < 0 || span >= 366 * 86_400_000) {
    app.showError(t('teams.ui.usageDateLimit'))
    return
  }
  range.value = next
  page.value = 1
}

function changeMember(value: unknown) {
  userId.value = typeof value === 'number' && value !== ALL_MEMBERS ? value : undefined
  page.value = 1
}

function refreshUsage() {
  reload.value++
  refresh()
}

function logTokens(row: TeamUsageLog) {
  return row.input_tokens + row.output_tokens + (row.cache_creation_tokens || 0) + (row.cache_read_tokens || 0)
}
</script>

<template>
  <section class="team-section-stack" :aria-label="t('teams.ui.usage')">
    <div class="team-usage-controls">
      <div class="team-filters">
        <DateRangePicker :start-date="range.startDate" :end-date="range.endDate" :time-zone="timeZone" date-only @change="changeRange" />
        <AntSelect v-if="manager" class="team-select team-member-filter" :value="userId ?? ALL_MEMBERS"
          :options="[{ value: ALL_MEMBERS, label: t('teams.usage.allMembers') }, ...memberOptions]"
          :aria-label="t('teams.ui.usageByMember')" :loading="membersPending"
          :allow-clear="userId != null" show-search option-filter-prop="label" @change="changeMember" />
      </div>
      <AntButton :loading="pending || summaryPending || membersPending" @click="refreshUsage">
        <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
      </AntButton>
    </div>

    <dl class="team-stats team-usage-stats" :aria-busy="summaryPending">
      <div class="ikun-metric-card team-stat">
        <dt class="ikun-metric-heading">{{ t('teams.usage.totalRequests') }}<span class="ikun-metric-icon"><ApiOutlined /></span></dt>
        <dd class="ikun-metric-number">{{ number(summary?.requests) }}</dd>
      </div>
      <div class="ikun-metric-card team-stat">
        <dt class="ikun-metric-heading">{{ t('teams.usage.totalTokens') }}<span class="ikun-metric-icon"><BarChartOutlined /></span></dt>
        <dd class="ikun-metric-number">{{ number(tokenTotal) }}</dd>
        <dd v-if="summary" class="team-stat-note team-number">
          {{ t('teams.ui.usageInputOutput', { input: number(summary.input_tokens), output: number(summary.output_tokens) }) }}
          <span v-if="summary.cache_tokens"> · {{ t('teams.ui.usageCache', { count: number(summary.cache_tokens) }) }}</span>
        </dd>
      </div>
      <div class="ikun-metric-card ikun-metric-card--balance team-stat">
        <dt class="ikun-metric-heading">{{ t('teams.usage.actualCost') }} / {{ t('teams.usage.standardCost') }}<span class="ikun-metric-icon"><WalletOutlined /></span></dt>
        <dd class="team-usage-costs">
          <span class="ikun-metric-number">{{ money(summary?.actual_cost) }}</span>
          <span class="team-usage-cost-separator">/</span>
          <span class="team-usage-standard">{{ money(summary?.total_cost) }}</span>
        </dd>
      </div>
    </dl>

    <p v-if="summaryFailed" class="team-caption" role="status">{{ t('teams.usage.summaryUnavailable') }}</p>
    <div :class="breakdown.length ? 'team-analysis-grid' : 'team-section-stack'">
      <section class="team-surface">
        <header class="team-panel-heading">
          <h3>{{ t('teams.usage.logsTitle') }}</h3>
          <AntInput v-model:value="modelInput" class="team-search team-model-filter" allow-clear
            :placeholder="t('teams.usage.modelPlaceholder')" :aria-label="t('teams.usage.modelFilter')">
            <template #prefix><SearchOutlined class="team-muted" /></template>
          </AntInput>
        </header>
        <DataTable class="team-table team-usage-table" fluid :columns="logColumns" :data="rows"
          :sticky-first-column="false" :sticky-actions-column="false" :loading="pending" row-key="id">
          <template #cell-model="{ row }">
            <div class="team-identity-text">
              <span class="team-primary-text team-ellipsis" :title="row.model">{{ row.model }}</span>
              <span v-if="row.api_key?.name" class="team-caption team-ellipsis" :title="row.api_key.name">{{ row.api_key.name }}</span>
            </div>
          </template>
          <template #cell-user_id="{ value }"><span class="team-caption">{{ names.get(value) || '#' + value }}</span></template>
          <template #cell-tokens="{ row }">
            <div class="team-token-values team-number">
              <span>{{ number(logTokens(row)) }}</span>
              <small :title="t('teams.ui.usageInputOutput', { input: number(row.input_tokens), output: number(row.output_tokens) })">
                {{ number(row.input_tokens) }} / {{ number(row.output_tokens) }}
              </small>
            </div>
          </template>
          <template #cell-actual_cost="{ value }"><span class="team-money">{{ money(value) }}</span></template>
          <template #cell-created_at="{ value }"><time class="team-caption team-number" :datetime="value">{{ formatTeamDateTime(value) }}</time></template>
          <template #empty>
            <TeamTableEmpty :description="t(model ? 'common.noData' : 'teams.usage.noLogs')"
              :loading="pending" :failed="!!error" @retry="refresh">
              <AntButton v-if="model" size="small" @click="modelInput = ''">{{ t('keys.clearFilters') }}</AntButton>
            </TeamTableEmpty>
          </template>
        </DataTable>
        <TeamPagination v-model:page="page" :page-size="pageSize" :total="total" :item-count="rows.length"
          :loading="pending" @update:page-size="setPageSize" />
      </section>

      <div v-if="breakdown.length" class="team-analysis-side">
        <section class="team-surface">
          <header class="team-panel-heading"><h3>{{ t('teams.usage.breakdownTitle') }}</h3></header>
          <DataTable class="team-table team-breakdown-table" fluid :columns="memberColumns" :data="breakdown" row-key="user_id"
            :sticky-first-column="false" :sticky-actions-column="false">
            <template #cell-username="{ row }">
              <button v-if="filterableMembers.has(row.user_id)" type="button" class="team-text-link team-ellipsis"
                :title="t('teams.ui.usageByMember')" @click="changeMember(row.user_id)">
                {{ names.get(row.user_id) || row.username || row.email || '#' + row.user_id }}
              </button>
              <span v-else>{{ names.get(row.user_id) || row.username || row.email || '#' + row.user_id }}</span>
            </template>
            <template #cell-requests="{ value }"><span class="team-number">{{ number(value) }}</span></template>
            <template #cell-actual_cost="{ value }"><span class="team-money">{{ money(value) }}</span></template>
          </DataTable>
        </section>
        <section class="team-surface team-member-usage">
          <header class="team-panel-heading team-member-usage-heading">
            <h3>{{ t('teams.usage.memberUsageDistribution') }}</h3>
            <span class="team-caption">{{ memberUsageMetricLabel }}</span>
          </header>
          <div v-if="memberUsageTotal > 0" class="team-member-usage-content">
            <div class="team-member-pie" role="img" :aria-label="t('teams.usage.memberUsageDistribution')">
              <Pie :data="memberUsagePieData" :options="memberUsagePieOptions" />
            </div>
            <ul class="team-member-usage-legend">
              <li v-for="(member, index) in memberUsageEntries" :key="member.userId" :title="member.name">
                <span class="team-member-usage-dot" :style="{ backgroundColor: memberUsageColors[index % memberUsageColors.length] }" />
                <span class="team-ellipsis">{{ member.name }}</span>
                <span class="team-member-usage-value team-number">{{ memberUsageValue(member.value) }}</span>
                <small>{{ memberUsageShare(member.value) }}</small>
              </li>
            </ul>
          </div>
          <TeamTableEmpty v-else :description="t('teams.usage.memberUsageEmpty')" />
        </section>
      </div>
    </div>
  </section>
</template>

<style scoped>
.team-usage-table :deep(.ant-table-content > table) { min-width: max(100%, 545px); }
.team-analysis-grid .team-usage-table :deep(.ant-table-content) { max-block-size: clamp(260px, 58dvh, 620px); }
.team-breakdown-table :deep(.ant-table-content) { max-block-size: 240px; }
</style>
