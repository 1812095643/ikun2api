<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import AntButton from 'ant-design-vue/es/button'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import { BarChartOutlined, DollarOutlined, InfoCircleOutlined, LockOutlined } from '@ant-design/icons-vue'
import { type DownstreamUser } from '@/api/admin/business'
import { businessMoney } from '@/utils/business'
import { formatDateTime } from '@/utils/format'

defineProps<{
  items: DownstreamUser[]
  loading: boolean
  selected: number[]
  policyBusy?: number[]
}>()

defineEmits<{
  'update:selected': [ids: (string | number)[]]
  detail: [user: DownstreamUser]
  price: [user: DownstreamUser, group?: number]
  usage: [user: DownstreamUser]
  sort: [key: string, order: 'asc' | 'desc']
  policy: [user: DownstreamUser, enabled: boolean]
}>()

const { t } = useI18n()
const widths = {
  user: 205,
  lifetime_spend: 156,
  group_rates: 286,
  downstream_recharge_only: 140,
  balance: 108,
  outstanding: 118,
  requests: 108,
  tokens: 124,
  cost: 132,
  last_used_at: 138,
  actions: 144
}
const columns = computed(() => Object.entries(widths).map(([key, width]) => ({
  key,
  width,
  sortable: !['group_rates', 'actions'].includes(key),
  label: t(`business.${key === 'lifetime_spend' ? 'tier' : key === 'group_rates' ? 'downstreamRates' : key === 'last_used_at' ? 'lastUsed' : key}`)
})))
</script>

<template>
  <DataTable
    class="downstream-table"
    :columns="columns"
    :data="items"
    :loading="loading"
    row-key="id"
    selectable
    :selected-keys="selected"
    sticky-first-column
    sticky-actions-column
    server-side-sort
    default-sort-key="id"
    default-sort-order="desc"
    sort-storage-key="admin-downstreams-sort"
    @sort="(key, order) => $emit('sort', key, order)"
    @update:selected-keys="$emit('update:selected', $event)"
  >
    <template #cell-user="{ row }">
      <div class="user-info">
        <button class="identity" :disabled="loading" @click="$emit('detail', row)">{{ row.username || row.email }}</button>
        <span v-if="row.username" class="secondary">{{ row.email }}</span>
        <span class="secondary">#{{ row.id }} <span v-if="row.status !== 'active'" class="manual">· {{ t('admin.users.disabled') }}</span></span>
      </div>
    </template>
    <template #cell-lifetime_spend="{ row }">
      <AntTag :color="row.tier_name ? 'processing' : undefined" :title="row.tier_fixed ? t('business.fixedTierHint') : t('business.autoTier')"><LockOutlined v-if="row.tier_fixed" /> {{ row.tier_name || t('business.ordinaryDownstream') }}</AntTag>
      <div class="secondary">{{ businessMoney(row.lifetime_spend || '0') }}</div>
    </template>
    <template #cell-group_rates="{ row }">
      <div class="group-rates">
        <div class="rate-list">
          <AntButton v-for="rate in row.group_rates?.slice(0, 2)" :key="rate.group_id" type="link" size="small"
            :title="`${rate.group_name}: ${rate.base_rate ?? rate.rate}× → ${rate.rate}×${rate.manual_override ? ` (${t('business.manualRate')})` : ''}`"
            :disabled="loading" @click="$emit('price', row, rate.group_id)">
            <PlatformBrandIcon v-if="rate.platform" :platform="rate.platform" :size="18" /><span class="rate-name">{{ rate.group_name }}</span><span class="rate-value" :class="{ manual: rate.manual_override }">{{ rate.rate }}×</span>
          </AntButton>
          <AntButton v-if="!row.group_rates?.length" type="link" size="small" :disabled="loading" @click="$emit('price', row)">
            {{ t('business.pricing') }}
          </AntButton>
        </div>
        <AntButton v-if="row.group_rates?.length > 2" type="text" size="small" :disabled="loading"
          :aria-label="t('business.pricing')" @click="$emit('price', row)">+{{ row.group_rates.length - 2 }}</AntButton>
      </div>
    </template>
    <template #cell-downstream_recharge_only="{ row }">
      <AntSwitch size="small" :checked="!!row.downstream_recharge_only" :loading="policyBusy?.includes(row.id)"
        :disabled="loading || policyBusy?.includes(row.id)" :aria-label="`${row.email} ${t('business.downstream_recharge_only')}`"
        @change="$emit('policy', row, !!$event)" />
    </template>
    <template #cell-balance="{ value }">{{ businessMoney(value) }}</template>
    <template #cell-outstanding="{ value }"><span class="outstanding" :class="{ pending: Number(value) > 0 }">{{ businessMoney(value) }}</span></template>
    <template #cell-requests="{ value }">{{ value.toLocaleString() }}</template>
    <template #cell-tokens="{ value }">{{ value.toLocaleString() }}</template>
    <template #cell-cost="{ value }">{{ businessMoney(value) }}</template>
    <template #cell-last_used_at="{ value }"><span class="secondary timestamp">{{ value ? formatDateTime(value) : '—' }}</span></template>
    <template #cell-actions="{ row }">
      <div class="row-actions">
        <AntButton type="text" :disabled="loading" @click="$emit('detail', row)">
          <template #icon><InfoCircleOutlined /></template>{{ t('business.details') }}
        </AntButton>
        <AntButton type="text" :disabled="loading" @click="$emit('price', row)">
          <template #icon><DollarOutlined /></template>{{ t('business.briefPricing') }}
        </AntButton>
        <AntButton type="text" :disabled="loading" @click="$emit('usage', row)">
          <template #icon><BarChartOutlined /></template>{{ t('business.briefUsage') }}
        </AntButton>
      </div>
    </template>
    <template #empty>{{ t('business.emptyDownstream') }}</template>
  </DataTable>
