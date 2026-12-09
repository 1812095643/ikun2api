<script setup lang="ts">
import { computed, onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { GiftOutlined, ReloadOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSpin from 'ant-design-vue/es/spin'
import DataTable from '@/components/common/DataTable.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { redeemAPI, type RedeemHistoryItem } from '@/api'
import type { Column } from '@/components/common/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatCurrency, formatDateTime } from '@/utils/format'
import '@/styles/billing-page.css'

const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const subscriptionStore = useSubscriptionStore()
const codeInputId = useId()
const user = computed(() => authStore.user)
const redeemCode = ref('')
const submitting = ref(false)
const redeemResult = ref<{
  message: string
  type: string
  value: number
  new_balance?: number
  new_concurrency?: number
  group_name?: string
  subscription_name?: string
  validity_days?: number
} | null>(null)
const errorMessage = ref('')
const history = ref<RedeemHistoryItem[]>([])
const loadingHistory = ref(false)
const historyPage = ref(1)
const historyPageSize = ref(20)
const historyTotal = ref(0)
let historyRequest = 0
let loadedHistoryPageSize = 20

const columns = computed<Column[]>(() => [
  { key: 'change', label: t('redeem.recentActivity') },
  { key: 'used_at', label: t('redeem.date'), width: 190 },
  { key: 'value', label: t('redeem.change'), width: 190, align: 'right' },
])

function isBalanceType(type: string) {
  return type === 'balance' || type === 'admin_balance'
}

function isSubscriptionType(type: string) {
  return type === 'subscription'
}

function isAdminAdjustment(type: string) {
  return type === 'admin_balance' || type === 'admin_concurrency'
}

function getHistoryItemTitle(item: RedeemHistoryItem) {
  if (item.type === 'balance') return t('redeem.balanceAddedRedeem')
  if (item.type === 'admin_balance') return item.value >= 0 ? t('redeem.balanceAddedAdmin') : t('redeem.balanceDeductedAdmin')
  if (item.type === 'concurrency') return t('redeem.concurrencyAddedRedeem')
  if (item.type === 'admin_concurrency') return item.value >= 0 ? t('redeem.concurrencyAddedAdmin') : t('redeem.concurrencyReducedAdmin')
  if (isSubscriptionType(item.type)) return t('redeem.subscriptionAssigned')
  return t('common.unknown')
}

function formatHistoryValue(item: RedeemHistoryItem) {
  if (isBalanceType(item.type)) {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}${formatCurrency(item.value, 'USD')}`
  }
  if (isSubscriptionType(item.type)) {
    const days = item.validity_days || Math.round(item.value)
    const groupName = item.subscription_name || item.group?.name || ''
    return groupName ? `${days}${t('redeem.days')} · ${groupName}` : `${days}${t('redeem.days')}`
  }
  const sign = item.value >= 0 ? '+' : ''
  return `${sign}${item.value} ${t('redeem.requests')}`
}

async function fetchHistory(page = 1, pageSize = historyPageSize.value) {
  const request = ++historyRequest
  loadingHistory.value = true
  try {
    const result = await redeemAPI.getHistory(page, pageSize)
    if (request !== historyRequest) return
    history.value = result.items
    historyTotal.value = result.total
    historyPage.value = page
    historyPageSize.value = pageSize
    loadedHistoryPageSize = pageSize
  } catch (error) {
    if (request !== historyRequest) return
    historyPageSize.value = loadedHistoryPageSize
    appStore.showError(t('redeem.historyLoadFailed'))
    console.error('Failed to fetch redemption history:', error)
  } finally {
    if (request === historyRequest) loadingHistory.value = false
  }
}

async function handleRedeem() {
  const code = redeemCode.value.trim()
  if (!code || submitting.value) return

  submitting.value = true
  errorMessage.value = ''
  redeemResult.value = null
  try {
    const result = await redeemAPI.redeem(code)
    redeemResult.value = result
    redeemCode.value = ''

    try {
      await authStore.refreshUser()
    } catch (error) {
      console.error('Failed to refresh user after redeem:', error)
      appStore.showWarning(t('redeem.userRefreshFailed'))
    }

    if (result.type === 'subscription') {
      try {
        await subscriptionStore.fetchActiveSubscriptions(true)
      } catch (error) {
        console.error('Failed to refresh subscriptions after redeem:', error)
        appStore.showWarning(t('redeem.subscriptionRefreshFailed'))
      }
    }

    await fetchHistory(1)
    appStore.showSuccess(t('redeem.codeRedeemSuccess'))
  } catch (error) {
    errorMessage.value = extractApiErrorMessage(error, t('redeem.failedToRedeem'))
  } finally {
    submitting.value = false
  }
}

onMounted(() => void fetchHistory())
</script>

<template>
  <AppLayout>
    <div class="ikun-billing-page">
      <div class="ikun-redeem-grid">
        <section class="billing-surface ikun-redeem-form" :aria-label="t('redeem.title')">
          <div class="ikun-redeem-account">
            <span class="ikun-redeem-account-icon"><WalletOutlined aria-hidden="true" /></span>
            <div class="ikun-redeem-account-balance">
              <span>{{ t('redeem.currentBalance') }}</span>
              <strong>{{ formatCurrency(user?.balance ?? 0, 'USD') }}</strong>
            </div>
            <div class="ikun-redeem-concurrency">
              <span>{{ t('redeem.concurrency') }}</span>
              <strong>{{ user?.concurrency ?? 0 }}</strong>
            </div>
          </div>

          <form class="ikun-redeem-code-form" @submit.prevent="handleRedeem">
            <label :for="codeInputId">{{ t('redeem.redeemCodeLabel') }}</label>
            <div class="ikun-redeem-input-row">
              <AntInput :id="codeInputId" v-model:value="redeemCode" autocomplete="off"
                :placeholder="t('redeem.redeemCodePlaceholder')" :disabled="submitting">
                <template #prefix><GiftOutlined aria-hidden="true" /></template>
              </AntInput>
              <AntButton type="primary" html-type="submit" :disabled="!redeemCode.trim()"
                :loading="submitting">
                {{ submitting ? t('redeem.redeeming') : t('redeem.redeemButton') }}
              </AntButton>
            </div>
            <span class="ikun-redeem-hint">{{ t('redeem.redeemCodeHint') }}</span>
          </form>

          <AntAlert v-if="errorMessage" type="error" show-icon :message="errorMessage" />
          <AntAlert v-if="redeemResult" type="success" show-icon>
            <template #message>{{ t('redeem.redeemSuccess') }}</template>
            <template #description>
              <div class="ikun-redeem-result">
                <span>{{ redeemResult.message }}</span>
                <strong v-if="redeemResult.type === 'balance'">{{ t('redeem.added') }} {{ formatCurrency(redeemResult.value, 'USD') }}</strong>
                <strong v-else-if="redeemResult.type === 'concurrency'">{{ t('redeem.added') }} {{ redeemResult.value }} {{ t('redeem.concurrentRequests') }}</strong>
                <strong v-else-if="redeemResult.type === 'subscription'">
                  {{ t('redeem.subscriptionAssigned') }}<span v-if="redeemResult.subscription_name"> · {{ redeemResult.subscription_name }}</span>
                  <span v-if="redeemResult.validity_days"> · {{ t('redeem.subscriptionDays', { days: redeemResult.validity_days }) }}</span>
                </strong>
                <span v-if="redeemResult.new_balance !== undefined">{{ t('redeem.newBalance') }} {{ formatCurrency(redeemResult.new_balance, 'USD') }}</span>
                <span v-if="redeemResult.new_concurrency !== undefined">{{ t('redeem.newConcurrency') }} {{ redeemResult.new_concurrency }} {{ t('redeem.requests') }}</span>
                <span v-if="redeemResult.subscription_name">{{ t('redeem.subscriptionRedeemHint') }}</span>
              </div>
            </template>
          </AntAlert>
        </section>

        <section class="billing-surface ikun-redeem-history" :aria-label="t('redeem.recentActivity')">
          <header class="ikun-redeem-history-heading">
            <h2>{{ t('redeem.recentActivity') }}</h2>
            <div class="ikun-redeem-history-actions">
              <span>{{ historyTotal }} {{ t('pagination.results') }}</span>
              <AntButton :aria-label="t('common.refresh')" :loading="loadingHistory" @click="fetchHistory(historyPage)">
                <template #icon><ReloadOutlined /></template>
              </AntButton>
            </div>
          </header>
          <AntSpin :spinning="loadingHistory">
            <DataTable class="ikun-redeem-table" :columns="columns" :data="history" row-key="id" fluid
              :sticky-first-column="false" :sticky-actions-column="false" :virtualize-threshold="100">
              <template #cell-change="{ row }">
                <div class="ikun-redeem-history-title">
                  <strong>{{ getHistoryItemTitle(row) }}</strong>
                  <span v-if="!isAdminAdjustment(row.type)" class="ikun-redeem-code">{{ row.code.slice(0, 8) }}…</span>
                  <span v-if="row.notes" class="ikun-redeem-note" :title="row.notes">{{ row.notes }}</span>
                </div>
              </template>
              <template #cell-used_at="{ row }">{{ formatDateTime(row.used_at || row.created_at) }}</template>
              <template #cell-value="{ row }">
                <strong class="ikun-redeem-value" :class="{ 'is-negative': row.value < 0, 'is-subscription': isSubscriptionType(row.type) }">
                  {{ formatHistoryValue(row) }}
                </strong>
              </template>
              <template #mobile-row="{ row }">
                <div class="ikun-redeem-mobile-row">
                  <div class="ikun-redeem-history-title">
                    <strong>{{ getHistoryItemTitle(row) }}</strong>
                    <span v-if="row.notes" class="ikun-redeem-note" :title="row.notes">{{ row.notes }}</span>
                    <span v-else-if="!isAdminAdjustment(row.type)" class="ikun-redeem-code">{{ row.code.slice(0, 8) }}…</span>
                  </div>
                  <strong class="ikun-redeem-value" :class="{ 'is-negative': row.value < 0, 'is-subscription': isSubscriptionType(row.type) }">{{ formatHistoryValue(row) }}</strong>
                  <time :datetime="row.used_at || row.created_at">{{ formatDateTime(row.used_at || row.created_at) }}</time>
                </div>
              </template>
              <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('redeem.historyWillAppear')" /></template>
            </DataTable>
          </AntSpin>
          <footer v-if="historyTotal > 20" class="ikun-redeem-pagination">
            <AntPagination :current="historyPage" :page-size="historyPageSize" :total="historyTotal"
              :show-size-changer="true" :page-size-options="['20', '50', '100']" size="small"
              :show-total="total => `${t('common.total')}: ${total}`" @change="fetchHistory" />
          </footer>
        </section>
      </div>
    </div>
  </AppLayout>
</template>

<style scoped>
.ikun-redeem-grid { display: grid; min-width: 0; grid-template-columns: minmax(265px, .72fr) minmax(0, 1.6fr); align-items: start; gap: 14px; }
.ikun-redeem-form { display: grid; min-width: 0; gap: 18px; padding: clamp(14px, 2vw, 20px); }
.ikun-redeem-account { display: flex; min-width: 0; align-items: center; gap: 12px; padding-block-end: 14px; border-block-end: 1px solid var(--ikun-line); }
.ikun-redeem-account-icon { display: grid; flex: none; width: 38px; height: 38px; place-items: center; border-radius: 8px; background: var(--ikun-balance-bg); color: var(--ikun-balance-text); font-size: 17px; }
.ikun-redeem-account-balance, .ikun-redeem-concurrency { display: grid; min-width: 0; gap: 3px; }
.ikun-redeem-account-balance { flex: 1; }
.ikun-redeem-account-balance span, .ikun-redeem-concurrency span { color: var(--ikun-muted); font-size: 12px; }
.ikun-redeem-account-balance strong { color: var(--ikun-balance-text); font-size: 20px; font-weight: 500; font-variant-numeric: tabular-nums; }
.ikun-redeem-concurrency { padding-inline-start: 14px; border-inline-start: 1px solid var(--ikun-line); text-align: end; }
.ikun-redeem-concurrency strong { font-size: 16px; font-weight: 500; font-variant-numeric: tabular-nums; }
.ikun-redeem-code-form { display: grid; gap: 8px; }
.ikun-redeem-code-form > label { font-size: 13px; font-weight: 500; }
.ikun-redeem-input-row { display: flex; min-width: 0; gap: 8px; }
.ikun-redeem-input-row :deep(.ant-input-affix-wrapper) { min-width: 0; flex: 1; }
.ikun-redeem-input-row :deep(.ant-input-prefix) { margin-inline-end: 8px; color: var(--ikun-muted); }
.ikun-redeem-input-row :deep(.ant-btn) { flex: none; min-width: 82px; }
.ikun-redeem-hint { color: var(--ikun-muted); font-size: 11px; }
.ikun-redeem-result { display: grid; gap: 4px; }
.ikun-redeem-history { min-width: 0; overflow: hidden; }
.ikun-redeem-history-heading { display: flex; min-height: 56px; align-items: center; justify-content: space-between; gap: 12px; padding: 9px 14px; border-block-end: 1px solid var(--ikun-line); }
.ikun-redeem-history-heading h2 { margin: 0; font-size: 14px; font-weight: 500; }
.ikun-redeem-history-actions { display: flex; align-items: center; gap: 10px; color: var(--ikun-muted); font-size: 12px; }
.ikun-redeem-table { min-width: 0; }
.ikun-redeem-history-title { display: grid; min-width: 0; gap: 2px; }
.ikun-redeem-history-title strong { font-weight: 500; }
.ikun-redeem-code, .ikun-redeem-note { overflow: hidden; color: var(--ikun-muted); font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
.ikun-redeem-value { color: var(--ikun-balance-text); font-variant-numeric: tabular-nums; font-weight: 500; overflow-wrap: anywhere; }
.ikun-redeem-value.is-negative { color: #cf1322; }
:global(.dark .ikun-redeem-value.is-negative) { color: #ff7875; }
.ikun-redeem-value.is-subscription { color: var(--ikun-accent); }
.ikun-redeem-pagination { display: flex; justify-content: flex-end; padding: 10px 14px; border-block-start: 1px solid var(--ikun-line); }
.ikun-redeem-pagination :deep(.ant-pagination) { display: flex; flex-wrap: wrap; justify-content: flex-end; }
.ikun-redeem-mobile-row { display: grid; grid-template-columns: minmax(0, 1fr) fit-content(50%); align-items: center; gap: 8px 12px; }
.ikun-redeem-mobile-row time { grid-column: 1 / -1; color: var(--ikun-muted); font-size: 11px; }
@media (max-width: 920px) { .ikun-redeem-grid { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 520px) {
  .ikun-redeem-input-row { align-items: stretch; flex-direction: column; }
  .ikun-redeem-input-row :deep(.ant-btn) { width: 100%; }
  .ikun-redeem-pagination { justify-content: center; padding-inline: 8px; }
}
</style>
