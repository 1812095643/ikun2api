<script setup lang="ts">
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs, { type Dayjs } from 'dayjs'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import { businessAPI, type ReceivableAccount } from '@/api/admin/business'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'
import { newBusinessOperationKey } from '@/utils/business'
import { receivableAmountInput, receivableMoney, receivableUnits, validReceivableAmount } from './receivableAmounts'

const props = defineProps<{ mode: 'credit' | 'payment'; account: ReceivableAccount; refreshing: boolean }>()
const emit = defineEmits<{ busy: [value: boolean]; ready: [value: boolean]; saved: []; refresh: [] }>()
const { t } = useI18n()
const isPayment = computed(() => props.mode === 'payment')
const outstanding = computed(() => receivableUnits(props.account.outstanding) ?? 0n)
const canFillFull = computed(() => validReceivableAmount(outstanding.value))
const form = reactive({
  amount: isPayment.value && canFillFull.value ? receivableAmountInput(outstanding.value) : '',
  paymentMethod: '',
  notes: '',
})
const occurredAt = shallowRef<Dayjs>()
const busy = ref(false)
const error = ref('')
const key = ref(newBusinessOperationKey())
const amount = computed(() => receivableUnits(form.amount))
const amountError = computed(() => {
  if (!form.amount.trim()) return ''
  if (!validReceivableAmount(amount.value)) return t('business.ledgerAmountRule')
  return isPayment.value && amount.value > outstanding.value ? t('business.excessPayment') : ''
})
const validDate = computed(() => {
  const value = occurredAt.value
  return !value || (value.isValid() && value.valueOf() >= Date.UTC(2000, 0, 1) && value.valueOf() <= Date.now() + 300_000)
})
const canSubmit = computed(() => validReceivableAmount(amount.value) && !amountError.value && validDate.value &&
  !(props.account.deleted && !isPayment.value) && !props.refreshing && !busy.value)
const remaining = computed(() => !validReceivableAmount(amount.value) || amountError.value ? null
  : isPayment.value ? outstanding.value - amount.value : outstanding.value + amount.value)
const methods = computed(() => ['transfer', 'alipay', 'wechat', 'cash'].map(key => ({ value: t('business.ledgerMethods.' + key) })))

watch(() => [form.amount, form.paymentMethod, occurredAt.value?.valueOf(), form.notes], () => {
  key.value = newBusinessOperationKey()
  error.value = ''
}, { flush: 'sync' })
watch(canSubmit, value => emit('ready', value), { immediate: true })

function disabledDate(date: Dayjs) {
  return date.isAfter(dayjs(), 'day') || date.year() < 2000
}

function changeDate(value: unknown) {
  occurredAt.value = dayjs.isDayjs(value) ? value : undefined
}

async function submit() {
  if (!canSubmit.value || amount.value === null) return
  const payload = {
    amount: receivableAmountInput(amount.value),
    notes: form.notes.trim(),
    operation_key: key.value,
    ...(occurredAt.value ? { occurred_at: occurredAt.value.toISOString() } : {}),
  }
  busy.value = true
  emit('busy', true)
  error.value = ''
  let saved = false
  try {
    if (isPayment.value) {
      await businessAPI.payment(props.account.user_id, { ...payload, payment_method: form.paymentMethod?.trim() || '' })
    } else {
      await businessAPI.credit(props.account.user_id, payload)
    }
    saved = true
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('business.ledgerSaveUnavailable'))
    if (extractApiErrorCode(err) === 'PAYMENT_EXCEEDS_DEBT') emit('refresh')
  } finally {
    busy.value = false
    emit('busy', false)
  }
  if (saved) emit('saved')
}
</script>

