<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntTable from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from './BusinessDrawer.vue'
import Pagination from '@/components/usage/UsagePagination.vue'
import BusinessError from './BusinessError.vue'
import {
  businessAPI,
  type ReceivableAccount,
  type ReceivableHistory
} from '@/api/admin/business'
import { businessMoney } from '@/utils/business'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { formatDateTime } from '@/utils/format'
const props = defineProps<{ user: ReceivableAccount | null }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const page = ref(1)
const { data, loading, error, load, clear } =
  useBusinessRequest<ReceivableHistory>()
function reload() {
  if (props.user)
    void load((signal) =>
      businessAPI.history(props.user!.user_id, page.value, signal)
    )
}
watch(
  () => props.user,
  (user) => {
    clear()
    page.value = 1
    if (user) reload()
  },
  { immediate: true }
)
watch(page, reload)
const columns = computed(() => [
  ['date', 'occurred_at'], ['mark', 'kind'], ['amount', 'amount'], ['balanceAfter', 'outstanding_after'],
  ['method', 'payment_method'], ['operator', 'actor_name'], ['notes', 'notes']
].map(([key, dataIndex]) => ({ key, dataIndex, title: t(`business.${key}`) })))
</script>
<template>
  <BusinessDrawer :open="!!user" :title="`${t('business.statement')} · ${user?.email || ''}`" :width="1000" @close="$emit('close')">
    <BusinessError v-if="error" :message="error" @retry="reload" />
    <template v-else>
      <dl v-if="data" class="totals">
        <div v-for="key in ['outstanding', 'credited', 'received'] as const" :key="key">
          <dt>{{ t(`business.${key}`) }}</dt>
          <dd>{{ businessMoney(data.account[key]) }}</dd>
        </div>
      </dl>
      <AntTable :columns="columns" :data-source="data?.items || []" :loading="loading" :pagination="false"
        row-key="id" :scroll="{ x: 820 }" size="middle">
        <template #bodyCell="{ column, record, text }">
          <span v-if="column.key === 'date'">{{ formatDateTime(text) }}</span>
          <AntTag v-else-if="column.key === 'mark'" :color="text === 'payment' ? 'success' : 'warning'">{{ t(`business.${text}`) }}</AntTag>
          <span v-else-if="column.key === 'amount'" class="tabular-nums">{{ record.kind === 'payment' ? '−' : '+' }}{{ businessMoney(text) }}</span>
          <span v-else-if="column.key === 'balanceAfter'" class="tabular-nums">{{ businessMoney(text) }}</span>
          <span v-else class="whitespace-pre-wrap break-all">{{ text || '—' }}</span>
        </template>
        <template #emptyText>{{ t('business.emptyDebt') }}</template>
      </AntTable>
      <Pagination v-if="data && data.total > 30" :page="page" :page-size="30" :total="data.total" :loading="loading" fixed-size @update:page="page = $event" />
    </template>
  </BusinessDrawer>
</template>
<style scoped>
.totals { display: flex; flex-wrap: wrap; gap: 12px 40px; margin: 0 0 20px; font-variant-numeric: tabular-nums; }
dt { color: var(--ikun-muted); }
dd { margin: 4px 0 0; font-size: 18px; }
</style>
