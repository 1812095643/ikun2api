<template>
  <div class="usage-breakdown">
    <div v-if="loading" class="usage-breakdown-placeholder" role="status" :aria-label="t('common.loading')">
      <AntSpin size="small" />
    </div>
    <div v-else-if="items.length === 0" class="usage-breakdown-placeholder">
      {{ t('admin.dashboard.noDataAvailable') }}
    </div>
    <table v-else class="usage-breakdown-table" :aria-label="t('usage.tabs.ranking')">
      <colgroup>
        <col />
        <col class="usage-breakdown-requests" />
        <col class="usage-breakdown-tokens" />
        <col class="usage-breakdown-actual" />
        <col v-if="showAccountCost" class="usage-breakdown-account" />
        <col class="usage-breakdown-standard" />
      </colgroup>
      <tbody>
        <tr
          v-for="user in items"
          :key="user.user_id"
        >
          <td class="usage-breakdown-user text-gray-600 dark:text-gray-300" :title="user.email">
            {{ user.email || `User #${user.user_id}` }}
          </td>
          <td class="py-1 text-right text-gray-500 dark:text-gray-400">
            {{ user.requests.toLocaleString() }}
          </td>
          <td class="py-1 text-right text-gray-500 dark:text-gray-400">
            {{ formatTokens(user.total_tokens) }}
          </td>
          <td class="py-1 text-right text-green-600 dark:text-green-400">
            ${{ formatCost(user.actual_cost) }}
          </td>
          <td v-if="showAccountCost" class="py-1 text-right text-orange-500 dark:text-orange-400">
            ${{ formatCost(user.account_cost) }}
          </td>
          <td class="py-1 pr-1 text-right text-gray-400 dark:text-gray-500">
            ${{ formatCost(user.cost) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntSpin from 'ant-design-vue/es/spin'
import type { UserBreakdownItem } from '@/types'

const { t } = useI18n()

withDefaults(defineProps<{
  items: UserBreakdownItem[]
  loading?: boolean
  showAccountCost?: boolean
}>(), {
  loading: false,
  showAccountCost: true,
})

const formatTokens = (value: number): string => {
  if (value >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(2)}B`
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`
  if (value >= 1_000) return `${(value / 1_000).toFixed(2)}K`
  return value.toLocaleString()
}

const formatCost = (value: number | undefined | null): string => {
  if (value == null) return '0.0000'
  if (value >= 1000) return (value / 1000).toFixed(2) + 'K'
  if (value >= 1) return value.toFixed(2)
  if (value >= 0.01) return value.toFixed(3)
  return value.toFixed(4)
}
</script>

<style scoped>
.usage-breakdown-placeholder { padding: 8px; color: var(--ikun-muted); text-align: center; font-size: 12px; }
.usage-breakdown-table { width: 100%; border-collapse: collapse; font-size: 12px; font-variant-numeric: tabular-nums; }
.usage-breakdown-table td { padding: 5px 6px; line-height: 17px; white-space: nowrap; }
.usage-breakdown-table tr + tr { border-block-start: 1px solid var(--ikun-line, #8882); }
.usage-breakdown-user { max-width: 140px; overflow: hidden; text-overflow: ellipsis; }
.usage-breakdown-requests { width: var(--usage-metric-requests, auto); }
.usage-breakdown-tokens { width: var(--usage-metric-tokens, auto); }
.usage-breakdown-actual { width: var(--usage-metric-actual, auto); }
.usage-breakdown-account { width: var(--usage-metric-account, auto); }
.usage-breakdown-standard { width: var(--usage-metric-standard, auto); }
</style>
