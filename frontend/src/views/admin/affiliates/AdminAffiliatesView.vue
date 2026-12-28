<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { watchDebounced } from '@vueuse/core'
import { GiftOutlined, InfoCircleOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, SettingOutlined, TeamOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import AntTooltip from 'ant-design-vue/es/tooltip'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import UsageDateRange from '@/components/usage/UsageDateRange.vue'
import type { UsageDateRangeValue } from '@/utils/usageDateRange'
import { businessMoney } from '@/utils/business'
import { affiliatesAPI as api, type AffiliateOutflowAction, type AffiliateRecordsScope, type AffiliateRecordsSummary, type AffiliateWithdrawResult, type FirstRechargeStats, type SimpleUser } from '@/api/admin/affiliates'
import AdminAffiliateRecordsTable from './AdminAffiliateRecordsTable.vue'
import AffiliateCampaignDrawer from './AffiliateCampaignDrawer.vue'
import AffiliatePolicyDrawer from './AffiliatePolicyDrawer.vue'
import AffiliateCustomUsersDrawer from './AffiliateCustomUsersDrawer.vue'
import AffiliateTrends from './AffiliateTrends.vue'
import AffiliateOfflineWithdrawDialog from './AffiliateOfflineWithdrawDialog.vue'
import AffiliateUserDrawer from './AffiliateUserDrawer.vue'

type RecordTab = 'invites' | 'rebates' | 'transfers'
type AffiliateTab = RecordTab | 'overview'
const { t, locale } = useI18n()
const tr = (key: string) => t('admin.affiliates.' + key)
const route = useRoute()
const router = useRouter()
const range = shallowRef({ startDate: '', endDate: '' })
const draft = shallowRef('')
const search = shallowRef('')
const revision = shallowRef(0)
const summary = shallowRef<AffiliateRecordsSummary>()
const summaryLoading = shallowRef(true)
const summaryError = shallowRef(false)
const campaignOpen = shallowRef(false)
const policyOpen = shallowRef(false)
const customUsersOpen = shallowRef(false)
const campaignStats = shallowRef<FirstRechargeStats>()
const campaignStatsError = shallowRef(false)
const overviewUser = shallowRef<SimpleUser>()
const userLabel = shallowRef<SimpleUser>()
const withdrawUser = shallowRef<SimpleUser>()
const withdrawOpen = shallowRef(false)
const recordedWithdrawal = shallowRef<{ userId: number; revision: number }>()
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
const tab = computed<AffiliateTab>(() => route.query.tab === 'invites' || route.query.tab === 'rebates' || route.query.tab === 'transfers' ? route.query.tab : 'overview')
const recordsTab = computed<RecordTab | undefined>(() => tab.value === 'overview' ? undefined : tab.value)
const outflow = (value: unknown): AffiliateOutflowAction | undefined => value === 'transfer' || value === 'withdraw' ? value : undefined
const action = computed(() => tab.value === 'transfers' ? outflow(route.query.action) : undefined)
const activeUserId = computed(() => {
  const id = typeof route.query.user_id === 'string' ? Number(route.query.user_id) : 0
  return Number.isSafeInteger(id) && id > 0 ? id : undefined
})
const activeUserLabel = computed(() => activeUserId.value === userLabel.value?.id
  ? userLabel.value?.username || userLabel.value?.email : undefined)
const withdrawalListRevision = computed(() => tab.value === 'transfers' && action.value === 'withdraw'
  && activeUserId.value === recordedWithdrawal.value?.userId ? recordedWithdrawal.value?.revision : undefined)
const scope = computed<AffiliateRecordsScope>(() => ({
  start_at: range.value.startDate || undefined,
  end_at: range.value.endDate || undefined,
  user_id: activeUserId.value,
  timezone,
}))

const tabs = computed(() => (['overview', 'invites', 'rebates', 'transfers'] as const).map(value => ({ value, label: tr('tabs.' + value) })))
const outflowOptions = computed(() => [
  { value: '', label: tr('records.allOutflows') },
  ...(['transfer', 'withdraw'] as const).map(value => ({ value, label: tr('outflowTypes.' + value) })),
])
const number = (value?: number) => value == null ? '—' : value.toLocaleString(locale.value)
const metrics = computed(() => {
  const current = summary.value
  return [
    { key: 'invites', target: 'invites', value: number(current?.invite_count),
      note: current ? t('admin.affiliates.summary.inviters', { count: number(current.inviter_count) }) : '' },
    { key: 'rebates', target: 'rebates', value: businessMoney(current?.rebate_amount),
      note: current ? logCount(current.rebate_count) : '' },
    { key: 'transfer', target: 'transfers', action: 'transfer', value: businessMoney(current?.transfer_total),
      note: current ? logCount(current.transfer_count) : '' },
    { key: 'withdraw', target: 'transfers', action: 'withdraw', value: businessMoney(current?.withdraw_total),
      note: current ? logCount(current.withdraw_count) : '' },
  ] as const
})
const campaignConversion = computed(() => {
  const stats = campaignStats.value
  return stats?.registrations ? (stats.paid / stats.registrations).toLocaleString(locale.value, { style: 'percent', maximumFractionDigits: 1 }) : '—'
})
const campaignCash = computed(() => Object.entries(campaignStats.value?.net_paid || {}).map(([currency, amount]) =>
  new Intl.NumberFormat(locale.value, { style: 'currency', currency, currencyDisplay: 'symbol' }).format(amount) + ' ' + currency))

function logCount(count: number) { return t('admin.affiliates.summary.transactions', { count: number(count) }) }
function applySearch() { search.value = draft.value.trim() }
watchDebounced(draft, applySearch, { debounce: 280 })

watch([scope, revision, tab], async ([values, , currentTab], _, onCleanup) => {
  if (currentTab !== 'overview') return
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  summaryLoading.value = true
  summaryError.value = false
  summary.value = undefined
  try {
    const result = await api.getRecordsSummary(values, signal)
    if (!signal.aborted) summary.value = result
  } catch {
    if (!signal.aborted) summaryError.value = true
  } finally {
    if (!signal.aborted) summaryLoading.value = false
  }
}, { immediate: true })

watch([scope, revision, tab], async ([values, , currentTab], _, onCleanup) => {
  if (currentTab !== 'overview') return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  campaignStatsError.value = false
  try {
    const result = await api.getFirstRechargeStats(values, controller.signal)
    if (!controller.signal.aborted) campaignStats.value = result
  } catch {
    if (!controller.signal.aborted) campaignStatsError.value = true
  }
}, { immediate: true })

function chooseTab(target: unknown, nextAction?: AffiliateOutflowAction) {
  if (target !== 'invites' && target !== 'rebates' && target !== 'transfers' && target !== 'overview') return
  void router.replace({ query: { ...route.query, tab: target, action: target === 'transfers' ? nextAction : undefined } })
}

function setRange({ startDate, endDate }: UsageDateRangeValue) {
  if (startDate !== range.value.startDate || endDate !== range.value.endDate) range.value = { startDate, endDate }
}

function clearDate() {
  if (range.value.startDate || range.value.endDate) range.value = { startDate: '', endDate: '' }
}

function clearFilters() {
  draft.value = ''
  search.value = ''
  clearDate()
  userLabel.value = undefined
  void router.replace({ query: { ...route.query, user_id: undefined, action: undefined } })
}

function focusUser(user: SimpleUser) {
  overviewUser.value = undefined
  draft.value = ''
  search.value = ''
  userLabel.value = user
  void router.replace({ query: { ...route.query, user_id: String(user.id) } })
}

function showWithdraw(user?: SimpleUser) {
  overviewUser.value = undefined
  const id = activeUserId.value
  if (user) withdrawUser.value = user
  else if (id && userLabel.value?.id === id) withdrawUser.value = userLabel.value
  else withdrawUser.value = id ? { id, email: '', username: '' } : undefined
  withdrawOpen.value = true
}

function afterWithdraw(result: AffiliateWithdrawResult, user?: SimpleUser) {
  withdrawOpen.value = false
  draft.value = ''
  search.value = ''
  clearDate()
  if (user?.id === result.user_id) userLabel.value = user
  recordedWithdrawal.value = { userId: result.user_id, revision: (recordedWithdrawal.value?.revision ?? 0) + 1 }
  revision.value++
  // 登记成功回到该用户的提现流水首页，旧日期、关键词或排序不会把新记录挡住。
  void router.replace({ query: { ...route.query, tab: 'transfers', action: 'withdraw', user_id: String(result.user_id) } })
}
</script>

<template>
  <AppLayout>
    <TablePageLayout class="affiliate-page">
      <template #table>
        <div class="affiliate-tabbar">
          <AntSegmented class="ikun-page-switcher" :value="tab" :options="tabs"
            :aria-label="tr('records.types')" @update:value="chooseTab" />
          <div v-if="tab === 'overview'" class="affiliate-settings" role="group" :aria-label="tr('tabs.overview')">
            <AntButton @click="policyOpen = true">
              <template #icon><SettingOutlined aria-hidden="true" /></template>{{ tr('policy.title') }}
            </AntButton>
            <AntButton @click="campaignOpen = true">
              <template #icon><GiftOutlined aria-hidden="true" /></template>{{ tr('campaign.title') }}
            </AntButton>
            <AntButton @click="customUsersOpen = true">
              <template #icon><TeamOutlined aria-hidden="true" /></template>{{ tr('policy.customUsers') }}
            </AntButton>
          </div>
          <AntSelect v-if="tab === 'transfers'" :value="action ?? ''" :options="outflowOptions"
            class="affiliate-outflow" :aria-label="tr('records.outflowType')" @change="chooseTab('transfers', outflow($event))" />
        </div>
        <div class="affiliate-toolbar">
          <AntInput v-if="recordsTab" v-model:value="draft" class="affiliate-search" allow-clear
            :placeholder="tr('records.searchByTab.' + recordsTab)" :aria-label="tr('records.search')" @press-enter="applySearch">
            <template #prefix><SearchOutlined aria-hidden="true" /></template>
          </AntInput>
          <div class="affiliate-date">
            <UsageDateRange date-only :start-date="range.startDate" :end-date="range.endDate"
              :empty-label="tr('records.allTime')" @change="setRange" />
            <AntButton v-if="range.startDate || range.endDate" type="text" size="small" @click="clearDate">{{ tr('records.allTime') }}</AntButton>
          </div>
          <div class="affiliate-tools">
            <AntButton :loading="tab === 'overview' && summaryLoading" @click="applySearch(); revision++">
              <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
            </AntButton>
            <AntButton v-if="recordsTab" type="primary" data-test="affiliate-withdraw-open" @click="showWithdraw()">
              <template #icon><PlusOutlined aria-hidden="true" /></template>{{ tr('withdraw.button') }}
            </AntButton>
          </div>
        </div>

        <section v-if="tab === 'overview'" class="affiliate-overview">
        <div class="affiliate-summary" :aria-busy="summaryLoading">
          <div class="affiliate-scope">
            <AntTooltip :title="tr('summary.scope')">
              <span class="affiliate-summary-label" tabindex="0">{{ tr('summary.title') }}<InfoCircleOutlined aria-hidden="true" /></span>
            </AntTooltip>
            <AntTag v-if="activeUserId" closable @close="router.replace({ query: { ...route.query, user_id: undefined } })">
              {{ activeUserLabel ? `${activeUserLabel} · #${activeUserId}` : `#${activeUserId}` }}
            </AntTag>
          </div>
          <AntAlert v-if="summaryError" type="warning" show-icon :message="tr('summary.loadRetry')">
            <template #action><AntButton size="small" type="link" @click="revision++">{{ t('common.refresh') }}</AntButton></template>
          </AntAlert>
          <div v-else class="affiliate-metrics">
            <button v-for="item in metrics" :key="item.key" type="button" class="affiliate-metric"
              @click="chooseTab(item.target, 'action' in item ? item.action : undefined)">
              <span>{{ tr('summary.' + item.key) }}</span>
              <strong>{{ item.value }}</strong>
              <small>{{ item.note || '\u00a0' }}</small>
            </button>
          </div>
        </div>

        <div v-if="campaignStatsError" class="campaign-summary">
          <AntAlert type="warning" :message="tr('campaign.statsRetry')" show-icon />
        </div>
        <div v-else-if="campaignStats && (campaignStats.enabled || campaignStats.registrations)" class="campaign-summary">
          <span class="campaign-summary-title">{{ tr('campaign.title') }}</span>
          <dl class="campaign-kpis">
            <div><dt>{{ tr('campaign.registrations') }}</dt><dd>{{ number(campaignStats.registrations) }}</dd></div>
            <div><dt>{{ tr('campaign.conversion') }}</dt><dd>{{ campaignConversion }} <small>({{ number(campaignStats.paid) }})</small></dd></div>
            <div><dt>{{ tr('campaign.netPaid') }}</dt><dd v-if="!campaignCash.length">—</dd><dd v-for="entry in campaignCash" :key="entry">{{ entry }}</dd></div>
            <div><dt>{{ tr('campaign.discount') }}</dt><dd>{{ businessMoney(campaignStats.discount_usd) }}</dd></div>
            <div><dt>{{ tr('campaign.reward') }}</dt><dd>{{ businessMoney(campaignStats.rebate_usd) }}</dd></div>
          </dl>
        </div>
        <AffiliateTrends :scope="scope" :revision="revision" />
        </section>
        <template v-else-if="recordsTab">
          <AntTag v-if="activeUserId" class="affiliate-record-filter" closable @close="router.replace({ query: { ...route.query, user_id: undefined } })">
            {{ activeUserLabel ? `${activeUserLabel} · #${activeUserId}` : `#${activeUserId}` }}
          </AntTag>
          <AdminAffiliateRecordsTable :key="withdrawalListRevision === undefined ? recordsTab : recordsTab + '-' + withdrawalListRevision"
            :type="recordsTab" :scope="scope" :search="search" :action="action" :revision="revision" :latest-first="withdrawalListRevision !== undefined"
            @user="overviewUser = $event" @clear="clearFilters" />
        </template>
      </template>
    </TablePageLayout>
    <AffiliateCampaignDrawer v-if="campaignOpen" @close="campaignOpen = false" @saved="campaignOpen = false; revision++" />
    <AffiliatePolicyDrawer v-if="policyOpen" @close="policyOpen = false" />
    <AffiliateCustomUsersDrawer v-if="customUsersOpen" @close="customUsersOpen = false" />
    <AffiliateUserDrawer v-if="overviewUser" :user="overviewUser" @close="overviewUser = undefined" @focus="focusUser" @withdraw="showWithdraw" />
    <AffiliateOfflineWithdrawDialog :show="withdrawOpen" :initial-user="withdrawUser" @close="withdrawOpen = false" @success="afterWithdraw" />
  </AppLayout>
</template>

<style scoped>
.affiliate-toolbar, .affiliate-date, .affiliate-tools, .affiliate-scope, .affiliate-tabbar, .affiliate-settings { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-width: 0; }
.affiliate-toolbar { padding: 12px 14px; border-block-end: 1px solid var(--ikun-line); }
.affiliate-search { flex: 1 1 260px; min-width: min(100%, 180px); }
.affiliate-date { gap: 4px; }
.affiliate-tools { margin-inline-start: auto; }
.affiliate-tools .ant-btn, .affiliate-settings .ant-btn, .affiliate-date :deep(.ant-btn) { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }
.affiliate-tools .ant-btn :deep(.anticon), .affiliate-settings :deep(.anticon), .affiliate-date :deep(.anticon) { display: inline-flex; align-items: center; line-height: 1; }
.affiliate-tools .ant-btn :deep(.anticon + span), .affiliate-settings :deep(.anticon + span), .affiliate-date :deep(.anticon + span) { margin-inline-start: 0; }
.affiliate-overview { display: grid; align-content: start; gap: 14px; min-height: 0; padding: 12px 14px 16px; overflow: auto; }
.affiliate-summary { display: grid; gap: 8px; }
.affiliate-scope { min-height: 22px; font-size: 13px; }
.affiliate-summary-label { display: inline-flex; align-items: center; gap: 5px; color: var(--ikun-muted); }
.affiliate-scope .ant-tag { max-width: 100%; margin: 0; white-space: normal; overflow-wrap: anywhere; }
.affiliate-metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); overflow: hidden; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: color-mix(in srgb, var(--ikun-panel) 96%, var(--ikun-text)); }
.affiliate-metric { display: grid; align-content: start; gap: 3px; min-width: 0; padding: 10px 14px; text-align: start; background: transparent; }
.affiliate-metric + .affiliate-metric { border-inline-start: 1px solid var(--ikun-line); }
.affiliate-metric:hover, .affiliate-metric[aria-pressed='true'] { background: var(--ikun-hover, var(--ikun-nav-hover)); }
.affiliate-metric:focus-visible { outline-offset: -2px; }
.affiliate-metric > span { color: var(--ikun-text); font-size: 14px; }
.affiliate-metric > strong { font-size: 22px; font-weight: 500; line-height: 1.3; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.affiliate-metric > small { color: var(--ikun-muted); font-size: 13px; }
.campaign-summary { display: grid; gap: 6px; padding-block-start: 10px; border-block-start: 1px solid var(--ikun-line); }
.campaign-summary-title { color: var(--ikun-text); }
.campaign-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(125px, 100%), 1fr)); gap: 6px 14px; margin: 0; }
.campaign-kpis dt, .campaign-kpis small { color: var(--ikun-muted); font-size: 13px; }
.campaign-kpis dd { margin: 3px 0 0; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.affiliate-settings { margin-inline-start: auto; justify-content: flex-end; }
.affiliate-record-filter { align-self: flex-start; margin: 8px 14px 0; max-width: calc(100% - 28px); overflow-wrap: anywhere; white-space: normal; }
.affiliate-tabbar { flex: none; justify-content: space-between; padding: 12px 14px; border-block-end: 1px solid var(--ikun-line); }
.affiliate-outflow { width: 158px; max-width: 100%; }
.affiliate-tabbar .ant-segmented { max-width: 100%; white-space: nowrap; overflow-x: auto; }
@media (max-width: 767px) {
  .affiliate-toolbar, .affiliate-overview, .affiliate-tabbar { padding-inline: 0; }
  .affiliate-toolbar { padding-block-start: 0; }
  .affiliate-tools { margin-inline-start: 0; }
  .affiliate-record-filter { margin-inline: 0; }
  .affiliate-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .affiliate-metric:nth-child(3) { border-inline-start: 0; }
  .affiliate-metric:nth-child(n + 3) { border-block-start: 1px solid var(--ikun-line); }
  .affiliate-metric > strong { font-size: 20px; }
}
</style>
