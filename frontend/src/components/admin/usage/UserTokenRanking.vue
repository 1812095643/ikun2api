<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSelect from 'ant-design-vue/es/select'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import { getUserBreakdown, type UserBreakdownParams } from '@/api/admin/dashboard'
import { formatCompactNumber, formatCostFixed } from '@/utils/format'
import type { UserBreakdownItem } from '@/types'

const props = defineProps<{
  startDate: string
  endDate: string
  filters: Record<string, unknown>
  model?: string
}>()
const emit = defineEmits<{ 'select-user': [userId: number, email: string] }>()
const { t } = useI18n()

type SortKey = NonNullable<UserBreakdownParams['sort_by']>
const secondary = 'text-gray-500 dark:text-gray-400'
const sortableColumns: { key: SortKey; label: string; color: string; format: (value: number) => string }[] = [
  { key: 'requests', label: 'requests', color: secondary, format: value => value.toLocaleString() },
  { key: 'input_tokens', label: 'inputTokens', color: secondary, format: formatCompactNumber },
  { key: 'output_tokens', label: 'outputTokens', color: secondary, format: formatCompactNumber },
  { key: 'cache_tokens', label: 'cacheTokens', color: secondary, format: formatCompactNumber },
  { key: 'total_tokens', label: 'totalTokens', color: 'font-medium text-gray-900 dark:text-gray-100', format: formatCompactNumber },
  { key: 'actual_cost', label: 'cost', color: 'font-medium text-green-600 dark:text-green-400', format: value => `$${formatCostFixed(value, 4)}` },
]
const columns = computed<Column[]>(() => [
  { key: 'rank', label: '#', width: 48 },
  { key: 'email', label: t('admin.usage.tokenRanking.columns.user'), width: 218 },
  ...sortableColumns.map(column => ({
    key: column.key, label: t(`admin.usage.tokenRanking.columns.${column.label}`),
    sortable: true, align: 'right' as const, width: 101,
  })),
])
const tableWidth = computed(() => columns.value.reduce((width, column) => width + Number(column.width), 0))

const limitOptions = [20, 50, 100, 200].map(value => ({ value, label: `Top ${value}` }))
const RANK_BADGE_CLASSES = [
  'bg-amber-100 text-amber-700 dark:bg-amber-500/20 dark:text-amber-400',
  'bg-gray-200 text-gray-600 dark:bg-gray-500/20 dark:text-gray-300',
  'bg-orange-100 text-orange-700 dark:bg-orange-500/20 dark:text-orange-400',
]
const items = ref<UserBreakdownItem[]>([])
const ranked = computed(() => items.value.map((item, index) => ({ ...item, rank: index + 1 })))
const loading = ref(false)
const sortBy = ref<SortKey>('total_tokens')
const limit = ref(50)
let reqSeq = 0

function selectUser(row: UserBreakdownItem) {
  emit('select-user', row.user_id, row.email)
}

function setSort(key: string) {
  const column = sortableColumns.find(column => column.key === key)
  if (!column || sortBy.value === column.key) return
  sortBy.value = column.key
  void load()
}

async function load() {
  const seq = ++reqSeq
  loading.value = true
  try {
    const params: UserBreakdownParams = {
      ...props.filters,
      start_date: props.startDate,
      end_date: props.endDate,
      sort_by: sortBy.value,
      limit: limit.value,
    }
    if (props.model) params.model = props.model
    const res = await getUserBreakdown(params)
    if (seq !== reqSeq) return
    items.value = res.users || []
  } catch {
    if (seq === reqSeq) items.value = []
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

watch(
  () => [props.startDate, props.endDate, props.model, JSON.stringify(props.filters)],
  () => load(),
  { immediate: true },
)

defineExpose({ reload: load })
</script>

<template>
  <div>
    <header class="usage-ranking-toolbar">
      <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('admin.usage.tokenRanking.userCount', { count: items.length }) }}</span>
      <AntSelect v-model:value="limit" :options="limitOptions" size="small"
        :aria-label="t('admin.usage.tokenRanking.subtitle')" @change="load" />
    </header>
    <DataTable class="usage-record-table" :columns="columns" :data="ranked" :loading="loading" row-key="user_id"
      :fixed-width="tableWidth" :sticky-first-column="false" clickable-rows server-side-sort
      default-sort-key="total_tokens" default-sort-order="desc" :sort-directions="['descend', 'descend']"
      @sort="setSort" @row-click="selectUser">
      <template #cell-rank="{ value }">
        <span v-if="value <= 3" class="inline-flex h-6 w-6 items-center justify-center rounded-full text-xs font-semibold"
          :class="RANK_BADGE_CLASSES[value - 1]">{{ value }}</span>
        <span v-else class="inline-block w-6 text-center text-sm tabular-nums text-gray-400">{{ value }}</span>
      </template>
      <template #cell-email="{ row }">
        <AntButton type="link" size="small" class="usage-ranking-user" :title="t('admin.usage.tokenRanking.rowHint')" @click="selectUser(row)">
          <span class="font-medium text-gray-700 dark:text-gray-200">{{ row.email || `#${row.user_id}` }}</span>
          <span v-if="row.email" class="text-gray-400 dark:text-gray-500">#{{ row.user_id }}</span>
        </AntButton>
      </template>
      <template v-for="column in sortableColumns" #[`cell-${column.key}`]="{ value }">
        <span :key="column.key" class="text-sm tabular-nums" :class="column.color">{{ column.format(value) }}</span>
      </template>
      <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.dashboard.noDataAvailable')" /></template>
    </DataTable>
  </div>
</template>

<style scoped>
.usage-ranking-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 14px;
  border-block-end: 1px solid var(--ikun-line);
}
.usage-ranking-user.ant-btn {
  display: inline-flex;
  flex-wrap: wrap;
  max-width: 100%;
  height: auto;
  gap: 3px 6px;
  padding: 0;
  text-align: start;
  white-space: normal;
}
.usage-ranking-user.ant-btn > span { min-width: 0; overflow-wrap: anywhere; }
</style>
