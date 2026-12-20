<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { DeleteOutlined, DownloadOutlined, EditOutlined, MoreOutlined, PlusOutlined } from '@ant-design/icons-vue'
import { useMediaQuery } from '@vueuse/core'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntEmpty from 'ant-design-vue/es/empty'
import AntMenu from 'ant-design-vue/es/menu'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSelect from 'ant-design-vue/es/select'
import AntTable, { type TableProps } from 'ant-design-vue/es/table'
import type { ColumnsType } from 'ant-design-vue/es/table/interface'
import AntTag from 'ant-design-vue/es/tag'
import { saveAs } from 'file-saver'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { useAppStore } from '@/stores/app'
import type { RedeemCode, RedeemCodeType } from '@/types'
import { formatCurrency, formatDateTimeToMinute } from '@/utils/format'
import CodeText from './CodeText.vue'
import CodeToolbar from './CodeToolbar.vue'
import RedeemCleanupDrawer from './RedeemCleanupDrawer.vue'
import RedeemEditDrawer from './RedeemEditDrawer.vue'
import RedeemGenerateDrawer from './RedeemGenerateDrawer.vue'
import { errorMessage, redeemValue } from './codePresentation'
import { useCodeList } from './useCodeList'

type Status = 'unused' | 'used' | 'expired' | 'disabled'
type ViewRow = { id: number; item: RedeemCode }
type Panel = { kind: 'generate' } | { kind: 'edit'; codes: RedeemCode[]; single?: boolean } |
  { kind: 'cleanup'; type?: RedeemCodeType; search?: string }

const { t, locale } = useI18n()
const appStore = useAppStore()
const compact = useMediaQuery('(max-width: 640px)')
const type = ref<RedeemCodeType>()
const status = ref<Status>()
const selected = shallowRef<RedeemCode[]>([])
const filters = () => ({ type: type.value, status: status.value })
const { rows, loading, failed, search, searchTerm, sort, page, size, total, load, changePage, changeSize, applyFilters, updateSearch, sortable, changeSort } =
  useCodeList<RedeemCode>('id', (page, size, query, signal) => adminAPI.redeem.list(page, size, { ...query, ...filters() }, { signal }),
    () => { selected.value = [] })
const tableRows = computed<ViewRow[]>(() => rows.value.map(item => ({ id: item.id, item })))
const hasFilters = computed(() => Boolean(type.value || status.value || searchTerm.value))
const types = ['balance', 'subscription', 'concurrency', 'invitation'] as const
const statuses = ['unused', 'used', 'expired', 'disabled'] as const
const typeOptions = computed(() => types.map(value => ({ value, label: t('admin.redeem.types.' + value) })))
const statusOptions = computed(() => statuses.map(value => ({ value, label: t('admin.redeem.status.' + value) })))
const statusColors = { unused: 'green', used: 'blue', expired: 'volcano', disabled: undefined }
const statusOf = (code: RedeemCode): Status => code.status === 'active' ? 'unused' : code.status
const dateLabel = (date?: string | null) => formatDateTimeToMinute(date, locale.value)
const columns = computed<ColumnsType<ViewRow>>(() => [
  { key: 'code', title: t('admin.redeem.columns.code') },
  ...(!compact.value ? [
    { ...sortable('type'), title: t('admin.redeem.columns.type'), width: 96 },
    { ...sortable('value'), title: t('admin.redeem.columns.value'), width: 110 },
    { ...sortable('status'), title: t('admin.redeem.columns.status'), width: 93 },
    { ...sortable('expires_at'), title: t('admin.redeem.columns.expiresAt'), width: 133 },
    { ...sortable('used_at'), title: t('admin.codes.redemption'), width: 150 },
  ] : []),
  { key: 'actions', title: t('common.actions'), align: 'center', width: compact.value ? 92 : 112 },
])
const selection = computed<TableProps<ViewRow>['rowSelection']>(() => ({
  columnWidth: 38,
  preserveSelectedRowKeys: true,
  selectedRowKeys: selected.value.map(code => code.id),
  getCheckboxProps: () => ({ disabled: loading.value }),
  onChange: (_, codes) => { selected.value = codes.map(code => code.item) },
}))

