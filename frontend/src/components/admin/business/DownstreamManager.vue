<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntPopover from 'ant-design-vue/es/popover'
import AntSelect from 'ant-design-vue/es/select'
import { DollarOutlined, FilterOutlined, ReloadOutlined, SearchOutlined, SettingOutlined } from '@ant-design/icons-vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import UsageDateRange from '@/components/usage/UsageDateRange.vue'
import BusinessError from './BusinessError.vue'
import DownstreamTable from './DownstreamTable.vue'
import DownstreamActionDialog, { type DownstreamAction } from './DownstreamActionDialog.vue'
import DownstreamPricingRulesDrawer from './DownstreamPricingRulesDrawer.vue'
import DownstreamUsageDialog from './DownstreamUsageDialog.vue'
import DownstreamDetailDrawer from './DownstreamDetailDrawer.vue'
import GroupRateMultipliersModal from '@/components/admin/group/GroupRateMultipliersModal.vue'
import { businessAPI, type DownstreamPricingConfig, type DownstreamUser, type DownstreamPage } from '@/api/admin/business'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { usageRangeInstant } from '@/utils/usageDateRange'
import { businessMoney, newBusinessOperationKey } from '@/utils/business'

const { t } = useI18n()
const app = useAppStore()
function day(value: Date) {
  return `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, '0')}-${String(value.getDate()).padStart(2, '0')}`
}
// 与表格的排序指示保持一致，刷新后第一条请求就应用上次的排序。
function savedSort() {
  try {
    const value = JSON.parse(localStorage.getItem('admin-downstreams-sort') || 'null')
    if (['user', 'balance', 'outstanding', 'requests', 'tokens', 'cost', 'last_used_at', 'downstream_recharge_only', 'lifetime_spend'].includes(value?.key) && (value.order === 'asc' || value.order === 'desc')) {
      return { sort_by: String(value.key), sort_order: value.order as 'asc' | 'desc' }
    }
  } catch { /* 存储不可用时按用户编号倒序 */ }
  return { sort_by: 'id', sort_order: 'desc' as const }
}
const today = new Date()
const start = new Date(today)
start.setDate(today.getDate() - 29)
const filter = reactive({
  search: '',
  status: '' as '' | 'active' | 'disabled',
  spend: '' as '' | 'paid' | 'unpaid' | 'unused',
  tierId: '',
  page: 1,
  page_size: 20,
  ...savedSort(),
  from: day(start),
  to: day(today)
})
const search = ref('')
const selected = ref<number[]>([])
const mode = ref<DownstreamAction | null>(null)
const targetIDs = ref<number[]>([])
const targetUser = ref<DownstreamUser | null>(null)
const initialGroup = ref<number | null>(null)
const detailUser = ref<DownstreamUser | null>(null)
const usageUser = ref<DownstreamUser | null>(null)
const showPricingRules = ref(false)
const showGroupRates = ref(false)
const policyBusy = reactive(new Set<number>())
const { data: pricingConfig, loading: pricingLoading, error: pricingError, load: loadPricing } = useBusinessRequest<DownstreamPricingConfig>()
const { data, loading, error, load } = useBusinessRequest<DownstreamPage>()

const range = computed(() => ({
  from: usageRangeInstant(filter.from)?.toISOString(),
  to: usageRangeInstant(filter.to, true)?.toISOString()
}))
const statusOptions = computed(() => [
  { value: '', label: t('business.allStatuses') },
  { value: 'active', label: t('common.active') },
  { value: 'disabled', label: t('admin.users.disabled') }
])
const spendOptions = computed(() => [
  { value: '', label: t('business.allSpendStates') },
  { value: 'paid', label: t('business.spendPaid') },
  { value: 'unpaid', label: t('business.spendUnpaid') },
  { value: 'unused', label: t('business.spendUnused') }
])
const tierOptions = computed(() => [
  { value: '', label: t('business.allTiers') },
  { value: '0', label: t('business.ordinaryDownstream') },
  ...(pricingConfig.value?.tiers ?? []).map(tier => ({ value: String(tier.id), label: tier.name }))
])
const activeFilters = computed(() => [
  filter.tierId && tierOptions.value.find(option => option.value === filter.tierId)?.label,
  filter.status && statusOptions.value.find(option => option.value === filter.status)?.label,
  filter.spend && spendOptions.value.find(option => option.value === filter.spend)?.label
].filter(Boolean))