</template>

<style scoped>
.downstream-table { font-variant-numeric: tabular-nums; }
.downstream-table :deep(.ant-table-cell) { white-space: nowrap; }
.downstream-table :deep(.ant-tag) { max-width: 134px; text-overflow: ellipsis; overflow: hidden; vertical-align: middle; }
.identity { text-align: start; color: var(--ikun-accent); overflow-wrap: anywhere; white-space: normal; }
.user-info { display: grid; grid-template-columns: minmax(0, 1fr); max-width: 195px; white-space: normal; overflow-wrap: anywhere; }
.secondary { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.timestamp { display: block; max-width: 124px; white-space: normal; }
.group-rates, .row-actions { display: flex; align-items: center; gap: 4px; }
.group-rates { max-width: 270px; }
.rate-list { display: grid; grid-template-columns: minmax(0, 1fr); flex: 1; min-width: 0; }
.rate-list .ant-btn { color: var(--ikun-accent); display: flex; align-items: center; justify-content: space-between; gap: 6px; min-width: 0; padding: 0; }
.rate-list .ant-btn.ant-btn-link { height: auto; min-height: 24px; line-height: 1.35; }
.rate-list .ant-btn > :first-child:not(.rate-name) { flex: none; }
.rate-name { flex: 1; text-align: start; white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.rate-value { flex: none; color: var(--ikun-text); }
.manual, .outstanding.pending { color: var(--ikun-vendor-warning); }
.outstanding { color: var(--ikun-muted); white-space: nowrap; }
.row-actions .ant-btn.ant-btn-text { color: var(--ikun-muted); display: inline-flex; align-items: center; justify-content: center; min-width: 38px; height: auto; padding: 3px 4px; flex-direction: column; gap: 3px; font-size: var(--ikun-text-xs, 13px); line-height: 1.25; }
.row-actions .anticon { display: inline-flex; font-size: 16px; }
.row-actions :deep(.anticon + span) { margin-inline-start: 0; }
.row-actions .ant-btn.ant-btn-text:hover { color: var(--ikun-accent); }
.rate-list .ant-btn:hover .rate-name { text-decoration: underline; }
.group-rates > .ant-btn { color: var(--ikun-muted); padding-inline: 4px; }
@media (max-width: 640px) {
  .group-rates, .user-info { max-width: 100%; }
  .timestamp { max-width: none; }
}
</style>
