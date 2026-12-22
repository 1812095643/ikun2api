<script setup lang="ts">
import { computed } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntPagination from 'ant-design-vue/es/pagination'
import { getConfiguredTablePageSizeOptions, normalizeTablePageSize } from '@/utils/tablePreferences'
import { setPersistedPageSize } from '@/composables/usePersistedPageSize'

const props = defineProps<{
  page: number
  pageSize: number
  total: number
  totalIsLowerBound?: boolean
  itemCount?: number
  loading?: boolean
  fixedSize?: boolean
}>()
const emit = defineEmits<{ 'update:page': [page: number]; 'update:pageSize': [size: number] }>()
const { t } = useI18n()
const compact = useMediaQuery('(max-width: 640px)')
const pageSizes = computed(() => [...new Set([...getConfiguredTablePageSizeOptions(), props.pageSize])].sort((a, b) => a - b).map(String))

function change(page: number, size: number) {
  if (!props.fixedSize && size !== props.pageSize) {
    const next = normalizeTablePageSize(size)
    setPersistedPageSize(next)
    emit('update:pageSize', next)
  } else if (page !== props.page) {
    emit('update:page', page)
  }
}
</script>

<template>
  <footer v-if="total > 0" class="usage-pagination">
    <span>{{ itemCount == null ? t('usage.recordCount', { count: total }) : t('usage.pageRecordCount', { count: itemCount }) }}</span>
    <span v-if="totalIsLowerBound">{{ t('pagination.pageOfAtLeast', { page, total: Math.ceil(total / pageSize) }) }}</span>
    <AntPagination
      :current="page" :page-size="pageSize" :total="total" :disabled="loading"
      :page-size-options="pageSizes" :show-size-changer="!compact && !fixedSize"
      :simple="compact" show-less-items size="small" @change="change"
    />
  </footer>
</template>

<style scoped>
.usage-pagination {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 8px 16px;
  padding: 10px 16px;
  border-block-start: 1px solid var(--ikun-line, #e8e8e8);
  color: var(--ikun-muted, inherit);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
</style>