async function loadPricingConfig() {
  const config = await loadPricing(signal => businessAPI.downstreamPricing(signal))
  if (pricingError.value) app.showError(pricingError.value)
  if (config && !tierOptions.value.some(option => option.value === filter.tierId)) filter.tierId = ''
}
function resetFilters() {
  Object.assign(filter, { status: '', spend: '', tierId: '', from: day(start), to: day(today), search: '', page: 1 })
  search.value = ''
}
function updateSelection(keys: (string | number)[]) {
  if (keys.length > 200) return app.showError(t('business.downstreamSelectionLimit'))
  selected.value = keys.map(Number)
}
function saved() {
  selected.value = selected.value.filter(id => !targetIDs.value.includes(id))
  reload()
}
function updatePageSize(size: number) {
  filter.page_size = Math.min(size, 100)
  filter.page = 1
}
function reload() {
  const params = {
    search: filter.search,
    status: filter.status || undefined,
    spend: filter.spend || undefined,
    tier_id: filter.tierId ? Number(filter.tierId) : undefined,
    page: filter.page,
    page_size: filter.page_size,
    sort_by: filter.sort_by,
    sort_order: filter.sort_order,
    ...range.value
  }
  void load(signal => businessAPI.downstreams(params, signal)).then(result => {
    if (result && !result.items.length && filter.page > 1) filter.page = Math.max(1, Math.ceil(result.total / filter.page_size))
  })
}
let timer: ReturnType<typeof setTimeout> | undefined
watch(search, value => {
  clearTimeout(timer)
  timer = setTimeout(() => {
    filter.page = 1
    filter.search = value.trim()
    selected.value = []
  }, 250)
})
watch(() => [filter.from, filter.to, filter.status, filter.spend, filter.tierId], () => {
  filter.page = 1
  selected.value = []
})
watch(() => ({ ...filter }), reload, { immediate: true })
onMounted(() => { void loadPricingConfig() })
onBeforeUnmount(() => clearTimeout(timer))

function action(value: DownstreamAction, row?: DownstreamUser, group?: number) {
  if (loading.value || (!row && !selected.value.length)) return
  detailUser.value = null
  targetIDs.value = row ? [row.id] : [...selected.value]
  targetUser.value = row ?? null
  initialGroup.value = group ?? null
  mode.value = value
}
function sort(key: string, order: 'asc' | 'desc') {
  filter.sort_by = key
  filter.sort_order = order
  filter.page = 1
}
function openDetail(row: DownstreamUser) {
  mode.value = null
  detailUser.value = row
}
async function setPurchasePolicy(row: DownstreamUser, enabled: boolean) {
  if (policyBusy.has(row.id)) return
  policyBusy.add(row.id)
  try {
    await businessAPI.apply({ user_ids: [row.id], downstream_recharge_only: enabled, operation_key: newBusinessOperationKey() })
    if (loading.value || filter.sort_by === 'downstream_recharge_only') reload()
    else if (data.value) {
      data.value = {
        ...data.value,
        items: data.value.items.map(item => item.id === row.id ? { ...item, downstream_recharge_only: enabled } : item)
      }
    }
  } catch (cause) {
    app.showError(extractApiErrorMessage(cause, t('business.loadingFailed')))
  } finally {
    policyBusy.delete(row.id)
  }
}
</script>

