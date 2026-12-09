<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { RightOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { RouterLink } from 'vue-router'
import { redeemAPI } from '@/api/redeem'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { extractApiErrorMessage } from '@/utils/apiError'
import { mySubscriptionsLocation } from '@/utils/siteBillingMode'
import { formatPaymentAmount } from './currency'

const { t, locale } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const subscriptions = useSubscriptionStore()
const { menuVisible } = useMenuVisibility()
const inputId = useId()
const redeemCode = ref('')
const submitting = ref(false)
const result = ref<Awaited<ReturnType<typeof redeemAPI.redeem>>>()
const errorMessage = ref('')
const redeemSteps = computed(() => [
  { title: t('redeem.steps.prepareTitle'), description: t('redeem.steps.prepareDescription') },
  { title: t('redeem.steps.submitTitle'), description: t('redeem.steps.submitDescription') },
  { title: t('redeem.steps.checkTitle'), description: t('redeem.steps.checkDescription') },
])

function updateCode(value: string) {
  redeemCode.value = value
  errorMessage.value = ''
}

async function handleRedeem() {
  const code = redeemCode.value.trim()
  if (!code || submitting.value) return

  submitting.value = true
  errorMessage.value = ''
  result.value = undefined
  try {
    const redeemed = await redeemAPI.redeem(code)
    result.value = redeemed
    redeemCode.value = ''
    await Promise.all([
      auth.refreshUser().catch(() => app.showWarning(t('redeem.userRefreshFailed'))),
      redeemed.type === 'subscription'
        ? subscriptions.fetchActiveSubscriptions(true).catch(() => app.showWarning(t('redeem.subscriptionRefreshFailed')))
        : undefined,
    ])
    app.showSuccess(t('redeem.codeRedeemSuccess'))
  } catch (error) {
    errorMessage.value = extractApiErrorMessage(error, t('redeem.failedToRedeem'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <section class="billing-surface redeem-code-panel" :aria-label="t('payment.tabRedeem')">
    <header class="redeem-account">
      <div class="redeem-account-identity">
        <span class="redeem-account-icon"><WalletOutlined aria-hidden="true" /></span>
        <div>
          <span>{{ t('redeem.receivingAccount') }}</span>
          <strong v-if="auth.user?.email || auth.user?.username" :title="auth.user.email || auth.user.username">
            {{ auth.user.email || auth.user.username }}
          </strong>
        </div>
      </div>
      <dl class="redeem-wallet-line">
        <dt>{{ t('redeem.currentBalance') }}</dt>
        <dd>{{ formatPaymentAmount(auth.user?.balance ?? 0, 'USD', locale) }}</dd>
      </dl>
    </header>

    <form class="redeem-code-form" @submit.prevent="handleRedeem">
      <label :for="inputId">{{ t('redeem.redeemCodeLabel') }}</label>
      <div class="redeem-code-controls">
        <AntInput :id="inputId" :value="redeemCode" autocomplete="off" autocapitalize="off" :spellcheck="false"
          :placeholder="t('redeem.redeemCodePlaceholder')" :disabled="submitting"
          :status="errorMessage ? 'error' : undefined" :aria-invalid="!!errorMessage"
          :aria-describedby="inputId + '-feedback'" @update:value="updateCode" />
        <AntButton type="primary" html-type="submit" :disabled="!redeemCode.trim()" :loading="submitting">
          {{ submitting ? t('redeem.redeeming') : t('redeem.redeemButton') }}
        </AntButton>
      </div>
      <span :id="inputId + '-feedback'" class="redeem-code-hint"
        :class="errorMessage ? 'text-red-600 dark:text-red-400' : 'redeem-code-hint--muted'" aria-live="polite">
        {{ errorMessage || t('redeem.redeemCodeHint') }}
      </span>

      <AntAlert v-if="result" type="success" show-icon :message="t('redeem.redeemSuccess')">
        <template v-if="result.type === 'balance' || result.type === 'subscription'" #description>
          <span v-if="result.type === 'balance'">
            {{ t('payment.orders.creditedAmount') }} {{ formatPaymentAmount(result.value, 'USD', locale) }}
          </span>
          <div v-else class="redeem-subscription-result">
            <span>{{ result.subscription_name || result.group_name || t('redeem.subscriptionAssigned') }}</span>
            <span v-if="result.validity_days">{{ t('redeem.subscriptionDays', { days: result.validity_days }) }}</span>
            <RouterLink v-if="app.cachedPublicSettings?.subscription_enabled !== false" :to="mySubscriptionsLocation" class="redeem-guide-link">
              {{ t('userSubscriptions.title') }} <RightOutlined aria-hidden="true" />
            </RouterLink>
          </div>
        </template>
      </AntAlert>
      <section class="redeem-guide" :aria-label="t('redeem.steps.title')">
        <h2>{{ t('redeem.steps.title') }}</h2>
        <ol>
          <li v-for="(step, index) in redeemSteps" :key="step.title">
            <span class="redeem-guide-number">{{ String(index + 1).padStart(2, '0') }}</span>
            <div>
              <strong>{{ step.title }}</strong>
              <p>
                {{ step.description }}
                <RouterLink v-if="index === 2 && menuVisible('/orders')" to="/orders" class="redeem-guide-link">
                  {{ t('redeem.steps.billingLink') }}
                </RouterLink>
              </p>
            </div>
          </li>
        </ol>
      </section>
    </form>
  </section>
</template>

<style scoped>
.redeem-code-panel {
  display: grid;
  width: 100%;
  gap: 20px;
  padding: clamp(16px, 2.2vw, 24px);
}
.redeem-account { display: flex; align-items: center; justify-content: space-between; gap: 12px 20px; min-width: 0; padding-bottom: 18px; border-bottom: 1px solid var(--ikun-line); }
.redeem-account-identity { display: flex; align-items: center; gap: 10px; min-width: 0; }
.redeem-account-icon { display: grid; flex: none; width: 40px; height: 40px; place-items: center; border-radius: 8px; background: var(--ikun-balance-bg); color: var(--ikun-balance-text); font-size: 18px; }
.redeem-account-identity > div { display: grid; min-width: 0; gap: 3px; }
.redeem-account-identity > div > span, .redeem-wallet-line dt { color: var(--ikun-muted); font-size: 12px; }
.redeem-account-identity strong { overflow: hidden; font-size: 14px; font-weight: 500; text-overflow: ellipsis; white-space: nowrap; }
.redeem-wallet-line { flex: none; max-inline-size: 46%; margin: 0; text-align: end; }
.redeem-wallet-line dd { margin: 3px 0 0; color: var(--ikun-balance-text); font-size: 20px; line-height: 1.2; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.redeem-code-form { display: grid; gap: 8px; min-width: 0; }
.redeem-code-form label { font-size: 14px; font-weight: 500; }
.redeem-code-controls { display: flex; gap: 10px; min-width: 0; }
.redeem-code-controls :deep(.ant-input) { flex: 1; min-width: 0; padding-inline: 12px; }
.redeem-code-controls :deep(.ant-btn) { flex: none; min-width: 88px; }
.redeem-code-controls :deep(:is(.ant-btn, .ant-input)) { min-height: 44px; font-size: 14px; }
.redeem-subscription-result { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; }
.redeem-code-hint { font-size: 12px; }
.redeem-code-hint--muted { color: var(--ikun-muted); }
.redeem-guide { display: grid; gap: 10px; margin-top: 14px; padding-top: 16px; border-top: 1px solid var(--ikun-line); }
.redeem-guide h2 { margin: 0; font-size: 14px; font-weight: 500; }
.redeem-guide ol { display: grid; gap: 0; margin: 0; padding: 0; list-style: none; }
.redeem-guide li { display: grid; grid-template-columns: 34px minmax(0, 1fr); align-items: start; gap: 12px; padding-block: 10px; border-top: 1px solid var(--ikun-line); }
.redeem-guide-number { display: grid; width: 26px; height: 26px; place-items: center; border-radius: 50%; background: var(--ikun-nav-hover); color: var(--ikun-accent); font-size: 11px; font-variant-numeric: tabular-nums; }
.redeem-guide strong { font-size: 13px; font-weight: 500; }
.redeem-guide p { margin: 2px 0 0; color: var(--ikun-muted); font-size: 12px; }
.redeem-guide-link { color: var(--ikun-accent); font-weight: 500; text-decoration: underline; text-decoration-color: color-mix(in srgb, var(--ikun-accent) 36%, transparent); text-underline-offset: 3px; }
.redeem-guide-link:hover { text-decoration-color: currentColor; }
.redeem-guide-link:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
@media (max-width: 479px) {
  .redeem-account { gap: 8px; }
  .redeem-wallet-line dd { font-size: 18px; }
  .redeem-code-controls :deep(.ant-btn) { min-width: 72px; }
}
</style>
