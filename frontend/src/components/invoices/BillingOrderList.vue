<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { BarcodeOutlined, CalendarOutlined, CreditCardOutlined, FileTextOutlined, GiftOutlined, MinusCircleOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntTag from 'ant-design-vue/es/tag'
import type { BillingOrder, BillingSource, InvoicePolicy } from '@/types/invoices'
import { INVOICE_CURRENCY } from '@/types/invoices'
import { formatPaymentAmount } from '@/components/payment/currency'
import { businessMoney } from '@/utils/business'
import { compareInvoiceAmounts, fundingKey, fundingNumber, isBillingActivitySource, isRechargeLedgerSource } from './invoiceFunding'

const props = defineProps<{
  orders: readonly BillingOrder[]
  selectedKeys: ReadonlySet<string>
  invoicesEnabled: boolean
  policy?: InvoicePolicy
  refundProviders: ReadonlySet<string>
}>()
const emit = defineEmits<{
  select: [order: BillingOrder, checked: boolean]
  apply: [order: BillingOrder]
  invoice: [id: number]
  cancel: [order: BillingOrder]
  refund: [order: BillingOrder]
}>()
const { t, locale } = useI18n()
const headingId = useId()
const icons: Record<BillingSource, typeof CreditCardOutlined> = {
  online: CreditCardOutlined,
  redeem: BarcodeOutlined,
  subscription: CalendarOutlined,
  manual: WalletOutlined,
  invoice_fee: FileTextOutlined,
  subscription_redeem: CalendarOutlined,
  balance_gift: GiftOutlined,
  balance_deduction: MinusCircleOutlined,
  on_account: WalletOutlined,
}
const statusColors: Partial<Record<BillingOrder['status'], string>> = {
  COMPLETED: 'success', PAID: 'processing', RECHARGING: 'processing',
  PENDING: 'warning', PARTIALLY_REFUNDED: 'warning', REFUND_REQUESTED: 'warning',
  REFUNDING: 'processing', REFUND_PENDING: 'processing', FAILED: 'error', REFUND_FAILED: 'error',
}
const dateFormatter = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }))

function canSelect(order: BillingOrder) {
  return props.invoicesEnabled && !!order.available
}

function canRefund(order: BillingOrder) {
  return !isBillingActivitySource(order.source) && order.source !== 'invoice_fee' && order.status === 'COMPLETED' &&
    !!order.provider_instance_id && props.refundProviders.has(order.provider_instance_id)
}

function applyLabel(order: BillingOrder) {
  const needsMore = props.policy && order.available && compareInvoiceAmounts(order.available, props.policy.minimum) < 0
  return t(needsMore ? 'invoices.addForInvoicing' : 'invoices.applyShort')
}

function money(value: string | undefined, currency: string) {
  return formatPaymentAmount(Number(value ?? 0), currency, locale.value)
}

function showsCreditedAmount(order: BillingOrder) {
  if (isRechargeLedgerSource(order.source)) return !!order.amount_cny
  return order.source === 'online' && ['COMPLETED', 'PARTIALLY_REFUNDED'].includes(order.status)
}

function displayAmount(order: BillingOrder) {
  if (order.source === 'subscription_redeem') {
    return order.subscription_days != null ? t('redeem.subscriptionDays', { days: order.subscription_days }) : '—'
  }
  if (isBillingActivitySource(order.source) && !order.amount_cny) {
    const amount = Number(order.amount)
    const sign = amount > 0 ? '+' : amount < 0 ? '−' : ''
    return sign + businessMoney(Math.abs(amount))
  }
  return money(order.amount_cny ?? order.pay_amount ?? order.amount, order.amount_cny ? INVOICE_CURRENCY : order.currency)
}
</script>

<template>
  <section class="billing-ledger-list" :aria-labelledby="headingId">
    <div class="billing-list-labels" :class="{ 'has-checks': invoicesEnabled }">
      <h2 :id="headingId">{{ t('invoices.orderIdentity') }}</h2>
      <span>{{ t('payment.orders.status') }}</span>
      <span>{{ t('invoices.amountOrChange') }}</span>
      <span>{{ t('common.actions') }}</span>
    </div>
    <ul class="billing-order-items">
      <li v-for="order in orders" :key="fundingKey(order)" class="billing-order-row"
        :class="{ 'has-checks': invoicesEnabled, 'is-selected': selectedKeys.has(fundingKey(order)) }">
        <div v-if="invoicesEnabled" class="billing-order-check">
          <AntCheckbox v-if="order.available" :checked="selectedKeys.has(fundingKey(order))"
            :disabled="!canSelect(order)" :aria-label="t('invoices.selectOrder', { id: fundingNumber(order) })"
            @update:checked="emit('select', order, $event)" />
        </div>
        <div class="billing-order-identity">
          <component :is="icons[order.source]" class="billing-order-glyph" :data-source="order.source" aria-hidden="true" />
          <div class="billing-order-name">
            <strong>{{ t('invoices.sources.' + order.source) }}</strong>
            <div class="billing-order-meta">
              <span :title="order.out_trade_no || undefined">{{ fundingNumber(order) }}</span>
              <span v-if="order.out_trade_no || order.description" class="billing-order-number" :title="order.out_trade_no || order.description">
                {{ order.out_trade_no || order.description }}
              </span>
              <time :datetime="order.created_at">{{ dateFormatter.format(new Date(order.created_at)) }}</time>
              <span v-if="order.payment_type">{{ t('payment.methods.' + order.payment_type, order.payment_type) }}</span>
            </div>
          </div>
        </div>
        <div class="billing-order-status">
          <AntTag :color="statusColors[order.status]">{{ t('payment.status.' + order.status.toLowerCase(), order.status) }}</AntTag>
        </div>
        <div class="billing-order-amount">
          <strong>{{ displayAmount(order) }}</strong>
          <span v-if="order.available">{{ t('invoices.shortAvailable', { amount: money(order.available, INVOICE_CURRENCY) }) }}</span>
          <span v-if="showsCreditedAmount(order)">
            {{ t('payment.orders.creditedAmount') }} {{ businessMoney(order.amount) }}
            <template v-if="Number(order.bonus_amount) > 0"> · {{ t('payment.orders.bonusIncluded', { amount: money(order.bonus_amount, 'USD') }) }}</template>
          </span>
        </div>
        <div class="billing-order-actions">
          <AntButton v-if="canSelect(order) && !selectedKeys.size" type="link" size="small" @click="emit('apply', order)">{{ applyLabel(order) }}</AntButton>
          <AntButton v-if="order.invoice_id" type="link" size="small" @click="emit('invoice', order.invoice_id)">{{ t('invoices.viewInvoice') }}</AntButton>
          <AntButton v-if="order.status === 'PENDING'" type="text" size="small" @click="emit('cancel', order)">{{ t('payment.orders.cancel') }}</AntButton>
          <AntButton v-if="canRefund(order)" type="text" size="small" @click="emit('refund', order)">{{ t('payment.orders.requestRefund') }}</AntButton>
          <span v-if="!canSelect(order) && !order.invoice_id && order.status !== 'PENDING' && !canRefund(order)" class="billing-no-action">—</span>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.billing-ledger-list { container-type: inline-size; }