function resetFilters() {
  type.value = undefined
  status.value = undefined
  search.value = ''
  applyFilters()
}

const panel = shallowRef<Panel>()
const panelOpen = ref(false)
function openPanel(next: Panel) { panel.value = next; panelOpen.value = true }
function closePanel() { panelOpen.value = false }
function clearPanel() { if (!panelOpen.value) panel.value = undefined }
function openBatchEdit() {
  if (!selected.value.length || loading.value) return
  const currentRows = new Map(rows.value.map(code => [code.id, code]))
  openPanel({ kind: 'edit', codes: selected.value.map(code => currentRows.get(code.id) ?? code) })
}

function afterMutation() {
  closePanel()
  selected.value = []
  void load()
}

const exporting = ref(false)
async function exportCodes() {
  if (exporting.value) return
  exporting.value = true
  try {
    const blob = await adminAPI.redeem.exportCodes({ ...filters(), ...sort.value, search: searchTerm.value })
    saveAs(blob, `redeem-codes-${new Date().toISOString().slice(0, 10)}.csv`)
    appStore.showSuccess(t('admin.redeem.codesExported'))
  } catch (error) {
    appStore.showError(errorMessage(error, t('admin.redeem.failedToExport')))
  } finally {
    exporting.value = false
  }
}

const deleting = ref<number>()
async function remove(code: RedeemCode) {
  if (deleting.value != null) return
  deleting.value = code.id
  try {
    await adminAPI.redeem.delete(code.id)
    selected.value = selected.value.filter(selected => selected.id !== code.id)
    appStore.showSuccess(t('admin.redeem.codeDeleted'))
    void load()
  } catch (error) {
    appStore.showError(errorMessage(error, t('admin.redeem.failedToDelete')))
  } finally {
    deleting.value = undefined
  }
}
</script>

