<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CreditCardOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntSpin from 'ant-design-vue/es/spin'
import { paymentAPI } from '@/api/payment'
import { formatPaymentAmount } from '@/components/payment/currency'
import { getVisibleMethods, invoicePaymentMethodAvailable } from '@/components/payment/paymentFlow'

const props = defineProps<{
  fee: string
  currency: string
  usd?: string
  orderId: number | null
  onlineEnabled: boolean
  busy: boolean
}>()
const emit = defineEmits<{ online: []; debit: [usd: string] }>()
const { t, locale } = useI18n()
const confirming = shallowRef(false)
const online = shallowRef<'checking' | 'available' | 'unavailable' | 'retry'>('checking')
watch(() => props.usd, () => { confirming.value = false })

async function checkOnline() {
  if (!props.onlineEnabled) {
    online.value = 'unavailable'
    return
  }
  online.value = 'checking'
  const { fee, currency } = props
  try {
    const { data } = await paymentAPI.getLimits()
    if (fee !== props.fee || currency !== props.currency || !props.onlineEnabled) return
    online.value = Object.values(getVisibleMethods(data.methods)).some(method =>
      invoicePaymentMethodAvailable(method, Number(fee), currency)
    ) ? 'available' : 'unavailable'
  } catch {
    if (fee === props.fee && currency === props.currency && props.onlineEnabled) online.value = 'retry'
  }
}

watch(() => [props.fee, props.currency, props.onlineEnabled], checkOnline, { immediate: true })
</script>

<template>
  <section class="invoice-fee-payment" :aria-label="t('invoices.payment')">
    <header class="invoice-fee-heading">
      <h3>{{ t('invoices.payment') }}</h3>
      <span>{{ t('invoices.paymentAmount') }} <strong>{{ formatPaymentAmount(Number(fee), currency, locale) }}</strong></span>
    </header>
    <div v-if="online === 'available' || orderId" class="invoice-fee-row">
      <CreditCardOutlined class="invoice-fee-glyph" aria-hidden="true" />
      <strong>{{ t('invoices.payOnline') }}</strong>
      <AntButton v-if="online === 'available'" :disabled="busy" @click="emit('online')">{{ t('invoices.pay') }}</AntButton>
      <router-link v-else :to="{ path: '/payment/result', query: { order_id: String(orderId) } }">
        {{ t('invoices.payHistory') }}
      </router-link>
    </div>
    <div v-if="usd" class="invoice-fee-row">
      <WalletOutlined class="invoice-fee-glyph" aria-hidden="true" />
      <div class="invoice-fee-label">
        <strong>{{ t('invoices.payFromBalance') }}</strong>
        <span class="invoice-fee-quote">USD {{ usd }}</span>
      </div>
      <AntButton v-if="!confirming" :disabled="busy" @click="confirming = true">{{ t('invoices.chooseBalancePay') }}</AntButton>
      <div v-else class="invoice-fee-confirm">
        <AntButton :disabled="busy" @click="confirming = false">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :loading="busy" @click="emit('debit', usd)">{{ t('invoices.confirmBalancePay') }}</AntButton>
      </div>
    </div>
    <div v-if="online === 'checking'" class="invoice-fee-info" role="status"><AntSpin size="small" /> {{ t('common.loading') }}</div>
    <div v-else-if="online === 'retry'" class="invoice-fee-info">
      <span>{{ t('invoices.onlinePaymentLoadFailed') }}</span>
      <AntButton size="small" @click="checkOnline">{{ t('common.refresh') }}</AntButton>
    </div>
    <p v-else-if="online === 'unavailable' && !usd && !orderId" class="invoice-fee-info">{{ t('invoices.paymentUnavailable') }}</p>
  </section>
</template>

<style scoped>
.invoice-fee-payment {
  min-width: 0;
  padding: 0 14px;
  border: 1px solid var(--ikun-line, #e8e8e8);
  border-radius: var(--ikun-radius, 8px);
  background: var(--invoice-detail-soft, var(--ikun-panel, Canvas));
}
.invoice-fee-heading { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 4px 12px; padding-block: 12px; }
.invoice-fee-heading h3 { margin: 0; font-size: 14px; font-weight: 500; }
.invoice-fee-heading > span, .invoice-fee-quote { color: var(--ikun-muted, #666); font-size: 12px; }
.invoice-fee-heading strong { margin-inline-start: 4px; color: var(--ikun-text, CanvasText); font-size: 16px; font-weight: 500; }
.invoice-fee-row { display: grid; grid-template-columns: 28px minmax(0, 1fr) auto; align-items: center; gap: 8px; padding-block: 10px; border-block-start: 1px solid var(--ikun-line, #e8e8e8); }
.invoice-fee-row strong { font-size: 13px; font-weight: 500; }
.invoice-fee-row > a { color: var(--ikun-accent, #0958d9); }
.invoice-fee-glyph { display: grid; width: 28px; height: 28px; place-items: center; border-radius: 6px; background: var(--ikun-nav-hover, #f5f5f5); color: var(--ikun-accent, #0958d9); }
.invoice-fee-label { display: grid; gap: 2px; }
.invoice-fee-heading strong, .invoice-fee-quote { font-variant-numeric: tabular-nums; }
.invoice-fee-confirm { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
.invoice-fee-info { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin: 0; padding-block: 10px; color: var(--ikun-muted, #666); font-size: 12px; }
@media (max-width: 440px) { .invoice-fee-confirm { grid-column: 2 / -1; } }
</style>
