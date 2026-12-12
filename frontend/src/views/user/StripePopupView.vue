<template>
  <main class="payment-popup">
    <PaymentFeedback :state="error ? 'unknown' : feedbackState" :title="error ? t('payment.result.unavailable') : undefined"
      :hint="error || (feedbackState === 'pending' ? hint : undefined)">
      <div v-if="orderId" class="popup-reference">{{ t('payment.orders.orderId') }} #{{ orderId }}</div>
      <template #actions>
        <AntButton v-if="error || feedbackState !== 'pending'" @click="closeWindow">{{ t('common.close') }}</AntButton>
        <AntButton v-if="orderId && (error || feedbackState === 'unknown')" type="primary" @click="viewResult">{{ t('payment.result.retry') }}</AntButton>
      </template>
    </PaymentFeedback>
  </main>
</template>

<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import PaymentFeedback from '@/components/payment/PaymentFeedback.vue'
import { paymentState } from '@/components/payment/paymentOutcome'
import type { PaymentState } from '@/components/payment/paymentOutcome'
import { ref, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { isMobileDevice } from '@/utils/device'
import { buildApiUrl } from '@/api/client'

interface StripeWithWechatPay {
  confirmWechatPayPayment(clientSecret: string, options: Record<string, unknown>): Promise<{ error?: { message?: string }; paymentIntent?: { status: string } }>
}

const { t } = useI18n()
const route = useRoute()

const orderId = String(route.query.order_id || '')
const method = String(route.query.method || 'alipay')
const router = useRouter()
function viewResult() {
  void router.replace({ path: '/payment/result', query: { order_id: orderId } })
}

const error = ref('')
const feedbackState = ref<PaymentState>('pending')
let closeTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false
const hint = ref(t('payment.stripePopup.redirecting'))

let pollTimer: ReturnType<typeof setInterval> | null = null
let initTimeoutTimer: ReturnType<typeof setTimeout> | null = null
let messageHandler: ((event: MessageEvent) => void) | null = null

function closeWindow() { window.close() }

function clearInitTimeout() {
  if (initTimeoutTimer) {
    clearTimeout(initTimeoutTimer)
    initTimeoutTimer = null
  }
}

onMounted(() => {
  messageHandler = (event: MessageEvent) => {
    if (event.origin !== window.location.origin) return
    if (event.data?.type !== 'STRIPE_POPUP_INIT') return
    // INIT 已到达，取消兜底超时，避免长时间的扫码支付被误判为超时。
    clearInitTimeout()
    if (messageHandler) {
      window.removeEventListener('message', messageHandler)
      messageHandler = null
    }
    initStripe(event.data.clientSecret, event.data.publishableKey)
  }
  window.addEventListener('message', messageHandler)

  if (window.opener) {
    window.opener.postMessage({ type: 'STRIPE_POPUP_READY' }, window.location.origin)
  }

  // 仅兜底“父窗口始终未发 STRIPE_POPUP_INIT”的场景。
  initTimeoutTimer = setTimeout(() => {
    if (!error.value && feedbackState.value === 'pending') {
      error.value = t('payment.stripePopup.timeout')
    }
  }, 15000)
})

onUnmounted(() => {
  disposed = true
  clearTimeout(closeTimer)
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
  clearInitTimeout()
  if (messageHandler) {
    window.removeEventListener('message', messageHandler)
    messageHandler = null
  }
})

async function initStripe(clientSecret: string, publishableKey: string) {
  if (!clientSecret || !publishableKey) {
    error.value = t('payment.stripeMissingParams')
    return
  }
  try {
    const { loadStripe } = await import('@stripe/stripe-js/pure')
    const stripe = await loadStripe(publishableKey)
    if (!stripe) { error.value = t('payment.stripeLoadFailed'); return }

    const returnUrl = window.location.origin + '/payment/result?order_id=' + orderId + '&status=success'

    if (method === 'alipay') {
      // Alipay: redirect this popup to Alipay payment page
      const { error: err } = await stripe.confirmAlipayPayment(clientSecret, { return_url: returnUrl })
      if (err) error.value = err.message || t('payment.result.failed')
    } else if (method === 'wechat_pay') {
      // WeChat: Stripe shows its built-in QR dialog, user scans, promise resolves
      hint.value = t('payment.stripePopup.loadingQr')
      const result = await (stripe as unknown as StripeWithWechatPay).confirmWechatPayPayment(clientSecret, {
        payment_method_options: { wechat_pay: { client: isMobileDevice() ? 'mobile_web' : 'web' } },
      })
      if (result.error) {
        error.value = result.error.message || t('payment.result.failed')
      } else if (result.paymentIntent?.status === 'succeeded') {
        feedbackState.value = 'crediting'
        startPolling()
      } else {
        // Payment not completed (user closed QR dialog)
        startPolling()
      }
    }
  } catch (err: unknown) {
    error.value = extractI18nErrorMessage(err, t, 'payment.errors', t('payment.stripeLoadFailed'))
  }
}

function startPolling() {
  if (disposed || pollTimer) return
  let inFlight = false
  let attempts = 0
  pollTimer = setInterval(async () => {
    // 防重入：接口响应慢于轮询间隔时避免并发重叠请求。
    if (inFlight) return
    inFlight = true
    try {
      // access token 存储在 localStorage 的 'auth_token' 键下（见 api/client.ts），
      // 之前误读 'token' 导致轮询请求不带认证、永远 401，支付成功无法被检测到。
      const token = localStorage.getItem('auth_token') || ''
      const res = await fetch(buildApiUrl(`/payment/orders/${orderId}`), {
        headers: token ? { Authorization: 'Bearer ' + token } : {},
        credentials: 'include',
      })
      if (!res.ok) return
      const data = await res.json()
      const status = data?.data?.status
      if (disposed) return
      const state = paymentState(status)
      if (state !== 'pending' && state !== 'unknown') feedbackState.value = state
      if (state !== 'pending' && state !== 'crediting' && state !== 'unknown') {
        if (pollTimer) clearInterval(pollTimer)
        pollTimer = null
        if (state === 'success') closeTimer = setTimeout(closeWindow, 2000)
      }
    } catch {
      // 暂时查不到订单时等待下一轮确认。
    } finally {
      if (++attempts >= 20 && pollTimer) {
        clearInterval(pollTimer)
        pollTimer = null
        if (!disposed) viewResult()
      }
      inFlight = false
    }
  }, 3000)
}
</script>

<style scoped>
.payment-popup { display: grid; grid-template-columns: minmax(0, 1fr); min-height: 100dvh; place-items: center; padding: 16px; background: var(--ikun-bg, Canvas); }
.popup-reference { margin-top: 14px; text-align: center; font-size: 13px; color: var(--ikun-muted); }
</style>
