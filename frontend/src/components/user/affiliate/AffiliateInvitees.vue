<script setup lang="ts">
import { computed, useId } from 'vue'
import { ReloadOutlined, TeamOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import { useI18n } from 'vue-i18n'
import AntEmpty from 'ant-design-vue/es/empty'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import type { AffiliateInvitee } from '@/types'
import { formatCurrency, formatDateTime } from '@/utils/format'

const props = defineProps<{ invitees: readonly AffiliateInvitee[]; refreshing: boolean; transferring: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const titleId = useId()
const columns = computed<Column[]>(() => [
  { key: 'email', label: t('affiliate.invitees.columns.email'), formatter: value => value || '—' },
  { key: 'username', label: t('affiliate.invitees.columns.username'), formatter: value => value || '—' },
  ...(props.invitees.some(invitee => invitee.first_recharge_state) ? [{
    key: 'first_recharge_state', label: t('affiliate.firstRecharge.status'),
    formatter: (value?: string) => value ? t('affiliate.firstRecharge.states.' + value) : '—',
  }] : []),
  { key: 'total_rebate', label: t('affiliate.invitees.columns.rebate'), align: 'right', formatter: formatCurrencyValue },
  { key: 'created_at', label: t('affiliate.invitees.columns.joinedAt'), align: 'right', formatter: value => formatDateTime(value) || '—' },
])

function formatCurrencyValue(value: number | null | undefined): string {
  return formatCurrency(value)
}
</script>

<template>
  <section class="affiliate-surface affiliate-invitees" :aria-labelledby="titleId">
    <header class="affiliate-section-head">
      <h2 :id="titleId">{{ t('affiliate.invitees.title') }}</h2>
      <AntButton size="small" type="text" class="affiliate-refresh" :loading="refreshing" :disabled="transferring"
        :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="emit('refresh')">
        <template #icon><ReloadOutlined aria-hidden="true" /></template>
      </AntButton>
    </header>
    <DataTable v-if="invitees.length" class="affiliate-table" :columns="columns" :data="invitees"
      row-key="user_id" fluid :sticky-first-column="false" />
    <AntEmpty v-else class="affiliate-invitees-empty" :description="t('affiliate.invitees.empty')">
      <template #image><TeamOutlined aria-hidden="true" /></template>
    </AntEmpty>
  </section>
</template>

<style scoped>
.affiliate-refresh.ant-btn { display: inline-grid; width: 28px; height: 28px; place-items: center; color: var(--ikun-muted); }
.affiliate-refresh.ant-btn:not(:disabled):is(:hover, :focus-visible) { color: var(--ikun-accent); }
.affiliate-invitees-empty {
  margin: 0 var(--affiliate-panel-padding) var(--affiliate-panel-padding);
  padding: 16px;
  border: 1px solid var(--affiliate-guide-border);
  border-radius: 6px;
  background: var(--affiliate-guide-bg);
  color: var(--ikun-muted);
}
.affiliate-invitees-empty :deep(.ant-empty-image) {
  display: grid;
  width: 32px;
  height: 32px;
  place-items: center;
  margin: 0 auto 8px;
  border-radius: 6px;
  background: color-mix(in srgb, var(--ikun-accent) 8%, var(--ikun-panel));
  color: var(--ikun-accent);
  font-size: 16px;
}
.affiliate-invitees-empty :deep(.ant-empty-description) { color: var(--ikun-muted); }
.affiliate-table { margin: 0 var(--affiliate-panel-padding) var(--affiliate-panel-padding); border-radius: 6px; }
.affiliate-table :deep([data-field="total_rebate"]),
.affiliate-table :deep(td:nth-last-child(-n + 2)) { font-variant-numeric: tabular-nums; }
</style>