<template>
  <form id="receivable-entry-form" class="ledger-entry-form" @submit.prevent="submit">
    <AntAlert v-if="error" type="warning" :message="error" show-icon />

    <div class="ledger-entry-amount">
      <label for="ledger-amount">{{ t(isPayment ? 'business.ledgerPaymentAmount' : 'business.ledgerCreditAmount') }}</label>
      <div class="ledger-amount-control">
        <AntInput id="ledger-amount" v-model:value="form.amount" :disabled="busy" :status="amountError ? 'error' : undefined"
          inputmode="decimal" :maxlength="24" addon-after="USD" autocomplete="off" required
          :aria-describedby="amountError ? 'ledger-amount-error' : undefined" />
        <AntButton v-if="isPayment && canFillFull" :disabled="busy" @click="form.amount = receivableAmountInput(outstanding)">
          {{ t('business.fillOutstanding') }}
        </AntButton>
      </div>
      <p v-if="amountError" id="ledger-amount-error" class="ledger-field-error">{{ amountError }}</p>
    </div>

    <dl class="ledger-entry-estimate" aria-live="polite">
      <div><dt>{{ t('business.currentDebt') }}</dt><dd>{{ receivableMoney(outstanding) }}</dd></div>
      <div><dt>{{ t('business.balanceAfter') }}</dt><dd>{{ receivableMoney(remaining) }}</dd></div>
    </dl>

    <div class="ledger-entry-fields">
      <div v-if="isPayment" class="ledger-entry-field">
        <label for="ledger-method">{{ t('business.method') }}</label>
        <AntAutoComplete v-model:value="form.paymentMethod" :options="methods" :filter-option="true" :disabled="busy" allow-clear>
          <AntInput id="ledger-method" :maxlength="100" :placeholder="t('business.ledgerMethodPlaceholder')" />
        </AntAutoComplete>
      </div>
      <div class="ledger-entry-field">
        <label for="ledger-date">{{ t(isPayment ? 'business.paidAt' : 'business.occurredAt') }}</label>
        <AntDatePicker id="ledger-date" :value="occurredAt" format="YYYY-MM-DD HH:mm" :show-time="{ format: 'HH:mm' }"
          :disabled-date="disabledDate" :disabled="busy" :placeholder="t('business.ledgerUseCurrentTime')" @update:value="changeDate" />
        <p v-if="!validDate" class="ledger-field-error">{{ t('business.ledgerDateRule') }}</p>
      </div>
    </div>
    <div class="ledger-entry-field">
      <label for="ledger-notes">{{ t('business.notes') }}</label>
      <AntTextarea id="ledger-notes" v-model:value="form.notes" :rows="3" :maxlength="2000" :disabled="busy" />
    </div>
    <p class="ledger-entry-note">{{ t(isPayment ? 'business.ledgerPaymentNote' : 'business.manualCreditHint') }}</p>
  </form>
</template>

<style scoped>
.ledger-entry-form, .ledger-entry-amount, .ledger-entry-field { display: grid; min-width: 0; gap: 6px; }
.ledger-entry-form { gap: 15px; }
.ledger-amount-control { display: flex; align-items: center; gap: 8px; }
.ledger-amount-control > :first-child { min-width: 0; flex: 1 1 auto; }
.ledger-amount-control > :last-child { max-width: 100%; }
.ledger-entry-fields { display: grid; align-items: start; grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr)); gap: 10px 14px; }
.ledger-entry-field :deep(.ant-picker), .ledger-entry-field :deep(.ant-select) { width: 100%; }
.ledger-entry-estimate { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); padding: 9px 12px; margin: 0; gap: 8px 12px; background: var(--ikun-nav-hover); border-radius: var(--ikun-radius); }
.ledger-entry-estimate dt, .ledger-entry-note { color: var(--ikun-muted); }
.ledger-entry-estimate dd { margin: 3px 0 0; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
.ledger-entry-estimate > div:last-child dd { color: var(--ikun-accent); }
.ledger-entry-note, .ledger-field-error { margin: 0; font-size: var(--ikun-text-caption, 12px); }
.ledger-field-error { color: var(--ant-color-error, #c73737); }
</style>
