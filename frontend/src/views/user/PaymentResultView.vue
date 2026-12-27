<template>
  <main class="payment-return">
    <AntSpin v-if="loading" size="large" />
    <PaymentFeedback v-else :state="state" :paused="paused" :title="resultTitle">
      <div v-if="order" class="receipt">
          <div class="space-y-3 text-sm">
            <div v-if="hasOrderId(order)" class="receipt-line">
              <span>{{ t('payment.orders.orderId') }}</span>
              <span>#{{ order.id }}</span>
            </div>
            <div v-if="order.out_trade_no" class="receipt-line">
              <span>{{ t('payment.orders.orderNo') }}</span>
              <span>{{ order.out_trade_no }}</span>
            </div>
            <div v-if="hasAmountFields(order) && order.order_type !== 'invoice_fee'" class="receipt-line">
              <span>{{ t('payment.orders.baseAmount') }}</span>
              <span>{{ formatGatewayAmount(baseAmount) }}</span>
            </div>
            <div v-if="hasAmountFields(order) && order.fee_rate > 0" class="receipt-line">
              <span>{{ t('payment.orders.fee') }} ({{ order.fee_rate }}%)</span>
              <span>{{ formatGatewayAmount(feeAmount) }}</span>
            </div>
            <div v-if="hasAmountFields(order)" class="receipt-line">
              <span>{{ t('payment.orders.payAmount') }}</span>
              <span>{{ formatGatewayAmount(order.pay_amount) }}</span>
            </div>
            <div v-if="isSuccess && hasAmountFields(order) && orderBonusAmount(order) > 0" class="receipt-line">
              <span>{{ t('payment.orders.bonusAmount') }}</span>
              <span>+${{ orderBonusAmount(order).toFixed(2) }}</span>
            </div>
            <div v-if="isSuccess && hasAmountFields(order) && order.order_type === 'balance'" class="receipt-line">
              <span>{{ t('payment.orders.creditedAmount') }}</span>
              <span>{{ formatPaymentAmount(order.amount, 'USD', localeCode) }}</span>
            </div>
            <div v-if="refreshedBalance != null" class="receipt-line">
              <span>{{ t('payment.currentBalance') }}</span>
              <strong>{{ formatPaymentAmount(refreshedBalance, 'USD', localeCode) }}</strong>
            </div>
            <div v-if="hasPaymentType(order)" class="receipt-line">
              <span>{{ t('payment.orders.paymentMethod') }}</span>
              <span>{{ t(paymentMethodI18nKey(order.payment_type), normalizedOrderPaymentType(order.payment_type)) }}</span>
            </div>
            <div v-if="state === 'refund'" class="receipt-line"><span>{{ t('payment.orders.status') }}</span>
              <OrderStatusBadge :status="displayOrderStatus(order.status)" />
            </div>
          </div>
        </div>
        <!-- EasyPay return info (when no order loaded) -->
        <div v-else-if="returnInfo" class="receipt">
          <div class="space-y-3 text-sm">
            <div v-if="returnInfo.outTradeNo" class="receipt-line">
              <span>{{ t('payment.orders.orderId') }}</span>
              <span>{{ returnInfo.outTradeNo }}</span>
            </div>
            <div v-if="returnInfo.money" class="receipt-line">
              <span>{{ t('payment.orders.payAmount') }}</span>
              <span>{{ formatGatewayAmount(Number(returnInfo.money) || 0) }}</span>
            </div>
            <div v-if="returnInfo.type" class="receipt-line">
              <span>{{ t('payment.orders.paymentMethod') }}</span>
              <span>{{ t(paymentMethodI18nKey(returnInfo.type), normalizedOrderPaymentType(returnInfo.type)) }}</span>
            </div>
          </div>
        </div>
      <p v-if="isSuccess && isInvoicePayment" class="receipt-hint">{{ t('invoices.issueHint') }}</p>
      <template #actions>
        <router-link v-if="isSuccess && canApplyInvoice" :to="{ path: '/orders', query: { source_order: String(verifiedOrderId) } }">{{ t('invoices.apply') }}</router-link>
        <router-link v-if="isInvoicePayment && verifiedOrderId" :to="{ path: '/orders', query: { tab: 'invoices', fee_order: String(verifiedOrderId) } }">{{ t('invoices.backToInvoice') }}</router-link>
        <AntButton v-if="isSuccess && !isInvoicePayment && authStore.isAuthenticated && menuVisible('/keys')" type="primary" @click="router.push({ path: '/keys', query: { setup: 'connect' } })">{{ t('payment.result.continueSetup') }}</AntButton>
        <AntButton v-else-if="!isInvoicePayment && !isPending && state !== 'refund'" @click="router.push('/purchase')">{{ t('payment.result.backToRecharge') }}</AntButton>
        <AntButton :type="canRetry || isSuccess ? 'default' : 'primary'" @click="router.push('/orders')">{{ t('payment.result.viewOrders') }}</AntButton>
        <AntButton v-if="canRetry" type="primary" :loading="refreshing" @click="retry"><template #icon><ReloadOutlined /></template>{{ t('payment.result.retry') }}</AntButton>
      </template>
    </PaymentFeedback>
  </main>
