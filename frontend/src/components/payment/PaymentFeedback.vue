<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircleFilled, ClockCircleOutlined, CloseCircleFilled, InfoCircleOutlined, LoadingOutlined } from '@ant-design/icons-vue'
import type { PaymentState } from './paymentOutcome'

const props = defineProps<{ state: PaymentState; title?: string; hint?: string; paused?: boolean }>()
const { t } = useI18n()
const feedback = computed(() => {
  switch (props.state) {
    case 'success': return [CheckCircleFilled, 'payment.result.success', ''] as const
    case 'failed': return [CloseCircleFilled, 'payment.result.failed', 'payment.result.failureHint'] as const
    case 'expired': return [ClockCircleOutlined, 'payment.qr.expired', 'payment.qr.expiredDesc'] as const
    case 'cancelled': return [InfoCircleOutlined, 'payment.qr.cancelled', 'payment.qr.cancelledDesc'] as const
    case 'refund': return [InfoCircleOutlined, 'payment.result.refund', ''] as const
    case 'pending': return [props.paused ? ClockCircleOutlined : LoadingOutlined, 'payment.result.processing', props.paused ? 'payment.result.delayed' : 'payment.result.processingHint'] as const
    case 'crediting': return [props.paused ? ClockCircleOutlined : LoadingOutlined, 'payment.result.crediting', props.paused ? 'payment.result.delayed' : 'payment.result.creditHint'] as const
    default: return [InfoCircleOutlined, 'payment.result.unknown', 'payment.result.unknownHint'] as const
  }
})
</script>

<template>
  <section class="payment-feedback" :data-state="state">
    <header role="status" aria-live="polite">
      <span class="payment-sign" aria-hidden="true"><component :is="feedback[0]" /></span>
      <h2>{{ title || t(feedback[1]) }}</h2>
      <p v-if="hint || feedback[2]">{{ hint || t(feedback[2]) }}</p>
    </header>
    <slot />
    <footer v-if="$slots.actions"><slot name="actions" /></footer>
  </section>
</template>

<style scoped>
.payment-feedback {
  --sign: var(--ikun-accent, #1677ff);
  margin-inline: auto;
  width: min(100%, 440px);
  padding: 24px;
  border-radius: 8px;
  border: 1px solid var(--ikun-line, #dedede);
  background: var(--ikun-panel, Canvas);
  color: var(--ikun-text, CanvasText);
  box-shadow: 0 6px 26px rgb(0 0 0 / 6%);
  overflow-wrap: anywhere;
}
.payment-feedback[data-state=success] { --sign: var(--ikun-balance-text, #0a9968); }
.payment-feedback[data-state=failed] { --sign: #e35252; }
.payment-feedback:is([data-state=expired], [data-state=unknown]) { --sign: #d59224; }
.payment-feedback[data-state=cancelled] { --sign: var(--ikun-muted, #888); }
header { text-align: center; }
.payment-sign { display: inline-grid; place-items: center; width: 52px; height: 52px; margin-bottom: 12px; color: var(--sign); background: color-mix(in srgb, var(--sign) 11%, transparent); border-radius: 50%; font-size: 28px; }
h2 { color: inherit; margin: 0; font-size: 20px; font-weight: 600; line-height: 1.45; }
p { color: var(--ikun-muted); font-size: 13px; line-height: 1.65; margin: 6px 0 0; }
footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 8px; margin-top: 20px; }
footer :deep(.ant-btn) { flex: 1 0 auto; margin: 0; }
@media (max-width: 480px) { .payment-feedback { padding: 18px 16px; } }
</style>
