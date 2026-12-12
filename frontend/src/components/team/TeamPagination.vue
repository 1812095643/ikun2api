<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntPagination from 'ant-design-vue/es/pagination'
import { getConfiguredTablePageSizeOptions } from '@/utils/tablePreferences'

const props = defineProps<{ page: number; pageSize: number; total: number; itemCount?: number; loading?: boolean }>()
const emit = defineEmits<{ 'update:page': [page: number]; 'update:pageSize': [size: number] }>()
const { t } = useI18n()
const compact = useMediaQuery('(max-width: 767px)')
const pageSizes = getConfiguredTablePageSizeOptions().map(String)

function change(page: number, size: number) {
  if (size !== props.pageSize) emit('update:pageSize', size)
  else emit('update:page', page)
}
</script>

<template>
  <footer v-if="total > 0" class="team-pagination">
    <span>{{ t(props.itemCount == null ? 'teams.ui.recordCount' : 'teams.ui.pageCount', { count: props.itemCount ?? total }) }}</span>
    <AntPagination :current="page" :page-size="pageSize" :total="total" :disabled="loading"
      :page-size-options="pageSizes" :show-size-changer="!compact" :simple="compact"
      size="small" show-less-items @change="change" />
  </footer>
</template>
