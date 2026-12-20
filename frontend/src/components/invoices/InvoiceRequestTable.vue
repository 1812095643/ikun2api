<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { AuditOutlined, EyeOutlined, UploadOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import type { InvoiceRequest } from '@/types/invoices'
import InvoiceDisplayAmount from './InvoiceDisplayAmount.vue'
import { invoiceDate, invoiceNextAction, invoiceStatusColor, type InvoiceAction } from './adminInvoiceUi'
import { invoiceSourceNumbers } from './invoiceFunding'

const props = defineProps<{ requests: InvoiceRequest[]; loading: boolean; filtered: boolean }>()
const emit = defineEmits<{ detail: [id: number, action?: InvoiceAction]; clear: [] }>()
const { t, locale } = useI18n()
const compact = useMediaQuery('(max-width: 640px)')
const rows = computed(() => props.requests.map(invoice => {
  const numbers = invoiceSourceNumbers(invoice)
  return {
    id: invoice.id, invoice, action: invoiceNextAction(invoice.status),
    actionLabel: invoice.status === 'delivery_failed' ? 'invoices.replaceAttachment'
      : invoice.status === 'awaiting_issue' ? 'invoices.uploadShort' : 'invoices.reviewShort',
    name: invoice.preview?.header.name || invoice.header.name,
    applicant: invoice.applicant?.username || invoice.applicant?.email || '#' + invoice.user_id,
    numbers: numbers.slice(0, 2).join(', '),
    remaining: Math.max(0, numbers.length - 2),
  }
}))
const columns = computed<ColumnsType>(() => [
  { key: 'ref', title: t(compact.value ? 'invoices.applications' : 'invoices.requestID'), width: compact.value ? undefined : 145 },
  ...(!compact.value ? [
    { key: 'title', title: t('invoices.name') },
    { key: 'applicant', title: t('invoices.applicant'), width: '20%' },
  ] : []),
  { key: 'amount', title: t('invoices.requestedAmount'), align: 'right', width: compact.value ? '43%' : 136 },
  ...(!compact.value ? [
    { key: 'status', title: t('invoices.statusList'), width: 116 },
    { key: 'created', title: t('invoices.created'), width: 136 },
    { key: 'action', title: t('common.actions'), align: 'center' as const, width: 116 },
  ] : []),
])
</script>

<template>
  <AntTable class="admin-invoice-table" row-key="id" size="middle" table-layout="fixed" :data-source="rows"
    :columns="columns" :loading="loading" :pagination="false" :scroll="{ x: compact ? '100%' : 850 }">
    <template #bodyCell="{ column, record: row }">
      <template v-if="column.key === 'ref'">
        <button type="button" class="invoice-ref" @click="emit('detail', row.id)">#{{ row.id }}</button>
        <span v-if="row.invoice.number" class="invoice-table-meta invoice-table-wrap" :title="row.invoice.number">{{ row.invoice.number }}</span>
        <span v-else-if="row.numbers" class="invoice-table-meta invoice-table-wrap">{{ row.numbers }}<template v-if="row.remaining"> +{{ row.remaining }}</template></span>
        <template v-if="compact">
          <span class="invoice-table-wrap" :title="row.name">{{ row.name || '—' }}</span>
          <span class="invoice-table-meta invoice-table-wrap" :title="row.applicant">{{ row.applicant }}</span>
          <AntButton v-if="row.action" type="link" size="small" class="invoice-mobile-action" @click="emit('detail', row.id, row.action)">
            {{ t(row.actionLabel) }}
          </AntButton>
        </template>
      </template>
      <span v-else-if="column.key === 'title'" class="invoice-table-wrap" :title="row.name">{{ row.name || '—' }}</span>
      <template v-else-if="column.key === 'applicant'">
        <span class="invoice-table-wrap" :title="row.applicant">{{ row.applicant }}</span>
        <span v-if="row.invoice.applicant" class="invoice-table-meta invoice-table-wrap">
          #{{ row.invoice.user_id }}<template v-if="row.invoice.applicant.username && row.invoice.applicant.email"> · {{ row.invoice.applicant.email }}</template>
        </span>
      </template>
      <template v-else-if="column.key === 'amount'">
        <InvoiceDisplayAmount :amount="row.invoice.requested_amount" :currency="row.invoice.currency" />
        <template v-if="compact">
          <AntTag class="invoice-table-tag invoice-mobile-tag" :color="invoiceStatusColor(row.invoice.status)">
            {{ t('invoices.status.' + row.invoice.status) }}
          </AntTag>
          <time class="invoice-table-meta invoice-mobile-time" :datetime="row.invoice.created_at">{{ invoiceDate(row.invoice.created_at, locale) }}</time>
        </template>
      </template>
      <AntTag v-else-if="column.key === 'status'" class="invoice-table-tag" :color="invoiceStatusColor(row.invoice.status)">
        {{ t('invoices.status.' + row.invoice.status) }}
      </AntTag>
      <time v-else-if="column.key === 'created'" class="invoice-time" :datetime="row.invoice.created_at">{{ invoiceDate(row.invoice.created_at, locale) }}</time>
      <div v-else-if="column.key === 'action'" class="invoice-row-actions">
        <AntButton type="text" class="invoice-row-action" @click="emit('detail', row.id)">
          <template #icon><EyeOutlined /></template>{{ t('invoices.detail') }}
        </AntButton>
        <AntButton v-if="row.action" type="link" class="invoice-row-action" @click="emit('detail', row.id, row.action)">
          <template #icon><AuditOutlined v-if="row.action === 'review'" /><UploadOutlined v-else /></template>
          {{ t(row.actionLabel) }}
        </AntButton>
      </div>
    </template>
    <template #emptyText>
      <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t(filtered ? 'invoices.noRequests' : 'invoices.noApplications')">
        <AntButton v-if="filtered && !loading" size="small" @click="emit('clear')">{{ t('invoices.clearFilters') }}</AntButton>
      </AntEmpty>
    </template>
  </AntTable>
</template>

<style scoped>
.admin-invoice-table :deep(.ant-table-cell) { vertical-align: middle; }
.invoice-ref {
  display: block; background: transparent; border: 0; padding: 0; color: var(--ikun-accent, #1677ff);
  font-variant-numeric: tabular-nums; text-align: start;
}
.invoice-ref:hover { text-decoration: underline; text-underline-offset: .2em; }
.invoice-table-wrap {
  display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; overflow-wrap: anywhere;
  line-height: 1.38;
}
.invoice-table-meta, .invoice-time { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); }
.invoice-table-meta { margin-top: 3px; }
.invoice-time { white-space: nowrap; font-variant-numeric: tabular-nums; }
.invoice-table-tag { margin-inline-end: 0; white-space: normal; }
.invoice-mobile-tag { display: table; margin-block-start: 5px; margin-inline: auto 0; }
.invoice-mobile-time { display: block; }
.invoice-row-actions { display: flex; justify-content: center; align-items: center; gap: 2px; }
.invoice-row-actions .invoice-row-action {
  display: inline-flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 4px; height: auto; min-width: 40px; padding: 4px; line-height: 1.25; font-size: 12px;
}
.invoice-row-action :deep(.anticon), .invoice-row-action :deep(.ant-btn-icon) {
  display: inline-flex; justify-content: center; align-items: center; margin-inline: 0; line-height: 1; font-size: 14px;
}
.invoice-row-action :deep(.anticon + span), .invoice-row-action :deep(.ant-btn-icon + span) { margin-inline-start: 0; }
.invoice-mobile-action { padding-inline: 0; }
@media (max-width: 640px) {
  .admin-invoice-table :deep(.ant-table-cell) { padding: 9px 10px; }
}
</style>
