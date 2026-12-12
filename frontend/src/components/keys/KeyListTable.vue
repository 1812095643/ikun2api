<script setup lang="ts">
import { useRouter } from 'vue-router'
import { computed, shallowRef, watch } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { KeyOutlined, SafetyCertificateOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import type { BatchApiKeyUsageStats } from '@/api/usage'
import type { ApiKey, Group } from '@/types'
import { formatDateTime } from '@/utils/format'
import { maskApiKey } from '@/utils/maskApiKey'
import { KEY_RATE_WINDOWS } from '@/utils/keyRateWindows'
import ApiKeyCopyCell from './ApiKeyCopyCell.vue'
import ApiKeyConcurrencyBadge from './ApiKeyConcurrencyBadge.vue'
import ApiKeyTimeCell from './ApiKeyTimeCell.vue'
import ApiKeyStatusBadge from './ApiKeyStatusBadge.vue'
import KeyLimitMeter from './KeyLimitMeter.vue'
import KeyRowActions from './KeyRowActions.vue'
import KeyRowGroup from './KeyRowGroup.vue'

const router = useRouter()
function inspectUsage(keyId: number, period: 'today' | '30d') {
  void router.push({ path: '/usage', query: { api_key_id: String(keyId), period } })
}

const props = defineProps<{
  columns: Column[]
  data: ApiKey[]
  loading: boolean
  failed: boolean
  filtered: boolean
  selectedIds: number[]
  usage: Record<string, BatchApiKeyUsageStats>
  usageLoading: boolean
  copiedKeyId: number | null
  groups: Group[]
  userRates: Record<number, number>
  busyIds: ReadonlySet<number>
}>()

const emit = defineEmits<{
  select: [ids: (number | string)[]]
  sort: [key: string, order: 'asc' | 'desc']
  copy: [row: ApiKey]
  changeGroup: [row: ApiKey, id: number]
  resetUsage: [row: ApiKey]
  use: [row: ApiKey]
  toggle: [row: ApiKey]
  edit: [row: ApiKey]
  delete: [row: ApiKey]
  create: []
  clear: []
  refresh: []
}>()

const { t } = useI18n()
const now = shallowRef(Date.now())
const showRateLimits = computed(() => props.columns.some(column => column.key === 'rate_limit'))
// 仅在用户显示周期限额列时更新倒计时。
const { pause, resume } = useIntervalFn(() => { now.value = Date.now() }, 60_000, { immediate: false, immediateCallback: true })

watch(showRateLimits, enabled => enabled ? resume() : pause(), { immediate: true })

const rateWindows = KEY_RATE_WINDOWS

function formatResetTime(at: string) {
  const remaining = Math.floor((Date.parse(at) - now.value) / 60_000)
  if (remaining <= 0) return t('keys.resetNow')
  if (remaining >= 1440) return `${Math.floor(remaining / 1440)}d ${Math.floor(remaining % 1440 / 60)}h`
  if (remaining >= 60) return `${Math.floor(remaining / 60)}h ${remaining % 60}m`
  return `${remaining}m`
}
</script>

<template>
  <DataTable
    class="keys-table" :columns="columns" :data="data" :loading="loading" :selected-keys="selectedIds"
    selectable fluid server-side-sort row-key="id" default-sort-key="created_at" default-sort-order="desc"
    :selection-label="(row: ApiKey) => t('keys.bulkEdit.selectKey', { name: row.name })"
    @update:selected-keys="emit('select', $event)" @sort="(key, order) => emit('sort', key, order)"
  >
    <template #cell-id="{ value }"><span class="keys-muted keys-number">#{{ value }}</span></template>
    <template #cell-name="{ row }">
      <div class="keys-row-identity">
        <div class="keys-row-title">
          <span class="keys-ellipsis" :title="row.name">{{ row.name }}</span>
          <SafetyCertificateOutlined v-if="row.ip_whitelist?.length || row.ip_blacklist?.length"
            class="keys-ip-icon" :title="t('keys.ipRestrictionEnabled')" />
        </div>
        <span class="keys-muted keys-row-funding">{{ t(row.funding_source === 'universal_subscription' ? 'keys.funding.subscription' : 'keys.funding.balance') }}</span>
      </div>
    </template>
    <template #cell-key="{ row }">
      <ApiKeyCopyCell class="keys-token-cell" :preview="maskApiKey(row.key)" :copied="copiedKeyId === row.id"
        :show-copy="Boolean(row.key)" @copy="emit('copy', row)" />
    </template>
    <template #cell-group="{ row }">
      <KeyRowGroup :api-key="row" :groups="groups" :user-rates="userRates" :loading="busyIds.has(row.id)"
        @edit="emit('edit', row)" @change="emit('changeGroup', row, $event)" />
    </template>
    <template #cell-current_concurrency="{ value }"><ApiKeyConcurrencyBadge :value="value" /></template>
    <template #cell-usage="{ row }">
      <div class="keys-usage">
        <AntSkeleton v-if="usageLoading" active :title="false" :paragraph="{ rows: 2 }" data-test="usage-pending" />
        <dl v-else class="keys-usage-values" :class="{ 'is-unavailable': !usage[row.id] }" :title="usage[row.id] ? undefined : t('usage.statsUnavailable')">
          <dt>{{ t('keys.today') }}</dt>
          <dd class="keys-usage-today"><button type="button" :disabled="!usage[row.id]" class="usage-link" :title="t('nav.usage')" @click.stop="inspectUsage(row.id, 'today')">{{ usage[row.id] ? '$' + usage[row.id].today_actual_cost.toFixed(4) : '—' }}</button></dd>
          <dt>{{ t('keys.total') }}</dt>
          <dd class="keys-usage-total"><button type="button" :disabled="!usage[row.id]" class="usage-link" :title="t('nav.usage')" @click.stop="inspectUsage(row.id, '30d')">{{ usage[row.id] ? '$' + usage[row.id].total_actual_cost.toFixed(4) : '—' }}</button></dd>
        </dl>
        <KeyLimitMeter v-if="row.quota > 0" :label="t('keys.quota')" :used="row.quota_used" :limit="row.quota" />
      </div>
    </template>
    <template #cell-rate_limit="{ row }">
      <div v-if="rateWindows.some(window => row[window.limit] > 0)" class="keys-window-usage">
        <template v-for="window in rateWindows" :key="window.limit">
          <div v-if="row[window.limit] > 0">
            <KeyLimitMeter :label="window.label" :used="row[window.used]" :limit="row[window.limit]" />
            <span v-if="row[window.reset]" class="keys-muted keys-window-reset">⟳ {{ formatResetTime(row[window.reset]) }}</span>
          </div>
        </template>
        <AntButton v-if="rateWindows.some(window => row[window.used] > 0)" type="text" size="small"
          :title="t('keys.resetRateLimitUsage')" @click="emit('resetUsage', row)">{{ t('keys.resetUsage') }}</AntButton>
      </div>
      <span v-else class="keys-muted">—</span>
    </template>
    <template #cell-expires_at="{ value }">
      <time v-if="value" :datetime="value" class="keys-date" :class="{ 'keys-date-expired': Date.parse(value) < now }">{{ formatDateTime(value) }}</time>
      <span v-else class="keys-muted">{{ t('keys.noExpiration') }}</span>
    </template>
    <template #cell-status="{ value }"><ApiKeyStatusBadge :value="value" /></template>
    <template #cell-last_used_at="{ value }"><ApiKeyTimeCell :value="value" class="keys-date" /></template>
    <template #cell-last_used_ip="{ value }"><span class="keys-number keys-muted">{{ value || '—' }}</span></template>
    <template #cell-created_at="{ value }"><ApiKeyTimeCell :value="value" class="keys-date" /></template>
    <template #cell-actions="{ row }">
      <KeyRowActions :api-key="row" :busy="busyIds.has(row.id)"
        @edit="emit('edit', row)"
        @use="emit('use', row)" @toggle="emit('toggle', row)" @delete="emit('delete', row)" />
    </template>
    <template #empty>
      <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" class="keys-table-empty"
        :description="t(failed ? 'keys.failedToLoad' : filtered ? 'keys.noMatchingKeys' : 'keys.noKeysYet')">
        <template v-if="!failed && !filtered" #image><KeyOutlined aria-hidden="true" /></template>
        <AntButton v-if="failed" @click="emit('refresh')">{{ t('common.refresh') }}</AntButton>
        <AntButton v-else-if="filtered" @click="emit('clear')">{{ t('keys.clearFilters') }}</AntButton>
        <AntButton v-else type="primary" @click="emit('create')">{{ t('keys.createKey') }}</AntButton>
      </AntEmpty>
    </template>
  </DataTable>
</template>

<style scoped>
.keys-table :deep(.ant-table) { background: var(--ikun-panel); }
.keys-table :deep(.ant-table-thead th),
.keys-table :deep(.ant-table-tbody td) { padding: 10px 10px; }
.keys-table :deep(.ant-table-thead th) { white-space: nowrap; }
.keys-table :deep(.ant-table-thead th::before) { display: none; }
.keys-table :deep(.ant-table-row:last-child > td) { border-bottom: 0; }
.keys-table :deep(.data-table-mobile) { padding: 8px 12px 12px; }
.keys-table :deep(.data-table-mobile-row .ant-card-body) {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 6px 10px;
  padding: 10px 12px 6px;
}
.keys-table :deep(.data-table-mobile-field),
.keys-table :deep(.data-table-mobile-actions) { grid-column: 1 / -1; }
.keys-table :deep(.data-table-mobile-row .ant-card-body > .ant-checkbox-wrapper) { grid-column: 2; grid-row: 1; align-self: center; }
.keys-table :deep(.data-table-mobile-field[data-field='name']) { grid-column: 1; grid-row: 1; }
.keys-table :deep(.data-table-mobile-field[data-field='name'] > span) { display: none; }
.keys-table :deep(.data-table-mobile-field[data-field='name'] > div) { width: 100%; text-align: start; }
.keys-table :deep(.data-table-mobile-field[data-field='group'] > div) { min-width: 0; width: min(70%, 290px); text-align: start; }
.keys-table :deep(.data-table-mobile-field[data-field='usage'] > div) { width: min(70%, 290px); }
.keys-muted { color: var(--ikun-muted); }
.keys-number, .keys-date { font-variant-numeric: tabular-nums; }
.keys-date { color: var(--ikun-muted); font-size: 12px; }
.keys-date-expired { color: #cf1322; }
:global(html.dark .keys-date-expired) { color: #ff7875; }
.keys-row-identity { display: grid; min-width: 0; gap: 3px; }
.keys-row-title { display: flex; min-width: 0; align-items: center; gap: 5px; font-size: 14px; font-weight: 500; }
.keys-ellipsis { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.keys-ip-icon { flex: none; color: var(--ikun-accent); }
.keys-row-funding { font-size: 11px; }
.keys-token-cell { flex-wrap: nowrap; }
.keys-token-cell :deep(.api-key-preview) { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.keys-token-cell :deep(button) { display: inline-grid; place-items: center; width: 28px; height: 28px; border-radius: 5px; }
.keys-token-cell :deep(button:hover) { background: var(--ikun-nav-hover); color: var(--ikun-accent); }
.keys-usage { display: grid; gap: 6px; min-width: 0; }
.keys-usage-values { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 2px 8px; margin: 0; font-size: 12px; text-align: start; }
.keys-usage-values dt { color: var(--ikun-muted); }
.keys-usage-values dd { margin: 0; justify-self: end; white-space: nowrap; font-variant-numeric: tabular-nums; }
.usage-link { color: inherit; font: inherit; }
.usage-link:hover:not(:disabled) { text-decoration: underline; text-underline-offset: 3px; }
.keys-usage-today { color: var(--ikun-accent); }
.keys-usage-total { color: var(--ikun-balance-text); }
.keys-usage-values.is-unavailable dd { color: var(--ikun-muted); }
.keys-usage :deep(.ant-skeleton-paragraph) { margin: 0; }
.keys-usage :deep(.ant-skeleton-paragraph li) { height: 10px; }
.keys-usage :deep(.ant-skeleton-paragraph li + li) { margin-block-start: 5px; }
.keys-window-usage { display: grid; gap: 6px; }
.keys-window-reset { display: block; text-align: end; font-size: 11px; }
.keys-table-empty { margin: 0; padding: 24px 8px; }
.keys-table-empty :deep(.ant-empty-image) { display: grid; height: 36px; place-items: center; color: var(--ikun-accent); font-size: 24px; }
@media (max-width: 767px) {
  .keys-token-cell :deep(button) { width: 40px; height: 40px; }
}
</style>
