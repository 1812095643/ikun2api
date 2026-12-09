<script setup lang="ts">
import { computed, shallowRef, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { PlusOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntEmpty from 'ant-design-vue/es/empty'
import AntModal from 'ant-design-vue/es/modal'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import InvoiceHeaderFields from './InvoiceHeaderFields.vue'
import { invoicesAPI } from '@/api/invoices'
import { extractApiErrorMessage } from '@/utils/apiError'
import { blankInvoiceHeader, type InvoiceSavedHeader } from '@/types/invoices'

const props = defineProps<{ headers: readonly InvoiceSavedHeader[]; email: string; loading?: boolean }>()
const emit = defineEmits<{ updated: [] }>()
const { t } = useI18n()
const formId = useId()
const columns = computed<Column[]>(() => [
  { key: 'name', label: t('invoices.name') },
  { key: 'kind', label: t('invoices.invoiceType'), width: 120 },
  { key: 'tax_id', label: t('invoices.taxId'), width: 180 },
  { key: 'email', label: t('invoices.email') },
  { key: 'actions', label: t('common.actions'), width: 140, align: 'right' },
])
const editing = shallowRef<InvoiceSavedHeader>()
const removing = shallowRef<InvoiceSavedHeader>()
const busy = shallowRef(false)
const error = shallowRef('')

function edit(header?: InvoiceSavedHeader) {
  error.value = ''
  editing.value = header ? { ...header } : { ...blankInvoiceHeader(props.email), id: 0, is_default: !props.headers.length }
}

function confirmRemove(header: InvoiceSavedHeader) {
  error.value = ''
  removing.value = header
}

async function save() {
  if (busy.value || (!editing.value && !removing.value)) return
  busy.value = true
  error.value = ''
  try {
    if (removing.value) {
      await invoicesAPI.deleteHeader(removing.value.id)
      removing.value = undefined
    } else if (editing.value) {
      await invoicesAPI.saveHeader(editing.value)
      editing.value = undefined
    }
    emit('updated')
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('invoices.actionFailed'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="invoice-headers-panel" :aria-label="t('invoices.titles')">
    <header class="invoice-headers-toolbar">
      <slot name="navigation" />
      <AntButton type="primary" :disabled="loading" @click="edit()">
        <template #icon><PlusOutlined /></template>{{ t('invoices.addHeader') }}
      </AntButton>
    </header>
    <slot name="notice" />
    <div class="invoice-headers-surface">
      <AntSpin :spinning="loading">
        <DataTable v-if="headers.length" class="invoice-headers-table" :columns="columns" :data="headers"
          row-key="id" fluid :sticky-first-column="false" :sticky-actions-column="false" :expandable-actions="false">
          <template #cell-name="{ row }">
            <div class="invoice-header-name">
              <strong>{{ row.name }}</strong>
              <AntTag v-if="row.is_default" color="processing">{{ t('invoices.default') }}</AntTag>
            </div>
          </template>
          <template #cell-kind="{ row }">{{ t('invoices.' + row.kind) }}</template>
          <template #cell-tax_id="{ row }"><span class="invoice-header-cell-value">{{ row.tax_id || '—' }}</span></template>
          <template #cell-email="{ row }"><span class="invoice-header-cell-value">{{ row.email }}</span></template>
          <template #cell-actions="{ row }">
            <div class="invoice-header-actions">
              <AntButton type="link" size="small" @click="edit(row)">{{ t('common.edit') }}</AntButton>
              <AntButton type="text" size="small" danger @click="confirmRemove(row)">{{ t('common.delete') }}</AntButton>
            </div>
          </template>
          <template #mobile-row="{ row }">
            <div class="invoice-header-mobile">
              <div class="invoice-header-name">
                <strong>{{ row.name }}</strong>
                <AntTag v-if="row.is_default" color="processing">{{ t('invoices.default') }}</AntTag>
              </div>
              <span>{{ t('invoices.' + row.kind) }}<template v-if="row.tax_id"> · {{ row.tax_id }}</template></span>
              <span class="invoice-header-cell-value">{{ row.email }}</span>
              <div class="invoice-header-actions">
                <AntButton type="link" size="small" @click="edit(row)">{{ t('common.edit') }}</AntButton>
                <AntButton type="text" size="small" danger @click="confirmRemove(row)">{{ t('common.delete') }}</AntButton>
              </div>
            </div>
          </template>
        </DataTable>
        <AntEmpty v-else-if="!loading" class="invoice-headers-empty" :description="t('invoices.noHeaders')" />
      </AntSpin>
    </div>
    <AntDrawer v-if="editing" :open="true" width="min(100%, 500px)"
      :title="t(editing.id ? 'invoices.editHeader' : 'invoices.addHeader')" role="dialog" aria-modal="true"
      :aria-label="t(editing.id ? 'invoices.editHeader' : 'invoices.addHeader')"
      :closable="!busy" :keyboard="!busy" :mask-closable="!busy" @close="editing = undefined">
      <form :id="formId" class="invoice-header-form" @submit.prevent="save">
        <InvoiceHeaderFields :model-value="editing" @update:model-value="value => editing && (editing = { ...editing, ...value })" />
        <AntCheckbox :checked="editing.is_default" @update:checked="editing = { ...editing!, is_default: $event }">{{ t('invoices.setDefault') }}</AntCheckbox>
        <AntAlert v-if="error" type="error" show-icon :message="error" />
      </form>
      <template #footer>
        <div class="invoice-header-actions">
          <AntButton :disabled="busy" @click="editing = undefined">{{ t('common.cancel') }}</AntButton>
          <AntButton type="primary" html-type="submit" :form="formId" :loading="busy">{{ t('common.save') }}</AntButton>
        </div>
      </template>
    </AntDrawer>
    <AntModal v-if="removing" :open="true" :title="t('invoices.deleteHeader')" :confirm-loading="busy"
      :closable="!busy" :keyboard="!busy" :mask-closable="!busy" :ok-text="t('common.delete')"
      :cancel-text="t('common.cancel')" :ok-button-props="{ danger: true }" @ok="save" @cancel="removing = undefined">
      <p>{{ t('invoices.deleteHeaderBody') }}</p>
      <AntAlert v-if="error" type="error" show-icon :message="error" />
    </AntModal>
  </section>
</template>

<style scoped>
.invoice-headers-panel, .invoice-header-form { display: grid; gap: 12px; }
.invoice-headers-toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
.invoice-headers-toolbar { background: transparent; }
.invoice-headers-surface { min-width: 0; overflow: hidden; background: var(--ikun-panel); border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); }
.invoice-headers-table { min-width: 0; }
.invoice-header-name { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
.invoice-header-name strong { overflow-wrap: anywhere; font-weight: 500; }
.invoice-header-cell-value { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.invoice-header-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
.invoice-header-mobile { display: grid; min-width: 0; gap: 7px; }
.invoice-header-mobile > span { color: var(--ikun-muted); font-size: 12px; overflow-wrap: anywhere; }
.invoice-headers-empty { margin: 0; padding: 30px 16px; }
@container (max-width: 550px) {
  .invoice-headers-toolbar :deep(.ant-segmented) { width: 100%; }
  .invoice-headers-toolbar :deep(.ant-segmented-item) { flex: 1; }
  .invoice-headers-toolbar > .ant-btn { margin-inline-start: auto; }
}
</style>
