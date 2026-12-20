<script setup lang="ts">
import { computed, inject, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CopyOutlined, FileTextOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { monitoringRange, openConnectionKey } from '../utils/connectionScope'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores'
import { opsAPI, type OpsRequestDetailsParams, type OpsRequestDetail } from '@/api/admin/ops'
import { parseTimeRangeMinutes, formatDateTime } from '../utils/opsFormatters'

export interface OpsRequestDetailsPreset {
  title: string
  kind?: OpsRequestDetailsParams['kind']
  sort?: OpsRequestDetailsParams['sort']
  min_duration_ms?: number
  max_duration_ms?: number
}

interface Props {
  modelValue: boolean
  timeRange: string
  customStartTime?: string | null
  customEndTime?: string | null
  preset: OpsRequestDetailsPreset
  platform?: string
  groupId?: number | null
  resumeState?: boolean
}

const props = defineProps<Props>()
const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'openErrorDetail', errorId: number): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const openConnection = inject(openConnectionKey, null)

const loading = ref(false)
const items = ref<OpsRequestDetail[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(10)

const close = () => emit('update:modelValue', false)

const showTTFT = computed(() => props.preset.sort === 'ttft_desc')
const latencyLabel = computed(() => t(showTTFT.value ? 'admin.ops.ttftLabel' : 'admin.ops.requestDetails.table.duration'))

function formatLatency(row: OpsRequestDetail): string {
  const value = showTTFT.value ? row.first_token_ms : row.duration_ms
  return typeof value === 'number' ? `${value} ms` : '-'
}

const rangeLabel = computed(() => {
  if (props.timeRange === 'custom' && props.customStartTime && props.customEndTime) {
    return [props.customStartTime, props.customEndTime].map(formatDateTime).join(' – ')
  }
  const minutes = parseTimeRangeMinutes(props.timeRange)
  if (minutes >= 60) return t('admin.ops.requestDetails.rangeHours', { n: Math.round(minutes / 60) })
  return t('admin.ops.requestDetails.rangeMinutes', { n: minutes })
})

let fetchSeq = 0
const fetchData = async () => {
  if (!props.modelValue) return
  const seq = ++fetchSeq
  loading.value = true
  try {
    const params: OpsRequestDetailsParams = {
      ...monitoringRange(props.timeRange, props.customStartTime, props.customEndTime),
      page: page.value,
      page_size: pageSize.value,
      kind: props.preset.kind ?? 'all',
      sort: props.preset.sort ?? 'created_at_desc'
    }

    const platform = (props.platform || '').trim()
    if (platform) params.platform = platform
    if (typeof props.groupId === 'number' && props.groupId > 0) params.group_id = props.groupId

    if (typeof props.preset.min_duration_ms === 'number') params.min_duration_ms = props.preset.min_duration_ms
    if (typeof props.preset.max_duration_ms === 'number') params.max_duration_ms = props.preset.max_duration_ms

    const res = await opsAPI.listRequestDetails(params)
    if (seq !== fetchSeq) return
    items.value = res.items || []
    total.value = res.total || 0
  } catch (e: any) {
    if (seq !== fetchSeq) return
    console.error('[OpsRequestDetailsModal] Failed to fetch request details', e)
    appStore.showError(e?.message || t('admin.ops.requestDetails.failedToLoad'))
    items.value = []
    total.value = 0
  } finally {
    if (seq === fetchSeq) loading.value = false
  }
}

watch(
  () => [props.modelValue, props.timeRange, props.customStartTime, props.customEndTime, props.platform, props.groupId,
    props.preset.kind, props.preset.sort, props.preset.min_duration_ms, props.preset.max_duration_ms] as const,
  ([open], previous) => {
    if (!open) {
      fetchSeq++
      loading.value = false
      return
    }
    if (props.resumeState && previous?.[0] === false) return
    page.value = 1
    if (!previous?.[0]) pageSize.value = 10
    void fetchData()
  },
  { immediate: true }
)

function handlePageChange(next: number) {
  page.value = next
  fetchData()
}

function handlePageSizeChange(next: number) {
  pageSize.value = next
  page.value = 1
  fetchData()
}

async function handleCopyRequestId(requestId: string) {
  const ok = await copyToClipboard(requestId, t('admin.ops.requestDetails.requestIdCopied'))
  if (ok) return
  // `useClipboard` already shows toast on failure; this keeps UX consistent with older ops modal.
  appStore.showWarning(t('admin.ops.requestDetails.copyFailed'))
}

function openErrorDetail(errorId: number | null | undefined) {
  if (!errorId) return
  emit('openErrorDetail', errorId)
}

const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('admin.ops.requestDetails.table.time'), width: 150 },
  { key: 'kind', label: t('admin.ops.requestDetails.table.kind'), width: 85 },
  { key: 'platform', label: t('admin.ops.requestDetails.table.platform'), width: 100 },
  { key: 'model', label: t('admin.ops.requestDetails.table.model'), width: 145 },
  { key: 'duration', label: latencyLabel.value, width: 96, align: 'right' },
  { key: 'status_code', label: t('admin.ops.requestDetails.table.status'), width: 78, align: 'center' },
  { key: 'request_id', label: t('admin.ops.requestDetails.table.requestId'), width: 245 },
  { key: 'actions', label: t('admin.ops.requestDetails.table.actions'), width: 85 }
])
</script>

