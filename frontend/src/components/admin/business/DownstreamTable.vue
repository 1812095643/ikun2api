<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import AntButton from 'ant-design-vue/es/button'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import { BarChartOutlined, WalletOutlined } from '@ant-design/icons-vue'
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
  price: [user: DownstreamUser, group?: number]
  usage: [user: DownstreamUser]
  credit: [user: DownstreamUser]
  debt: [user: DownstreamUser]
  sort: [key: string, order: 'asc' | 'desc']
  policy: [user: DownstreamUser, enabled: boolean]
}>()
const { t } = useI18n()
const widths = {
  user: 168, tier: 132, group_rates: 252, downstream_recharge_only: 138,
  balance: 102, outstanding: 114, requests: 108, tokens: 124, cost: 132, last_used_at: 124, actions: 124
}
const columns = computed(() => Object.entries(widths).map(([key, width]) => ({
  key,
  width,
  sortable: !['group_rates', 'tier', 'actions'].includes(key),
  label: t(`business.${key === 'group_rates' ? 'downstreamRates' : key === 'last_used_at' ? 'lastUsed' : key}`)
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
        <span>{{ row.username || row.email }}</span>
        <span v-if="row.username" class="secondary">{{ row.email }}</span>
      </div>
    </template>
    <template #cell-tier="{ row }">
      <AntTag :color="row.tier_name ? 'processing' : undefined">{{ row.tier_name || t('business.ordinaryDownstream') }}</AntTag>
      <div class="secondary">{{ businessMoney(row.lifetime_spend || '0') }}</div>
    </template>
    <template #cell-group_rates="{ row }">
      <div class="group-rates">
        <div class="rate-list">
          <AntButton v-for="rate in row.group_rates?.slice(0, 2)" :key="rate.group_id" type="link" size="small"
            :title="`${rate.group_name}: ${rate.base_rate ?? rate.rate}× → ${rate.rate}×${rate.manual_override ? ` (${t('business.manualRate')})` : ''}`"
            :disabled="loading" @click="$emit('price', row, rate.group_id)">
            <span class="rate-name">{{ rate.group_name }}</span><span class="rate-value" :class="{ manual: rate.manual_override }">{{ rate.rate }}×</span>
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
    <template #cell-outstanding="{ value, row }">
      <AntButton type="link" size="small" class="debt" :class="{ pending: Number(value) > 0 }"
        :title="t('business.statement')" @click="$emit('debt', row)">{{ businessMoney(value) }}</AntButton>
    </template>
    <template #cell-requests="{ value }">{{ value.toLocaleString() }}</template>
    <template #cell-tokens="{ value }">{{ value.toLocaleString() }}</template>
    <template #cell-cost="{ value }">{{ businessMoney(value) }}</template>
    <template #cell-last_used_at="{ value }"><span class="secondary timestamp">{{ value ? formatDateTime(value) : '—' }}</span></template>
    <template #cell-actions="{ row }">
      <div class="row-actions">
        <AntButton type="text" :disabled="loading" @click="$emit('usage', row)">
          <template #icon><BarChartOutlined /></template>{{ t('business.usage') }}
        </AntButton>
        <AntButton type="text" :disabled="loading" @click="$emit('credit', row)">
          <template #icon><WalletOutlined /></template>{{ t('business.creditAction') }}
        </AntButton>
      </div>
    </template>
    <template #empty>{{ t('business.emptyDownstream') }}</template>
  </DataTable>
</template>

<style scoped>
.downstream-table { font-variant-numeric: tabular-nums; }
.user-info { display: grid; max-width: 160px; white-space: normal; overflow-wrap: anywhere; }
.secondary { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.timestamp { display: block; max-width: 108px; white-space: normal; }
.group-rates, .row-actions { display: flex; align-items: center; gap: 4px; }
.group-rates { max-width: 236px; }
.rate-list { display: grid; flex: 1; min-width: 0; }
.rate-list .ant-btn { color: var(--ikun-accent); display: flex; align-items: center; justify-content: space-between; gap: 6px; min-width: 0; padding: 0; }
.rate-name { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.rate-value { flex: none; color: var(--ikun-text); }
.ant-btn.debt { padding: 0; color: var(--ikun-muted); }
.ant-btn.debt.pending, .rate-value.manual { color: var(--ikun-vendor-warning); }
.row-actions .ant-btn.ant-btn-text { color: var(--ikun-muted); display: inline-flex; height: auto; padding: 3px 4px; flex-direction: column; gap: 3px; font-size: var(--ikun-text-xs, 13px); line-height: 1.25; }
.row-actions .anticon { font-size: 16px; }
.row-actions .ant-btn.ant-btn-text:hover { color: var(--ikun-accent); }
.rate-list .ant-btn:hover .rate-name { text-decoration: underline; }
.group-rates > .ant-btn { color: var(--ikun-muted); padding-inline: 4px; }
@media (max-width: 640px) {
  .group-rates, .user-info { max-width: 100%; }
  .timestamp { max-width: none; }
}
</style>
