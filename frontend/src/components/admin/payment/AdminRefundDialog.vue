<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDescriptions, { DescriptionsItem as AntDescriptionsItem } from 'ant-design-vue/es/descriptions'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import type { AdminPaymentOrder } from '@/types/payment'
import AdminOrderAmount from './AdminOrderAmount.vue'

const props = defineProps<{
  order: AdminPaymentOrder
  submitting?: boolean
  userBalance?: number | null
  requireForce?: boolean
  warning?: string
}>()
const emit = defineEmits<{ confirm: [payload: { amount: number; reason: string; deduct_balance: boolean; force: boolean }] }>()
const { t } = useI18n()

const form = reactive({ amount: null as number | null, reason: '', deduct_balance: true, force: false })
const subscription = computed(() => props.order.order_type === 'subscription')
const alreadyRefunded = computed(() => ['REFUNDED', 'PARTIALLY_REFUNDED'].includes(props.order.status) ? props.order.refund_amount : 0)
const maxRefundable = computed(() => Math.max(0, props.order.amount - alreadyRefunded.value))
const balanceInsufficient = computed(() => !subscription.value && form.deduct_balance && props.userBalance != null &&
  form.amount != null && props.userBalance < form.amount)
const validAmount = computed(() => form.amount != null && Number.isFinite(form.amount) &&
  form.amount > 0 && form.amount <= maxRefundable.value)
const canSubmit = computed(() => validAmount.value && Boolean(form.reason.trim()) &&
  (!props.order.first_recharge || !balanceInsufficient.value) &&
  (!props.requireForce || form.force) && !props.submitting)

watch(() => props.order.id, () => {
  const requested = props.order.status === 'REFUND_REQUESTED' ? props.order.refund_amount : 0
  form.amount = props.order.full_refund_only || requested <= 0 ? maxRefundable.value : Math.min(requested, maxRefundable.value)
  form.reason = props.order.refund_request_reason || ''
  form.deduct_balance = true
  form.force = false
}, { immediate: true })

function handleSubmit() {
  if (!canSubmit.value || form.amount == null) return
  emit('confirm', { ...form, amount: form.amount, reason: form.reason.trim() })
}
defineExpose({ canSubmit })
</script>

<template>
  <AntForm id="admin-order-refund" :model="form" layout="vertical" class="order-refund-form" @finish="handleSubmit">
    <AntAlert v-if="order.status === 'REFUND_REQUESTED' && order.refund_request_reason" type="info" show-icon
      :message="t('payment.admin.refundRequestReason')" :description="order.refund_request_reason" />

    <AntDescriptions size="small" :column="2" layout="vertical" :colon="false" class="order-refund-summary">
      <AntDescriptionsItem :label="t('payment.orders.payAmount')">
        <AdminOrderAmount :amount="order.pay_amount" :currency="order.currency" />
      </AntDescriptionsItem>
      <AntDescriptionsItem :label="t('payment.admin.maxRefundable')">
        <AdminOrderAmount :amount="maxRefundable" currency="USD" />
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="alreadyRefunded > 0" :label="t('payment.admin.alreadyRefunded')">
        <AdminOrderAmount :amount="alreadyRefunded" currency="USD" />
      </AntDescriptionsItem>
      <AntDescriptionsItem v-if="!subscription && userBalance != null" :label="t('payment.admin.userBalance')">
        <AdminOrderAmount :amount="userBalance" currency="USD" />
      </AntDescriptionsItem>
    </AntDescriptions>

    <AntFormItem :label="t('payment.admin.orderRefundBasis')" html-for="admin-order-refund-amount" required>
      <div class="order-refund-amount-row">
        <AntInputNumber id="admin-order-refund-amount" :value="form.amount ?? undefined" :min="0" :max="maxRefundable" :step="0.01"
          addon-after="USD" :disabled="submitting || order.full_refund_only" :status="validAmount ? undefined : 'error'"
          @change="value => { form.amount = typeof value === 'number' ? value : null }" />
        <AntButton v-if="!order.full_refund_only && form.amount !== maxRefundable" :disabled="submitting"
          @click="form.amount = maxRefundable">{{ t('payment.admin.orderRefundMax') }}</AntButton>
      </div>
    </AntFormItem>
    <AntFormItem :label="t('payment.admin.refundReason')" html-for="admin-order-refund-reason" required>
      <AntTextarea id="admin-order-refund-reason" v-model:value="form.reason" :rows="3"
        :disabled="submitting" :placeholder="t('payment.admin.refundReasonPlaceholder')" />
    </AntFormItem>

    <AntAlert v-if="order.full_refund_only" type="info" show-icon :message="t('payment.admin.orderFullRefund')" />
    <AntAlert v-else-if="order.first_recharge" type="info" show-icon :message="t('affiliate.firstRecharge.refundNote')" />
    <AntCheckbox v-else id="deduct-balance" v-model:checked="form.deduct_balance" :disabled="submitting">
      {{ t(subscription ? 'payment.admin.orderDeductSubscription' : 'payment.admin.deductBalance') }}
    </AntCheckbox>
    <AntAlert v-if="balanceInsufficient" type="warning" show-icon :message="t('payment.admin.insufficientBalance')" />
    <AntAlert v-else-if="!subscription && !form.deduct_balance" type="info" show-icon :message="t('payment.admin.noDeduction')" />
    <AntAlert v-if="warning" type="warning" show-icon :message="warning" />
    <AntCheckbox v-if="requireForce && !order.first_recharge" id="force-refund" v-model:checked="form.force" :disabled="submitting">
      {{ t('payment.admin.orderForceRefund') }}
    </AntCheckbox>
  </AntForm>
</template>

<style scoped>
.order-refund-form { display: grid; gap: 14px; }
.order-refund-form :deep(.ant-form-item) { margin-bottom: 0; }
.order-refund-summary {
  padding: 10px 14px; border-radius: 8px; background: var(--ikun-btn-hover-bg, rgb(127 127 127 / 8%));
}
.order-refund-amount-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.order-refund-amount-row :deep(.ant-input-number-group-wrapper) { flex: 1 1 145px; max-width: 224px; }
.order-refund-amount-row .ant-btn { display: inline-flex; align-items: center; }
</style>