<template>
  <BusinessDrawer :open="modelValue" :title="preset.title || t('admin.ops.requestDetails.title')" :width="1240" class="ops-drawer" @close="close">
    <div class="ops-field-stack">
      <div class="ops-row justify-between">
        <span class="ops-caption">{{ t('admin.ops.requestDetails.rangeLabel', { range: rangeLabel }) }}</span>
        <AntButton :loading="loading" @click="fetchData">
          <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
        </AntButton>
      </div>
      <DataTable :columns="columns" :data="items" :loading="loading" :row-key="row => row.error_id != null ? 'error-' + row.error_id : row.request_id + ':' + row.created_at">
        <template #cell-created_at="{ row }">{{ formatDateTime(row.created_at) }}</template>
        <template #cell-kind="{ row }">
          <AntTag :color="row.kind === 'error' ? 'error' : 'success'">{{ t('admin.ops.requestDetails.kind.' + row.kind) }}</AntTag>
        </template>
        <template #cell-platform="{ row }">{{ row.platform?.toUpperCase() || '—' }}</template>
        <template #cell-model="{ row }"><span class="ops-wrap">{{ row.model || '—' }}</span></template>
        <template #cell-duration="{ row }"><span class="whitespace-nowrap">{{ formatLatency(row) }}</span></template>
        <template #cell-status_code="{ row }">{{ row.status_code ?? '—' }}</template>
        <template #cell-request_id="{ row }">
          <div v-if="row.request_id" class="ops-request-id">
            <AntButton v-if="openConnection" type="link" :title="t('connections.title')" class="ops-wrap" @click="openConnection?.(row)">{{ row.request_id }}</AntButton>
            <span v-else class="ops-wrap">{{ row.request_id }}</span>
            <AntButton type="text" size="small" :title="t('admin.ops.requestDetails.copy')" :aria-label="t('admin.ops.requestDetails.copy')" @click="handleCopyRequestId(row.request_id)">
              <template #icon><CopyOutlined /></template>
            </AntButton>
          </div>
          <span v-else>—</span>
        </template>
        <template #cell-actions="{ row }">
          <AntButton v-if="row.kind === 'error' && row.error_id" type="text" danger class="ops-row-action" @click="openErrorDetail(row.error_id)">
            <template #icon><FileTextOutlined /></template>{{ t('admin.ops.requestDetails.viewError') }}
          </AntButton>
        </template>
        <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.ops.requestDetails.empty')" /></template>
      </DataTable>
      <UsagePagination :total="total" :page="page" :page-size="pageSize" :loading="loading"
        @update:page="handlePageChange" @update:page-size="handlePageSizeChange" />
    </div>
  </BusinessDrawer>
</template>
