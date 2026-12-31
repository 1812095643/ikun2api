<script setup lang="ts">
import VideoRecords from '@/components/usage/VideoRecords.vue'
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import { PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInput, { Textarea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import AntTable, { type ColumnsType as TableColumnsType, type TablePaginationConfig } from 'ant-design-vue/es/table'
import AntTabs, { TabPane } from 'ant-design-vue/es/tabs'
import AntTag from 'ant-design-vue/es/tag'
import AppLayout from '@/components/layout/AppLayout.vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import BusinessReportTrend from '@/components/admin/finance/BusinessReportTrend.vue'
import UsageDateRange from '@/components/usage/UsageDateRange.vue'
import {
  businessReportAPI, type BusinessAccountCostRow, type BusinessCostEntry, type BusinessCostInput, type BusinessCostRevision,
  type BusinessCurrency, type BusinessReportOverview, type SelfUseAPIKey, type SelfUseKeyState,
} from '@/api/admin/businessReport'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { getDateRangePresets } from '@/utils/dateInput'
import { isUsageCalendarDate, type UsageDateRangeValue } from '@/utils/usageDateRange'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
const labels = (key: string, args: Record<string, unknown> = {}) => t('admin.businessReport.' + key, args)
const tabs = [
  { key: 'overview', label: 'overview' }, { key: 'accounts', label: 'accountCosts' },
  { key: 'expenses', label: 'otherExpenses' }, { key: 'self-use', label: 'selfUseKeys' },
] as const
const activeTab = computed(() => tabs.find(item => item.key === route.query.tab)?.key || 'overview')
const presets = getDateRangePresets(timezone).filter(p => ['today', '7days', '30days', 'thisMonth'].includes(p.value))
const presetOptions = computed(() => presets.map(p => ({ value: p.value, label: t(p.labelKey) })))
const defaultRange = presets.find(p => p.value === '30days')!.getRange()
const range = computed<UsageDateRangeValue>(() => {
  const { start_date: start, end_date: end, preset } = route.query
  if (typeof start === 'string' && typeof end === 'string' && isUsageCalendarDate(start) && isUsageCalendarDate(end)) {
    return { startDate: start, endDate: end, preset: typeof preset === 'string' ? preset : null }
  }
  return { startDate: defaultRange.start, endDate: defaultRange.end, preset: '30days' }
})
function applyRange(value: UsageDateRangeValue) {
  void router.replace({ query: { ...route.query, start_date: value.startDate, end_date: value.endDate, preset: value.preset ?? undefined } })
}
function choosePreset(value: string | number) {
  const preset = presets.find(p => p.value === value)
  if (!preset) return
  const { start, end } = preset.getRange()
  applyRange({ startDate: start, endDate: end, preset: preset.value })
}

const costType = computed(() => route.query.cost === 'ip' ? 'proxy_purchase' : 'operating_expense')
const report = shallowRef<BusinessReportOverview>()
const accountRows = shallowRef<BusinessAccountCostRow[]>([])
const costRows = shallowRef<BusinessCostEntry[]>([])
const keyRows = shallowRef<SelfUseAPIKey[]>([])
const selectedEmails = ref<string[]>([])
const selectedKeys = ref<number[]>([])
const keyState = ref<SelfUseKeyState>('')
const accountState = ref('')
const includeVoided = ref(false)
const search = ref('')
const page = ref(1)
const pageSize = 20
const total = ref(0)
const noEmail = ref(0)
const loading = ref(false)
const error = ref('')
const saving = ref(false)
const effectiveAt = ref(dayjs().format('YYYY-MM-DD'))
let controller: AbortController | undefined
let searchTimer: ReturnType<typeof setTimeout> | undefined

async function refresh() {
  clearTimeout(searchTimer)
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  error.value = ''
  try {
    const query = { page: page.value, page_size: pageSize, search: search.value.trim() || undefined }
    if (activeTab.value === 'overview') {
      const data = await businessReportAPI.getOverview({
        start_date: range.value.startDate, end_date: range.value.endDate, timezone,
      }, current.signal)
      if (!current.signal.aborted) report.value = data
    } else if (activeTab.value === 'accounts') {
      const data = await businessReportAPI.getAccounts({ ...query, state: accountState.value }, current.signal)
      if (!current.signal.aborted) {
        accountRows.value = data.items
        total.value = data.total
        noEmail.value = data.no_email
      }
    } else if (activeTab.value === 'expenses') {
      const data = await businessReportAPI.listCosts({ ...query, type: costType.value, include_voided: includeVoided.value }, current.signal)
      if (!current.signal.aborted) {
        costRows.value = data.items
        total.value = data.total
      }
    } else {
      const data = await businessReportAPI.getSelfUseKeys({ ...query, state: keyState.value }, current.signal)
      if (!current.signal.aborted) {
        const lastPage = Math.max(1, Math.ceil(data.total / pageSize))
        if (query.page > lastPage) {
          page.value = lastPage
          void refresh()
          return
        }
        keyRows.value = data.items
        total.value = data.total
      }
    }
  } catch (cause) {
    if (!current.signal.aborted) error.value = extractApiErrorMessage(cause, labels('loadFailed'))
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}
watch([activeTab, costType], () => {
  clearTimeout(searchTimer)
  search.value = ''
  page.value = 1
  total.value = 0
  selectedEmails.value = []
  selectedKeys.value = []
  void refresh()
}, { immediate: true })
watch([() => range.value.startDate, () => range.value.endDate], () => {
  if (activeTab.value === 'overview') void refresh()
})
watch([accountState, includeVoided], () => { page.value = 1; selectedEmails.value = []; void refresh() })
onBeforeUnmount(() => { controller?.abort(); historyController?.abort(); clearTimeout(searchTimer) })

function changeTab(value: string | number) {
  void router.replace({ query: { ...route.query, tab: value === 'overview' ? undefined : String(value), cost: undefined } })
}
function changeCostType(value: string | number) {
  void router.replace({ query: { ...route.query, cost: value === 'proxy_purchase' ? 'ip' : undefined } })
}
function changeSearch(value: string) {
  search.value = value
  page.value = 1
  selectedEmails.value = []
  selectedKeys.value = []
  if (activeTab.value === 'self-use') {
    controller?.abort()
    loading.value = true
    error.value = ''
  }
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => { void refresh() }, 220)
}
function changeKeyState(value: unknown) {
  if (value !== '' && value !== 'self_use' && value !== 'revenue') return
  keyState.value = value
  page.value = 1
  selectedKeys.value = []
  void refresh()
}
function changePage(value: TablePaginationConfig) {
  page.value = value.current ?? 1
  selectedEmails.value = []
  selectedKeys.value = []
  void refresh()
}

const format = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 6 }))
const formatMoney = (value: number) => format.value.format(value)
const summaryFormat = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 4 }))
function withCurrency(value: number, unit: BusinessCurrency | null) {
  return unit === 'CNY' ? '¥' + formatMoney(value) : formatMoney(value) + ' ' + labels('unit')
}
const priceFormat = (value: number | null, unit: BusinessCurrency | null) => value == null ? '—' : withCurrency(value, unit)
const incomeTotals = computed(() => report.value ? [
  { key: 'revenue', value: report.value.revenue },
  { key: 'totalCost', value: report.value.total_cost },
  { key: 'profit', value: report.value.profit },
] : [])
const breakdown = computed(() => report.value ? [
  { key: 'usageCost', value: report.value.usage_cost },
  { key: 'accountPurchaseCost', value: report.value.account_purchase_cost, link: { tab: 'accounts' } },
  { key: 'proxyPurchaseCost', value: report.value.proxy_purchase_cost, link: { tab: 'expenses', cost: 'ip' } },
  { key: 'operatingCost', value: report.value.operating_cost, link: { tab: 'expenses' } },
] : [])
const accountColumns = computed<TableColumnsType<BusinessAccountCostRow>>(() => [
  { title: labels('accounts.email'), key: 'identity' },
  { title: labels('accounts.status'), key: 'status', width: 110 },
  { title: labels('accounts.price'), key: 'amount', width: 132, align: 'right' },
  { title: labels('accounts.credits'), key: 'credits', width: 130, align: 'right' },
  { title: labels('accounts.purchasedAt'), dataIndex: 'occurred_at', width: 126 },
  { title: labels('accounts.actions'), key: 'actions', width: 108 },
])
const costColumns = computed<TableColumnsType<BusinessCostEntry>>(() => [
  { title: costType.value === 'proxy_purchase' ? labels('ip') : labels('expenses.category'), key: 'category', width: 130 },
  { title: labels('expenses.description'), key: 'description', dataIndex: 'description' },
  { title: labels('amount'), key: 'amount', width: 125, align: 'right' },
  { title: labels('accounts.credits'), key: 'credits', width: 120, align: 'right' },
  { title: labels('expenses.occurredAt'), dataIndex: 'occurred_at', width: 128 },
  { title: labels('accounts.actions'), key: 'actions', width: 125 },
])
const keyColumns = computed<TableColumnsType<SelfUseAPIKey>>(() => [
  { title: labels('selfUse.keyName'), key: 'name', width: '24%' },
  { title: labels('selfUse.owner'), key: 'owner' },
  { title: labels('selfUse.status'), key: 'status', width: 120 },
  { title: labels('selfUse.effectiveAt'), key: 'effective_at', width: 160 },
  { title: labels('accounts.actions'), key: 'actions', width: 124 },
])
const keyStateOptions = computed<{ value: SelfUseKeyState; label: string }[]>(() => [
  { value: '', label: labels('selfUse.all') },
  { value: 'self_use', label: labels('selfUse.enabled') },
  { value: 'revenue', label: labels('selfUse.disabled') },
])
const selectedKeyRows = computed(() => keyRows.value.filter(key => selectedKeys.value.includes(key.id)))
const selectedIncomeKeys = computed(() => selectedKeyRows.value.filter(key => !key.self_use).map(key => key.id))
const selectedSelfUseKeys = computed(() => selectedKeyRows.value.filter(key => key.self_use).map(key => key.id))
const pagination = computed(() => ({ current: page.value, pageSize, total: total.value, showSizeChanger: false,
  showTotal: (count: number) => labels('count', { count }) }))
