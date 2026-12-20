<script setup lang="ts">
import { computed } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { DollarOutlined, FileTextOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntTable from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import type { ColumnsType } from 'ant-design-vue/es/table'
import type { ReceivableAccount } from '@/api/admin/business'
import { formatDateTimeToMinute } from '@/utils/format'
import { receivableMoney, receivableUnits } from './receivableAmounts'

defineProps<{ items: ReceivableAccount[]; loading: boolean }>()
const emit = defineEmits<{ payment: [account: ReceivableAccount]; statement: [account: ReceivableAccount] }>()
const { t } = useI18n()
const compact = useMediaQuery('(max-width: 700px)')
const medium = useMediaQuery('(max-width: 1180px)')
const columns = computed<ColumnsType<ReceivableAccount>>(() => {
  const amounts = (keys: (keyof ReceivableAccount)[]) => keys.map(key => ({
    key, title: t(`business.${key}`), dataIndex: key, align: 'right' as const, width: 132,
  }))
  return [
    { key: 'user', title: t('business.user') },
    ...amounts(compact.value ? ['outstanding'] : medium.value ? ['outstanding', 'received', 'credited'] : ['outstanding', 'received', 'credited', 'balance']),
    ...(!compact.value && !medium.value ? [{ key: 'last_payment_at', title: t('business.lastPayment'), dataIndex: 'last_payment_at', width: 147 }] : []),
    { key: 'actions', title: t('business.actions'), align: 'center', width: compact.value ? 74 : 150, fixed: compact.value ? undefined : 'right' },
  ]
})
</script>

<template>
  <AntTable class="receivable-table" :columns="columns" :data-source="items" :loading="loading" :pagination="false"
    :scroll="{ x: compact ? '100%' : medium ? 720 : 990 }" :table-layout="compact ? 'fixed' : 'auto'"
    :row-key="(row: ReceivableAccount) => row.user_id" size="small">
    <template #bodyCell="{ column, record, text }">
      <div v-if="column.key === 'user'" class="receivable-user">
        <div class="receivable-user-title">
          <button type="button" class="receivable-user-link" :disabled="loading"
            @click="emit('statement', record as ReceivableAccount)">{{ record.username || record.email || `#${record.user_id}` }}</button>
          <AntTag v-if="record.is_downstream && !compact" color="blue">{{ t('business.downstream') }}</AntTag>
          <AntTag v-if="record.deleted">{{ t('business.deleted') }}</AntTag>
        </div>
        <div v-if="record.username && record.email && record.username !== record.email" class="receivable-email">{{ record.email }}</div>
      </div>
      <span v-else-if="column.key === 'actions'" class="receivable-row-actions">
        <AntButton v-if="(receivableUnits(record.outstanding) ?? 0n) > 0n" size="small" type="link" class="receivable-row-action"
          :disabled="loading" @click="emit('payment', record as ReceivableAccount)">
          <template #icon><DollarOutlined /></template>{{ t('business.payment') }}
        </AntButton>
        <AntButton v-if="!compact || (receivableUnits(record.outstanding) ?? 0n) <= 0n" size="small" type="text" class="receivable-row-action"
          :disabled="loading" @click="emit('statement', record as ReceivableAccount)">
          <template #icon><FileTextOutlined /></template>{{ t('business.ledgerDetailsShort') }}
        </AntButton>
      </span>
      <span v-else-if="column.key === 'last_payment_at'" class="receivable-date">{{ text ? formatDateTimeToMinute(text) : '—' }}</span>
      <span v-else class="receivable-money" :class="{ 'receivable-money-due': column.key === 'outstanding' && (receivableUnits(text) ?? 0n) > 0n }">
        {{ receivableMoney(text) }}
      </span>
    </template>
    <template #emptyText><slot name="empty" /></template>
  </AntTable>
</template>

<style scoped>
.receivable-user { min-width: 0; }
.receivable-user-title { display: flex; flex-wrap: wrap; align-items: baseline; gap: 3px 7px; }
.receivable-user-title :deep(.ant-tag) { margin: 0; }
.receivable-user-link { padding: 0; border: 0; background: none; color: var(--ikun-accent); overflow-wrap: anywhere; text-align: start; cursor: pointer; }
.receivable-user-link:is(:hover, :focus-visible) { text-decoration: underline; }
.receivable-user-link:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
.receivable-user-link:disabled { cursor: default; }
.receivable-email { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); line-height: 1.35; overflow-wrap: anywhere; }
.receivable-money, .receivable-date { white-space: nowrap; font-variant-numeric: tabular-nums; }
.receivable-money-due { color: var(--ikun-accent); font-weight: 600; }
.receivable-row-actions { display: inline-flex; align-items: center; gap: 4px; }
.receivable-row-action { display: inline-flex; flex-direction: column; align-items: center; justify-content: center; gap: 4px; height: auto; padding: 5px 7px; line-height: 1.1; }
.receivable-row-action :deep(.anticon) { display: inline-flex; align-items: center; justify-content: center; margin: 0; line-height: 1; }
.receivable-row-action :deep(.ant-btn-icon) { margin-inline-end: 0; }
@media (max-width: 700px) {
  .receivable-table :deep(.ant-table-cell) { padding-inline: 8px; }
  .receivable-money { white-space: normal; overflow-wrap: anywhere; }
}
</style>
