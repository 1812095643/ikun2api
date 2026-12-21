<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntInput from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import { adminPaymentAPI } from '@/api/admin/payment'
import type { AdminPaymentOrder, PaymentAuditLog } from '@/types/payment'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ order: AdminPaymentOrder; logs: PaymentAuditLog[] }>()
const emit = defineEmits<{ updated: [] }>()
const app = useAppStore()
const { t } = useI18n()
const tr = (key: string) => t('payment.admin.easyPayReview.' + key)
const refund = computed(() => props.order.status === 'REFUND_PENDING')
const pending = computed(() => {
  const log = props.logs.find(entry => entry.action === 'REFUND_PENDING')
  try {
    return JSON.parse(log?.detail || '{}') as { attemptID?: string; gatewayAmount?: number }
  } catch { return {} }
})
const decision = ref<'closed_unpaid' | 'refunded' | 'refund_failed'>()
const options = computed(() => (refund.value ? ['refunded', 'refund_failed'] : ['closed_unpaid'])
  .map(value => ({ value, label: tr(value) })))
const identifier = ref('')
const amount = ref('')
const evidence = ref('')
const busy = ref(false)
const expected = computed(() => refund.value ? pending.value.gatewayAmount : props.order.pay_amount)
const valid = computed(() => identifier.value.trim() === props.order.out_trade_no &&
  !!decision.value && !!expected.value && Number(amount.value) === expected.value &&
  evidence.value.trim().length >= 6 && (!refund.value || !!pending.value.attemptID))

async function submit() {
  if (busy.value || !decision.value || !valid.value) return
  busy.value = true
  try {
    await adminPaymentAPI.reviewEasyPay(props.order.id, {
      order_no: identifier.value.trim(), amount: Number(amount.value), decision: decision.value,
      attempt_id: refund.value ? pending.value.attemptID || '' : '', evidence: evidence.value.trim(),
    })
    app.showSuccess(tr('saved'))
    emit('updated')
  } catch (error) {
    app.showError(extractApiErrorMessage(error, tr('error')))
  } finally { busy.value = false }
}
</script>

<template>
  <details class="easy-review">
    <summary>{{ tr('title') }}</summary>
    <form @submit.prevent="submit">
      <p>{{ tr(refund ? 'refund' : 'unpaid') }}</p>
      <strong v-if="refund">{{ pending.attemptID }} · {{ expected }} {{ order.currency }}</strong>
      <AntSelect v-model:value="decision" :options="options" :placeholder="tr('result')" :aria-label="tr('result')" />
      <AntInput v-model:value="identifier" :placeholder="tr('order')" :aria-label="tr('order')" />
      <AntInput v-model:value="amount" inputmode="decimal" :placeholder="tr('amount')" :aria-label="tr('amount')" />
      <AntInput v-model:value="evidence" :maxlength="240" :placeholder="tr('evidence')" :aria-label="tr('evidence')" />
      <AntButton danger html-type="submit" :disabled="!valid" :loading="busy">{{ tr('confirm') }}</AntButton>
    </form>
  </details>
</template>

<style scoped>
.easy-review { margin-block: 18px; overflow-wrap: anywhere; }
.easy-review summary { cursor: pointer; font-weight: 600; }
.easy-review form { display: grid; gap: 10px; margin-top: 10px; }
.easy-review p { margin: 0; font-size: 13px; }
</style>