const accountSelection = computed(() => ({
  selectedRowKeys: selectedEmails.value,
  onChange: (keys: (string | number)[]) => { selectedEmails.value = keys.map(String) },
  getCheckboxProps: (record: Record<string, unknown>) => ({ disabled: Boolean(record.cost_id) }),
}))
const keySelection = computed(() => ({
  selectedRowKeys: selectedKeys.value,
  onChange: (keys: (string | number)[]) => { selectedKeys.value = keys.map(Number) },
  getCheckboxProps: () => ({ disabled: loading.value || saving.value || Boolean(error.value) }),
}))

type EditorMode = 'account' | 'expense' | 'ip' | 'void'
const editor = shallowRef<{ mode: EditorMode; id?: number; emails?: string[]; name?: string; rate?: number; currency?: BusinessCurrency }>()
const amount = ref<number>()
const currency = ref<BusinessCurrency>('CNY')
const category = ref('server')
const occurredAt = ref(dayjs().format('YYYY-MM-DD'))
const description = ref('')
const revisions = shallowRef<BusinessCostRevision[]>()
const historyLoading = ref(false)
const historyError = ref(false)
const currentRate = ref<number>()
let historyController: AbortController | undefined
const categories = computed(() => ['server', 'traffic', 'tax', 'other'].map(value => ({
  value, label: labels('expenses.' + value),
})))
const editorTitle = computed(() => {
  const state = editor.value
  if (!state) return ''
  if (state.mode === 'void') return labels('expenses.void')
  if (state.mode === 'account') return labels(state.id ? 'accounts.edit' : 'accounts.add')
  if (state.mode === 'ip') return labels('editIP')
  return labels(state.id ? 'expenses.edit' : 'expenses.add')
})
const lockedRate = computed(() => currency.value === 'CNY' && editor.value?.currency === 'CNY'
  ? editor.value?.rate : currentRate.value)

