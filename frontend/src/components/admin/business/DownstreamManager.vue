<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { DollarOutlined, ReloadOutlined, SearchOutlined, SettingOutlined } from '@ant-design/icons-vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import UsageDateRange from '@/components/usage/UsageDateRange.vue'
import GroupRateMultipliersModal from '@/components/admin/group/GroupRateMultipliersModal.vue'
import BusinessError from './BusinessError.vue'
import DownstreamTable from './DownstreamTable.vue'
import DownstreamActionDialog, {
  type DownstreamAction
} from './DownstreamActionDialog.vue'
import DownstreamPricingRulesDrawer from './DownstreamPricingRulesDrawer.vue'
import DownstreamUsageDialog from './DownstreamUsageDialog.vue'
import ReceivableHistoryDialog from './ReceivableHistoryDialog.vue'
import UserBalanceModal from '@/components/admin/user/UserBalanceModal.vue'
import { adminAPI } from '@/api/admin'
import {
  businessAPI,
  type DownstreamUser,
  type DownstreamPage,
  type ReceivableAccount
} from '@/api/admin/business'

import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { AdminUser } from '@/types'
import { usageRangeInstant } from '@/utils/usageDateRange'
import { newBusinessOperationKey } from '@/utils/business'
const { t } = useI18n()
const app = useAppStore()
function day(value: Date) {
  return `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, '0')}-${String(value.getDate()).padStart(2, '0')}`
}
const today = new Date()
const start = new Date(today)
start.setDate(today.getDate() - 29)
const filter = reactive({
  search: '',
  page: 1,
  page_size: 20,
  sort_by: 'id',
  sort_order: 'desc' as 'asc' | 'desc',
  from: day(start),
  to: day(today)
})
const showGroupRates = ref(false)
const search = ref('')
const selected = ref<number[]>([])
const mode = ref<DownstreamAction | null>(null)
const showPricingRules = ref(false)
const targetIDs = ref<number[]>([])
const initialGroup = ref<number | null>(null)
const usageUser = ref<DownstreamUser | null>(null)
const debtUser = ref<ReceivableAccount | null>(null)
const balanceUser = ref<AdminUser | null>(null)
const creditLoading = ref(false)
const policyBusy = reactive(new Set<number>())
const { data, loading, error, load } = useBusinessRequest<DownstreamPage>()

