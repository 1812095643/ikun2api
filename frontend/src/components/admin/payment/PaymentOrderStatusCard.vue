<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RouteLocationRaw } from 'vue-router'
import AntBadge from 'ant-design-vue/es/badge'
import AntTable from 'ant-design-vue/es/table'

const props = defineProps<{
  items: { status: string; count: number }[]
  orderLink: (status: string) => RouteLocationRaw
}>()
const { t, locale } = useI18n()
const total = computed(() => props.items.reduce((sum, item) => sum + item.count, 0))
const rows = computed(() => [...props.items].sort((a, b) => b.count - a.count || a.status.localeCompare(b.status)))
const columns = computed(() => [
  { title: t('payment.orders.status'), key: 'status', width: '48%' },
  { title: t('payment.admin.createdOrders'), key: 'count', align: 'right' as const },
  { title: t('payment.admin.statusShare'), key: 'share', align: 'right' as const },
])
const tones: Record<string, 'default' | 'error' | 'processing' | 'success' | 'warning'> = {
  COMPLETED: 'success', PAID: 'processing', RECHARGING: 'processing', PENDING: 'warning',
  REFUND_REQUESTED: 'warning', REFUNDING: 'processing', REFUND_PENDING: 'warning', FAILED: 'error', REFUND_FAILED: 'error',
}
</script>

<template>
  <AntTable class="payment-order-status-table" :columns="columns" :data-source="rows" row-key="status" size="small"
    :pagination="false" :locale="{ emptyText: t('payment.admin.noData') }">
    <template #bodyCell="{ column, record }">
      <RouterLink v-if="column.key === 'status'" :to="orderLink(record.status)" class="payment-status-link">
        <AntBadge :status="tones[record.status] ?? 'default'" />
        {{ t('payment.status.' + record.status.toLowerCase(), record.status) }}
      </RouterLink>
      <span v-else-if="column.key === 'count'">{{ record.count.toLocaleString(locale) }}</span>
      <span v-else-if="column.key === 'share'" class="payment-status-share">{{ (record.count / (total || 1) * 100).toFixed(1) }}%</span>
    </template>
  </AntTable>
</template>

<style scoped>
.payment-order-status-table { font-variant-numeric: tabular-nums; }
.payment-status-link { display: inline-flex; align-items: center; gap: 6px; color: var(--ikun-accent); overflow-wrap: anywhere; }
.payment-status-link:hover { text-decoration: underline; text-underline-offset: 3px; }
.payment-status-share { color: var(--ikun-muted); white-space: nowrap; }
</style>
