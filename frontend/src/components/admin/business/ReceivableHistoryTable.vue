<script setup lang="ts">
import { computed } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntTable from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import type { ColumnsType } from 'ant-design-vue/es/table'
import type { ReceivableEntry } from '@/api/admin/business'
import { formatDateTimeToMinute } from '@/utils/format'
import { receivableMoney } from './receivableAmounts'

defineProps<{ items: ReceivableEntry[]; total: number; page: number; loading: boolean }>()
const emit = defineEmits<{ page: [number: number] }>()
const { t } = useI18n()
const compact = useMediaQuery('(max-width: 700px)')
const columns = computed<ColumnsType<ReceivableEntry>>(() => [{ key: 'entry', title: t('business.date'), width: compact.value ? undefined : 180 },
  { key: 'amount', title: t('business.ledgerChange'), dataIndex: 'amount', align: 'right', width: compact.value ? 119 : 145 },
  ...(!compact.value ? [{ key: 'details', title: t('business.notes') }] : []),
])
</script>

<template>
  <div class="ledger-history">
    <AntTable :columns="columns" :data-source="items" :loading="loading" :pagination="false" row-key="id" size="small">
      <template #bodyCell="{ column, record }">
        <div v-if="column.key === 'entry'" class="ledger-history-primary">
          <div class="ledger-history-date">{{ formatDateTimeToMinute(record.occurred_at) }}</div>
          <AntTag :color="record.kind === 'payment' ? 'success' : record.kind === 'manual_credit' ? 'gold' : 'blue'">
            {{ t(`business.${record.kind}`) }}
          </AntTag>
          <div v-if="compact" class="ledger-history-details">
            <span v-if="record.payment_method || record.actor_name">{{ [record.payment_method, record.actor_name].filter(Boolean).join(' · ') }}</span>
            <span v-if="record.notes" class="ledger-history-note">{{ record.notes }}</span>
          </div>
        </div>
        <div v-else-if="column.key === 'amount'" class="ledger-history-primary ledger-history-money">
          <div :class="{ 'ledger-history-collected': record.kind === 'payment' }">
            {{ record.kind === 'payment' ? '−' : '+' }}{{ receivableMoney(record.amount) }}
          </div>
          <small>{{ t('business.ledgerAfterShort') }} {{ receivableMoney(record.outstanding_after) }}</small>
        </div>
        <div v-else class="ledger-history-details">
          <span v-if="record.notes" class="ledger-history-note">{{ record.notes }}</span>
          <span v-if="record.payment_method || record.actor_name" class="ledger-history-meta">
            {{ [record.payment_method, record.actor_name].filter(Boolean).join(' · ') }}
          </span>
          <span v-if="!(record.notes || record.payment_method || record.actor_name)" class="ledger-history-meta">—</span>
        </div>
      </template>
      <template #emptyText><AntEmpty :description="t('business.emptyDebt')" /></template>
    </AntTable>
    <AntPagination v-if="total > 30" class="ledger-history-pagination" :current="page" :page-size="30" :total="total"
      :disabled="loading" :show-size-changer="false" size="small" @change="emit('page', $event)" />
  </div>
</template>

<style scoped>
.ledger-history { border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); overflow: hidden; }
.ledger-history :deep(.ant-table-cell) { vertical-align: top; }
.ledger-history-primary, .ledger-history-details { display: grid; justify-items: start; gap: 4px; min-width: 0; overflow-wrap: anywhere; }
.ledger-history-money { justify-items: end; font-variant-numeric: tabular-nums; }
.ledger-history-primary :deep(.ant-tag) { margin: 0; }
.ledger-history-money small, .ledger-history-meta { color: var(--ikun-muted); }
.ledger-history-collected { color: var(--ant-color-success, #37813d); }
.ledger-history-note { white-space: pre-wrap; }
.ledger-history-pagination { display: flex; justify-content: flex-end; padding: 10px 12px; }
@media (max-width: 700px) {
  .ledger-history :deep(.ant-table-cell) { padding-inline: 8px; }
  .ledger-history-details { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); }
}
</style>
