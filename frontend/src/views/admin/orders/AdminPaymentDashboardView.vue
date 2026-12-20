<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined, UnorderedListOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import AntTag from 'ant-design-vue/es/tag'
import { adminPaymentAPI } from '@/api/admin/payment'
import { extractApiErrorCode } from '@/utils/apiError'
import { getDateRangePresets } from '@/utils/dateInput'
import { isUsageCalendarDate, type UsageDateRangeValue } from '@/utils/usageDateRange'
import type { DashboardStats, OrderStatus, PaymentOrderDateScope } from '@/types/payment'
import AppLayout from '@/components/layout/AppLayout.vue'
import UsageDateRange from '@/components/usage/UsageDateRange.vue'
import OrderStatsCards from '@/components/admin/payment/OrderStatsCards.vue'
import DailyRevenueChart from '@/components/admin/payment/DailyRevenueChart.vue'
import PaymentMethodChart from '@/components/admin/payment/PaymentMethodChart.vue'
import PaymentOrderStatusCard from '@/components/admin/payment/PaymentOrderStatusCard.vue'
import PaymentHourlyChart from '@/components/admin/payment/PaymentHourlyChart.vue'
import TopUsersLeaderboard from '@/components/admin/payment/TopUsersLeaderboard.vue'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
const datePresets = getDateRangePresets(timezone)
const presets = datePresets.filter(item => ['today', '7days', '30days', 'thisMonth'].includes(item.value))
const presetOptions = computed(() => presets.map(item => ({ value: item.value, label: t(item.labelKey) })))
const initialRange = datePresets.find(item => item.value === '30days')!.getRange()
const range = computed<UsageDateRangeValue>(() => {
  const { start_date: start, end_date: end, preset } = route.query
  if (typeof start === 'string' && typeof end === 'string' && isUsageCalendarDate(start) && isUsageCalendarDate(end)) {
    return { startDate: start, endDate: end, preset: typeof preset === 'string' ? preset : null }
  }
  return { startDate: initialRange.start, endDate: initialRange.end, preset: '30days' }
})
const loading = shallowRef(false)
const error = shallowRef('')
const stats = shallowRef<DashboardStats>()
let controller: AbortController | undefined

const attentionStatuses = [
  { status: 'REFUND_REQUESTED', label: 'reviewRefunds', color: 'orange' },
  { status: 'REFUND_FAILED', label: 'retryRefunds', color: 'red' },
  { status: 'FAILED', label: 'retryFulfillment', color: 'red' },
  { status: 'REFUND_PENDING', label: 'checkRefunds', color: 'blue' },
] as const satisfies readonly { status: OrderStatus; label: string; color: string }[]
const attentionItems = computed(() => attentionStatuses.flatMap(item => {
  const count = stats.value?.attention_orders?.[item.status] ?? 0
  return count > 0 ? [{ ...item, count }] : []
}))

function selectPreset(value: string | number) {
  const preset = presets.find(item => item.value === value)
  if (!preset) return
  const { start, end } = preset.getRange()
  applyRange({ startDate: start, endDate: end, preset: preset.value })
}

function applyRange(next: UsageDateRangeValue) {
  // 订单下钻后返回时，继续使用刚才查看的报表范围。
  void router.replace({ query: { ...route.query, start_date: next.startDate, end_date: next.endDate, preset: next.preset ?? undefined } })
}

function ordersLink(filters: LocationQueryRaw = {}, scope?: PaymentOrderDateScope) {
  return {
    name: 'AdminOrders',
    query: {
      ...(scope ? {
        date_scope: scope, start_date: range.value.startDate, end_date: range.value.endDate, timezone,
      } : {}),
      ...filters,
    },
  }
}