<template>
  <CodeToolbar :search="search" :placeholder="t('admin.redeem.searchCodes')" :loading="loading"
    :selected-count="selected.length" :batch-disabled="failed"
    @search="updateSearch" @submit-search="applyFilters" @refresh="load" @clear-selection="selected = []" @edit-selection="openBatchEdit">
    <template #filters>
      <AntSelect class="code-filter" v-model:value="type" :options="typeOptions" :placeholder="t('admin.redeem.allTypes')"
        :aria-label="t('admin.redeem.columns.type')" allow-clear @change="applyFilters" />
      <AntSelect class="code-filter" v-model:value="status" :options="statusOptions" :placeholder="t('admin.redeem.allStatus')"
        :aria-label="t('admin.redeem.columns.status')" allow-clear @change="applyFilters" />
    </template>
    <template #actions>
      <AntDropdown :trigger="['click']">
        <AntButton :aria-label="t('admin.codes.more')" :loading="exporting">
          <template #icon><MoreOutlined aria-hidden="true" /></template>{{ t('admin.codes.more') }}
        </AntButton>
        <template #overlay>
          <AntMenu>
            <AntMenu.Item :disabled="exporting" @click="exportCodes">
              <template #icon><DownloadOutlined aria-hidden="true" /></template>{{ t('admin.redeem.exportCsv') }}
            </AntMenu.Item>
            <AntMenu.Divider />
            <AntMenu.Item danger @click="openPanel({ kind: 'cleanup', type, search: searchTerm })">
              <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('admin.codes.cleanup') }}
            </AntMenu.Item>
          </AntMenu>
        </template>
      </AntDropdown>
      <AntButton type="primary" @click="openPanel({ kind: 'generate' })">
        <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('admin.redeem.generateCodes') }}
      </AntButton>
    </template>
  </CodeToolbar>

  <AntAlert v-if="failed" class="code-list-error" type="warning" show-icon :message="t('admin.redeem.failedToLoad')">
    <template #action><AntButton type="link" size="small" @click="load">{{ t('common.tryAgain') }}</AntButton></template>
  </AntAlert>
  <template v-else>
    <AntTable class="code-table" row-key="id" size="middle" :columns="columns" :data-source="tableRows" :row-selection="selection"
      :loading="loading" :pagination="false" table-layout="fixed" :scroll="{ x: compact ? '100%' : 920 }"
      :show-sorter-tooltip="false" @change="changeSort">
      <template #bodyCell="{ column, record: { item: row } }">
        <div v-if="column.key === 'code'" class="code-identity">
          <CodeText :value="row.code" />
          <div v-if="compact" class="code-inline-meta">
            <AntTag :color="statusColors[statusOf(row)]">{{ t('admin.redeem.status.' + statusOf(row)) }}</AntTag>
            <span>{{ t('admin.redeem.types.' + row.type) }}</span>
            <span v-if="row.type !== 'invitation'">{{ row.type === 'subscription' ? (row.subscription_name || row.group?.name || '—') : redeemValue(row) }}</span>
          </div>
        </div>
        <AntTag v-else-if="column.key === 'type'" class="code-type-tag">{{ t('admin.redeem.types.' + row.type) }}</AntTag>
        <div v-else-if="column.key === 'value'" class="code-value">
          <template v-if="row.type === 'subscription'">
            <span>{{ row.validity_days || 30 }} {{ t('admin.redeem.days') }}</span>
            <span v-if="row.subscription_name || row.group" class="code-caption">
              {{ row.subscription_name ? row.subscription_name + ' · ' + formatCurrency(row.value) : row.group.name }}
            </span>
          </template>
          <span v-else>{{ redeemValue(row) }}</span>
        </div>
        <AntTag v-else-if="column.key === 'status'" :color="statusColors[statusOf(row)]">{{ t('admin.redeem.status.' + statusOf(row)) }}</AntTag>
        <time v-else-if="column.key === 'expires_at' && row.expires_at" class="code-date" :datetime="row.expires_at">{{ dateLabel(row.expires_at) }}</time>
        <span v-else-if="column.key === 'expires_at'" class="code-caption">{{ t('admin.redeem.neverExpires') }}</span>
        <div v-else-if="column.key === 'used_at'" class="code-value">
          <span>{{ row.user?.email || (row.used_by == null ? '—' : t('admin.redeem.userPrefix', { id: row.used_by })) }}</span>
          <time v-if="row.used_at" class="code-date code-caption" :datetime="row.used_at">{{ dateLabel(row.used_at) }}</time>
        </div>
        <div v-else-if="column.key === 'actions'" class="code-row-actions">
          <AntButton type="text" size="small" @click="openPanel({ kind: 'edit', codes: [row], single: true })">
            <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('common.edit') }}
          </AntButton>
          <AntPopconfirm v-if="statusOf(row) === 'unused'" placement="topRight" :title="t('admin.redeem.deleteCode')"
            :description="t('admin.redeem.deleteCodeConfirm')" :ok-text="t('common.delete')" :ok-button-props="{ danger: true }"
            :cancel-text="t('common.cancel')" @confirm="remove(row)">
            <AntButton type="text" size="small" danger :loading="deleting === row.id" :disabled="deleting !== undefined && deleting !== row.id">
              <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('common.delete') }}
            </AntButton>
          </AntPopconfirm>
        </div>
      </template>
      <template #emptyText>
        <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
          :description="t(hasFilters ? 'admin.codes.noMatches' : 'admin.codes.noRedeemCodes')">
          <AntButton v-if="hasFilters" size="small" @click="resetFilters">{{ t('admin.codes.resetFilters') }}</AntButton>
        </AntEmpty>
        <span v-else aria-hidden="true" />
      </template>
    </AntTable>
    <UsagePagination :page="page" :page-size="size" :total="total" :loading="loading"
      @update:page="changePage" @update:page-size="changeSize" />
  </template>

  <RedeemGenerateDrawer v-if="panel?.kind === 'generate'" :open="panelOpen" @close="closePanel" @closed="clearPanel"
    @generated="changePage(1)" />
  <RedeemEditDrawer v-else-if="panel?.kind === 'edit'" :open="panelOpen" :codes="panel.codes" :single="panel.single"
    @close="closePanel" @closed="clearPanel" @saved="afterMutation" />
  <RedeemCleanupDrawer v-else-if="panel?.kind === 'cleanup'" :open="panelOpen" :type="panel.type" :search="panel.search"
    @close="closePanel" @closed="clearPanel" @removed="afterMutation" />
</template>
