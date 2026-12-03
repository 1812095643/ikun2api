<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DataTable from '@/components/common/DataTable.vue'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import InvoiceHeaderFields from './InvoiceHeaderFields.vue'
import { invoicesAPI } from '@/api/invoices'
import { extractApiErrorMessage } from '@/utils/apiError'
import { blankInvoiceHeader } from '@/types/invoices'
import type { InvoiceSavedHeader } from '@/types/invoices'

const props = defineProps<{ headers: InvoiceSavedHeader[]; email: string }>()
const emit = defineEmits<{ updated: [] }>()
const { t } = useI18n()
const active = ref<InvoiceSavedHeader | null>(null)
const removing = ref(false)
const busy = ref(false)
const error = ref('')
const columns = [
  { key: 'name', label: t('invoices.name') }, { key: 'kind', label: t('invoices.invoiceType') },
  { key: 'tax_id', label: t('invoices.taxId') }, { key: 'email', label: t('invoices.email') },
  { key: 'actions', label: t('common.actions') },
]

function open(header?: InvoiceSavedHeader, remove = false) {
  removing.value = remove
  error.value = ''
  active.value = header ? { ...header } : { ...blankInvoiceHeader(props.email), id: 0, is_default: props.headers.length === 0 }
}

async function save() {
  if (!active.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (removing.value) await invoicesAPI.deleteHeader(active.value.id)
    else await invoicesAPI.saveHeader(active.value)
    active.value = null
    emit('updated')
  } catch (err) { error.value = extractApiErrorMessage(err, t('invoices.actionFailed')) }
  finally { busy.value = false }
}
</script>

<template>
  <div class="space-y-3">
    <div class="flex justify-end">
      <button type="button" class="btn btn-primary" @click="open()">{{ t('invoices.addHeader') }}</button>
    </div>
    <DataTable class="md:card" :columns="columns" :data="headers" row-key="id" :expandable-actions="false">
      <template #cell-name="{ row }">
        <strong>{{ row.name }}</strong>
        <span v-if="row.is_default" class="ml-2 rounded bg-primary-500/10 px-2 py-0.5 text-xs text-primary-600 dark:text-primary-300">{{ t('invoices.default') }}</span>
      </template>
      <template #cell-kind="{ row }">{{ t('invoices.' + row.kind) }}</template>
      <template #cell-tax_id="{ row }"><span class="font-mono">{{ row.tax_id || '—' }}</span></template>
      <template #cell-actions="{ row }">
        <div class="flex gap-2"><button class="btn btn-secondary btn-sm" @click="open(row)">{{ t('common.edit') }}</button>
          <button class="btn btn-secondary btn-sm" @click="open(row, true)">{{ t('common.delete') }}</button></div>
      </template>
      <template #empty><p class="p-8 text-center text-sm text-gray-500">{{ t('invoices.noHeaders') }}</p></template>
    </DataTable>
    <WorkspaceDialog v-if="active" :open="true" :busy="busy" :title="t(removing ? 'invoices.deleteHeader' : active.id ? 'invoices.editHeader' : 'invoices.addHeader')" @update:open="active = null">
      <form id="invoice-header-form" class="space-y-4" @submit.prevent="save">
        <p v-if="removing" class="text-sm">{{ t('invoices.deleteHeaderBody') }}</p>
        <template v-else>
          <InvoiceHeaderFields :model-value="active" @update:model-value="value => active && Object.assign(active, value)" />
          <label class="flex items-center gap-2 text-sm"><input v-model="active.is_default" type="checkbox" /> {{ t('invoices.setDefault') }}</label>
        </template>
        <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
      </form>
      <template #footer>
        <button type="button" class="btn btn-secondary" :disabled="busy" @click="active = null">{{ t('common.cancel') }}</button>
        <button type="submit" form="invoice-header-form" :class="removing ? 'btn btn-danger' : 'btn btn-primary'" :disabled="busy">{{ t(removing ? 'common.delete' : 'common.save') }}</button>
      </template>
    </WorkspaceDialog>
  </div>
</template>