async function loadDashboard() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  loading.value = true
  error.value = ''
  try {
    const response = await adminPaymentAPI.getDashboard({
      start_date: range.value.startDate, end_date: range.value.endDate, timezone,
    }, { signal: request.signal })
    if (!request.signal.aborted) stats.value = response.data
  } catch (err) {
    if (request.signal.aborted) return
    stats.value = undefined
    const code = extractApiErrorCode(err)
    error.value = code === 'INVALID_DATE_RANGE' ? t('payment.admin.dashboardRangeLimit') : t('payment.admin.dashboardUnavailable')
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

watch([() => range.value.startDate, () => range.value.endDate], () => {
  stats.value = undefined
  void loadDashboard()
}, { immediate: true })
onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <AppLayout>
    <div class="payment-overview" :aria-busy="loading">
      <div class="payment-overview-toolbar">
        <div class="payment-overview-dates">
          <AntSegmented :value="range.preset ?? ''" :options="presetOptions"
            :aria-label="t('dates.selectDateRange')" @change="selectPreset" />
          <UsageDateRange :start-date="range.startDate" :end-date="range.endDate" date-only @change="applyRange" />
        </div>
        <div class="payment-overview-actions">
          <AntButton :loading="loading" @click="loadDashboard">
            <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
          </AntButton>
          <RouterLink v-slot="{ href, navigate }" :to="ordersLink()" custom>
            <AntButton type="primary" :href="href" @click="navigate">
              <template #icon><UnorderedListOutlined aria-hidden="true" /></template>{{ t('nav.orderManagement') }}
            </AntButton>
          </RouterLink>
        </div>
      </div>

      <AntAlert v-if="error" type="error" show-icon :message="error" />
      <AntCard v-else-if="loading && !stats">
        <AntSkeleton active :paragraph="{ rows: 5 }" />
      </AntCard>

      <template v-if="stats">
        <OrderStatsCards :stats="stats" />
        <div class="payment-overview-workbench">
          <AntCard class="payment-overview-attention" size="small" :title="t('payment.admin.attentionTitle')">
            <template #extra><span class="payment-scope-note">{{ t('payment.admin.attentionScope') }}</span></template>
            <div v-if="attentionItems.length" class="payment-attention-list">
              <RouterLink v-for="item in attentionItems" :key="item.status" class="payment-attention-link"
                :to="ordersLink({ status: item.status, date_scope: item.status === 'FAILED' ? 'paid' : undefined })">
                <span>{{ t('payment.admin.' + item.label) }}</span>
                <AntTag :color="item.color">{{ item.count.toLocaleString(locale) }}</AntTag>
              </RouterLink>
            </div>
            <AntEmpty v-else class="payment-attention-empty" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
              :description="t(stats.attention_orders ? 'payment.admin.attentionEmpty' : 'payment.admin.attentionUnavailable')" />
          </AntCard>
          <DailyRevenueChart class="payment-overview-trend" :data="stats.daily_series || []" />
        </div>

        <div class="payment-overview-analysis">
          <AntCard class="payment-analysis-card" size="small">
            <template #title><h2 class="payment-analysis-title">{{ t('payment.admin.paymentDistribution') }}</h2></template>
            <PaymentMethodChart :methods="stats.payment_methods || []"
              :order-link="type => ordersLink({ payment_type: type }, 'paid')" />
          </AntCard>
          <AntCard class="payment-analysis-card" size="small">
            <template #title><h2 class="payment-analysis-title">{{ t('payment.admin.orderTypeDistribution') }}</h2></template>
            <PaymentMethodChart :methods="stats.order_types || []" kind="order"
              :order-link="type => ordersLink({ order_type: type }, 'paid')" />
          </AntCard>
          <AntCard class="payment-analysis-card" size="small">
            <template #title><h2 class="payment-analysis-title">{{ t('payment.admin.orderStatusDistribution') }}</h2></template>
            <PaymentOrderStatusCard :items="stats.order_statuses || []"
              :order-link="status => ordersLink({ status }, 'created')" />
          </AntCard>
          <AntCard class="payment-analysis-card" size="small">
            <template #title><h2 class="payment-analysis-title">{{ t('payment.admin.hourlyPayments') }}</h2></template>
            <PaymentHourlyChart :data="stats.hourly_series || []" :timezone="timezone" />
          </AntCard>
          <AntCard class="payment-analysis-card payment-analysis-rank" size="small">
            <template #title><h2 class="payment-analysis-title">{{ t('payment.admin.topUsers') }}</h2></template>
            <TopUsersLeaderboard :users="stats.top_users || {}"
              :order-link="userId => ordersLink({ user_id: String(userId) }, 'paid')" />
          </AntCard>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<style scoped>
.payment-overview {
  --payment-overview-heading: var(--ikun-nav-font-size, var(--ikun-text-sm));
  --payment-overview-body: var(--ikun-text-xs);
  display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; gap: 14px;
  container-type: inline-size; font-size: var(--payment-overview-body);
}
.payment-overview > * { min-width: 0; }
.payment-overview :deep(:is(.ant-card, .ant-btn, .ant-segmented, .ant-select, .ant-table, .ant-alert-message, .ant-empty-description)) {
  font-size: var(--payment-overview-body);
}
.payment-overview :deep(.ant-card-head-title), .payment-analysis-title { font-size: var(--payment-overview-heading); }
.payment-overview :deep(.payment-amount-unit) {
  color: var(--ikun-muted); font-size: var(--ikun-text-badge); white-space: nowrap;
}
.payment-overview-toolbar, .payment-overview-dates, .payment-overview-actions { display: flex; min-width: 0; align-items: center; flex-wrap: wrap; gap: 8px; }
.payment-overview-toolbar { justify-content: space-between; }
.payment-overview-actions .ant-btn, .payment-overview-dates :deep(.ant-btn) {
  display: inline-flex; align-items: center; justify-content: center; gap: 6px; white-space: nowrap;
}
.payment-overview-toolbar :deep(.ant-btn .anticon) { display: inline-flex; align-items: center; line-height: 1; }
.payment-overview-toolbar :deep(.ant-btn > .anticon + span) { margin-inline-start: 0; }
.payment-overview-dates .ant-segmented { max-width: 100%; overflow-x: auto; }
.payment-overview-workbench { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; gap: 14px; }
.payment-overview-workbench > * { min-width: 0; }
.payment-overview-attention { align-self: start; }
.payment-scope-note { color: var(--ikun-muted); font-size: var(--ikun-text-caption); }
.payment-attention-list { display: grid; }
.payment-attention-link { display: flex; min-height: 42px; align-items: center; justify-content: space-between; gap: 8px; color: var(--ikun-accent); }
.payment-attention-link + .payment-attention-link { border-block-start: 1px solid var(--ikun-line); }
.payment-attention-link:hover span:first-child { text-decoration: underline; text-underline-offset: 3px; }
.payment-attention-link .ant-tag { flex: none; margin-inline-end: 0; font-variant-numeric: tabular-nums; }
.payment-attention-empty { margin-block: 14px; }
.payment-overview-analysis { display: grid; grid-template-columns: minmax(0, 1fr); gap: 14px; }
.payment-analysis-card { min-width: 0; container-type: inline-size; }
.payment-analysis-title { margin: 0; line-height: inherit; }
.payment-overview :deep(.ant-empty-description) { color: var(--ikun-muted); }
@container (min-width: 760px) {
  .payment-overview-workbench { grid-template-columns: minmax(0, 1fr) minmax(235px, 29%); align-items: start; }
  .payment-overview-attention { grid-column: 2; grid-row: 1; }
  .payment-overview-trend { grid-column: 1; grid-row: 1; }
}
@container (min-width: 880px) {
  .payment-overview-analysis { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .payment-analysis-rank { grid-column: 1 / -1; }
}
</style>
