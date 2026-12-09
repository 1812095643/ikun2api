<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileTextOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import { invoiceAmount, type InvoiceRequest } from '@/types/invoices'
import { invoiceSourceNumbers } from './invoiceFunding'

defineProps<{ requests: readonly InvoiceRequest[]; loading: boolean }>()
const emit = defineEmits<{ detail: [id: number] }>()
const { t, locale } = useI18n()
const date = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }))
const colors: Partial<Record<InvoiceRequest['status'], string>> = {
  pending_review: 'processing', awaiting_confirmation: 'warning', awaiting_payment: 'warning',
  needs_revision: 'processing', awaiting_issue: 'processing', completed: 'success', delivery_failed: 'error',
}

function action(status: InvoiceRequest['status']) {
  if (status === 'awaiting_confirmation') return t('invoices.preview')
  if (status === 'awaiting_payment') return t('invoices.viewFee')
  return t('invoices.detail')
}
</script>

<template>
  <section class="user-invoice-list" :aria-label="t('invoices.applications')">
    <AntSpin :spinning="loading">
      <div v-if="requests.length" class="invoice-list-labels">
        <span>{{ t('invoices.name') }}</span>
        <span>{{ t('invoices.statusList') }}</span>
        <span>{{ t('invoices.requestedAmount') }}</span>
        <span>{{ t('common.actions') }}</span>
      </div>
      <ul v-if="requests.length" class="invoice-list-items">
        <li v-for="item in requests" :key="item.id" class="invoice-list-row">
          <div class="invoice-list-title">
            <FileTextOutlined class="invoice-list-glyph" aria-hidden="true" />
            <div class="invoice-list-name">
              <strong>{{ item.preview?.header.name ?? item.header.name }}</strong>
              <div class="invoice-list-meta">
                <span>#{{ item.id }}</span><time :datetime="item.created_at">{{ date.format(new Date(item.created_at)) }}</time>
                <span v-if="invoiceSourceNumbers(item).length" :title="invoiceSourceNumbers(item).join(' · ')" class="invoice-list-sources">
                  {{ invoiceSourceNumbers(item).join(' · ') }}
                </span>
              </div>
            </div>
          </div>
          <div class="invoice-list-status"><AntTag :color="colors[item.status]">{{ t('invoices.status.' + item.status) }}</AntTag></div>
          <strong class="invoice-list-amount">{{ invoiceAmount(item.requested_amount, item.currency) }}</strong>
          <AntButton class="invoice-list-action" type="link" size="small" @click="emit('detail', item.id)">{{ action(item.status) }}</AntButton>
        </li>
      </ul>
      <AntEmpty v-else class="invoice-list-empty" :description="t('invoices.noRequests')" />
    </AntSpin>
  </section>
</template>

<style scoped>
.user-invoice-list { container-type: inline-size; min-width: 0; overflow: hidden; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.invoice-list-labels, .invoice-list-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(116px, .4fr) minmax(110px, .38fr) 100px; align-items: center; gap: 12px; padding-inline: 16px; }
.invoice-list-labels { padding-block: 9px; color: var(--ikun-muted); background: var(--ikun-nav-hover); font-size: 12px; }
.invoice-list-labels > span:nth-child(3) { text-align: end; }
.invoice-list-labels > span:last-child { text-align: center; }
.invoice-list-items { margin: 0; padding: 0; list-style: none; }
.invoice-list-row { min-height: 67px; padding-block: 10px; border-block-start: 1px solid var(--ikun-line); }
.invoice-list-title { display: flex; align-items: center; gap: 10px; min-width: 0; }
.invoice-list-glyph { display: grid; place-items: center; flex: none; width: 30px; height: 30px; border-radius: 6px; background: var(--ikun-nav-hover); color: var(--ikun-accent); }
.invoice-list-name { min-width: 0; }
.invoice-list-name > strong, .invoice-list-amount { font-weight: 500; overflow-wrap: anywhere; }
.invoice-list-meta { display: flex; align-items: center; gap: 3px 9px; flex-wrap: wrap; margin-block-start: 3px; color: var(--ikun-muted); font-size: 11px; font-variant-numeric: tabular-nums; }
.invoice-list-sources { overflow: hidden; max-width: min(34ch, 100%); text-overflow: ellipsis; white-space: nowrap; }
.invoice-list-amount { text-align: end; font-variant-numeric: tabular-nums; }
.invoice-list-status .ant-tag { margin-inline-end: 0; }
.invoice-list-action { justify-self: center; }
.invoice-list-empty { margin: 0; padding: 30px 16px; }
@container (max-width: 570px) {
  .invoice-list-labels { display: none; }
  .invoice-list-row { grid-template-columns: minmax(0, 1fr) minmax(70px, auto); grid-template-areas: "title amount" "status action"; gap: 6px 10px; padding-inline: 12px; }
  .invoice-list-title { grid-area: title; }
  .invoice-list-status { grid-area: status; }
  .invoice-list-amount { grid-area: amount; max-width: 34vw; }
  .invoice-list-action { grid-area: action; justify-self: end; }
  .invoice-list-glyph { display: none; }
}
</style>
