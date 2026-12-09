<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntCard from 'ant-design-vue/es/card'
import AntTag from 'ant-design-vue/es/tag'
import UniversalQuotaMeter from './UniversalQuotaMeter.vue'
import { subscriptionMoney as money, subscriptionTime as time, type UniversalSubscription } from '@/api/universalSubscriptions'

const props = defineProps<{ subscription: UniversalSubscription }>()
const { t } = useI18n()
const statusColors: Partial<Record<UniversalSubscription['status'], string>> = { active: 'success', scheduled: 'processing', suspended: 'warning' }
const periods = computed(() => {
  const sub = props.subscription
  return [
    { label: 'daily', used: sub.daily_used_usd, limit: sub.daily_limit_usd, resetAt: sub.daily_reset_at },
    { label: 'weekly', used: sub.weekly_used_usd, limit: sub.weekly_limit_usd, resetAt: sub.weekly_reset_at },
    { label: 'monthly', used: sub.monthly_used_usd, limit: sub.monthly_limit_usd, resetAt: sub.monthly_reset_at },
  ]
})
</script>

<template>
  <AntCard class="billing-subscription-card" size="small">
    <header class="subscription-card-head">
      <h3>{{ subscription.name }}</h3>
      <AntTag :color="statusColors[subscription.status]">{{ t('userSubscriptions.status.' + subscription.status) }}</AntTag>
    </header>
    <div class="subscription-card-balance">
      <div>
        <span class="subscription-caption">{{ t('subscriptionProgress.remainingCredit') }}</span>
        <p class="subscription-amount">
          <strong>${{ money(subscription.remaining_usd) }}</strong>
          <span>/ {{ subscription.total_credit_usd == null ? t('userSubscriptions.unlimited') : '$' + money(subscription.total_credit_usd) }}</span>
        </p>
      </div>
      <span v-if="subscription.held_usd > 0" class="subscription-caption">{{ t('userSubscriptions.held', { amount: '$' + money(subscription.held_usd) }) }}</span>
    </div>
    <div class="subscription-periods">
      <UniversalQuotaMeter v-for="period in periods" :key="period.label" :label="t('userSubscriptions.' + period.label)"
        :used="period.used" :limit="period.limit" :expires-at="subscription.expires_at" :reset-at="period.resetAt" />
    </div>
    <dl class="subscription-dates">
      <div><dt>{{ t('userSubscriptions.starts') }}</dt><dd>{{ time(subscription.starts_at) }}</dd></div>
      <div><dt>{{ t('userSubscriptions.expires') }}</dt><dd>{{ time(subscription.expires_at) }}</dd></div>
    </dl>
  </AntCard>
</template>

<style scoped>
.billing-subscription-card.ant-card { border-color: var(--ikun-line); background: var(--ikun-panel); }
.billing-subscription-card :deep(.ant-card-body) { padding: 16px; }
.subscription-card-head, .subscription-card-balance { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 12px; }
.subscription-card-head h3 { margin: 0; min-width: 0; font-size: 16px; font-weight: 500; overflow-wrap: anywhere; }
.subscription-card-head .ant-tag { margin-inline-end: 0; }
.subscription-card-balance { margin-block: 12px; padding: 9px 12px; border-radius: 6px; background: var(--ikun-balance-bg); }
.subscription-caption { color: var(--ikun-balance-text); font-size: 12px; }
.subscription-amount { display: flex; align-items: baseline; flex-wrap: wrap; gap: 5px; margin: 0; color: var(--ikun-balance-text); font-variant-numeric: tabular-nums; }
.subscription-amount strong { font-size: 24px; font-weight: 500; }
.subscription-amount span { font-size: 13px; }
.subscription-periods { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.subscription-dates { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; border-block-start: 1px solid var(--ikun-line); padding-block-start: 10px; margin: 12px 0 0; font-size: 12px; }
.subscription-dates dt { color: var(--ikun-muted); }
.subscription-dates dd { margin: 2px 0 0; font-variant-numeric: tabular-nums; }
@media (max-width: 520px) {
  .subscription-periods { grid-template-columns: minmax(0, 1fr); gap: 8px; }
}
</style>