function openEditor(mode: EditorMode, row?: BusinessCostEntry | BusinessAccountCostRow, emails?: string[]) {
  historyController?.abort()
  revisions.value = undefined
  historyError.value = false
  historyLoading.value = false
  const id = row && ('id' in row ? row.id : row.cost_id ?? undefined)
  const name = row && ('id' in row ? row.name : row.email)
  editor.value = { mode, id, name, emails: emails ?? (row && !('id' in row) ? [row.email] : undefined),
    rate: row?.exchange_rate ?? undefined, currency: row?.currency ?? undefined }
  amount.value = row?.amount ?? undefined
  currency.value = row?.currency ?? 'CNY'
  category.value = row && 'category' in row ? row.category : 'server'
  occurredAt.value = row?.occurred_at ?? dayjs().format('YYYY-MM-DD')
  description.value = mode === 'void' ? '' : row?.description ?? ''
  if (mode !== 'void') {
    currentRate.value = undefined
    void businessReportAPI.getExchangeRate().then(res => { currentRate.value = res.cny_to_credit }).catch(() => {})
  }
}

async function openHistory() {
  const id = editor.value?.id
  if (!id) return
  const current = new AbortController()
  historyController?.abort()
  historyController = current
  historyLoading.value = true
  historyError.value = false
  try {
    const data = await businessReportAPI.getCostHistory(id, current.signal)
    if (!current.signal.aborted) revisions.value = data
  } catch {
    if (!current.signal.aborted) historyError.value = true
  } finally {
    if (!current.signal.aborted) historyLoading.value = false
  }
}
function closeEditor() {
  historyController?.abort()
  editor.value = undefined
}