<template>
  <TablePageLayout class="downstream-page">
    <template #table>
      <header v-if="!selected.length" class="downstream-toolbar">
        <AntInput v-model:value="search" allow-clear :placeholder="t('business.searchDownstream')" :aria-label="t('business.searchDownstream')">
          <template #prefix><SearchOutlined /></template>
        </AntInput>
        <div class="inline-filters">
          <AntSelect v-model:value="filter.tierId" :options="tierOptions" :loading="pricingLoading" :aria-label="t('business.allTiers')" />
          <AntSelect v-model:value="filter.status" :options="statusOptions" :aria-label="t('business.allStatuses')" />
          <AntSelect v-model:value="filter.spend" :options="spendOptions" :aria-label="t('business.allSpendStates')" />
        </div>
        <div class="filter-trigger">
          <AntPopover trigger="click" placement="bottomLeft">
            <template #content>
              <div class="compact-filters">
                <AntSelect v-model:value="filter.tierId" :options="tierOptions" :loading="pricingLoading" :aria-label="t('business.allTiers')" />
                <AntSelect v-model:value="filter.status" :options="statusOptions" :aria-label="t('business.allStatuses')" />
                <AntSelect v-model:value="filter.spend" :options="spendOptions" :aria-label="t('business.allSpendStates')" />
                <AntButton @click="resetFilters">{{ t('common.reset') }}</AntButton>
              </div>
            </template>
            <AntButton :type="activeFilters.length ? 'primary' : 'default'"><template #icon><FilterOutlined /></template>{{ t('admin.users.moreFilters') }}{{ activeFilters.length || '' }}</AntButton>
          </AntPopover>
        </div>
        <UsageDateRange date-only :start-date="filter.from" :end-date="filter.to" @change="({ startDate, endDate }) => { filter.from = startDate; filter.to = endDate }" />
        <div class="downstream-tools">
          <AntButton :loading="loading" :title="t('business.refresh')" :aria-label="t('business.refresh')" @click="reload(); loadPricingConfig()"><template #icon><ReloadOutlined /></template></AntButton>
          <AntButton @click="showGroupRates = true"><template #icon><DollarOutlined /></template>{{ t('business.groupPricing') }}</AntButton>
          <AntButton type="primary" @click="showPricingRules = true"><template #icon><SettingOutlined /></template>{{ t('business.pricingRules') }}</AntButton>
        </div>
      </header>
      <div v-if="data && !error && !selected.length" class="downstream-summary" aria-live="polite">
        <span>{{ t('business.downstreamCount', { count: data.total }) }}</span>
        <span>{{ t('business.balance') }} {{ businessMoney(data.summary.balance) }}</span>
        <span v-if="activeFilters.length" class="applied-filters">{{ activeFilters.join(' · ') }}</span>
        <AntButton v-if="activeFilters.length || search || filter.from !== day(start) || filter.to !== day(today)" type="link" size="small" @click="resetFilters">{{ t('common.reset') }}</AntButton>
      </div>
      <div v-if="selected.length" class="downstream-batch">
        <span>{{ t('business.selected', { count: selected.length }) }}</span>
        <AntButton type="link" size="small" :disabled="loading" @click="action('price')">{{ t('business.pricing') }}</AntButton>
        <AntButton type="link" size="small" :disabled="loading" @click="action('purchase')">{{ t('business.purchasePolicy') }}</AntButton>
        <AntButton type="text" size="small" class="deselect" @click="selected = []">{{ t('common.cancel') }}</AntButton>
      </div>
      <BusinessError v-if="error" class="m-4" :message="error" @retry="reload" />
      <DownstreamTable
        v-else
        :items="data?.items || []"
        :loading="loading"
        :selected="selected"
        :policy-busy="[...policyBusy]"
        @update:selected="updateSelection"
        @detail="openDetail"
        @price="(row, group) => action('price', row, group)"
        @usage="usageUser = $event"
        @sort="sort"
        @policy="setPurchasePolicy"
      />
    </template>
    <template #pagination>
      <UsagePagination v-if="data && !error" :loading="loading" :page="filter.page" :page-size="filter.page_size" :total="data.total" @update:page="filter.page = $event" @update:page-size="updatePageSize" />
    </template>
  </TablePageLayout>
  <GroupRateMultipliersModal v-if="showGroupRates" :show="showGroupRates" :group="null" selectable @close="showGroupRates = false" @success="reload" />
  <DownstreamDetailDrawer v-if="detailUser" :user-id="detailUser.id" :user="detailUser" :start-date="filter.from" :end-date="filter.to" @close="detailUser = null" @pricing="action('price', $event)" />
  <DownstreamActionDialog :mode="mode" :user-ids="targetIDs" :initial-group="initialGroup" :users="data?.items || []" :target-email="targetUser?.email" @close="mode = null" @saved="saved" />
  <DownstreamPricingRulesDrawer v-if="showPricingRules" open @close="showPricingRules = false" @saved="reload(); loadPricingConfig()" />
  <DownstreamUsageDialog :user="usageUser" :range="range" :start-date="filter.from" :end-date="filter.to" @close="usageUser = null" />
