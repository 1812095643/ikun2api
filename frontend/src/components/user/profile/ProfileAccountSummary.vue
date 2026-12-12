<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowDownOutlined,
  CalendarOutlined,
  DashboardOutlined,
  InfoCircleOutlined,
  ReloadOutlined,
  WalletOutlined,
} from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntTooltip from 'ant-design-vue/es/tooltip'
import { getDashboardStats, type UserDashboardStats } from '@/api/usage'
import type { User } from '@/types'
import { resolveSiteName } from '@/utils/branding'
import { formatCurrency, formatDateOnly, formatNumber } from '@/utils/format'

const props = defineProps<{ user: User | null; siteName?: string; active: boolean }>()
const { t, locale } = useI18n()
const stats = shallowRef<UserDashboardStats | null>(null)
const loading = shallowRef(false)
const failed = shallowRef(false)
const reload = shallowRef(0)

const siteName = computed(() => resolveSiteName(props.siteName))
const savings = computed(() => {
  if (!stats.value) return null
  return stats.value.total_cost - stats.value.total_actual_cost
})

const discount = computed(() => {
  if (!stats.value || stats.value.total_cost <= 0 || savings.value === null || savings.value <= 0) return null
  return Math.min(100, savings.value / stats.value.total_cost * 100)
})

const savedLabel = computed(() => discount.value === null ? '' : new Intl.NumberFormat(locale.value, {
  style: 'percent',
  minimumFractionDigits: 1,
  maximumFractionDigits: 1,
}).format(discount.value / 100))
const usageCount = computed(() => stats.value ? new Intl.NumberFormat(locale.value).format(stats.value.total_requests) : '—')
const exactTokens = computed(() => stats.value ? new Intl.NumberFormat(locale.value).format(stats.value.total_tokens) : undefined)

function money(value: number | null | undefined) {
  return value != null && Number.isFinite(value) ? formatCurrency(value) : '—'
}

watch(
  [() => props.active, () => props.user?.id, reload],
  async ([active, userId], previous, onCleanup) => {
    if (userId !== previous?.[1]) stats.value = null
    if (!active || !userId) {
      loading.value = false
      return
    }
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    loading.value = true
    failed.value = false
    try {
      const result = await getDashboardStats(controller.signal)
      if (!controller.signal.aborted) stats.value = result
    } catch {
      if (!controller.signal.aborted) failed.value = true
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)
</script>

<template>
  <section class="profile-surface profile-account-summary" aria-labelledby="profile-summary-heading" :aria-busy="loading">
    <header class="profile-section-head profile-account-head">
      <h2 id="profile-summary-heading" class="profile-section-title">{{ t('profile.overviewTitle') }}</h2>
      <AntButton class="profile-control" size="small" type="text" :loading="loading" @click="reload++">
        <template #icon><ReloadOutlined /></template>
        {{ t('common.refresh') }}
      </AntButton>
    </header>
    <div class="profile-account-body">
      <dl class="profile-account-funds" data-testid="profile-info-summary-grid">
        <div class="profile-fund-balance" data-testid="profile-overview-metric-balance">
          <dt><WalletOutlined />{{ t('profile.accountBalance') }}</dt>
          <dd>{{ money(user?.balance) }}</dd>
        </div>
        <div>
          <dt>
            {{ t('profile.accountTotals.recharged') }}
            <AntTooltip :title="t('profile.accountTotals.rechargeHint')" :trigger="['hover', 'focus']">
              <button type="button" class="profile-help-icon" :aria-label="t('profile.accountTotals.rechargeHint')"><InfoCircleOutlined /></button>
            </AntTooltip>
          </dt>
          <dd data-testid="profile-total-recharged">{{ money(user?.total_recharged) }}</dd>
        </div>
      </dl>
      <dl class="profile-account-details">
        <div>
          <dt>{{ t('profile.accountTotals.requests') }}</dt>
          <dd>{{ usageCount }}</dd>
        </div>
        <div>
          <dt>{{ t('profile.accountTotals.tokens') }}</dt>
          <dd :title="exactTokens">{{ stats ? formatNumber(stats.total_tokens) : '—' }}</dd>
        </div>
        <div data-testid="profile-overview-metric-concurrency">
          <dt><DashboardOutlined />{{ t('profile.concurrencyLimit') }}</dt>
          <dd>{{ user?.concurrency ?? '—' }}</dd>
        </div>
        <div data-testid="profile-overview-metric-member-since">
          <dt><CalendarOutlined />{{ t('profile.memberSince') }}</dt>
          <dd>{{ user?.created_at ? formatDateOnly(user.created_at) : '—' }}</dd>
        </div>
      </dl>
      <p v-if="failed" class="profile-summary-failed" role="status">{{ t('profile.accountTotals.unavailable') }}</p>
    </div>
  </section>

  <section
    class="profile-surface profile-savings"
    :class="{ 'has-savings': discount !== null }"
    aria-labelledby="profile-savings-heading"
    :aria-busy="loading"
  >
    <header class="profile-savings-head">
      <div class="profile-savings-label">
        <h2 id="profile-savings-heading" class="profile-section-title">
          {{ t('profile.accountTotals.savings', { site: siteName }) }}
        </h2>
        <span v-if="savedLabel" class="profile-savings-rate"><ArrowDownOutlined aria-hidden="true" />{{ savedLabel }}</span>
      </div>
      <strong class="profile-savings-number" data-testid="profile-savings-value">
        {{ money(savings === null ? null : Math.max(0, savings)) }}
      </strong>
    </header>
    <div v-if="stats && stats.total_cost > 0 && savings !== null && savings >= 0" class="profile-savings-track" aria-hidden="true">
      <span :style="{ width: (100 - (discount ?? 0)) + '%' }" />
    </div>
    <dl class="profile-cost-comparison">
      <div>
        <dt>{{ t('profile.accountTotals.spent') }}</dt>
        <dd data-testid="profile-total-spent">{{ money(stats?.total_actual_cost) }}</dd>
      </div>
      <div class="profile-cost-standard">
        <dt>
          {{ t('profile.accountTotals.standard') }}
          <AntTooltip :title="t('profile.accountTotals.standardHint')" :trigger="['hover', 'focus']">
            <button type="button" class="profile-help-icon" :aria-label="t('profile.accountTotals.standardHint')"><InfoCircleOutlined /></button>
          </AntTooltip>
        </dt>
        <dd>{{ money(stats?.total_cost) }}</dd>
      </div>
    </dl>
    <p v-if="savings !== null && savings < -0.000001" class="profile-section-description">
      {{ t('profile.accountTotals.aboveStandard', { amount: money(-savings) }) }}
    </p>
  </section>
</template>
