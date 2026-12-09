<template>
  <div class="billing-amount-input">
    <div v-if="quickAmounts.length" role="group" :aria-label="t('payment.quickAmounts')">
      <p class="billing-input-label">
        {{ t('payment.quickAmounts') }}
      </p>
      <div class="billing-amount-options" :class="{ 'has-promotions': quickAmounts.some(option => option.badge) }">
        <AntButton
          v-for="option in quickAmounts"
          :key="option.amount"
          class="billing-amount-option"
          :class="{ 'is-selected': modelValue === option.amount, 'has-promotion': option.badge }"
          :aria-pressed="modelValue === option.amount"
          :data-testid="`quick-amount-${option.amount}`"
          @click="selectAmount(option.amount)"
        >
          <span class="billing-amount-value">{{ option.amount }}</span>
          <span v-if="option.badge" class="billing-amount-bonus" data-testid="quick-amount-bonus-badge">{{ option.badge }}</span>
          <span
            v-if="option.hint"
            class="billing-amount-hint"
            data-testid="quick-amount-credited"
          >{{ option.hint }}</span>
        </AntButton>
      </div>
    </div>

    <div>
      <label :for="inputId" class="billing-input-label">
        {{ t('payment.customAmount') }}
      </label>
      <AntInput :id="inputId" size="large" inputmode="decimal" :value="customText" :placeholder="placeholderText" @input="handleInput">
        <template #prefix>{{ currencySymbol(currency || 'USD') }}</template>
      </AntInput>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import type { RechargeBonusTier } from '@/types/payment'
import { formatRechargeBonusNumber, quoteRechargeBonus, type RechargeBonusMode } from '@/utils/rechargeBonus'
import { currencySymbol, formatPaymentAmount } from './currency'

const props = withDefaults(defineProps<{
  amounts?: number[]
  modelValue: number | null
  min?: number
  max?: number
  /** 充值优惠阶梯（按 min_amount 升序）；为空时不显示价签与第二行 */
  bonusTiers?: RechargeBonusTier[]
  /** 阶梯模式：bonus 赠金 / discount 折扣 */
  bonusMode?: RechargeBonusMode
  /** 充值倍率（1 支付币种 = multiplier USD），用于计算到账金额 */
  multiplier?: number
  /** 支付币种（折扣模式第二行实付金额的币种与精度） */
  currency?: string
}>(), {
  amounts: () => [10, 20, 30, 50, 100, 200, 300, 500, 1000, 2000, 3000, 5000],
  min: 0,
  max: 0,
  bonusTiers: () => [],
  bonusMode: 'bonus',
  multiplier: 1,
  currency: undefined,
})

const emit = defineEmits<{
  'update:modelValue': [value: number | null]
}>()

const { t } = useI18n()
const inputId = useId()

const customText = ref('')

function currencyDigits(): number {
  if (!props.currency) return 2
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency: props.currency }).resolvedOptions().maximumFractionDigits ?? 2
  } catch {
    return 2
  }
}

const quickAmounts = computed(() => {
  const options = {
    multiplier: props.multiplier,
    mode: props.bonusMode,
    currencyDigits: currencyDigits(),
  }
  return props.amounts
    .filter(amount => (props.min <= 0 || amount >= props.min) && (props.max <= 0 || amount <= props.max))
    .map(amount => {
      if (!props.bonusTiers.length) return { amount, badge: '', hint: '' }
      const quote = quoteRechargeBonus(props.bonusTiers, amount, options)
      const percent = formatRechargeBonusNumber(quote.percent)
      const discount = props.bonusMode === 'discount'
      const badge = quote.percent > 0 ? (discount ? `${percent}% OFF` : `+${percent}%`) : ''
      const hint = discount
        ? t('payment.rechargeBonus.payShort', { amount: formatPaymentAmount(quote.payBase, props.currency) })
        : t('payment.rechargeBonus.creditedShort', { amount: '$' + quote.credited.toFixed(2) })
      return { amount, badge, hint }
    })
})

const placeholderText = computed(() => {
  if (props.min > 0 && props.max > 0) return `${props.min} - ${props.max}`
  if (props.min > 0) return `≥ ${props.min}`
  if (props.max > 0) return `≤ ${props.max}`
  return t('payment.enterAmount')
})

const AMOUNT_PATTERN = /^\d*(\.\d{0,2})?$/

function selectAmount(amt: number) {
  customText.value = String(amt)
  emit('update:modelValue', amt)
}

function handleInput(e: Event) {
  // Ant Input 会转发原生 input 和 change，金额只在输入时更新。
  if (e.type !== 'input') return
  const input = e.target as HTMLInputElement
  const val = input.value
  if (!AMOUNT_PATTERN.test(val)) {
    input.value = customText.value
    return
  }
  customText.value = val
  if (val === '') {
    emit('update:modelValue', null)
    return
  }
  const num = parseFloat(val)
  if (!isNaN(num) && num > 0) {
    emit('update:modelValue', num)
  } else {
    emit('update:modelValue', null)
  }
}

watch(() => props.modelValue, (v) => {
  if (v !== null && String(v) !== customText.value) {
    customText.value = String(v)
  }
}, { immediate: true })
</script>

<style scoped>
.billing-amount-input { display: grid; gap: 18px; }
.billing-input-label { display: block; margin: 0 0 8px; font-size: 13px; }
.billing-amount-options { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.billing-amount-options.has-promotions { row-gap: 14px; padding-block-start: 5px; }
.billing-amount-option.ant-btn { position: relative; display: grid; place-content: center; gap: 3px; min-width: 0; height: auto; min-height: 56px; padding: 9px 6px; line-height: 1.3; white-space: normal; }
.billing-amount-option.ant-btn.is-selected { border-color: var(--ikun-accent); color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 7%, var(--ikun-panel)); }
.billing-amount-option.has-promotion {
  --promotion-accent: #bf202d;
  --promotion-border: #e38a90;
  --promotion-ticket: #d62b36;
  border-color: var(--promotion-border);
}
:global(.dark .billing-amount-option.has-promotion) {
  --promotion-accent: #ffb6bb;
  --promotion-border: #a44b52;
  --promotion-ticket: #d83944;
}
.billing-amount-option.ant-btn.has-promotion:is(:hover, .is-selected) {
  border-color: var(--promotion-accent);
  color: var(--ikun-text);
  background: color-mix(in srgb, var(--promotion-ticket) 8%, var(--ikun-panel));
}
.billing-amount-option.ant-btn.has-promotion.is-selected {
  box-shadow: inset 0 0 0 1px var(--promotion-accent);
}
.billing-amount-value { font-weight: 500; font-variant-numeric: tabular-nums; }
.billing-amount-option.ant-btn > .billing-amount-bonus {
  position: absolute;
  z-index: 1;
  inset-block-start: -8px;
  inset-inline-end: 1px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 6px;
  border-radius: 4px;
  background: var(--promotion-ticket);
  box-shadow: 0 1px 3px rgb(0 0 0 / 25%);
  color: #fff;
  font-size: 10px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
  pointer-events: none;
  rotate: 10deg;
}
.billing-amount-bonus::before { position: absolute; inset: 2px; border: 1px dotted rgb(255 255 255 / 75%); border-radius: 2px; content: ''; }
.billing-amount-bonus::after { width: 3px; height: 3px; flex: none; border-radius: 50%; background: currentColor; content: ''; }
.billing-amount-hint { color: var(--ikun-muted); font-size: 11px; }
.has-promotion .billing-amount-hint { color: var(--promotion-accent); }
</style>
