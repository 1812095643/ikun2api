<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntTable, { type TableProps } from 'ant-design-vue/es/table'
import type { ColumnsType } from 'ant-design-vue/es/table/interface'
import AntTag from 'ant-design-vue/es/tag'
import { adminAPI } from '@/api/admin'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import type { AnnouncementUserReadStatus } from '@/types'
import { formatDateTimeToMinute } from '@/utils/format'
import AnnouncementAdminDrawer from './AnnouncementAdminDrawer.vue'

type SortKey = 'email' | 'username' | 'balance'
const props = defineProps<{ open: boolean; announcementId: number; announcementTitle: string }>()
const emit = defineEmits<{ close: []; closed: [] }>()
const { t, locale } = useI18n()
const compact = useMediaQuery('(max-width: 640px)')
const search = ref('')
const items = ref<AnnouncementUserReadStatus[]>([])
const loading = ref(false)
const failed = ref(false)
const pagination = reactive({ page: 1, size: getPersistedPageSize(), total: 0 })
const sort = reactive<{ key: SortKey; order: 'asc' | 'desc' }>({ key: 'email', order: 'asc' })
const sortable = (key: SortKey) => ({
  key, sorter: true as const, sortDirections: ['ascend', 'descend', 'ascend'] as ('ascend' | 'descend')[],
  sortOrder: sort.key === key ? (sort.order === 'asc' ? 'ascend' as const : 'descend' as const) : null,
})
const columns = computed<ColumnsType<AnnouncementUserReadStatus>>(() => [
  { ...sortable('email'), title: t(compact.value ? 'admin.announcements.readUser' : 'common.email') },
  ...(!compact.value ? [
    { ...sortable('username'), title: t('admin.users.columns.username'), width: 120 },
    { ...sortable('balance'), title: t('common.balance'), width: 108, align: 'right' as const },
    { key: 'eligible', title: t('admin.announcements.readTarget'), width: 112 },
  ] : []),
  { key: 'read_at', title: t('admin.announcements.readStatus'), width: compact.value ? 137 : 153 },
])
const money = computed(() => new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD' }))

let controller: AbortController | undefined
let searchTimer: ReturnType<typeof setTimeout> | undefined
function cancelPending() {
  clearTimeout(searchTimer)
  searchTimer = undefined
  controller?.abort()
  controller = undefined
}

async function load() {
  if (!props.open) return
  cancelPending()
  const request = new AbortController()
  controller = request
  loading.value = true
  failed.value = false
  try {
    const page = await adminAPI.announcements.getReadStatus(props.announcementId, pagination.page, pagination.size, {
      search: search.value.trim() || undefined,
      sort_by: sort.key,
      sort_order: sort.order,
    }, { signal: request.signal })
    if (request.signal.aborted) return
    items.value = page.items
    Object.assign(pagination, { page: page.page, size: page.page_size, total: page.total })
  } catch {
    if (!request.signal.aborted) failed.value = true
  } finally {
    if (controller === request) {
      controller = undefined
      loading.value = false
    }
  }
}

function updateSearch(value: string) {
  if (search.value === value) return
  search.value = value
  pagination.page = 1
  cancelPending()
  if (!value.trim()) return void load()
  searchTimer = setTimeout(load, 260)
}

function changePage(page: number) {
  pagination.page = page
  void load()
}

function changeSize(size: number) {
  pagination.size = size
  changePage(1)
}

const sortTable: NonNullable<TableProps<AnnouncementUserReadStatus>['onChange']> = (_, __, sorter, extra) => {
  if (extra.action !== 'sort' || Array.isArray(sorter) || !sorter.columnKey) return
  sort.key = sorter.columnKey as SortKey
  sort.order = sorter.order === 'descend' ? 'desc' : 'asc'
  changePage(1)
}

function close() {
  cancelPending()
  emit('close')
}

watch(() => [props.open, props.announcementId] as const, ([open]) => {
  if (!open) {
    cancelPending()
    return
  }
  search.value = ''
  items.value = []
  pagination.page = 1
  pagination.total = 0
  sort.key = 'email'
  sort.order = 'asc'
  void load()
}, { immediate: true })

onUnmounted(cancelPending)
</script>

<template>
  <AnnouncementAdminDrawer :open="open" :title="t('admin.announcements.readStatus')" :width="860" @close="close" @closed="emit('closed')">
    <div class="announcement-read">
      <h3 :title="announcementTitle">{{ announcementTitle }}</h3>
      <div class="announcement-read-toolbar" role="search" :aria-label="t('admin.announcements.searchUsers')">
        <AntInput :value="search" allow-clear :placeholder="t('admin.announcements.searchUsers')"
          :aria-label="t('admin.announcements.searchUsers')" @update:value="updateSearch" @press-enter="changePage(1)">
          <template #prefix><SearchOutlined aria-hidden="true" /></template>
        </AntInput>
        <AntButton :loading="loading" @click="load">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
        </AntButton>
      </div>
      <AntAlert v-if="failed" type="warning" show-icon :message="t('admin.announcements.failedToLoadReadStatus')">
        <template #action><AntButton type="link" size="small" @click="load">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <div v-else class="announcement-read-table">
        <AntTable :columns="columns" :data-source="items" row-key="user_id" size="small" :scroll="{ x: compact ? '100%' : 660 }"
          table-layout="fixed"
          :pagination="false" :loading="loading" :show-sorter-tooltip="false" @change="sortTable">
          <template #bodyCell="{ column, record }">
            <div v-if="column.key === 'email'" class="announcement-read-identity">
              {{ record.email || '#' + record.user_id }}
              <span v-if="compact && record.username" class="announcement-caption">{{ record.username }}</span>
              <span v-if="compact && typeof record.balance === 'number'" class="announcement-caption">{{ money.format(record.balance) }}</span>
            </div>
            <span v-else-if="column.key === 'username'" class="announcement-read-identity">{{ record.username || '—' }}</span>
            <span v-else-if="column.key === 'balance'" class="announcement-date">
              {{ typeof record.balance === 'number' ? money.format(record.balance) : '—' }}
            </span>
            <AntTag v-else-if="column.key === 'eligible'" :color="record.eligible ? 'green' : undefined">
              {{ t(record.eligible ? 'admin.announcements.eligible' : 'admin.announcements.notEligible') }}
            </AntTag>
            <div v-else-if="column.key === 'read_at'" class="announcement-read-result">
              <AntTag v-if="compact" :color="record.eligible ? 'green' : undefined">
                {{ t(record.eligible ? 'admin.announcements.eligible' : 'admin.announcements.notEligible') }}
              </AntTag>
              <time v-if="record.read_at" class="announcement-date" :datetime="record.read_at"
                :title="t('admin.announcements.readAt')">{{ formatDateTimeToMinute(record.read_at, locale) }}</time>
              <span v-else class="announcement-caption">{{ record.eligible ? t('admin.announcements.unread') : '—' }}</span>
            </div>
          </template>
          <template #emptyText>
            <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.announcements.noUsers')" />
            <span v-else aria-hidden="true"></span>
          </template>
        </AntTable>
        <UsagePagination :page="pagination.page" :page-size="pagination.size" :total="pagination.total" :loading="loading"
          @update:page="changePage" @update:page-size="changeSize" />
      </div>
    </div>
  </AnnouncementAdminDrawer>
</template>