</template>

<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import PaymentFeedback from '@/components/payment/PaymentFeedback.vue'
import { paymentState } from '@/components/payment/paymentOutcome'
import AntSpin from 'ant-design-vue/es/spin'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { ref, computed, onBeforeUnmount, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import OrderStatusBadge from '@/components/payment/OrderStatusBadge.vue'
import {
  PAYMENT_RECOVERY_STORAGE_KEY,
  clearPaymentRecoverySnapshot,
  readPaymentRecoverySnapshot,
} from '@/components/payment/paymentFlow'
import { usePaymentStore } from '@/stores/payment'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { paymentAPI } from '@/api/payment'
import type { PublicOrderVerifyResult } from '@/api/payment'
import type { OrderStatus, PaymentOrder } from '@/types/payment'
import { formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'
import { normalizePaymentMethodForDisplay, paymentMethodI18nKey } from './paymentUx'

const i18n = useI18n()
const { t } = i18n
const route = useRoute()
const router = useRouter()
const paymentStore = usePaymentStore()
const authStore = useAuthStore()
const { menuVisible } = useMenuVisibility()
const refreshedBalance = ref<number>()
const appStore = useAppStore()
const subscriptionStore = useSubscriptionStore()

type ResolvedOrder = PaymentOrder | PublicOrderVerifyResult

const order = ref<ResolvedOrder | null>(null)
const loading = ref(true)
const currency = ref('CNY')

interface ReturnInfo {
  outTradeNo: string
  money: string
  type: string
  tradeStatus: string
}
const returnInfo = ref<ReturnInfo | null>(null)

const STATUS_REFRESH_INTERVAL_MS = 2000
const STATUS_REFRESH_MAX_ATTEMPTS = 15

let statusRefreshTimer: ReturnType<typeof setTimeout> | null = null
let fulfillmentRefreshStarted = false
let restoredOrderId: number | undefined
const refreshAttempts = ref(0)

/** 充值金额 = pay_amount / (1 + fee_rate/100)，fee_rate=0 时等于 pay_amount */
const baseAmount = computed(() => {
  if (!hasAmountFields(order.value)) return 0
  const feeRate = Number(order.value.fee_rate) || 0
  if (feeRate <= 0) return order.value.pay_amount ?? 0
  return Math.round((order.value.pay_amount / (1 + feeRate / 100)) * 100) / 100
})

/** 手续费 = pay_amount - baseAmount */
const feeAmount = computed(() => {
  if (!hasAmountFields(order.value)) return 0
  const feeRate = Number(order.value.fee_rate) || 0
  if (feeRate <= 0) return 0
  return Math.round((order.value.pay_amount - baseAmount.value) * 100) / 100
})

const localeCode = computed(() => {
  const raw = i18n.locale as unknown
  if (typeof raw === 'string') return raw
  if (raw && typeof raw === 'object' && 'value' in raw) {
    return String((raw as { value?: string }).value || '')
  }
  return undefined
})

const state = computed(() => paymentState(order.value?.status))
const isSuccess = computed(() => state.value === 'success')
const isPending = computed(() => ['pending', 'crediting', 'unknown'].includes(state.value))
const refreshing = ref(false)
const paused = computed(() => refreshAttempts.value >= STATUS_REFRESH_MAX_ATTEMPTS && !refreshing.value)
const hasLookup = ref(false)
const canRetry = computed(() => hasLookup.value && isPending.value && (state.value === 'unknown' || paused.value))

const verifiedOrderId = computed(() => hasOrderId(order.value) ? order.value.id : 0)
const isInvoicePayment = computed(() => !!order.value && 'order_type' in order.value && order.value.order_type === 'invoice_fee')
const canApplyInvoice = computed(() => verifiedOrderId.value > 0 && !isInvoicePayment.value && appStore.cachedPublicSettings?.invoice_enabled &&
  normalizeOrderStatus(order.value?.status) === 'COMPLETED')
const resultTitle = computed(() => {
  if (state.value === 'crediting' && isInvoicePayment.value) return t('payment.result.processing')
  if (!isSuccess.value || !order.value || !('order_type' in order.value)) return undefined
  return order.value.order_type === 'subscription' ? t('payment.result.subscriptionSuccess') : undefined
})

function normalizedOrderPaymentType(paymentType: string): string {
  return normalizePaymentMethodForDisplay(paymentType || '') || paymentType || ''
}

function formatGatewayAmount(value: number): string {
  return formatPaymentAmount(value, currency.value, localeCode.value)
}

function setResolvedOrder(nextOrder: ResolvedOrder | null): void {
  order.value = nextOrder
  if (nextOrder && 'currency' in nextOrder && nextOrder.currency) {
    currency.value = normalizePaymentCurrency(nextOrder.currency)
  }
  refreshAfterFulfillment(nextOrder)
}

function refreshAfterFulfillment(nextOrder: ResolvedOrder | null): void {
  if (!nextOrder || fulfillmentRefreshStarted || normalizeOrderStatus(nextOrder.status) !== 'COMPLETED') {
    return
  }
  fulfillmentRefreshStarted = true
  if ('order_type' in nextOrder && nextOrder.order_type === 'subscription') {
    if (authStore.isAuthenticated) {
      void subscriptionStore.fetchActiveSubscriptions(true).catch(() => {
        // A refresh failure must not change the confirmed order status.
      })
    }
    return
  }
  if ('order_type' in nextOrder && nextOrder.order_type !== 'balance') {
    return
  }

  void authStore.refreshUser().then(() => {
    if (!disposed && authStore.user && hasOrderId(nextOrder) && nextOrder.user_id === authStore.user.id) {
      refreshedBalance.value = authStore.user.balance
    }
  }).catch(() => {
    // 余额读取异常不改变已经核实的订单结果。
  })
}

function hasOrderId(nextOrder: ResolvedOrder | null): nextOrder is PaymentOrder {
  return !!nextOrder && 'id' in nextOrder && typeof nextOrder.id === 'number'
}

function hasAmountFields(nextOrder: ResolvedOrder | null): nextOrder is PaymentOrder {
  return !!nextOrder && 'pay_amount' in nextOrder && typeof nextOrder.pay_amount === 'number' && 'amount' in nextOrder && typeof nextOrder.amount === 'number'
}

/** 充值赠送额度（USD）；老接口/订阅订单没有该字段时视为 0 */
function orderBonusAmount(target: unknown): number {
  const value = (target as { bonus_amount?: unknown } | null | undefined)?.bonus_amount
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : 0
}

function hasPaymentType(nextOrder: ResolvedOrder | null): nextOrder is PaymentOrder {
  return !!nextOrder && 'payment_type' in nextOrder && typeof nextOrder.payment_type === 'string' && nextOrder.payment_type.trim() !== ''
}

function normalizeOrderStatus(status: string | null | undefined): string {
  return String(status || '').trim().toUpperCase()
}

function displayOrderStatus(status: string): OrderStatus {
  return normalizeOrderStatus(status) as OrderStatus
}

function readRouteQueryString(key: string): string {
  const value = route.query[key]
  if (Array.isArray(value)) {
    return typeof value[0] === 'string' ? value[0] : ''
  }
  return typeof value === 'string' ? value : ''
}

function restoreRecoverySnapshot(context: {
  resumeToken: string
  routeOrderId: number
  routeOutTradeNo: string
}) {
  if (typeof window === 'undefined') {
    return null
  }

  const rawSnapshot = window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)
  if (!rawSnapshot) {
    return null
  }

  if (context.resumeToken) {
    return readPaymentRecoverySnapshot(rawSnapshot, {
      resumeToken: context.resumeToken,
    })
  }

  if (!context.routeOrderId && !context.routeOutTradeNo) {
    return null
  }

  const restored = readPaymentRecoverySnapshot(rawSnapshot)
  if (!restored) {
    return null
  }

  if (context.routeOrderId > 0 && restored.orderId !== context.routeOrderId) {
    return null
  }

  if (context.routeOutTradeNo && restored.outTradeNo !== context.routeOutTradeNo) {
    return null
  }

  return restored
}

async function resolveOrderFromResumeToken(resumeToken: string): Promise<ResolvedOrder | null> {
  try {
    const result = await paymentAPI.resolveOrderPublicByResumeToken(resumeToken)
    return result.data
  } catch (_err: unknown) {
    return null
  }
}

async function resolveOrderFromOutTradeNo(outTradeNo: string): Promise<ResolvedOrder | null> {
  try {
    const result = await paymentAPI.verifyOrder(outTradeNo)
    return result.data
  } catch (_err: unknown) {
    if (disposed) return null
    try {
      const result = await paymentAPI.verifyOrderPublic(outTradeNo)
      return result.data
    } catch (_innerErr: unknown) {
      return null
    }
  }
}

function clearStatusRefreshTimer(): void {
  if (statusRefreshTimer !== null) {
    clearTimeout(statusRefreshTimer)
    statusRefreshTimer = null
  }
}

function clearRecoverySnapshot(): void {
  if (typeof window === 'undefined' || !restoredOrderId) return
  const current = readPaymentRecoverySnapshot(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY))
  if (current?.orderId !== restoredOrderId) return
  clearPaymentRecoverySnapshot(window.localStorage, PAYMENT_RECOVERY_STORAGE_KEY)
}