.billing-list-labels,
.billing-order-row { display: grid; grid-template-columns: minmax(170px, 1fr) minmax(90px, .33fr) minmax(100px, .42fr) minmax(76px, .29fr); align-items: center; gap: 12px; padding-inline: 16px; }
.billing-list-labels.has-checks,
.billing-order-row.has-checks { grid-template-columns: 18px minmax(170px, 1fr) minmax(90px, .33fr) minmax(100px, .42fr) minmax(76px, .29fr); }
.billing-list-labels { padding-block: 9px; color: var(--ikun-muted); font-size: 12px; background: var(--ikun-nav-hover); }
.billing-list-labels h2 { margin: 0; color: var(--ikun-text); font-size: 13px; font-weight: 500; }
.billing-list-labels.has-checks h2 { grid-column: 1 / 3; }
.billing-list-labels > span:nth-last-child(2) { text-align: end; }
.billing-list-labels > span:last-child { text-align: center; }
.billing-order-items { margin: 0; padding: 0; list-style: none; }
.billing-order-row { min-height: 69px; padding-block: 10px; border-block-start: 1px solid var(--ikun-line); transition: background var(--ikun-color-duration); }
.billing-order-row.is-selected { background: color-mix(in srgb, var(--ikun-accent) 6%, var(--ikun-panel)); }
.billing-order-check { display: flex; align-items: center; }
.billing-order-identity { display: flex; align-items: center; gap: 10px; min-width: 0; }
.billing-order-glyph { display: grid; place-items: center; flex: none; width: 30px; height: 30px; border-radius: 6px; background: var(--ikun-nav-hover); color: var(--ikun-muted); font-size: 15px; }
.billing-order-glyph[data-source="online"], .billing-order-glyph[data-source="subscription"] { color: var(--ikun-accent); }
.billing-order-name { min-width: 0; }
.billing-order-name > strong { font-size: 14px; font-weight: 500; }
.billing-order-meta { display: flex; align-items: center; flex-wrap: wrap; gap: 2px 8px; margin-block-start: 3px; color: var(--ikun-muted); font-size: 11px; font-variant-numeric: tabular-nums; }
.billing-order-number { overflow: hidden; min-width: 0; max-width: min(16ch, 100%); text-overflow: ellipsis; white-space: nowrap; }
.billing-order-meta time { white-space: nowrap; }
.billing-order-status .ant-tag { margin-inline-end: 0; white-space: nowrap; }
.billing-order-amount { min-width: 0; text-align: end; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.billing-order-amount > strong { font-size: 15px; font-weight: 500; }
.billing-order-amount small { color: var(--ikun-muted); font-size: 10px; }
.billing-order-amount > span { display: block; margin-block-start: 3px; color: var(--ikun-muted); font-size: 11px; }
.billing-order-actions { display: flex; justify-content: center; align-items: center; flex-wrap: wrap; gap: 2px; }
.billing-no-action { color: var(--ikun-muted); }
@container (max-width: 570px) {
  .billing-list-labels { position: absolute; width: 1px; height: 1px; padding: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .billing-order-row, .billing-order-row.has-checks {
    grid-template-columns: minmax(0, 1fr) max-content;
    grid-template-areas: "identity amount" "status actions";
    gap: 6px 10px;
    padding: 11px 12px;
  }
  .billing-order-row.has-checks { grid-template-columns: 18px minmax(0, 1fr) max-content; grid-template-areas: "check identity amount" ". status actions"; }
  .billing-order-check { grid-area: check; }
  .billing-order-identity { grid-area: identity; }
  .billing-order-amount { grid-area: amount; max-width: 35vw; }
  .billing-order-status { grid-area: status; }
  .billing-order-actions { grid-area: actions; justify-content: flex-end; }
  .billing-order-meta { row-gap: 1px; }
  .billing-no-action { display: none; }
}
@container (max-width: 365px) {
  .billing-order-glyph { display: none; }
  .billing-order-meta time { white-space: normal; }
}
</style>
