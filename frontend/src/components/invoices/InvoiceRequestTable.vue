<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import { invoiceAmount } from '@/types/invoices'
import type { InvoiceRequest } from '@/types/invoices'

const props = defineProps<{ requests: InvoiceRequest[]; admin: boolean; loading: boolean }>()
const emit = defineEmits<{ detail: [id: number]; quick: [kind: 'reject'|'delete', row: InvoiceRequest] }>()
const { t, locale } = useI18n()
const columns = computed(() => [
  { key: 'id', label: t('invoices.applications') },
  ...(props.admin ? [{ key: 'user_id', label: t('invoices.applicant') }] : []),
  { key: 'header', label: t('invoices.name') },
  { key: 'amount', label: t('invoices.requestedAmount') },
  { key: 'status', label: t('invoices.statusList') },
  { key: 'created_at', label: t('invoices.created') },
  { key: 'actions', label: t('common.actions') },
])
const colors: Partial<Record<InvoiceRequest['status'], string>> = {
  awaiting_confirmation: 'bg-amber-500/10 text-amber-700 dark:text-amber-300',
  awaiting_payment: 'bg-amber-500/10 text-amber-700 dark:text-amber-300',
  completed: 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  delivery_failed: 'bg-rose-500/10 text-rose-700 dark:text-rose-300',
  rejected: 'bg-gray-500/10 text-gray-600 dark:text-gray-300',
}
</script>

<template>
  <DataTable class="md:card" :columns="columns" :data="requests" row-key="id" :loading="loading" :expandable-actions="false">
    <template #cell-id="{ row }">
      <button type="button" class="font-mono text-sm font-medium text-primary-700 hover:underline dark:text-primary-300" @click="emit('detail', row.id)">#{{ row.id }}</button>
      <p v-if="row.source_order_id || row.source_order_ids?.length" class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.sourceOrder') }} {{ (row.source_order_ids?.length ? row.source_order_ids : [row.source_order_id]).map((id: number) => '#' + id).join(', ') }}</p>
    </template>
    <template #cell-user_id="{ row }"><span class="block font-medium">{{ row.applicant?.username || row.applicant?.email || '#' + row.user_id }}</span><span class="text-xs text-gray-500">#{{ row.user_id }} · {{ row.applicant?.email }}</span></template>
    <template #cell-header="{ row }"><span class="block max-w-64 break-words font-medium">{{ row.preview?.header.name ?? row.header.name }}</span></template>
    <template #cell-amount="{ row }"><span class="whitespace-nowrap font-mono">{{ invoiceAmount(row.requested_amount, row.currency) }}</span></template>
    <template #cell-status="{ row }">
      <span :class="colors[row.status as InvoiceRequest['status']] ?? 'bg-primary-500/10 text-primary-700 dark:text-primary-300'" class="whitespace-nowrap rounded-md px-2 py-1 text-xs font-medium">{{ t('invoices.status.' + row.status) }}</span>
    </template>
    <template #cell-created_at="{ row }">{{ new Date(row.created_at).toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' }) }}</template>
    <template #cell-actions="{ row }"><div class="flex items-center gap-2 whitespace-nowrap"><button type="button" class="btn btn-secondary btn-sm" @click="emit('detail', row.id)">{{ t('invoices.detail') }}</button>
      <button v-if="admin && ['pending_review','awaiting_confirmation','needs_revision'].includes(row.status)" type="button" class="btn btn-secondary btn-sm" @click="emit('quick','reject',row)">{{ t('invoices.reject') }}</button>
      <button v-if="admin && row.status === 'rejected'" type="button" class="btn btn-danger btn-sm" @click="emit('quick','delete',row)">{{ t('common.delete') }}</button></div></template>
    <template #empty><p class="p-8 text-center text-sm text-gray-500 dark:text-gray-400">{{ t('invoices.noRequests') }}</p></template>
  </DataTable>
</template>
