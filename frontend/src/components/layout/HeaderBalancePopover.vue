<script setup lang="ts">
import { computed, shallowRef, useId, watch } from 'vue'
import { useNow } from '@vueuse/core'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { BarcodeOutlined, CreditCardOutlined, OrderedListOutlined, RightOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import { useAppStore, useAuthStore, useSubscriptionStore } from '@/stores'
import { useBalanceActivity } from '@/composables/useBalanceActivity'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { getCurrentSubscriptionCredit } from '@/utils/subscriptionQuota'
import { mySubscriptionsLocation, redeemCodeLocation } from '@/utils/siteBillingMode'
import type { User } from '@/types'
import { onLayoutPageChange } from './layoutShell'
import userAPI from '@/api/user'

const props = defineProps<{ user: Pick<User, 'id' | 'balance' | 'frozen_balance'> }>()
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const subscriptionStore = useSubscriptionStore()
const { menuVisible } = useMenuVisibility()
const open = shallowRef(false)
const receivableOutstanding = shallowRef<number | null>(null)
const receivableLoading = shallowRef(false)
let receivableRequestId = 0
const anchor = shallowRef<HTMLElement | null>(null)
const panelId = useId()
const walletFillId = useId()
const balanceActive = useBalanceActivity(() => props.user)
const available = computed(() => Number(props.user.balance ?? 0))
const frozen = computed(() => Number(props.user.frozen_balance ?? 0))
const total = computed(() => available.value + frozen.value)
const subscriptionEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.subscription))
const now = useNow({ interval: 30_000 })
const hasSubscriptions = computed(() => subscriptionEnabled.value && subscriptionStore.hasActiveSubscriptions)
const subscriptionCredit = computed(() => hasSubscriptions.value
  ? getCurrentSubscriptionCredit(subscriptionStore.activeSubscriptions, props.user.id, now.value)
  : null)
const availableQuota = computed(() => available.value + (subscriptionCredit.value?.remaining ?? 0))
const canUseShortcuts = computed(() => !authStore.isSimpleMode && (!appStore.backendModeEnabled || authStore.isAdmin))
const canViewSubscriptions = computed(() => canUseShortcuts.value && menuVisible(mySubscriptionsLocation.path))

watch(open, async isOpen => {
  const requestId = ++receivableRequestId
  if (!isOpen) {
    receivableLoading.value = false
    return
  }
  receivableLoading.value = true
  try {
    const summary = await userAPI.getReceivableSummary()
    if (requestId !== receivableRequestId) return
    const amount = Number(summary.outstanding)
    receivableOutstanding.value = Number.isFinite(amount) ? Math.max(amount, 0) : null
  } catch {
    if (requestId === receivableRequestId) receivableOutstanding.value = null
  } finally {
    if (requestId === receivableRequestId) receivableLoading.value = false
  }
})

const shortcuts = computed(() => {
  if (!canUseShortcuts.value) return []

  const settings = appStore.cachedPublicSettings
  const paymentEnabled = resolveFeatureFlag(settings, FeatureFlags.payment)
  const rechargeEnabled = settings?.payment_balance_disabled !== true
  const links = [
    ...(paymentEnabled && rechargeEnabled
      ? [{ to: { path: '/purchase', query: { tab: 'recharge' } }, label: 'nav.recharge', icon: CreditCardOutlined }]
      : []),
    { to: redeemCodeLocation, label: 'redeem.title', icon: BarcodeOutlined },
    { to: { path: '/orders' }, label: 'nav.billingManagement', icon: OrderedListOutlined },
  ]
  return links.filter((link) => menuVisible(link.to.path))
})

onLayoutPageChange(() => {
  open.value = false
  // 订阅入口合并后，切页时仍按缓存规则刷新额度。
  if (subscriptionEnabled.value) void subscriptionStore.fetchActiveSubscriptions().catch(() => {})
})

function formatMoney(value: number) {
  return Number.isFinite(value) ? '$' + value.toFixed(2) : '$0.00'
}

// 弹层紧跟余额按钮，Tab 可以直接进入快捷入口。
function getPopupContainer(trigger: HTMLElement) {
  return trigger.parentElement ?? document.body
}

function closeOnBlur(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && !anchor.value?.contains(event.relatedTarget)) open.value = false
}

function closeOnEscape(event: KeyboardEvent) {
  if (!open.value) return
  event.stopPropagation()
  open.value = false
  anchor.value?.querySelector('button')?.focus()
}
</script>