function clearRecoverySnapshotForTerminalStatus(status: string | null | undefined): void {
  if (!status) return
  if (!isPending.value) {
    clearRecoverySnapshot()
  }
}

let lookup: (() => Promise<ResolvedOrder | null>) | undefined
let disposed = false

function scheduleStatusRefresh() {
  clearStatusRefreshTimer()
  if (disposed || !hasLookup.value || !isPending.value || paused.value) return
  statusRefreshTimer = setTimeout(() => void refreshStatus(), STATUS_REFRESH_INTERVAL_MS)
}

async function refreshStatus() {
  if (disposed || !lookup || refreshing.value || !isPending.value) return
  refreshing.value = true
  refreshAttempts.value++
  try {
    const next = await lookup()
    if (!disposed && next) {
      setResolvedOrder(next)
      clearRecoverySnapshotForTerminalStatus(next.status)
    }
  } finally {
    refreshing.value = false
    scheduleStatusRefresh()
  }
}

function retry() {
  if (refreshing.value) return
  clearStatusRefreshTimer()
  refreshAttempts.value = 0
  void refreshStatus()
}

onMounted(async () => {
  const resumeToken = readRouteQueryString('resume_token')
  const routeOrderId = Number(readRouteQueryString('order_id')) || 0
  let outTradeNo = readRouteQueryString('out_trade_no')
  let orderId = 0
  let resumeTokenLookupFailed = false

  const restored = restoreRecoverySnapshot({
    resumeToken,
    routeOrderId,
    routeOutTradeNo: outTradeNo,
  })
  if (restored?.orderId) {
    orderId = restored.orderId
    restoredOrderId = restored.orderId
  }
  if (restored?.currency) {
    currency.value = normalizePaymentCurrency(restored.currency)
  }
  if (!outTradeNo && restored?.outTradeNo) {
    outTradeNo = restored.outTradeNo
  }

  if (resumeToken) {
    const resolvedOrder = await resolveOrderFromResumeToken(resumeToken)
    if (disposed) return
    if (resolvedOrder) {
      setResolvedOrder(resolvedOrder)
      if (!orderId) {
        orderId = hasOrderId(resolvedOrder) ? resolvedOrder.id : 0
      }
    } else if (routeOrderId > 0) {
      resumeTokenLookupFailed = true
      orderId = routeOrderId
    } else {
      resumeTokenLookupFailed = true
    }
  } else if (routeOrderId > 0) {
    orderId = routeOrderId
  }

  const hasLegacyFallbackContext = readRouteQueryString('trade_status').trim() !== ''
  const shouldUsePublicOutTradeNo = outTradeNo !== '' && (hasLegacyFallbackContext || routeOrderId > 0 || orderId > 0)

  if (!order.value && orderId && (!resumeToken || routeOrderId > 0)) {
    try {
      const result = await paymentStore.pollOrderStatus(orderId)
      if (disposed) return
      setResolvedOrder(result)
    } catch (_err: unknown) {
      if (disposed) return
      // Order lookup failed, will try legacy fallback below when possible.
    }
  }

  if (!order.value && shouldUsePublicOutTradeNo && (!resumeToken || resumeTokenLookupFailed)) {
    const legacyOrder = await resolveOrderFromOutTradeNo(outTradeNo)
    if (disposed) return
    if (legacyOrder) {
      setResolvedOrder(legacyOrder)
      if (!orderId) {
        orderId = hasOrderId(legacyOrder) ? legacyOrder.id : 0
      }
    }
  }

  if (!order.value && !orderId && outTradeNo && hasLegacyFallbackContext) {
    returnInfo.value = {
      outTradeNo,
      money: String(route.query.money || ''),
      type: String(route.query.type || ''),
      tradeStatus: String(route.query.trade_status || ''),
    }
  }

  if (disposed) return
  hasLookup.value = Boolean(resumeToken || orderId || shouldUsePublicOutTradeNo)
  lookup = async (): Promise<ResolvedOrder | null> => {
    if (resumeToken) {
      const resolvedOrder = await resolveOrderFromResumeToken(resumeToken)
      if (disposed) return null
      if (resolvedOrder) {
        return resolvedOrder
      }
    }

    if (orderId) {
      try {
        const polled = await paymentStore.pollOrderStatus(orderId)
        if (polled) return polled
      } catch (_err: unknown) {
        if (disposed) return null
        // Fall through to legacy public verification when order polling is unavailable.
      }
    }

    if (shouldUsePublicOutTradeNo) {
      return await resolveOrderFromOutTradeNo(outTradeNo)
    }

    return null
  }

  if (isPending.value) {
    scheduleStatusRefresh()
  } else if (order.value) {
    clearRecoverySnapshotForTerminalStatus(order.value.status)
  }
  loading.value = false
})

onBeforeUnmount(() => {
  disposed = true
  clearStatusRefreshTimer()
})
</script>

<style scoped>
.payment-return { min-height: 100dvh; display: grid; grid-template-columns: minmax(0, 1fr); place-items: center; padding: 16px; background: var(--ikun-bg, Canvas); }
.receipt { margin-top: 18px; padding-block: 12px; border-block: 1px solid var(--ikun-line); display: grid; gap: 10px; font-size: 13px; font-variant-numeric: tabular-nums; }
.receipt-line { display: flex; align-items: baseline; justify-content: space-between; gap: 16px; }
.receipt-line > :first-child { color: var(--ikun-muted); flex: none; }
.receipt-line > :last-child { text-align: end; font-weight: 500; overflow-wrap: anywhere; }
.receipt-hint { color: var(--ikun-muted); text-align: center; margin: 12px 0 0; }
</style>