async function saveEditor() {
  const state = editor.value
  if (saving.value || !state) return
  if ((state.mode === 'void' || state.mode === 'expense') && !description.value.trim() ||
      state.mode !== 'void' && (amount.value == null || !occurredAt.value)) {
    app.showWarning(labels('required'))
    return
  }
  saving.value = true
  try {
    if (state.mode === 'void' && state.id) {
      await businessReportAPI.voidExpense(state.id, description.value.trim())
      app.showSuccess(labels('expenses.voided'))
    } else {
      const draft: BusinessCostInput = { amount: amount.value!, currency: currency.value,
        occurred_at: occurredAt.value, description: description.value.trim(), category: state.mode === 'expense' ? category.value : undefined }
      if (state.id) {
        await businessReportAPI.updateCost(state.id, draft)
        app.showSuccess(labels('saved'))
      } else if (state.mode === 'expense') {
        await businessReportAPI.createExpense(draft)
        app.showSuccess(labels('saved'))
      } else if (state.emails?.length) {
        const { amount: totalAmount, ...details } = draft
        const result = await businessReportAPI.createAccountPurchaseBatch({ ...details, emails: state.emails, total_amount: totalAmount })
        app.showSuccess(t('admin.accounts.dataImportPurchaseSaved', result))
      }
    }
    closeEditor()
    selectedEmails.value = []
    await refresh()
  } catch (cause) {
    app.showError(extractApiErrorMessage(cause, labels('unknownError')))
  } finally {
    saving.value = false
  }
}