<template>
  <div ref="anchor" class="ikun-balance-anchor" @keydown.esc="closeOnEscape" @focusout="closeOnBlur">
    <AntDropdown
      v-model:open="open" placement="bottomRight" :trigger="['click']" overlay-class-name="ikun-balance-popover"
      :get-popup-container="getPopupContainer"
    >
      <AntButton
        type="text" class="ikun-topbar-control ikun-topbar-balance header-balance" :data-active="balanceActive || undefined"
        :aria-label="`${t('common.availableQuota')} ${formatMoney(availableQuota)}`"
        :aria-expanded="open" :aria-controls="open ? panelId : undefined"
      >
        <template #icon>
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true" focusable="false">
            <defs>
              <linearGradient :id="walletFillId" x1="0" y1="0" x2="1" y2="1">
                <stop stop-color="#77c5ff" />
                <stop offset="1" stop-color="#3164ed" />
              </linearGradient>
            </defs>
            <rect x="1" y="4.5" width="20" height="16" rx="3.5" fill="#2347a4" />
            <rect x="3" y="5.25" width="15.5" height="9" rx="1.8" transform="rotate(-15 3 5.25)" fill="#ffbc49" />
            <path d="M4 7.8 18.9 3.8" stroke="#ffdf92" stroke-width="1.6" />
            <path d="M1 7c.6 1 1.6 1.5 3 1.5h15a3 3 0 0 1 3 3V19a3 3 0 0 1-3 3H4.5A3.5 3.5 0 0 1 1 18.5Z" :fill="`url(#${walletFillId})`" />
            <path d="M17 12h5a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1h-5a3 3 0 0 1 0-6Z" fill="#eaf5ff" />
            <circle cx="17.5" cy="15" r="1.25" fill="#2959bd" />
          </svg>
        </template>
        <span class="ikun-balance-amount">{{ formatMoney(availableQuota) }}</span>
      </AntButton>
      <template #overlay>
        <section :id="panelId" class="ikun-balance-panel" :aria-label="t('common.balance')">
          <dl class="ikun-balance-details" :class="{ 'ikun-balance-details--with-credit': subscriptionCredit }">
            <div class="ikun-balance-available">
              <dt>{{ subscriptionCredit ? t('common.availableQuota') : t('common.availableBalance') }}</dt>
              <dd>{{ formatMoney(availableQuota) }}</dd>
            </div>
            <div v-if="subscriptionCredit" class="ikun-balance-summary">
              <dt>{{ t('common.availableBalance') }}</dt>
              <dd>{{ formatMoney(available) }}</dd>
            </div>
            <div class="ikun-balance-summary">
              <dt>{{ t('common.frozenBalance') }}</dt>
              <dd>{{ formatMoney(frozen) }}</dd>
            </div>
            <div class="ikun-balance-summary">
              <dt>{{ t('common.totalBalance') }}</dt>
              <dd>{{ formatMoney(total) }}</dd>
            </div>
            <div v-if="receivableLoading || (receivableOutstanding ?? 0) > 0" class="ikun-balance-summary">
              <dt>{{ t('common.onAccountPending') }}</dt>
              <dd>{{ receivableLoading ? '…' : formatMoney(receivableOutstanding ?? 0) }}</dd>
            </div>
          </dl>
          <div v-if="subscriptionCredit || (hasSubscriptions && canViewSubscriptions)" class="ikun-balance-subscription">
            <div class="ikun-balance-subscription-heading">
              <span v-if="subscriptionCredit">{{ t('subscriptionProgress.remainingCredit') }}</span>
              <RouterLink v-if="canViewSubscriptions" :to="mySubscriptionsLocation" class="ikun-balance-subscription-link" @click="open = false">
                {{ t('nav.mySubscriptions') }} <RightOutlined aria-hidden="true" />
              </RouterLink>
            </div>
            <dl v-if="subscriptionCredit" class="ikun-balance-subscription-row">
              <dt>{{ subscriptionCredit.name || t('subscriptionProgress.title') }}</dt>
              <dd>{{ formatMoney(subscriptionCredit.remaining) }}</dd>
            </dl>
          </div>
          <div v-if="shortcuts.length" class="ikun-balance-shortcuts">
            <RouterLink
              v-for="link in shortcuts" :key="link.label" :to="link.to"
              class="ikun-balance-link" :class="{ 'ikun-balance-link--purchase': link.label === 'nav.recharge' }"
              @click="open = false"
            >
              <component :is="link.icon" aria-hidden="true" />
              <span>{{ t(link.label) }}</span>
            </RouterLink>
          </div>
        </section>
      </template>
    </AntDropdown>
  </div>
</template>

<style scoped>
.ikun-balance-anchor {
  position: relative;
  flex: none;
}

