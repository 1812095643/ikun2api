<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PaymentStatusPanel from './PaymentStatusPanel.vue'

const props = defineProps<{
  show: boolean
  orderId: number
  qrCode: string
  expiresAt: string
  paymentType: string
  payUrl?: string
}>()
const emit = defineEmits<{ close: []; success: [] }>()
const { t } = useI18n()
</script>

<template>
  <BaseDialog :show="show" :title="t('payment.orders.orderId') + ' #' + orderId" width="narrow" @close="emit('close')">
    <PaymentStatusPanel v-if="show" :key="orderId" :order-id="props.orderId" :qr-code="qrCode"
      :payment-type="paymentType" :expires-at="expiresAt" :pay-url="payUrl"
      @done="emit('close')" @success="emit('success')" />
  </BaseDialog>
</template>
