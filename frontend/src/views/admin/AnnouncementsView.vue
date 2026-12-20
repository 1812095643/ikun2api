<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { DeleteOutlined, EditOutlined, ReadOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSelect from 'ant-design-vue/es/select'
import AntTable, { type TableProps } from 'ant-design-vue/es/table'
import type { ColumnsType } from 'ant-design-vue/es/table/interface'
import AntTag from 'ant-design-vue/es/tag'
import { adminAPI } from '@/api/admin'
import AppLayout from '@/components/layout/AppLayout.vue'
import AnnouncementContent from '@/components/common/AnnouncementContent.vue'
import AnnouncementAdminDrawer from '@/components/admin/announcements/AnnouncementAdminDrawer.vue'
import AnnouncementEditorDrawer from '@/components/admin/announcements/AnnouncementEditorDrawer.vue'
import AnnouncementReadStatusDrawer from '@/components/admin/announcements/AnnouncementReadStatusDrawer.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useAppStore } from '@/stores/app'
import type { Announcement, AnnouncementStatus } from '@/types'
import { formatDateTimeToMinute } from '@/utils/format'

type SortKey = 'title' | 'status' | 'notify_mode' | 'created_at'
type Panel = { kind: 'editor'; announcement?: Announcement } | { kind: 'preview' | 'read'; announcement: Announcement }

const { t, locale } = useI18n()
const appStore = useAppStore()
const compact = useMediaQuery('(max-width: 640px)')
const announcements = ref<Announcement[]>([])
const rows = computed(() => announcements.value.map(announcement => ({ id: announcement.id, announcement })))
const loading = ref(true)
const listFailed = ref(false)
const search = ref('')
const status = ref<AnnouncementStatus>()
const pagination = reactive({ page: 1, size: getPersistedPageSize(), total: 0 })
const sort = reactive<{ key: SortKey; order: 'asc' | 'desc' }>({ key: 'created_at', order: 'desc' })
const hasFilters = computed(() => Boolean(search.value.trim() || status.value))
const statusOptions = computed(() => (['draft', 'active', 'archived'] as const).map(value => ({
  value, label: t('admin.announcements.statusLabels.' + value),
})))
const sortable = (key: SortKey) => ({
  key, sorter: true as const, sortDirections: ['ascend', 'descend', 'ascend'] as ('ascend' | 'descend')[],
  sortOrder: sort.key === key ? (sort.order === 'asc' ? 'ascend' as const : 'descend' as const) : null,
})
const columns = computed<ColumnsType<Announcement>>(() => [
  { ...sortable('title'), title: t('admin.announcements.columns.title') },
  ...(!compact.value ? [
    { ...sortable('status'), title: t('admin.announcements.columns.status'), width: 104 },
    { ...sortable('notify_mode'), title: t('admin.announcements.columns.notifyMode'), width: 115 },
    { key: 'targeting', title: t('admin.announcements.columns.targeting'), width: 113 },
    { key: 'schedule', title: t('admin.announcements.columns.timeRange'), width: 183 },
    { ...sortable('created_at'), title: t('admin.announcements.columns.createdAt'), width: 148 },
  ] : []),
  { key: 'actions', title: t('admin.announcements.columns.actions'), align: 'center', width: compact.value ? 140 : 150 },
])

function lifecycle(row: Announcement) {
  if (row.status !== 'active') return row.status
  const now = Date.now()
  if (row.ends_at && Date.parse(row.ends_at) <= now) return 'ended'
  if (row.starts_at && Date.parse(row.starts_at) > now) return 'scheduled'
  return 'live'
}

const statusColors = { draft: undefined, archived: undefined, ended: undefined, scheduled: 'blue', live: 'green' }
const dateLabel = (value?: string) => formatDateTimeToMinute(value, locale.value)
const audienceLabel = (row: Announcement) => row.targeting?.any_of?.length
  ? t('admin.announcements.targetingSummaryCustom', { groups: row.targeting.any_of.length })
  : t('admin.announcements.targetingSummaryAll')

let controller: AbortController | undefined
let searchTimer: ReturnType<typeof setTimeout> | undefined

function clearSearchTimer() {
  clearTimeout(searchTimer)
  searchTimer = undefined
}

async function load() {
  clearSearchTimer()
  controller?.abort()
  const request = new AbortController()
  controller = request
  loading.value = true
  listFailed.value = false
  try {
    const page = await adminAPI.announcements.list(pagination.page, pagination.size, {
      status: status.value,
      search: search.value.trim() || undefined,
      sort_by: sort.key,
      sort_order: sort.order,
    }, { signal: request.signal })
    if (request.signal.aborted) return
    const lastPage = Math.max(1, Math.ceil(page.total / page.page_size))
    if (pagination.page > lastPage) {
      pagination.page = lastPage
      return load()
    }
    announcements.value = page.items
    Object.assign(pagination, { page: page.page, size: page.page_size, total: page.total })
  } catch {
    if (!request.signal.aborted) listFailed.value = true
  } finally {
    if (controller === request) {
      controller = undefined
      loading.value = false
    }
  }
}

function updateSearch(value: string) {
  if (value === search.value) return
  search.value = value
  pagination.page = 1
  clearSearchTimer()
  controller?.abort()
  if (!value.trim()) return void load()
  searchTimer = setTimeout(load, 260)
}

function updateStatus(value: unknown) {
  status.value = value === 'draft' || value === 'active' || value === 'archived' ? value : undefined
  changePage(1)
}

function changePage(page: number) {
  pagination.page = page
  void load()
}

function changeSize(size: number) {
  pagination.size = size
  changePage(1)
}

function resetFilters() {
  search.value = ''
  updateStatus(undefined)
}

const sortTable: NonNullable<TableProps<Announcement>['onChange']> = (_, __, sorter, extra) => {
  if (extra.action !== 'sort' || Array.isArray(sorter) || !sorter.columnKey) return
  sort.key = sorter.columnKey as SortKey
  sort.order = sorter.order === 'ascend' ? 'asc' : 'desc'
  changePage(1)
}

const panel = ref<Panel>()
const panelOpen = ref(false)
function openPanel(next: Panel) {
  panel.value = next
  panelOpen.value = true
}
function closePanel() { panelOpen.value = false }
function clearPanel() { if (!panelOpen.value) panel.value = undefined }
function afterSave(created: boolean) {
  closePanel()
  if (created) pagination.page = 1
  void load()
}

const deleting = ref<number>()
async function remove(row: Announcement) {
  if (deleting.value !== undefined) return
  deleting.value = row.id
  try {
    await adminAPI.announcements.delete(row.id)
    appStore.showSuccess(t('admin.announcements.deleted'))
    void load()
  } catch {
    appStore.showError(t('admin.announcements.failedToDelete'))
  } finally {
    deleting.value = undefined
  }
}

onMounted(load)
onUnmounted(() => {
  clearSearchTimer()
  controller?.abort()
})
</script>

<template>
  <AppLayout>
    <AntCard class="announcement-admin" :body-style="{ padding: 0 }">
      <header class="announcement-toolbar" role="search" :aria-label="t('admin.announcements.searchAnnouncements')">
        <AntInput class="announcement-search" :value="search" allow-clear
          :placeholder="t('admin.announcements.searchAnnouncements')" :aria-label="t('admin.announcements.searchAnnouncements')"
          @update:value="updateSearch" @press-enter="changePage(1)">
          <template #prefix><SearchOutlined aria-hidden="true" /></template>
        </AntInput>
        <AntSelect class="announcement-status-filter" :options="statusOptions" :value="status" allow-clear
          :placeholder="t('admin.announcements.allStatus')" :aria-label="t('admin.announcements.columns.status')"
          @change="updateStatus" />
        <div class="announcement-toolbar-actions">
          <AntButton :loading="loading" @click="load">
            <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
          </AntButton>
          <AntButton type="primary" @click="openPanel({ kind: 'editor' })">
            <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('admin.announcements.createAnnouncement') }}
          </AntButton>
        </div>
      </header>

      <AntAlert v-if="listFailed" class="announcement-list-error" type="warning" show-icon
        :message="t('admin.announcements.failedToLoad')">
        <template #action><AntButton type="link" size="small" @click="load">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <template v-else>
        <AntTable class="announcement-table" row-key="id" size="middle" :columns="columns" :data-source="rows"
          :pagination="false" :loading="loading" :scroll="{ x: compact ? '100%' : 986 }" table-layout="fixed"
          :show-sorter-tooltip="false" @change="sortTable">
          <template #bodyCell="{ column, record: { announcement: row } }">
            <div v-if="column.key === 'title'" class="announcement-identity">
              <AntButton type="link" class="announcement-title-link" :title="row.title"
                :aria-label="t('admin.announcements.previewNamed', { title: row.title })"
                @click="openPanel({ kind: 'preview', announcement: row })">{{ row.title }}</AntButton>
              <div class="announcement-identity-meta">
                <span class="announcement-caption">#{{ row.id }}</span>
                <AntTag v-if="compact" :color="statusColors[lifecycle(row)]">
                  {{ t('admin.announcements.statusLabels.' + lifecycle(row)) }}
                </AntTag>
              </div>
            </div>
            <AntTag v-else-if="column.key === 'status'" :color="statusColors[lifecycle(row)]">
              {{ t('admin.announcements.statusLabels.' + lifecycle(row)) }}
            </AntTag>
            <AntTag v-else-if="column.key === 'notify_mode'" :color="row.notify_mode === 'popup' ? 'gold' : undefined">
              {{ t('admin.announcements.notifyModeLabels.' + (row.notify_mode || 'silent')) }}
            </AntTag>
            <span v-else-if="column.key === 'targeting'">{{ audienceLabel(row) }}</span>
            <dl v-else-if="column.key === 'schedule'" class="announcement-schedule">
              <dt>{{ t('admin.announcements.scheduleStart') }}</dt>
              <dd><time v-if="row.starts_at" :datetime="row.starts_at">{{ dateLabel(row.starts_at) }}</time><span v-else>{{ t('admin.announcements.timeImmediate') }}</span></dd>
              <dt>{{ t('admin.announcements.scheduleEnd') }}</dt>
              <dd><time v-if="row.ends_at" :datetime="row.ends_at">{{ dateLabel(row.ends_at) }}</time><span v-else>{{ t('admin.announcements.timeNever') }}</span></dd>
            </dl>
            <time v-else-if="column.key === 'created_at'" class="announcement-date" :datetime="row.created_at">{{ dateLabel(row.created_at) }}</time>
            <div v-else-if="column.key === 'actions'" class="announcement-row-actions">
              <AntButton type="text" size="small" @click="openPanel({ kind: 'editor', announcement: row })">
                <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('common.edit') }}
              </AntButton>
              <AntButton type="text" size="small" @click="openPanel({ kind: 'read', announcement: row })">
                <template #icon><ReadOutlined aria-hidden="true" /></template>{{ t('admin.announcements.readAction') }}
              </AntButton>
              <AntPopconfirm placement="topRight" :title="t('admin.announcements.deleteAnnouncement')"
                :description="t('admin.announcements.deleteConfirm', { title: row.title })"
                :ok-text="t('common.delete')" :ok-button-props="{ danger: true }" :cancel-text="t('common.cancel')"
                @confirm="remove(row)">
                <AntButton type="text" size="small" danger :loading="deleting === row.id" :disabled="deleting !== undefined && deleting !== row.id">
                  <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('common.delete') }}
                </AntButton>
              </AntPopconfirm>
            </div>
          </template>
          <template #emptyText>
            <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
              :description="t(hasFilters ? 'admin.announcements.noMatches' : 'admin.announcements.createFirstAnnouncement')">
              <AntButton v-if="hasFilters" size="small" @click="resetFilters">{{ t('common.reset') }}</AntButton>
            </AntEmpty>
            <span v-else aria-hidden="true"></span>
          </template>
        </AntTable>
        <UsagePagination :page="pagination.page" :page-size="pagination.size" :total="pagination.total" :loading="loading"
          @update:page="changePage" @update:page-size="changeSize" />
      </template>
    </AntCard>

    <AnnouncementEditorDrawer v-if="panel?.kind === 'editor'" :key="panel.announcement?.id ?? 'new'"
      :open="panelOpen" :announcement="panel.announcement" @close="closePanel" @closed="clearPanel" @saved="afterSave" />
    <AnnouncementReadStatusDrawer v-else-if="panel?.kind === 'read'" :open="panelOpen" :announcement-id="panel.announcement.id"
      :announcement-title="panel.announcement.title" @close="closePanel" @closed="clearPanel" />
    <AnnouncementAdminDrawer v-else-if="panel?.kind === 'preview'" :open="panelOpen" :title="t('admin.announcements.preview')"
      :width="660" @close="closePanel" @closed="clearPanel">
      <div class="announcement-preview">
        <h3>{{ panel.announcement.title }}</h3>
        <div class="announcement-preview-meta">
          <AntTag :color="statusColors[lifecycle(panel.announcement)]">
            {{ t('admin.announcements.statusLabels.' + lifecycle(panel.announcement)) }}
          </AntTag>
          <AntTag>{{ audienceLabel(panel.announcement) }}</AntTag>
          <AntTag :color="panel.announcement.notify_mode === 'popup' ? 'gold' : undefined">
            {{ t('admin.announcements.notifyModeLabels.' + (panel.announcement.notify_mode || 'silent')) }}
          </AntTag>
        </div>
        <p class="announcement-caption announcement-preview-dates">
          <span>{{ t('admin.announcements.columns.timeRange') }}：{{ dateLabel(panel.announcement.starts_at) || t('admin.announcements.timeImmediate') }} – {{ dateLabel(panel.announcement.ends_at) || t('admin.announcements.timeNever') }}</span>
          <span>{{ t('admin.announcements.columns.createdAt') }}：{{ dateLabel(panel.announcement.created_at) }}</span>
        </p>
        <AnnouncementContent :content="panel.announcement.content" />
      </div>
      <template #footer>
        <AntButton @click="openPanel({ kind: 'read', announcement: panel.announcement })">
          <template #icon><ReadOutlined aria-hidden="true" /></template>{{ t('admin.announcements.readStatus') }}
        </AntButton>
        <AntButton type="primary" @click="openPanel({ kind: 'editor', announcement: panel.announcement })">
          <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('common.edit') }}
        </AntButton>
      </template>
    </AnnouncementAdminDrawer>
  </AppLayout>
</template>

<style src="@/styles/admin-announcements.css"></style>