.ikun-balance-panel {
  inline-size: min(316px, calc(100vw - 24px));
  padding: 14px;
  border-radius: 10px;
  background: var(--ikun-panel);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--ikun-text) 9%, transparent),
    0 3px 8px rgb(0 0 0 / 8%), 0 12px 28px rgb(0 0 0 / 14%);
  color: var(--ikun-text);
  font-family: var(--ikun-font-ui);
  line-height: 1.45;
}

.ikun-balance-details {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin: 0;
}

.ikun-balance-details--with-credit { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px 8px; }

.ikun-balance-details dt { color: var(--ikun-muted); font-size: 12px; }
.ikun-balance-details dd {
  margin: 0;
  font-variant-numeric: tabular-nums;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.ikun-balance-available {
  grid-column: 1 / -1;
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 4px 12px;
  padding: 2px 2px 9px;
  border-block-end: 1px solid var(--ikun-line);
}

.ikun-balance-available dt { color: var(--ikun-text); font-size: 13px; }
.ikun-balance-available dd { color: var(--ikun-balance-text); font-size: 25px; line-height: 1.25; }
.ikun-balance-summary { display: grid; gap: 2px; padding-inline: 2px; font-size: 15px; }

.ikun-balance-subscription {
  display: grid;
  gap: 5px;
  margin-block-start: 12px;
  padding: 8px 10px;
  border-radius: 6px;
  background: var(--ikun-nav-hover);
  font-size: 12px;
}

.ikun-balance-subscription-heading, .ikun-balance-subscription-row {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 3px 8px;
  margin: 0;
}

.ikun-balance-subscription-heading { color: var(--ikun-muted); }
.ikun-balance-subscription-link { color: var(--ikun-accent); }
.ikun-balance-subscription-link > .anticon { font-size: 9px; }
.ikun-balance-subscription-link:hover { color: var(--ikun-accent); text-decoration: underline; }
.ikun-balance-subscription-row dt { min-inline-size: 0; overflow-wrap: anywhere; }
.ikun-balance-subscription-row dd { margin: 0; font-size: 15px; font-weight: 500; font-variant-numeric: tabular-nums; }

.ikun-balance-shortcuts {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(0, 1fr);
  gap: 6px;
  margin-block-start: 14px;
}

.ikun-balance-link {
  display: flex;
  align-items: center;
  gap: 7px;
  min-block-size: 38px;
  padding: 6px 9px;
  border: 1px solid var(--ikun-line);
  border-radius: 6px;
  color: var(--ikun-text);
  font-size: 12px;
  overflow-wrap: anywhere;
  transition: background-color var(--ikun-color-duration), border-color var(--ikun-color-duration),
    scale var(--ikun-spring-motion);
}

.ikun-balance-link > .anticon { flex: none; font-size: 15px; }
.ikun-balance-link:hover { background: var(--ikun-nav-hover); color: var(--ikun-text); }
.ikun-balance-link--purchase { border-color: transparent; background: var(--ikun-balance-bg); color: var(--ikun-balance-text); }
.ikun-balance-link--purchase:hover { border-color: var(--ikun-balance-border); background: var(--ikun-balance-bg); color: var(--ikun-balance-text); }
:is(.ikun-balance-link, .ikun-balance-subscription-link):focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 1px; }
.ikun-balance-link:active { scale: var(--ikun-press-scale); transition-duration: var(--ikun-press-duration); }

@media (max-width: 479px) {
  .ikun-topbar .ikun-topbar-balance { --ikun-nav-icon-size: 20px; gap: 4px; padding-inline: 5px; }
}

@media (pointer: coarse) {
  .ikun-balance-link { min-block-size: 44px; }
}

@property --ikun-balance-angle {
  syntax: '<angle>';
  inherits: false;
  initial-value: 0deg;
}

@supports (mask-composite: exclude) {
  .header-balance[data-active]::before {
    position: absolute;
    inset: -1px;
    padding: 2px;
    border-radius: inherit;
    background:
      conic-gradient(from var(--ikun-balance-angle), transparent 305deg, rgb(255 255 255 / 85%) 350deg, transparent),
      conic-gradient(from var(--ikun-balance-angle), #ff5079, #ff9746, #ffdb52, #40df9a, #36d9ff, #547bff, #b76aff, #ff5079);
    mask: linear-gradient(#fff 0 0) content-box, linear-gradient(#fff 0 0);
    mask-composite: exclude;
    animation: balance-border-travel 2.8s linear infinite;
    pointer-events: none;
    content: '';
  }
}

@keyframes balance-border-travel {
  to { --ikun-balance-angle: 360deg; }
}

@media (prefers-reduced-motion: reduce) {
  .header-balance[data-active]::before { animation: none; }
}
</style>
