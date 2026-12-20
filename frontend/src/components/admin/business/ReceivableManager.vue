<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import BusinessError from './BusinessError.vue'
import ReceivableDrawer from './ReceivableDrawer.vue'
import ReceivableTable from './ReceivableTable.vue'
import { businessAPI, type ReceivableAccount, type ReceivablePage } from '@/api/admin/business'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { receivableMoney } from './receivableAmounts'

type LedgerMode = 'statement' | 'payment' | 'credit'
type LedgerState = 'open' | 'settled' | 'all'
const { t } = useI18n()
const filter = reactive({ search: '', state: 'open' as LedgerState, page: 1, page_size: 20 })
const search = ref('')
const drawer = shallowRef<{ mode: LedgerMode; account?: ReceivableAccount }>()
const { data, loading, error, load } = useBusinessRequest<ReceivablePage>()
const summary = shallowRef<ReceivablePage['summary']>()
const metrics = ['outstanding', 'received', 'credited', 'debtors'] as const
const states = computed(() => [
  { value: 'open', label: t('business.open') },
  { value: 'settled', label: t('business.settled') },
  { value: 'all', label: t('business.allAccounts') },
])
const hasFilter = computed(() => !!filter.search || filter.state !== 'all')
let timer: ReturnType<typeof setTimeout> | undefined

async function reload() {
  const params = { ...filter }
  const result = await load(signal => businessAPI.receivables(params, signal))
  if (!result) return
  summary.value = result.summary
  const lastPage = Math.max(1, Math.ceil(result.total / params.page_size))
  if (filter.page > lastPage) filter.page = lastPage
}

function applyFilters(state = filter.state) {
  clearTimeout(timer)
  const term = search.value.trim()
  if (filter.search === term && filter.state === state && filter.page === 1) return false
  Object.assign(filter, { search: term, state, page: 1 })
  return true
}

function updateSearch(value: string) {
  search.value = value
  clearTimeout(timer)
  if (!value.trim()) applyFilters()
  else timer = setTimeout(applyFilters, 260)
}

function refresh() {
  if (search.value.trim() !== filter.search && applyFilters()) return
  void reload()
}

function changeState(value: unknown) {
  if (value === 'open' || value === 'settled' || value === 'all') applyFilters(value)
}

function clearFilters() {
  search.value = ''
  applyFilters('all')
}

function changePage(page: number, size: number) {
  filter.page = size === filter.page_size ? page : 1
  filter.page_size = size
}

function openDrawer(mode: LedgerMode, account?: ReceivableAccount) {
  drawer.value = { mode, account }
}

watch(() => ({ ...filter }), reload, { immediate: true })
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div class="receivables-workspace">
    <AntCard size="small" class="receivables-metrics">
      <dl :aria-label="t('business.ledgerSummary')">
        <div v-for="key in metrics" :key="key" :class="{ 'receivable-total-due': key === 'outstanding' }">
          <dt>{{ t(key === 'outstanding' ? 'business.siteOutstanding' : key === 'received' ? 'business.siteReceived' : `business.${key}`) }}</dt>
          <dd>
            {{ !summary || error ? '—' : key === 'debtors' ? summary.debtors : receivableMoney(summary[key]) }}
            <small v-if="summary && !error && key !== 'debtors'">USD</small>
          </dd>
        </div>
      </dl>
    </AntCard>

    <AntCard size="small" class="receivables-panel">
      <header class="receivables-toolbar">
        <AntInput :value="search" :placeholder="t('business.ledgerSearch')" :aria-label="t('business.ledgerSearch')"
          allow-clear :maxlength="100" class="receivables-search" @update:value="updateSearch" @press-enter="applyFilters()">
          <template #prefix><SearchOutlined /></template>
        </AntInput>
        <AntSelect :value="filter.state" :options="states" :aria-label="t('common.status')"
          class="receivables-status" @update:value="changeState" />
        <div class="receivables-toolbar-actions">
          <AntButton :loading="loading" @click="refresh">
            <template #icon><ReloadOutlined /></template>{{ t('business.refresh') }}
          </AntButton>
          <AntButton type="primary" @click="openDrawer('credit')">
            <template #icon><PlusOutlined /></template>{{ t('business.addCredit') }}
          </AntButton>
        </div>
      </header>

      <BusinessError v-if="error" class="receivables-error" :message="error" @retry="refresh" />
      <ReceivableTable v-else :items="data?.items ?? []" :loading="loading" @payment="openDrawer('payment', $event)"
        @statement="openDrawer('statement', $event)">
        <template #empty>
          <AntEmpty :description="t(filter.search ? 'business.emptyLedgerSearch' : filter.state === 'open' ? 'business.emptyOpenLedger' : 'business.emptyDebt')">
            <AntButton v-if="hasFilter" size="small" @click="clearFilters">{{ t('business.showAllLedger') }}</AntButton>
            <AntButton v-else size="small" @click="openDrawer('credit')">{{ t('business.addCredit') }}</AntButton>
          </AntEmpty>
        </template>
      </ReceivableTable>

      <footer v-if="data?.total" class="receivables-pagination">
        <span>{{ t('business.ledgerAccountsTotal', { count: data.total }) }}</span>
        <AntPagination v-if="data.total > 10" :current="filter.page" :page-size="filter.page_size" :total="data.total" :disabled="loading"
          :page-size-options="['10', '20', '50', '100']" show-size-changer size="small" @change="changePage" />
      </footer>
    </AntCard>
  </div>
  <ReceivableDrawer v-if="drawer" :initial-mode="drawer.mode" :initial-account="drawer.account"
    @close="drawer = undefined" @saved="reload" />
</template>

<style scoped>
.receivables-workspace { display: grid; grid-template-columns: minmax(0, 1fr); gap: 14px; min-width: 0; }
.receivables-metrics dl { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); margin: 0; }
.receivables-metrics dl > div { padding: 4px 14px; min-width: 0; }
.receivables-metrics dl > div + div { border-inline-start: 1px solid var(--ikun-line); }
.receivables-metrics dt { color: var(--ikun-muted); }
.receivables-metrics dd { margin: 4px 0 0; font-size: 1.13em; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.receivables-metrics small { margin-inline-start: 2px; color: var(--ikun-muted); font-size: .68em; }
.receivable-total-due dd { color: var(--ikun-accent); font-weight: 600; }
.receivables-panel :deep(.ant-card-body) { padding: 0; }
.receivables-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 12px; }
.receivables-search { width: auto; min-width: 0; flex: 1 1 220px; max-width: 360px; }
.receivables-status { min-width: 112px; }
.receivables-toolbar-actions { display: flex; gap: 8px; margin-inline-start: auto; max-width: 100%; flex-wrap: wrap; }
.receivables-toolbar-actions :deep(.ant-btn), .receivables-toolbar-actions :deep(.anticon) {
  display: inline-flex; align-items: center; justify-content: center;
}
.receivables-error { margin: 0 12px 12px; }
.receivables-pagination { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 12px; padding: 10px 12px; color: var(--ikun-muted); }
@media (max-width: 680px) {
  .receivables-metrics dl { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .receivables-metrics dl > div { padding: 7px 10px; }
  .receivables-metrics dl > div:nth-child(odd) { border-inline-start: 0; }
  .receivables-metrics dl > div:nth-child(n + 3) { border-top: 1px solid var(--ikun-line); }
  .receivables-search { max-width: none; flex-basis: min(56%, 220px); }
  .receivables-toolbar-actions { margin-inline-start: 0; }
}
</style>
