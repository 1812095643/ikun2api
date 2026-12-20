<script setup lang="ts">
import { computed, reactive, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntRadio from 'ant-design-vue/es/radio'
import InvoiceHeaderFields from './InvoiceHeaderFields.vue'
import InvoiceDisplayAmount from './InvoiceDisplayAmount.vue'
import type { InvoiceApproval, InvoiceRequest, InvoiceReviewAmounts, InvoiceTemplate } from '@/types/invoices'

const props = defineProps<{ invoice: InvoiceRequest; template: InvoiceTemplate; amounts: InvoiceReviewAmounts; busy: boolean }>()
const emit = defineEmits<{ submit: [value: InvoiceApproval] }>()
const { t } = useI18n()
const payerId = useId()
const source = props.invoice
const previous = source.preview
const form = reactive({
  legacyFee: source.version ? source.fee : '',
  platformPays: source.platform_pays,
  note: '',
  preview: {
    seller_name: previous?.seller_name ?? props.template.seller_name,
    seller_tax_id: previous?.seller_tax_id ?? props.template.seller_tax_id,
    item_name: previous?.item_name ?? props.template.item_name,
    notes: previous?.notes ?? props.template.notes,
    invoice_type: previous?.invoice_type ?? t('invoices.defaultType'),
    header: { ...(previous?.header ?? source.header), email: source.header.email },
  },
})
const manualFee = computed(() => !form.platformPays && source.currency !== source.fee_currency)
const payableFee = computed(() => form.platformPays ? '0.00' : props.amounts.tax)
function submit() {
  if (props.busy) return
  emit('submit', {
    version: source.version,
    platform_pays: form.platformPays,
    note: form.note.trim(),
    preview: { ...form.preview, tax_rate: props.amounts.tax_rate, total: props.amounts.total },
    ...(manualFee.value ? { fee: form.legacyFee.trim() } : {}),
  })
}
</script>

<template>
  <form id="admin-invoice-review" class="invoice-review-form" @submit.prevent="submit">
    <section class="invoice-review-pricing">
      <dl class="invoice-review-amounts">
        <div><dt>{{ t('invoices.subtotal') }}</dt><dd><InvoiceDisplayAmount :amount="amounts.subtotal" :currency="source.currency" /></dd></div>
        <div><dt>{{ t('invoices.taxWithRate', { rate: amounts.tax_rate }) }}</dt><dd><InvoiceDisplayAmount :amount="amounts.tax" :currency="source.currency" /></dd></div>
        <div class="invoice-review-total"><dt>{{ t('invoices.total') }}</dt><dd><InvoiceDisplayAmount :amount="amounts.total" :currency="source.currency" /></dd></div>
      </dl>
      <div class="invoice-review-terms">
        <div class="invoice-review-payer">
          <span :id="payerId">{{ t('invoices.feePayer') }}</span>
          <AntRadio.Group :value="form.platformPays" :aria-labelledby="payerId" :name="payerId" :disabled="busy"
            @update:value="form.platformPays = $event === true">
            <AntRadio :value="false">{{ t('invoices.customer') }}</AntRadio>
            <AntRadio :value="true">{{ t('invoices.platform') }}</AntRadio>
          </AntRadio.Group>
        </div>
        <label v-if="manualFee"><span>{{ t('invoices.feeAmount') }}</span>
          <AntInput v-model:value="form.legacyFee" inputmode="decimal" :maxlength="15" :disabled="busy" required
            aria-describedby="invoice-legacy-fee-hint" />
          <span id="invoice-legacy-fee-hint" class="invoice-review-note">{{ t('invoices.legacyFeeHint') }}</span>
        </label>
        <dl v-else class="invoice-review-payable">
          <dt>{{ t('invoices.fee') }}</dt>
          <dd><InvoiceDisplayAmount :amount="payableFee" :currency="source.fee_currency" /></dd>
        </dl>
      </div>
      <p v-if="!form.platformPays && (manualFee || payableFee !== '0.00') && template.policy.balance_pay_enabled"
        class="invoice-review-note">{{ t('invoices.payerChoiceHint') }}</p>
    </section>
    <section class="invoice-form-pair">
      <label><span>{{ t('invoices.seller') }}</span><AntInput v-model:value="form.preview.seller_name" :disabled="busy" :maxlength="160" required /></label>
      <label><span>{{ t('invoices.sellerTax') }}</span><AntInput v-model:value="form.preview.seller_tax_id" :disabled="busy" :maxlength="48" /></label>
      <label><span>{{ t('invoices.invoiceType') }}</span><AntInput v-model:value="form.preview.invoice_type" :disabled="busy" :maxlength="64" required /></label>
      <label><span>{{ t('invoices.item') }}</span><AntInput v-model:value="form.preview.item_name" :disabled="busy" :maxlength="160" required /></label>
    </section>
    <section class="invoice-review-section">
      <h3>{{ t('invoices.buyer') }}</h3>
      <InvoiceHeaderFields v-model="form.preview.header" hide-email />
    </section>
    <section class="invoice-review-section">
      <div class="invoice-form-pair">
        <label><span>{{ t('invoices.remark') }}</span>
          <AntTextarea v-model:value="form.preview.notes" :rows="2" :maxlength="1000" :disabled="busy" />
        </label>
        <label><span>{{ t('invoices.reviewNote') }}</span>
          <AntTextarea v-model:value="form.note" :rows="2" :maxlength="1000" :disabled="busy" />
        </label>
      </div>
    </section>
  </form>
</template>

<style scoped>
.invoice-review-form, .invoice-review-section { display: grid; gap: 12px; }
.invoice-review-form label, .invoice-review-payer { display: grid; gap: 6px; align-content: start; min-width: 0; }
.invoice-review-section { border-top: 1px solid var(--ikun-line); padding-top: 13px; }
.invoice-review-section h3 { margin: 0; font-size: var(--ikun-nav-font-size, 15px); }
.invoice-form-pair { display: grid; gap: 10px 14px; grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr)); }
.invoice-review-pricing {
  display: grid; gap: 12px; padding: 12px 14px;
  border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-nav-hover);
}
.invoice-review-amounts { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 120px), 1fr)); gap: 8px 16px; }
.invoice-review-amounts, .invoice-review-payable, .invoice-review-amounts dd, .invoice-review-payable dd, .invoice-review-note { margin: 0; }
.invoice-review-amounts dt, .invoice-review-payable dt, .invoice-review-note { font-size: var(--ikun-text-caption, 12px); color: var(--ikun-muted); }
.invoice-review-amounts dd, .invoice-review-payable dd { margin-top: 3px; }
.invoice-review-total dd, .invoice-review-payable dd { font-weight: 600; }
.invoice-review-terms { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: end; gap: 10px 20px; border-top: 1px solid var(--ikun-line); padding-top: 10px; }
.invoice-review-terms > label { flex: 1 1 180px; max-width: 280px; }
.invoice-review-payer :deep(.ant-radio-group) { display: flex; flex-direction: row; flex-wrap: wrap; align-items: center; gap: 6px 16px; }
.invoice-review-payer :deep(.ant-radio-wrapper) { display: inline-flex; flex: 0 0 auto; align-items: center; margin-inline-end: 0; }
</style>