</template>

<style scoped>
.downstream-page.table-page-layout { container-type: inline-size; gap: 0; height: auto; overflow: hidden; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.downstream-page :deep(.card.table-scroll-container) { height: auto; flex: 1; border: 0; border-radius: 0; background: transparent; }
@media (min-width: 1024px) and (min-height: 620px) { .downstream-page.table-page-layout { max-height: calc(100dvh - var(--ikun-header-height, 64px) - 2 * var(--ikun-space-y, 24px)); } }
.downstream-toolbar, .downstream-tools, .downstream-batch, .downstream-summary { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.downstream-toolbar, .downstream-batch { flex: none; padding: 10px 16px; border-bottom: 1px solid var(--ikun-line); }
.downstream-tools { margin-inline-start: auto; }
.downstream-toolbar .ant-input-affix-wrapper { flex: 1 1 165px; min-width: 145px; }
.inline-filters { display: flex; gap: 8px; }
.inline-filters .ant-select { width: 132px; }
.inline-filters .ant-select:last-child { width: 156px; }
.compact-filters { display: grid; width: min(240px, 76vw); gap: 12px; }
.filter-trigger, .applied-filters { display: none; }
.downstream-toolbar :deep(.ant-btn), .downstream-batch :deep(.ant-btn) { display: inline-flex; align-items: center; justify-content: center; }
.downstream-toolbar :deep(.anticon) { display: inline-flex; align-items: center; }
@container (max-width: 1220px) {
  .inline-filters { display: none; }
  .filter-trigger, .applied-filters { display: inline-flex; }
}
.downstream-toolbar :deep(.ant-input-prefix) { margin-inline-end: 8px; color: var(--ikun-muted); }
.downstream-summary { padding: 8px 16px; color: var(--ikun-muted); font-size: 13px; border-bottom: 1px solid var(--ikun-line); }
.downstream-summary span + span { padding-inline-start: 12px; border-inline-start: 1px solid var(--ikun-line); }
.downstream-batch { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 6%, transparent); }
.deselect { margin-inline-start: auto; }
@container (min-width: 641px) and (max-width: 1120px) { .downstream-toolbar { gap: 6px; padding-inline: 10px; } .downstream-tools { gap: 6px; } .downstream-toolbar .ant-input-affix-wrapper { flex-basis: 164px; min-width: 150px; } .downstream-toolbar :deep(.ant-btn) { padding-inline: 8px; } }
@container (max-width: 640px) { .downstream-toolbar, .downstream-batch, .downstream-summary { padding: 10px 12px; } .downstream-tools { gap: 6px; width: 100%; } .downstream-tools .ant-btn { flex: 1 0 auto; padding-inline: 8px; } .downstream-toolbar :deep(.usage-range-trigger), .downstream-toolbar :deep(.usage-range-trigger .ant-btn) { width: 100%; } .downstream-summary span + span { padding-inline-start: 8px; } }
</style>
