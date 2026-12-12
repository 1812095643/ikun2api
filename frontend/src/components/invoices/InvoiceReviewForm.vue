<script setup lang="ts">
import { computed, reactive, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntRadio from 'ant-design-vue/es/radio'
import InvoiceHeaderFields from './InvoiceHeaderFields.vue'
import type { InvoiceApproval, InvoiceRequest, InvoiceTemplate } from '@/types/invoices'
import { invoiceAmount } from '@/types/invoices'

const props = defineProps<{ invoice: InvoiceRequest; template: InvoiceTemplate; busy: boolean }>()
const emit = defineEmits<{ submit: [value: InvoiceApproval]; close: [] }>()
const { t } = useI18n()
const payerId = useId()
const source = props.invoice
const previous = source.preview
const form = reactive<InvoiceApproval>({
  version: source.version,
  fee: source.version ? source.fee : '',
  platform_pays: source.platform_pays,
  note: '',
  preview: {
    seller_name: previous?.seller_name ?? props.template.seller_name,
    seller_tax_id: previous?.seller_tax_id ?? props.template.seller_tax_id,
    item_name: previous?.item_name ?? props.template.item_name,
    notes: previous?.notes ?? props.template.notes,
    invoice_type: previous?.invoice_type ?? t('invoices.defaultType'),
    header: { ...(previous?.header ?? source.header), email: source.header.email },
    currency: source.currency,
    subtotal: '',
    tax: previous?.tax ?? '0',
    total: '',
  },
})
const subtotal = computed(() => {
  const value = Number(source.requested_amount) - Number(form.preview.tax)
  return Number.isFinite(value) && value >= 0 ? value.toLocaleString('en-US', { useGrouping: false, maximumFractionDigits: 3 }) : '—'
})
function selectPayer(platformPays: boolean) {
  form.platform_pays = platformPays
  if (platformPays && !form.fee) form.fee = '0'
}
</script>

<template>
  <form class="space-y-4" @submit.prevent="emit('submit', form)">
    <section class="grid gap-3 sm:grid-cols-2">
      <label><span class="input-label">{{ t('invoices.seller') }}</span><input v-model.trim="form.preview.seller_name" class="input" required maxlength="160" /></label>
      <label><span class="input-label">{{ t('invoices.sellerTax') }}</span><input v-model.trim="form.preview.seller_tax_id" class="input" maxlength="48" /></label>
      <label><span class="input-label">{{ t('invoices.invoiceType') }}</span><input v-model.trim="form.preview.invoice_type" class="input" required maxlength="64" /></label>
      <label><span class="input-label">{{ t('invoices.item') }}</span><input v-model.trim="form.preview.item_name" class="input" required maxlength="160" /></label>
    </section>
    <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700">
      <h3 class="text-sm font-semibold">{{ t('invoices.buyer') }}</h3>
      <InvoiceHeaderFields v-model="form.preview.header" hide-email />
    </section>
    <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700">
      <div class="grid grid-cols-2 items-end gap-3">
        <label><span class="input-label">{{ t('invoices.tax') }} · {{ source.currency }}</span><input v-model.trim="form.preview.tax" class="input font-mono" inputmode="decimal" maxlength="16" required /></label>
        <div class="px-2 py-2 text-sm"><span class="mr-1 text-gray-500 dark:text-gray-400">{{ t('invoices.subtotal') }}</span><span class="font-mono">{{ subtotal }}</span></div>
      </div>
      <div class="flex justify-between rounded-lg bg-gray-50 px-3 py-2 text-sm font-medium dark:bg-dark-800">
        <span>{{ t('invoices.total') }}</span><span class="font-mono">{{ invoiceAmount(source.requested_amount, source.currency) }}</span>
      </div>
      <label class="block"><span class="input-label">{{ t('invoices.remark') }}</span><textarea v-model.trim="form.preview.notes" class="input" rows="2" maxlength="1000" /></label>
    </section>
    <section class="grid gap-3 border-t border-gray-200 pt-4 dark:border-dark-700 sm:grid-cols-2">
      <label><span class="input-label">{{ t('invoices.feeAmount') }}</span><input v-model.trim="form.fee" class="input font-mono" inputmode="decimal" maxlength="15" required /></label>
      <div>
        <span :id="payerId" class="input-label">{{ t('invoices.feePayer') }}</span>
        <AntRadio.Group :value="form.platform_pays" :aria-labelledby="payerId" :name="payerId" :disabled="busy"
          @update:value="selectPayer($event === true)">
          <AntRadio :value="false">{{ t('invoices.customer') }}</AntRadio>
          <AntRadio :value="true">{{ t('invoices.platform') }}</AntRadio>
        </AntRadio.Group>
      </div>
      <p v-if="!form.platform_pays && template.policy.balance_pay_enabled" class="text-xs text-gray-500 dark:text-gray-400 sm:col-span-2">
        {{ t('invoices.payerChoiceHint') }}
      </p>
      <label class="sm:col-span-2"><span class="input-label">{{ t('invoices.reviewNote') }}</span><textarea v-model.trim="form.note" class="input" rows="2" maxlength="1000" /></label>
    </section>
    <div class="flex justify-end gap-2">
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy">{{ t('invoices.review') }}</button>
    </div>
  </form>
</template>