async function setSelfUse(ids: number[], selfUse: boolean) {
  if (!ids.length || saving.value || loading.value || error.value) return
  saving.value = true
  try {
    await businessReportAPI.updateSelfUseKeys({ key_ids: ids, self_use: selfUse, effective_at: effectiveAt.value, timezone })
    selectedKeys.value = []
    app.showSuccess(labels('selfUse.updated'))
    if (activeTab.value === 'self-use') await refresh()
  } catch (cause) {
    app.showError(extractApiErrorMessage(cause, labels('unknownError')))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div class="business-report-page">
      <AntTabs :active-key="activeTab" @change="changeTab">
        <template #rightExtra>
            <VideoRecords admin report/>
          <AntButton :loading="loading" @click="refresh">
            <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
          </AntButton>
        </template>
        <TabPane v-for="tab in tabs" :key="tab.key" :tab="labels(tab.label)">
          <template v-if="activeTab === tab.key">
            <AntAlert v-if="error" class="report-alert" type="warning" show-icon :message="error" />
            <section v-if="activeTab === 'overview'" class="report-content" :aria-busy="loading">
              <div class="report-toolbar">
                <AntSegmented :value="range.preset ?? ''" :options="presetOptions" :aria-label="t('dates.selectDateRange')" @change="choosePreset" />
                <UsageDateRange :start-date="range.startDate" :end-date="range.endDate" date-only @change="applyRange" />
                <span class="report-hint">{{ labels('usageBasis') }}</span>
              </div>
              <AntSkeleton v-if="loading && !report" active :paragraph="{ rows: 7 }" />
              <template v-else-if="report && !error">
                <AntCard size="small">
                  <dl class="report-totals">
                    <div v-for="item in incomeTotals" :key="item.key" :class="{ 'report-negative': item.key === 'profit' && item.value < 0 }">
                      <dt>{{ labels(item.key) }}</dt>
                      <dd :title="formatMoney(item.value)">{{ summaryFormat.format(item.value) }} <small>{{ labels('unit') }}</small></dd>
                    </div>
                    <div>
                      <dt>{{ labels('margin') }}</dt>
                      <dd>{{ report.profit_margin == null ? '—' : formatMoney(Math.round(report.profit_margin * 100) / 100) + '%' }}</dd>
                    </div>
                  </dl>
                </AntCard>
                <div class="report-charts">
                  <AntCard size="small" :title="labels('trend')">
                    <BusinessReportTrend class="report-trend" :points="report.trend" />
                  </AntCard>
                  <AntCard size="small" :title="labels('costBreakdown')">
                    <dl class="report-breakdown">
                      <div v-for="item in breakdown" :key="item.key">
                        <dt>
                          <RouterLink v-if="item.link" :to="{ query: { ...route.query, ...item.link } }">{{ labels(item.key) }}</RouterLink>
                          <template v-else>{{ labels(item.key) }}</template>
                        </dt>
                        <dd :title="formatMoney(item.value)">{{ summaryFormat.format(item.value) }}</dd>
                      </div>
                      <div class="report-self-use">
                        <dt><RouterLink :to="{ query: { tab: 'self-use' } }">{{ labels('selfUseCost') }}</RouterLink></dt>
                        <dd>{{ formatMoney(report.self_use_cost) }}</dd>
                      </div>
                    </dl>
                    <p class="report-hint">{{ labels('selfUseSubset') }}</p>
                  </AntCard>
                </div>
              </template>
            </section>

            <section v-else-if="activeTab === 'accounts'" class="report-content">
              <div class="report-toolbar">
                <AntInput :value="search" allow-clear :maxlength="120" :placeholder="labels('accounts.search')" :aria-label="labels('accounts.search')" @update:value="changeSearch">
                  <template #prefix><SearchOutlined /></template>
                </AntInput>
                <AntSelect v-model:value="accountState" :aria-label="labels('accounts.status')" :options="[
                  { value: '', label: labels('allCosts') }, { value: 'missing', label: labels('missingCosts') }, { value: 'recorded', label: labels('recordedCosts') },
                ]" />
                <span v-if="noEmail" class="report-hint">{{ labels('accountsWithoutEmail', { count: noEmail }) }}</span>
                <AntButton v-if="selectedEmails.length" type="primary" class="report-toolbar-end" @click="openEditor('account', undefined, selectedEmails)">
                  {{ labels('batchAdd', { count: selectedEmails.length }) }}
                </AntButton>
              </div>
              <AntTable :columns="accountColumns" :data-source="accountRows" :row-selection="accountSelection" :loading="loading"
                :pagination="pagination" :scroll="{ x: 790 }" row-key="email" @change="changePage">
                <template #bodyCell="{ column, record }">
                  <div v-if="column.key === 'identity'" class="report-identity">
                    <span>{{ record.email }}</span>
                    <small v-if="record.platforms">{{ record.platforms }} · {{ labels('linkedAccounts', { count: record.account_count }) }}</small>
                    <small v-else-if="record.name !== record.email">{{ record.name }}</small>
                  </div>
                  <AntTag v-else-if="column.key === 'status'" :color="record.status === 'active' ? 'success' : 'default'">
                    {{ labels('accounts.' + record.status) }}
                  </AntTag>
                  <template v-else-if="column.key === 'amount'">{{ priceFormat(record.amount, record.currency) }}</template>
                  <template v-else-if="column.key === 'credits'">{{ record.credit_amount == null ? '—' : formatMoney(record.credit_amount) }}</template>
                  <AntButton v-else-if="column.key === 'actions'" type="link" size="small" @click="openEditor('account', record as BusinessAccountCostRow)">
                    {{ labels(record.cost_id ? 'accounts.edit' : 'accounts.add') }}
                  </AntButton>
                </template>
              </AntTable>
            </section>

            <section v-else-if="activeTab === 'expenses'" class="report-content">
              <div class="report-toolbar">
                <AntSegmented :value="costType" :options="[
                  { value: 'operating_expense', label: labels('operatingCost') }, { value: 'proxy_purchase', label: labels('proxyPurchaseCost') },
                ]" @change="changeCostType" />
                <AntInput :value="search" allow-clear :maxlength="120" :placeholder="labels('searchCosts')" :aria-label="labels('searchCosts')" @update:value="changeSearch">
                  <template #prefix><SearchOutlined /></template>
                </AntInput>
                <AntButton v-if="costType === 'operating_expense'" :type="includeVoided ? 'primary' : 'default'" :aria-pressed="includeVoided" @click="includeVoided = !includeVoided">
                  {{ labels('showVoided') }}
                </AntButton>
                <AntButton v-if="costType === 'operating_expense'" class="report-toolbar-end" type="primary" @click="openEditor('expense')">
                  <template #icon><PlusOutlined /></template>{{ labels('expenses.add') }}
                </AntButton>
                <RouterLink v-else class="report-toolbar-end" to="/admin/proxies">{{ labels('openIP') }}</RouterLink>
              </div>
              <AntTable :columns="costColumns" :data-source="costRows" :loading="loading" :pagination="pagination"
                :scroll="{ x: 765 }" row-key="id" @change="changePage">
                <template #bodyCell="{ column, record }">
                  <template v-if="column.key === 'category'">{{ record.type === 'proxy_purchase' ? record.name : labels('expenses.' + record.category) }}</template>
                  <template v-else-if="column.key === 'description'">
                    <span class="report-text">{{ record.description || '—' }}</span>
                    <small v-if="record.voided_at" class="report-hint">{{ labels('expenses.voidReason') }}：{{ record.void_reason }}</small>
                  </template>
                  <template v-else-if="column.key === 'amount'">{{ priceFormat(record.amount, record.currency) }}</template>
                  <template v-else-if="column.key === 'credits'">{{ formatMoney(record.credit_amount) }}</template>
                  <template v-else-if="column.key === 'actions'">
                    <AntTag v-if="record.voided_at">{{ labels('voidedStatus') }}</AntTag>
                    <template v-else>
                      <AntButton type="link" size="small" @click="openEditor(record.type === 'proxy_purchase' ? 'ip' : 'expense', record as BusinessCostEntry)">{{ t('common.edit') }}</AntButton>
                      <AntButton v-if="record.type === 'operating_expense'" type="link" danger size="small" @click="openEditor('void', record as BusinessCostEntry)">{{ labels('expenses.void') }}</AntButton>
                    </template>
                  </template>
                </template>
              </AntTable>
            </section>

            <section v-else class="report-content">
              <div class="report-toolbar report-key-toolbar">
                <AntInput :value="search" allow-clear :maxlength="320" :placeholder="labels('selfUse.search')"
                  :aria-label="labels('selfUse.search')" @update:value="changeSearch" @press-enter="refresh">
                  <template #prefix><SearchOutlined /></template>
                </AntInput>
                <AntSelect class="report-key-filter" :value="keyState" :options="keyStateOptions"
                  :aria-label="labels('selfUse.status')" @update:value="changeKeyState" />
                <div class="report-toolbar-end report-key-effective">
                  <label for="business-effective-day">{{ labels('selfUse.effectiveAt') }}</label>
                  <AntDatePicker id="business-effective-day" v-model:value="effectiveAt" value-format="YYYY-MM-DD"
                    :allow-clear="false" :disabled="saving" :disabled-date="date => date.isAfter(dayjs(), 'day')" />
                </div>
              </div>
              <div class="report-key-context">
                <p class="report-hint">{{ labels('selfUse.hint') }}</p>
                <div v-if="selectedKeys.length" class="report-key-batch">
                  <AntButton v-if="selectedIncomeKeys.length" type="primary" size="small" :loading="saving" :disabled="loading || Boolean(error)"
                    @click="setSelfUse(selectedIncomeKeys, true)">{{ labels('markSelfUse') }}（{{ selectedIncomeKeys.length }}）</AntButton>
                  <AntButton v-if="selectedSelfUseKeys.length" size="small" :loading="saving" :disabled="loading || Boolean(error)"
                    @click="setSelfUse(selectedSelfUseKeys, false)">{{ labels('unmarkSelfUse') }}（{{ selectedSelfUseKeys.length }}）</AntButton>
                </div>
              </div>

              <AntTable size="middle" table-layout="fixed" :columns="keyColumns" :data-source="keyRows" :row-selection="keySelection" :loading="loading"
                :locale="{ emptyText: labels('selfUse.noKeys') }" :pagination="total > pageSize ? pagination : false"
                :scroll="{ x: 735 }" row-key="id" @change="changePage">
                <template #bodyCell="{ column, record }">
                  <div v-if="column.key === 'name'" class="report-key-name">
                    <span class="report-key-value" :title="record.name">{{ record.name }}</span><small>#{{ record.id }}</small>
                  </div>
                  <div v-else-if="column.key === 'owner'" class="report-identity">
                    <span class="report-key-value" :title="record.owner_email">{{ record.owner_email || '#' + record.owner_user_id }}</span>
                    <small v-if="record.owner_username" class="report-key-value" :title="record.owner_username">{{ record.owner_username }}</small>
                  </div>
                  <AntTag v-else-if="column.key === 'status'" :color="record.self_use ? 'processing' : 'default'">
                    {{ labels(record.self_use ? 'selfUse.enabled' : 'selfUse.disabled') }}
                  </AntTag>
                  <template v-else-if="column.key === 'effective_at'">{{ record.effective_at ? dayjs(record.effective_at).format('YYYY-MM-DD HH:mm') : '—' }}</template>
                  <AntButton v-else-if="column.key === 'actions'" class="report-key-action" type="text" size="small"
                    :disabled="loading || saving || Boolean(error)" @click="setSelfUse([record.id], !record.self_use)">
                    {{ labels(record.self_use ? 'unmarkSelfUse' : 'markSelfUse') }}
                  </AntButton>
                </template>
              </AntTable>
            </section>
          </template>
        </TabPane>
      </AntTabs>

      <AccountDrawer :show="Boolean(editor)" :title="editorTitle" :busy="saving" @close="closeEditor">
        <form v-if="editor" id="business-cost-editor" class="report-editor" @submit.prevent="saveEditor">
          <AntAlert v-if="editor.mode === 'void'" type="warning" show-icon :message="labels('expenses.voidConfirm')" />
          <div v-if="editor.name && editor.mode !== 'void'" class="report-editor-subject">{{ editor.name }}</div>
          <template v-if="editor.mode !== 'void'">
            <div v-if="editor.mode === 'expense'" class="report-editor-field">
              <label for="business-expense-category">{{ labels('expenses.category') }}</label>
              <AntSelect id="business-expense-category" v-model:value="category" :options="categories" />
            </div>
            <div class="report-editor-row">
              <div class="report-editor-field">
                <label for="business-cost-amount">{{ labels((editor.emails?.length ?? 0) > 1 ? 'batchTotal' : 'amount') }}</label>
                <AntInputNumber id="business-cost-amount" v-model:value="amount" :precision="6" :min="0" :controls="false" />
              </div>
              <div class="report-editor-field">
                <label for="business-cost-currency">{{ labels('accounts.currency') }}</label>
                <AntSelect id="business-cost-currency" v-model:value="currency" :options="[
                  { value: 'CNY', label: labels('accounts.cny') }, { value: 'CREDIT', label: labels('accounts.credit') },
                ]" />
              </div>
            </div>
            <small v-if="currency === 'CNY'" class="report-hint">
              {{ lockedRate == null ? labels('accounts.rateHint') : labels('rateValue', { rate: formatMoney(lockedRate) }) }}
            </small>
            <small v-if="(editor.emails?.length ?? 0) > 1" class="report-hint">{{ labels('importHint') }}</small>
            <div class="report-editor-field">
              <label for="business-cost-date">{{ labels(editor.mode === 'expense' ? 'expenses.occurredAt' : 'accounts.date') }}</label>
              <AntDatePicker id="business-cost-date" v-model:value="occurredAt" :allow-clear="false" value-format="YYYY-MM-DD" />
            </div>
          </template>
          <div class="report-editor-field">
            <label for="business-cost-note">{{ labels(editor.mode === 'void' ? 'expenses.voidReason' : 'expenses.description') }}</label>
            <Textarea id="business-cost-note" v-model:value="description" :maxlength="editor.mode === 'void' ? 300 : 1000"
              :rows="3" :placeholder="labels('expenses.descriptionPlaceholder')" />
          </div>
          <div v-if="editor.id && editor.mode !== 'void'" class="report-history">
            <AntButton type="link" :loading="historyLoading" @click="openHistory">{{ labels('history') }}</AntButton>
            <p v-if="historyError" class="report-hint">{{ labels('loadFailed') }}</p>
            <p v-else-if="revisions && revisions.length === 0" class="report-hint">{{ labels('noHistory') }}</p>
            <ul v-else-if="revisions">
              <li v-for="(revision, index) in revisions" :key="index">
                <small>{{ dayjs(revision.changed_at).format('YYYY-MM-DD HH:mm') }} · #{{ revision.changed_by }}</small>
                <span>{{ withCurrency(revision.before.source_amount, revision.before.currency) }} → {{ withCurrency(revision.after.source_amount, revision.after.currency) }}</span>
                <small>{{ revision.before.occurred_at }} → {{ revision.after.occurred_at }}</small>
                <small v-if="revision.before.description !== revision.after.description">{{ revision.before.description || '—' }} → {{ revision.after.description || '—' }}</small>
              </li>
            </ul>
          </div>
        </form>
        <template #footer>
          <AntButton :disabled="saving" @click="closeEditor">{{ t('common.cancel') }}</AntButton>
          <AntButton type="primary" html-type="submit" form="business-cost-editor" :danger="editor?.mode === 'void'" :loading="saving">
            {{ editor?.mode === 'void' ? labels('expenses.void') : t('common.save') }}
          </AntButton>
        </template>
      </AccountDrawer>
    </div>
  </AppLayout>
