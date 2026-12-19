<script setup lang="ts">
import { computed, defineComponent, h, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import OrderStatusBadge from '@/components/payment/OrderStatusBadge.vue'
import {
  affiliatesAPI as api,
  type AffiliateInviteRecord, type AffiliateOutflowAction, type AffiliateRebateRecord,
  type AffiliateRecordsScope, type AffiliateTransferRecord, type ListAffiliateRecordsParams, type SimpleUser,
} from '@/api/admin/affiliates'
import type { PaginatedResponse } from '@/types'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { businessMoney } from '@/utils/business'
import { formatDateTime } from '@/utils/format'

type RecordType = 'invites' | 'rebates' | 'transfers'
type RecordItem = AffiliateInviteRecord | AffiliateRebateRecord | AffiliateTransferRecord

const props = defineProps<{
  type: RecordType
  scope?: AffiliateRecordsScope
  search?: string
  action?: AffiliateOutflowAction
  revision?: number
  latestFirst?: boolean
}>()
const emit = defineEmits<{ user: [user: SimpleUser]; clear: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.affiliates.records.' + key)
const mobile = useMediaQuery('(max-width: 767px)')
const records = shallowRef<RecordItem[]>([])
const pending = shallowRef(true)
const error = shallowRef('')
const page = shallowRef(1)
const pageSize = shallowRef(20)
const total = shallowRef(0)
const retry = shallowRef(0)
const yuan = new Intl.NumberFormat('zh-CN', { style: 'currency', currency: 'CNY', maximumFractionDigits: 2 })

const column = (key: string, label: string, width?: number, align?: Column['align']): Column =>
  ({ key, label: tr(label), width, align, sortable: true })
const columns = computed<Column[]>(() => {
  const inviter = column('inviter', 'inviter')
  const invitee = column('invitee', 'invitee')
  if (props.type === 'invites') return [
    inviter, invitee,
    column('aff_code', 'affCode', 154), column('total_rebate', 'totalRebate', 148, 'right'),
    column('created_at', 'invitedAt', 188),
  ]
  if (props.type === 'rebates') return [
    inviter, invitee, column('rebate_amount', 'rebateAmount', 132, 'right'),
    column('order', 'order', 284),
    column('created_at', 'rebatedAt', 184),
  ]
  return [
    column('user', 'user'),
    column('action', 'outflowType', 118), column('amount', 'transferAmount', 122, 'right'),
    column('available_quota_after', 'availableQuotaAfter', 134, 'right'),
    { key: 'snapshot', label: tr('snapshot'), width: 288 },
    column('created_at', 'transferredAt', 184),
  ]
})
const sortStorageKey = computed(() => `admin-affiliate-${props.type}-table-sort`)
const sort = shallowRef(initialSort())
const isFiltered = computed(() => !!(props.search || props.scope?.start_at || props.scope?.end_at || props.scope?.user_id || props.action))
const filters = computed<ListAffiliateRecordsParams>(() => ({
  ...props.scope, search: props.search, action: props.action,
  sort_by: sort.value.key, sort_order: sort.value.order,
}))
watch(filters, () => { page.value = 1 }, { flush: 'sync' })
watch([page, pageSize, filters, retry, () => props.revision], async ([current, size, values], _, onCleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  pending.value = true
  error.value = ''
  try {
    const fetch: (params: ListAffiliateRecordsParams, signal: AbortSignal) => Promise<PaginatedResponse<RecordItem>> =
      props.type === 'invites' ? api.listInviteRecords : props.type === 'rebates' ? api.listRebateRecords : api.listTransferRecords
    const result = await fetch({ ...values, page: current, page_size: size }, signal)
    if (signal.aborted) return
    if (current > Math.max(1, result.pages)) {
      page.value = Math.max(1, result.pages)
      return
    }
    records.value = result.items
    total.value = result.total
  } catch (e) {
    if (signal.aborted) return
    error.value = extractI18nErrorMessage(e, t, 'admin.affiliates.errors', tr('loadRetry'))
  } finally {
    if (!signal.aborted) pending.value = false
  }
}, { immediate: true })

function initialSort(): { key: string; order: 'asc' | 'desc' } {
  if (props.latestFirst) return { key: 'created_at', order: 'desc' }
  try {
    const stored = JSON.parse(localStorage.getItem(sortStorageKey.value) ?? 'null')
    if (columns.value.some(item => item.key === stored?.key && item.sortable)) {
      return { key: stored.key, order: stored.order === 'asc' ? 'asc' : 'desc' }
    }
  } catch {
    // 无法读取首选项时依然按最新记录优先查询。
  }
  return { key: 'created_at', order: 'desc' }
}

function changePage(next: number, size: number) {
  if (size !== pageSize.value) {
    pageSize.value = size
    page.value = 1
  } else {
    page.value = next
  }
}

function keyOf(row: RecordItem) {
  return 'ledger_id' in row ? row.ledger_id : row.invitee_id
}

const UserCell = defineComponent({
  props: { id: Number, email: String, username: String },
  setup(user) {
    return () => {
      if (!user.id) return '—'
      const id = user.id
      const name = user.username || user.email
      return h('div', { class: 'affiliate-user-cell' }, [
        h('div', { class: 'affiliate-user-title' }, [
          h('button', {
            type: 'button', class: 'affiliate-user-link',
            onClick: () => emit('user', { id, email: user.email ?? '', username: user.username ?? '' }),
          }, name || `#${id}`),
          name ? h('small', `#${id}`) : null,
        ]),
        user.email && user.username && user.email !== user.username ? h('small', user.email) : null,
      ])
    }
  },
})
</script>

<template>
  <div class="affiliate-records" :class="'affiliate-records--' + type">
    <AntAlert v-if="error" class="affiliate-records-error" type="warning" show-icon :message="error">
      <template #action><AntButton type="link" size="small" @click="retry++">{{ t('common.refresh') }}</AntButton></template>
    </AntAlert>
    <DataTable v-else class="affiliate-table" fluid :columns="columns" :data="records" :loading="pending"
      :sticky-first-column="false" :sticky-actions-column="false" :row-key="keyOf"
      server-side-sort default-sort-key="created_at" default-sort-order="desc" :sort-storage-key="latestFirst ? undefined : sortStorageKey"
      @sort="(key, order) => sort = { key, order }">
      <template #cell-inviter="{ row }"><UserCell :id="row.inviter_id" :email="row.inviter_email" :username="row.inviter_username" /></template>
      <template #cell-invitee="{ row }"><UserCell :id="row.invitee_id ?? undefined" :email="row.invitee_email" :username="row.invitee_username" /></template>
      <template #cell-user="{ row }"><UserCell :id="row.user_id" :email="row.user_email" :username="row.username" /></template>
      <template #cell-aff_code="{ row }"><span class="affiliate-code">{{ row.aff_code || '—' }}</span></template>
      <template #cell-order="{ row }">
        <span v-if="row.order_id == null" class="affiliate-muted">{{ tr('nonOrder') }}</span>
        <div v-else class="affiliate-order">
          <div class="affiliate-order-line">
            <span class="affiliate-number">#{{ row.order_id }}</span>
            <OrderStatusBadge v-if="row.order_status" :status="row.order_status" />
            <span v-if="row.payment_type" class="affiliate-muted">{{ t('payment.methods.' + row.payment_type, row.payment_type) }}</span>
          </div>
          <div v-if="row.order_amount != null || row.pay_amount != null" class="affiliate-order-line affiliate-muted">
            <span v-if="row.order_amount != null" class="affiliate-number">{{ tr('orderAmount') }} {{ businessMoney(row.order_amount) }}</span>
            <span v-if="row.pay_amount != null" class="affiliate-number">{{ tr('payAmount') }} {{ yuan.format(row.pay_amount) }}</span>
          </div>
          <small v-if="row.out_trade_no" class="affiliate-muted" :title="row.out_trade_no">{{ row.out_trade_no }}</small>
        </div>
      </template>
      <template #cell-total_rebate="{ row }"><span class="affiliate-number">{{ businessMoney(row.total_rebate) }}</span></template>
      <template #cell-rebate_amount="{ row }"><span class="affiliate-number affiliate-money">{{ businessMoney(row.rebate_amount) }}</span></template>
      <template #cell-action="{ row }">
        <AntTag :color="row.action === 'withdraw' ? 'warning' : 'processing'">{{ t('admin.affiliates.outflowTypes.' + row.action) }}</AntTag>
      </template>
      <template #cell-amount="{ row }"><span class="affiliate-number affiliate-money">{{ businessMoney(row.amount) }}</span></template>
      <template #cell-available_quota_after="{ row }"><span class="affiliate-number">{{ businessMoney(row.available_quota_after) }}</span></template>
      <template #cell-snapshot="{ row }">
        <div v-if="row.balance_after != null || row.frozen_quota_after != null || row.history_quota_after != null" class="affiliate-order-line affiliate-muted">
          <span class="affiliate-number">{{ tr('balanceShort') }} {{ businessMoney(row.balance_after) }}</span>
          <span class="affiliate-number">{{ tr('frozenShort') }} {{ businessMoney(row.frozen_quota_after) }}</span>
          <span class="affiliate-number">{{ tr('lifetimeShort') }} {{ businessMoney(row.history_quota_after) }}</span>
        </div>
        <span v-else class="affiliate-muted">—</span>
      </template>
      <template #cell-created_at="{ row }"><time class="affiliate-number" :datetime="row.created_at">{{ formatDateTime(row.created_at) }}</time></template>
      <template #empty>
        <AntEmpty v-if="!pending" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="tr(isFiltered ? 'noMatches' : 'empty')">
          <AntButton v-if="isFiltered" size="small" @click="emit('clear')">{{ t('keys.clearFilters') }}</AntButton>
        </AntEmpty>
      </template>
    </DataTable>
    <footer v-if="!error && total" class="affiliate-pagination">
      <span>{{ t('usage.recordCount', { count: total }) }}</span>
      <AntPagination :current="page" :page-size="pageSize" :total="total" :disabled="pending"
        :simple="mobile" :show-size-changer="!mobile" :page-size-options="['10', '20', '50', '100']"
        size="small" show-less-items @change="changePage" />
    </footer>
  </div>
</template>

<style scoped>
.affiliate-records { display: flex; flex: 1; min-height: 0; min-width: 0; flex-direction: column; }
.affiliate-records-error { margin: 14px; }
.affiliate-records .affiliate-table :deep(.ant-table-content > table) { min-width: max(100%, 760px); }
.affiliate-records--rebates .affiliate-table :deep(.ant-table-content > table) { min-width: max(100%, 920px); }
.affiliate-records--transfers .affiliate-table :deep(.ant-table-content > table) { min-width: max(100%, 890px); }
.affiliate-table :deep(tr > .ant-table-cell) { padding: 10px; font-size: 14px; }
.affiliate-table :deep(th.ant-table-cell) { font-size: 13px; white-space: nowrap; }
.affiliate-table :deep(.ant-table-cell .ant-tag) { margin-inline-end: 0; }
.affiliate-records :deep(.affiliate-user-cell), .affiliate-order { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
.affiliate-records :deep(.affiliate-user-title), .affiliate-order-line { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 8px; }
.affiliate-records :deep(.affiliate-user-link) { max-width: 100%; padding: 0; color: var(--ikun-accent); text-align: start; overflow-wrap: anywhere; }
.affiliate-records :deep(.affiliate-user-link:hover) { text-decoration: underline; }
.affiliate-records :deep(.affiliate-user-cell small) { color: var(--ikun-muted); font-size: 13px; }
.affiliate-muted { color: var(--ikun-muted); font-size: 13px; }
.affiliate-code { white-space: nowrap; font-variant-numeric: tabular-nums; }
.affiliate-money { color: var(--ikun-balance-text); }
.affiliate-number { white-space: nowrap; font-variant-numeric: tabular-nums; }
.affiliate-pagination { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; padding: 11px 14px; border-block-start: 1px solid var(--ikun-line); color: var(--ikun-muted); font-size: 13px; }
@media (max-width: 767px) {
  .affiliate-table :deep(.data-table-mobile-row) { margin: 0; }
  .affiliate-table :deep(.data-table-mobile) { padding: 8px; }
}
</style>
