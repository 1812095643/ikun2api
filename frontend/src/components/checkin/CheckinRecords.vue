<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import DataTable from '@/components/common/DataTable.vue'
import { checkinMoney, type CheckinStatus } from '@/api/checkin'

defineProps<{ open: boolean; status: CheckinStatus; loading: boolean; error: string }>()
const emit = defineEmits<{ close: []; closed: []; page: [value: number]; refresh: [] }>()
const { t } = useI18n()

const columns = computed(() => [
  { key: 'day', label: t('dashboard.checkin.history.date') },
  { key: 'amount', label: t('dashboard.checkin.history.amount'), align: 'right' as const },
  { key: 'consecutive_days', label: t('dashboard.checkin.history.streak') },
  { key: 'mode', label: t('dashboard.checkin.history.mode') },
])

function onVisibilityChange(visible: boolean) {
  if (!visible) emit('closed')
}
</script>

<template>
  <AntDrawer id="dashboard-checkin-records" root-class-name="ikun-checkin-drawer" :open="open" width="min(100%, 576px)" destroy-on-close
    :title="t('dashboard.checkin.records')" :aria-label="t('dashboard.checkin.records')" role="dialog" aria-modal="true"
    :body-style="{ padding: '16px' }" @close="emit('close')" @after-open-change="onVisibilityChange">
    <template #extra>
      <AntButton size="small" class="checkin-records-refresh" :loading="loading" @click="emit('refresh')">
        <template #icon><ReloadOutlined aria-hidden="true" /></template>
        {{ t('common.refresh') }}
      </AntButton>
    </template>
    <AntAlert v-if="error" class="checkin-records-alert" :message="error" type="error" show-icon />
    <DataTable class="checkin-records-table" :columns="columns" :data="status.items" :loading="loading"
      row-key="id" fluid :sticky-first-column="false">
      <template #cell-amount="{ value }">
        <span class="font-medium tabular-nums">+{{ checkinMoney(value) }}</span>
      </template>
      <template #cell-consecutive_days="{ value }">{{ t('dashboard.checkin.history.days', { count: value }) }}</template>
      <template #cell-mode="{ value }">{{ t(value === 'fixed' ? 'dashboard.checkin.history.fixed' : 'dashboard.checkin.history.random') }}</template>
      <template #empty>
        <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('dashboard.checkin.history.empty')" />
      </template>
    </DataTable>
    <template v-if="status.total > status.page_size" #footer>
      <AntPagination class="checkin-records-pagination" size="small" :total="status.total"
        :current="status.page" :page-size="status.page_size" :disabled="loading" :show-size-changer="false"
        show-less-items @change="emit('page', $event)" />
    </template>
  </AntDrawer>
</template>

<style scoped>
.checkin-records-refresh.ant-btn { display: inline-flex; align-items: center; gap: 6px; }
.checkin-records-refresh :deep(.anticon + span) { margin-inline-start: 0; }
.checkin-records-alert { margin-block-end: 12px; }
.checkin-records-table :deep(.ant-table-tbody) { font-variant-numeric: tabular-nums; }
.checkin-records-pagination { display: flex; flex-wrap: wrap; justify-content: flex-end; padding-block: 4px; }
</style>
