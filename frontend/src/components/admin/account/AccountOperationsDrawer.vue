<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebounceFn } from '@vueuse/core'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import Pagination from '@/components/usage/UsagePagination.vue'
import AntSpin from 'ant-design-vue/es/spin'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import { ArrowLeftOutlined, ClockCircleOutlined, PlayCircleOutlined, ReloadOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AccountDrawer from './AccountDrawer.vue'
import AccountTimerModal from './AccountTimerModal.vue'
import AccountAutomationPanel from '@/components/account/AccountAutomationPanel.vue'
import AccountWarmupPanel from '@/components/admin/account-warmup/AccountWarmupPanel.vue'
import DataTable from '@/components/common/DataTable.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import * as accountsAPI from '@/api/admin/accounts'
import { schedulableTimersAPI, type ScheduleSummary } from '@/api/admin/schedulableTimers'
import { platformLabel } from '@/utils/platformColors'
import { formatDateTime } from '@/utils/format'
import type { Account, AccountListItem } from '@/types'

const props = defineProps<{
  account?: Account | null
  initialTab: 'warmup' | 'timer' | 'tests' | 'automation'
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const tab = ref(props.initialTab === 'tests' ? 'timer' : props.initialTab)
const timerTab = ref<'timer' | 'tests'>(props.initialTab === 'tests' ? 'tests' : 'timer')
const current = shallowRef<Account | null>(null)
const requestedAccount = shallowRef<{ id: number; tests: boolean } | null>(null)
const accounts = shallowRef<AccountListItem[]>([])
const summaries = shallowRef<Record<number, ScheduleSummary>>({})
const loadingSummaries = ref(false)
const search = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const loading = ref(false)
const loadingAccount = ref(false)
const error = ref('')
const warmup = ref<InstanceType<typeof AccountWarmupPanel>>()
const timer = ref<InstanceType<typeof AccountTimerModal>>()
const automation = ref<InstanceType<typeof AccountAutomationPanel>>()
const busy = computed(() => !!(warmup.value?.busy || timer.value?.busy || automation.value?.busy))
const blocked = computed(() => !!(warmup.value?.confirming || timer.value?.confirming))
const globalOverview = computed(() => !requestedAccount.value && tab.value !== 'warmup')
const supportsWarmup = computed(() => current.value?.platform === 'anthropic' && current.value.type === 'oauth' &&
  !current.value.parent_account_id && current.value.extra?.synthetic_ui_test !== true)
const hasWarmupTab = computed(() => !current.value || supportsWarmup.value || tab.value === 'warmup')
const hasAutomationTab = computed(() => !current.value || current.value.type === 'apikey' || tab.value === 'automation')
const showCloseFooter = computed(() => globalOverview.value || (requestedAccount.value && !current.value) ||
  (current.value && (tab.value === 'automation' && current.value.type !== 'apikey' || tab.value === 'warmup' && !supportsWarmup.value)))
const columns = computed(() => [
  { key: 'name', label: t('admin.accounts.columns.name') },
  { key: 'status', label: t('admin.accounts.columns.status'), width: 84 },
  ...(tab.value === 'timer' ? [
    { key: 'timers', label: t('accountTimer.title'), width: 212 },
    { key: 'tests', label: t('admin.scheduledTests.title'), width: 213 },
  ] : [{ key: 'automation', label: t('admin.accounts.automation.title') }]),
  { key: 'actions', label: t('common.actions'), width: tab.value === 'timer' ? 172 : 100 },
])
let listRequest: AbortController | undefined
let accountVersion = 0
let disposed = false
function stopOverview() {
  listRequest?.abort()
  loading.value = false
  loadingSummaries.value = false
}
onBeforeUnmount(() => { disposed = true; stopOverview(); accountVersion++ })

async function loadAccounts() {
  if (disposed || !globalOverview.value) return
  stopOverview()
  const request = new AbortController()
  listRequest = request
  const { signal } = request
  loading.value = true
  error.value = ''
  accounts.value = []
  summaries.value = {}
  total.value = 0
  try {
    const data = await accountsAPI.list(page.value, pageSize.value, {
      search: search.value.trim(), lite: '1',
      ...(tab.value === 'automation' ? { type: 'apikey' } : {}),
    }, { signal })
    if (signal.aborted) return
    accounts.value = data.items
    total.value = data.total
    loading.value = false
    if (tab.value !== 'timer' || !data.items.length) return
    // 只取本页启停和测试计划摘要，历史与表单留到选中账号后再读。
    loadingSummaries.value = true
    const result = await schedulableTimersAPI.summaries(data.items.map(item => item.id), signal)
    if (!signal.aborted) summaries.value = result ?? {}
  } catch {
    if (!signal.aborted) error.value = t(loadingSummaries.value ? 'admin.accounts.summaryUnavailable' : 'admin.accounts.operationsLoadError')
  } finally {
    if (!signal.aborted) {
      loading.value = false
      loadingSummaries.value = false
    }
  }
}
async function chooseAccount(id: number, tests = false) {
  if (busy.value || blocked.value) return
  const version = ++accountVersion
  requestedAccount.value = { id, tests }
  stopOverview()
  loadingAccount.value = true
  error.value = ''
  timerTab.value = tests ? 'tests' : 'timer'
  try {
    const account = await accountsAPI.getById(id)
    if (version === accountVersion) current.value = account
  } catch {
    if (version === accountVersion) error.value = t('admin.accounts.operationsLoadError')
  } finally {
    if (version === accountVersion) loadingAccount.value = false
  }
}
function retry() {
  const target = requestedAccount.value
  if (target) void chooseAccount(target.id, target.tests)
  else void loadAccounts()
}
function showAllAccounts() {
  if (busy.value || blocked.value) return
  accountVersion++
  loadingAccount.value = false
  current.value = null
  requestedAccount.value = null
  error.value = ''
  if (globalOverview.value) void loadAccounts()
}
const searchAccounts = useDebounceFn(() => { if (page.value === 1) void loadAccounts(); else page.value = 1 }, 250)
watch(pageSize, () => { page.value = 1 })
watch([page, pageSize], loadAccounts)
watch(tab, () => {
  error.value = ''
  if (globalOverview.value) {
    if (page.value === 1) void loadAccounts()
    else page.value = 1
  } else if (!requestedAccount.value) {
    stopOverview()
  }
})
watch(() => props.account?.id, id => {
  current.value = null
  if (id) void chooseAccount(id, props.initialTab === 'tests')
  else if (tab.value !== 'warmup') void loadAccounts()
}, { immediate: true })
</script>

<template>
  <AccountDrawer show flush :title="t('admin.accounts.operationsTitle')" :account="current" width="extra-wide" :page="`${tab}-${current?.id ?? 'all'}`" :busy="busy" :blocked="blocked" @close="emit('close')">
    <template v-if="requestedAccount" #extra>
      <AntButton size="small" type="text" class="operations-back" :disabled="busy || blocked" @click="showAllAccounts"><template #icon><ArrowLeftOutlined /></template>{{ t('admin.accounts.allAccounts') }}</AntButton>
    </template>
    <div class="account-operations">
      <AntAlert v-if="error" type="error" show-icon :message="error">
        <template #action><AntButton size="small" @click="retry">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <AntSpin v-if="loadingAccount" class="operations-loading" />
      <AntTabs v-else-if="!requestedAccount || current" v-model:active-key="tab" :tab-bar-gutter="28" class="operations-tabs"
        :class="{ 'is-overview': globalOverview, 'timer-only': !hasWarmupTab && !hasAutomationTab }">
        <AntTabPane v-if="hasWarmupTab" key="warmup" :tab="t('admin.accounts.warmupTitle')" :disabled="(busy || blocked) && tab !== 'warmup'">
          <AntAlert v-if="current && !supportsWarmup" type="info" show-icon :message="t('admin.accounts.warmupUnsupported')" />
          <AccountWarmupPanel v-else ref="warmup" show embedded :account-id="current?.id ?? null" @close="emit('close')" />
        </AntTabPane>
        <AntTabPane key="timer" :tab="t('accountTimer.schedules')" :disabled="(busy || blocked) && tab !== 'timer'">
          <AccountTimerModal v-if="current" ref="timer" :account="current" :initial-tab="timerTab" embedded @close="emit('close')" />
        </AntTabPane>
        <AntTabPane v-if="hasAutomationTab" key="automation" :tab="t('admin.accounts.automation.title')" :disabled="(busy || blocked) && tab !== 'automation'">
          <AccountAutomationPanel v-if="current?.type === 'apikey'" ref="automation" :account="current" embedded @close="emit('close')" />
          <AntAlert v-else-if="current" type="info" show-icon :message="t('admin.accounts.automationApiKeyOnly')" />
        </AntTabPane>
      </AntTabs>
      <div v-if="globalOverview" class="operations-overview">
        <div class="operations-toolbar">
          <AntInput v-model:value="search" allow-clear :placeholder="t('admin.accounts.searchAccounts')" :aria-label="t('admin.accounts.searchAccounts')" @change="searchAccounts" />
          <AntButton :loading="loading || loadingSummaries" @click="loadAccounts"><template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}</AntButton>
        </div>
        <DataTable :columns="columns" :data="accounts" :loading="loading" :expandable-actions="false" row-key="id" fluid>
          <template #cell-name="{ row }">
            <span class="operations-name"><PlatformBrandIcon :platform="row.platform" :size="19" /><span>{{ row.name }}</span></span>
            <p class="operations-secondary">{{ platformLabel(row.platform) }} · #{{ row.id }}</p>
          </template>
          <template #cell-status="{ row }">{{ t(`admin.accounts.status.${row.status}`) }}</template>
          <template #cell-timers="{ row }">
            <AntSpin v-if="loadingSummaries" size="small" />
            <template v-else-if="summaries[row.id]?.tasks">
              <div v-for="task in summaries[row.id].tasks" :key="task.action">
                {{ t(`accountTimer.${task.action}`) }}<p class="operations-secondary">{{ formatDateTime(task.execute_at) }}</p>
              </div>
              <template v-if="summaries[row.id].recurring">
                <div v-for="(period, index) in summaries[row.id].recurring?.periods" :key="index">{{ period.start }}–{{ period.end }}</div>
                <p class="operations-secondary">
                  <span v-if="summaries[row.id].recurring?.weekdays_only">{{ t('accountTimer.weekdays') }} · </span>{{ summaries[row.id].recurring?.timezone }}
                </p>
              </template>
              <span v-else-if="!summaries[row.id].tasks.length" class="operations-secondary">{{ t('accountTimer.noPlan') }}</span>
            </template>
            <span v-else>—</span>
          </template>
          <template #cell-tests="{ row }">
            <AntSpin v-if="loadingSummaries" size="small" />
            <template v-else-if="summaries[row.id]?.tests">
              <div v-for="plan in summaries[row.id].tests" :key="plan.id">
                <span>{{ plan.model_id }}</span>
                <p class="operations-secondary">{{ plan.cron_expression }} · {{ t(plan.enabled ? 'common.enabled' : 'common.disabled') }}</p>
              </div>
              <span v-if="!summaries[row.id].tests.length" class="operations-secondary">{{ t('admin.scheduledTests.noPlans') }}</span>
            </template>
            <span v-else>—</span>
          </template>
          <template #cell-automation="{ row }">
            <template v-if="row.extra?.account_automation"><div>{{ t(row.extra.account_automation.model_sync ? 'admin.accounts.modelSyncEnabled' : 'admin.accounts.modelSyncDisabled') }}</div><span class="operations-secondary">{{ t(`admin.accounts.automation.${row.extra.account_automation.rate_guard || 'off'}`) }}</span></template>
            <span v-else class="operations-secondary">{{ t('admin.accounts.viewAccountSettings') }}</span>
          </template>
          <template #cell-actions="{ row }">
            <div class="operations-row-actions">
              <AntButton type="text" size="small" @click="chooseAccount(row.id)">
                <ClockCircleOutlined v-if="tab === 'timer'" /><SettingOutlined v-else />
                <span>{{ t(tab === 'timer' ? 'accountTimer.title' : 'admin.accounts.configureOperations') }}</span>
              </AntButton>
              <AntButton v-if="tab === 'timer'" type="link" size="small" @click="chooseAccount(row.id, true)">
                <PlayCircleOutlined /><span>{{ t('admin.scheduledTests.title') }}</span>
              </AntButton>
            </div>
          </template>
        </DataTable>
        <Pagination v-model:page="page" v-model:page-size="pageSize" :total="total" :loading="loading" class="operations-pagination" />
      </div>
    </div>
    <template v-if="showCloseFooter" #footer><AntButton @click="emit('close')">{{ t('common.close') }}</AntButton></template>
  </AccountDrawer>
</template>

<style scoped>
.account-operations { display: flex; flex-direction: column; min-width: 0; height: 100%; overflow-wrap: anywhere; }
.account-operations > .ant-alert { margin: 12px var(--drawer-gutter) 0; }
.operations-tabs, .operations-overview { flex: 1; min-height: 0; }
.operations-tabs.is-overview { flex: none; }
.operations-tabs.timer-only > :deep(.ant-tabs-nav) { display: none; }
.operations-tabs > :deep(.ant-tabs-nav) { margin: 4px var(--drawer-gutter) 0; }
.operations-tabs > :deep(.ant-tabs-content-holder) { min-height: 0; }
.operations-tabs > :deep(.ant-tabs-content-holder > .ant-tabs-content),
.operations-tabs > :deep(.ant-tabs-content-holder > .ant-tabs-content > .ant-tabs-tabpane) { height: 100%; }
.operations-overview { display: flex; flex-direction: column; padding: 16px var(--drawer-gutter) 0; overflow: auto; }
.operations-overview :deep(.table-wrapper) { min-height: 120px; }
.operations-overview :deep(.ant-table-content > table) { min-width: 845px; }
.operations-back.ant-btn, .account-operations :deep(.ant-btn:is(.ant-btn-text, .ant-btn-link)) { border-color: transparent; box-shadow: none; }
.operations-back.ant-btn { white-space: nowrap; }
.operations-loading { display: block; padding: 60px 0; }
.operations-toolbar { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 16px; }
.operations-toolbar .ant-input-affix-wrapper { max-width: 350px; }
.operations-name, .operations-row-actions { display: inline-flex; align-items: center; gap: 8px; }
.operations-name > :first-child { flex: none; }
.operations-row-actions .ant-btn { flex: none; flex-direction: column; line-height: 18px; gap: 2px; }
.operations-row-actions .ant-btn > span { white-space: nowrap; }
.operations-row-actions .anticon { font-size: 16px; }
.operations-secondary { color: var(--ikun-muted); font-size: 13px; }
.operations-pagination { margin-top: 10px; padding-inline: 0; }
</style>
