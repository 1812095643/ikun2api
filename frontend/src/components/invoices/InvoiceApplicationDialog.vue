<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import InvoiceOrderPicker from './InvoiceOrderPicker.vue'
import InvoiceHeaderFields from './InvoiceHeaderFields.vue'
import { blankInvoiceHeader, invoiceCurrencies } from '@/types/invoices'
import type { InvoiceApplication, InvoiceSavedHeader, InvoicePolicy } from '@/types/invoices'

const props = defineProps<{
  headers: InvoiceSavedHeader[]
  email: string
  source?: { id: number; amount: string; currency: string }
  busy: boolean
  error: string
}>()
const emit = defineEmits<{ close: []; submit: [input: InvoiceApplication] }>()
const { t } = useI18n()
const headerID = ref(props.headers.find(h => h.is_default)?.id ?? 0)
const header = ref(blankInvoiceHeader(props.headers.find(h => h.id === headerID.value)?.email ?? props.email))
const amount = ref(props.source?.amount ?? '')
const currency = ref(props.source?.currency ?? 'CNY')
const selected = ref<number[]>([])
const availableCurrencies = ref<string[]>([])
const policy = ref<InvoicePolicy>()
function selection(ids: number[], total: string) { selected.value = ids; amount.value = total }
const currencies = computed(() => [...new Set([...(props.source ? [props.source.currency] : []), ...availableCurrencies.value, ...invoiceCurrencies])])

function selectHeader() {
  header.value.email = props.headers.find(h => h.id === headerID.value)?.email || props.email
}

function submit() {
  emit('submit', {
    header: { ...header.value },
    header_id: headerID.value || undefined,
    order_ids: selected.value,
    amount: amount.value,
    currency: currency.value,
  })
}
</script>

<template>
  <WorkspaceDialog :open="true" :title="t('invoices.apply')" :busy="busy" @update:open="emit('close')">
    <form id="invoice-application-form" class="space-y-5" @submit.prevent="submit">
      <section class="space-y-3">
        <h3 class="text-sm font-semibold">{{ t('invoices.orderAmount') }}</h3>
        <InvoiceOrderPicker :currency="currency" :source="source" @selection="selection" @rules="(rules, list) => { policy = rules; availableCurrencies = list }" />
        <div class="grid grid-cols-[minmax(0,1fr)_6rem] gap-3">
          <label><span class="input-label">{{ t('invoices.requestedAmount') }}</span>
            <input v-model.trim="amount" class="input font-mono" inputmode="decimal" pattern="[0-9]{1,12}(\.[0-9]{1,3})?" maxlength="16" required />
          </label>
          <label><span class="input-label">{{ t('invoices.currency') }}</span>
            <select v-model="currency" class="input"><option v-for="item in currencies" :key="item">{{ item }}</option></select>
          </label>
        </div>
        <p v-if="policy" class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.ruleHint', { currency, amount: policy.minimum, count: policy.daily_limit }) }}</p>
      </section>
      <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700">
        <label v-if="headers.length" class="block"><span class="input-label">{{ t('invoices.useSaved') }}</span>
          <select v-model="headerID" class="input" @change="selectHeader">
            <option :value="0">{{ t('invoices.newHeader') }}</option>
            <option v-for="item in headers" :key="item.id" :value="item.id">{{ item.name }}{{ item.is_default ? ' · ' + t('invoices.default') : '' }}</option>
          </select>
        </label>
        <InvoiceHeaderFields v-model="header" :email-only="headerID > 0" />
      </section>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    </form>
    <template #footer>
      <button class="btn btn-secondary" type="button" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" type="submit" form="invoice-application-form" :disabled="busy">{{ t('invoices.apply') }}</button>
    </template>
  </WorkspaceDialog>
</template>