const range = computed(() => ({
  from: usageRangeInstant(filter.from)?.toISOString(),
  to: usageRangeInstant(filter.to, true)?.toISOString()
}))
function updatePageSize(size: number) {
  filter.page_size = Math.min(size, 100)
  filter.page = 1
}
function reload() {
  selected.value = []
  const params = {
    search: filter.search,
    page: filter.page,
    page_size: filter.page_size,
    sort_by: filter.sort_by,
    sort_order: filter.sort_order,
    ...range.value
  }
  void load((signal) => businessAPI.downstreams(params, signal))
}
let timer: ReturnType<typeof setTimeout> | undefined
watch(search, (value) => {
  clearTimeout(timer)
  timer = setTimeout(() => {
    filter.page = 1
    filter.search = value.trim()
  }, 250)
})
watch(
  () => [filter.from, filter.to],
  () => {
    filter.page = 1
  }
)
watch(() => ({ ...filter }), reload, { immediate: true })
onBeforeUnmount(() => clearTimeout(timer))
function action(value: DownstreamAction, row?: DownstreamUser, group?: number) {
  targetIDs.value = row ? [row.id] : [...selected.value]
  initialGroup.value = group || null
  mode.value = value
}
function sort(key: string, order: 'asc' | 'desc') {
  filter.sort_by = key
  filter.sort_order = order
  filter.page = 1
}
async function setPurchasePolicy(row: DownstreamUser, enabled: boolean) {
  if (policyBusy.has(row.id)) return
  policyBusy.add(row.id)
  try {
    await businessAPI.apply({ user_ids: [row.id], downstream_recharge_only: enabled, operation_key: newBusinessOperationKey() })
    if (data.value) {
      data.value = {
        ...data.value,
        items: data.value.items.map(item => item.id === row.id ? { ...item, downstream_recharge_only: enabled } : item)
      }
    }
  } catch (error) {
    app.showError(extractApiErrorMessage(error, t('business.loadingFailed')))
  } finally { policyBusy.delete(row.id) }
}
async function credit(row: DownstreamUser) {
  if (creditLoading.value) return
  creditLoading.value = true
  try {
    balanceUser.value = await adminAPI.users.getById(row.id)
  } catch (e) {
    app.showError(extractApiErrorMessage(e, t('common.error')))
  } finally {
    creditLoading.value = false
  }
}
function debt(row: DownstreamUser) {
  debtUser.value = {
    user_id: row.id,
    email: row.email,
    username: row.username,
    deleted: false,
    is_downstream: true,
    balance: row.balance,
    outstanding: row.outstanding,
    credited: '',
    received: ''
  }
}
</script>
<template>
  <TablePageLayout class="downstream-page">
    <template #table>
      <header class="downstream-toolbar">
        <AntInput v-model:value="search" allow-clear :placeholder="t('business.searchUser')" :aria-label="t('business.searchUser')">
          <template #prefix><SearchOutlined /></template>
        </AntInput>
        <UsageDateRange date-only :start-date="filter.from" :end-date="filter.to"
          @change="({ startDate, endDate }) => { filter.from = startDate; filter.to = endDate }" />
        <div class="downstream-tools">
          <AntButton :loading="loading" @click="reload">
            <template #icon><ReloadOutlined /></template>{{ t('business.refresh') }}
          </AntButton>
          <AntButton @click="showGroupRates = true">
            <template #icon><DollarOutlined /></template>{{ t('business.groupPricing') }}
          </AntButton>
          <AntButton type="primary" @click="showPricingRules = true">
            <template #icon><SettingOutlined /></template>{{ t('business.pricingRules') }}
          </AntButton>
        </div>
      </header>
      <div v-if="selected.length" class="downstream-batch">
        <span>{{ t('business.selected', { count: selected.length }) }}</span>
        <AntButton type="link" size="small" @click="action('price')">{{ t('business.pricing') }}</AntButton>
        <AntButton type="link" size="small" @click="action('purchase')">{{ t('business.purchasePolicy') }}</AntButton>
        <AntButton type="link" size="small" danger @click="action('remove')">{{ t('business.removeDownstream') }}</AntButton>
        <AntButton type="text" size="small" class="deselect" @click="selected = []">{{ t('common.cancel') }}</AntButton>
      </div>
      <BusinessError v-if="error" class="m-4" :message="error" @retry="reload" />
      <DownstreamTable
        v-else
        :items="data?.items || []"
        :loading="loading || creditLoading"
        :selected="selected"
        :policy-busy="[...policyBusy]"
        @update:selected="selected = $event.map(Number)"
        @price="(row, group) => action('price', row, group)"
        @usage="usageUser = $event"
        @credit="credit"
        @debt="debt"
        @sort="sort"
        @policy="setPurchasePolicy"
      />
    </template>
    <template #pagination>
      <UsagePagination
        v-if="data && !error"
        :loading="loading"
        :page="filter.page"
        :page-size="filter.page_size"
        :total="data.total"
        @update:page="filter.page = $event"
        @update:page-size="updatePageSize"
      />
    </template>
  </TablePageLayout>
  <GroupRateMultipliersModal v-if="showGroupRates" :show="showGroupRates" :group="null" selectable
    @close="showGroupRates = false" @success="reload" />
  <DownstreamActionDialog
    :mode="mode"
    :user-ids="targetIDs"
    :initial-group="initialGroup"
    :users="data?.items || []"
    @close="mode = null"
    @saved="reload"
  />
  <DownstreamPricingRulesDrawer :open="showPricingRules" @close="showPricingRules = false" @saved="reload" />
  <DownstreamUsageDialog
    :user="usageUser"
    :range="range"
    @close="usageUser = null"
  />
  <ReceivableHistoryDialog :user="debtUser" @close="debtUser = null" />
  <UserBalanceModal
    :show="!!balanceUser"
    :user="balanceUser"
    operation="add"
    @close="balanceUser = null"
    @success="reload"
  />
</template>

<style scoped>
.downstream-page.table-page-layout {
  container-type: inline-size;
  gap: 0;
  height: auto;
  overflow: hidden;
  border: 1px solid var(--ikun-line);
  border-radius: var(--ikun-radius);
  background: var(--ikun-panel);
}
.downstream-page :deep(.card.table-scroll-container) { height: auto; flex: 1; border: 0; border-radius: 0; background: transparent; }
@media (min-width: 1024px) and (min-height: 620px) {
  .downstream-page.table-page-layout { max-height: calc(100dvh - var(--ikun-header-height, 64px) - 2 * var(--ikun-space-y, 24px)); }
}
.downstream-toolbar, .downstream-tools, .downstream-batch {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.downstream-toolbar, .downstream-batch { flex: none; padding: 10px 16px; border-bottom: 1px solid var(--ikun-line); }
.downstream-tools { margin-inline-start: auto; }
.downstream-toolbar .ant-input-affix-wrapper { flex: 1 1 190px; min-width: 0; }
.downstream-toolbar :deep(.ant-input-prefix) { margin-inline-end: 8px; color: var(--ikun-muted); }
.downstream-batch { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 6%, transparent); }
.deselect { margin-inline-start: auto; }
@container (min-width: 641px) and (max-width: 820px) {
  .downstream-toolbar { gap: 6px; padding-inline: 10px; }
  .downstream-tools { gap: 6px; }
  .downstream-toolbar .ant-input-affix-wrapper { flex-basis: 164px; }
  .downstream-toolbar :deep(.ant-btn) { padding-inline: 8px; }
}
@container (max-width: 640px) {
  .downstream-toolbar, .downstream-batch { padding: 10px 12px; }
  .downstream-tools { gap: 6px; width: 100%; }
  .downstream-tools .ant-btn { flex: 1 0 auto; padding-inline: 8px; }
  .downstream-toolbar :deep(.usage-range-trigger), .downstream-toolbar :deep(.usage-range-trigger .ant-btn) { width: 100%; }
}
</style>
