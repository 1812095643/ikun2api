<script setup lang="ts">
import { computed, shallowRef, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import InvoiceHeaderFields from './InvoiceHeaderFields.vue'
import { blankInvoiceHeader, INVOICE_CURRENCY, invoiceAmount } from '@/types/invoices'
import type { InvoiceApplication, InvoiceFundingSelection, InvoiceSavedHeader, InvoicePolicy } from '@/types/invoices'
import { compareInvoiceAmounts, fundingNumber, invoiceFundingIDs, sumInvoiceFunding } from './invoiceFunding'

const props = defineProps<{
  headers: InvoiceSavedHeader[]
  email: string
  items: readonly InvoiceFundingSelection[]
  policy?: InvoicePolicy
  busy: boolean
  error: string
}>()
const emit = defineEmits<{ close: []; submit: [input: InvoiceApplication] }>()
const { t } = useI18n()
const formId = useId()
const headerID = shallowRef(props.headers.find(h => h.is_default)?.id ?? 0)
const header = shallowRef(blankInvoiceHeader(props.headers.find(h => h.id === headerID.value)?.email ?? props.email))
const total = computed(() => sumInvoiceFunding(props.items))
const currency = INVOICE_CURRENCY
const sourceNumbers = computed(() => props.items.map(fundingNumber).join(' · '))
const amount = shallowRef(total.value)
const headerOptions = computed(() => [
  { value: 0, label: t('invoices.newHeader') },
  ...props.headers.map(item => ({ value: item.id, label: item.name + (item.is_default ? ' · ' + t('invoices.default') : '') })),
])
const amountHint = computed(() => {
  const value = amount.value.trim()
  if (!value) return ''
  const pattern = /^[0-9]{1,12}(\.[0-9]{1,2})?$/
  if (!pattern.test(value) || compareInvoiceAmounts(value, '0') <= 0) return t('invoices.checkAmount')
  if (compareInvoiceAmounts(value, total.value) > 0) return t('invoices.selectionExceeded')
  if (props.policy && compareInvoiceAmounts(value, props.policy.minimum) < 0) {
    return t('invoices.selectionMinimum', { amount: invoiceAmount(props.policy.minimum, currency) })
  }
  return ''
})

function selectHeader() {
  header.value = { ...header.value, email: props.headers.find(h => h.id === headerID.value)?.email || props.email }
}

function submit() {
  if (props.busy || !props.items.length || !amount.value.trim() || amountHint.value) return
  emit('submit', {
    header: { ...header.value },
    header_id: headerID.value || undefined,
    ...invoiceFundingIDs(props.items),
    amount: amount.value.trim(),
    currency,
  })
}
</script>

<template>
  <AntDrawer :open="true" width="min(100%, 500px)" :title="t('invoices.apply')" role="dialog" aria-modal="true"
    :aria-label="t('invoices.apply')" :closable="!busy" :keyboard="!busy" :mask-closable="!busy" @close="emit('close')">
    <form :id="formId" class="invoice-apply-form" @submit.prevent="submit">
      <div class="invoice-apply-summary">
        <div><span>{{ t('invoices.selectedOrders', { count: items.length }) }}</span><strong>{{ invoiceAmount(total, currency) }}</strong></div>
        <p :title="sourceNumbers">{{ sourceNumbers }}</p>
      </div>
      <label class="invoice-apply-field">
        <span>{{ t('invoices.requestedAmount') }}</span>
        <AntInput v-model:value="amount" :addon-before="currency" inputmode="decimal" :maxlength="16" required :status="amountHint ? 'error' : undefined" />
      </label>
      <p v-if="amountHint" class="invoice-apply-hint" role="status">{{ amountHint }}</p>
      <p v-else-if="policy" class="invoice-apply-hint">{{ t('invoices.selectionRules', { amount: invoiceAmount(policy.minimum, currency), count: policy.daily_limit }) }}</p>
      <div v-if="headers.length" class="invoice-apply-field">
        <label :for="formId + '-header'">{{ t('invoices.useSaved') }}</label>
        <AntSelect :id="formId + '-header'" v-model:value="headerID" :options="headerOptions" @change="selectHeader" />
      </div>
      <InvoiceHeaderFields v-model="header" :email-only="headerID > 0" />
      <AntAlert v-if="error" type="error" show-icon :message="error" />
    </form>
    <template #footer>
      <div class="invoice-apply-actions">
        <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" html-type="submit" :form="formId" :loading="busy" :disabled="!amount.trim() || !!amountHint">{{ t('invoices.submitApplication') }}</AntButton>
      </div>
    </template>
  </AntDrawer>
</template>

<style scoped>
.invoice-apply-form, .invoice-apply-field { display: grid; gap: 7px; font-family: var(--ikun-font-ui); }
.invoice-apply-form { gap: 16px; }
.invoice-apply-summary { padding: 12px 14px; border-radius: 6px; background: var(--ikun-nav-hover, color-mix(in srgb, currentColor 6%, transparent)); }
.invoice-apply-summary > div { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
.invoice-apply-summary strong { font-size: 17px; font-weight: 500; font-variant-numeric: tabular-nums; }
.invoice-apply-summary p { overflow: hidden; margin: 4px 0 0; opacity: .75; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.invoice-apply-hint { margin: -9px 0 0; opacity: .8; font-size: 12px; }
.invoice-apply-actions { display: flex; justify-content: flex-end; gap: 8px; }
</style>