</template>

<style scoped>
.business-report-page, .report-content, .report-editor, .report-editor-field { display: grid; gap: 14px; min-width: 0; }
.business-report-page :deep(.ant-tabs-nav) { margin-bottom: 0; }
.business-report-page :deep(.ant-tabs-content-holder) { padding-block-start: 14px; }
.report-alert { margin-bottom: 10px; }
.report-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
.report-toolbar > .ant-input-affix-wrapper { width: min(100%, 270px); }
.report-toolbar-end { margin-inline-start: auto; }
.report-hint, .report-totals small, .report-identity small, .report-history small { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.report-key-toolbar > .ant-input-affix-wrapper { width: min(100%, 310px); }
.report-key-filter { min-width: 126px; }
.report-key-effective, .report-key-context, .report-key-batch { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.report-key-effective .ant-picker { width: 145px; }
.report-key-context { justify-content: space-between; }
.report-key-context p { margin: 0; }
.report-key-name { display: flex; align-items: baseline; gap: 7px; }
.report-key-name small { flex-shrink: 0; color: var(--ikun-muted); font-size: 12px; }
.report-key-value { display: block; min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.report-key-action.ant-btn { border-color: transparent; box-shadow: none; }
.report-key-action.ant-btn:not(:disabled) { color: var(--ikun-accent); }
.report-totals { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); margin: 0; }
.report-totals > div { display: grid; gap: 5px; padding: 3px 12px; }
.report-totals > div + div { border-inline-start: 1px solid var(--ikun-line); }
.report-totals dt { color: var(--ikun-muted); }
.report-totals dd { margin: 0; font-size: 19px; overflow-wrap: anywhere; }
.report-totals dd, .report-breakdown dd { font-variant-numeric: tabular-nums; }
.report-negative dd { color: var(--ant-color-error, #c14b42); }
.report-charts { display: grid; grid-template-columns: minmax(0, 2.5fr) minmax(225px, 1fr); gap: 14px; }
.report-trend { height: 275px; }
.report-breakdown { margin: 0; }
.report-breakdown > div { display: flex; justify-content: space-between; gap: 12px; padding: 8px 0; }
.report-breakdown dd { margin: 0; text-align: end; overflow-wrap: anywhere; }
.report-self-use { border-block-start: 1px solid var(--ikun-line); }
.report-identity, .report-text { display: grid; gap: 3px; overflow-wrap: anywhere; }
.report-editor-field { gap: 5px; }
.report-editor-field :is(.ant-select, .ant-picker, .ant-input-number) { width: 100%; }
.report-editor-row { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr); gap: 12px; }
.report-editor-subject { padding: 9px 12px; border: 1px solid var(--ikun-line); border-radius: 7px; overflow-wrap: anywhere; }
.report-history { border-block-start: 1px solid var(--ikun-line); padding-block-start: 9px; }
.report-history .ant-btn { padding-inline: 0; }
.report-history ul { margin: 5px 0 0; padding: 0; list-style: none; }
.report-history li { display: grid; gap: 3px; padding: 8px 0; border-block-end: 1px solid var(--ikun-line); }
@media (max-width: 790px) { .report-charts { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 620px) {
  .report-totals { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px 0; }
  .report-totals > div:nth-child(odd) { border-inline-start: 0; }
  .report-toolbar-end { margin-inline-start: 0; }
}
</style>
