<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { DeleteOutlined, EditOutlined, LinkOutlined, PlusOutlined } from '@ant-design/icons-vue'
import { useMediaQuery } from '@vueuse/core'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSelect from 'ant-design-vue/es/select'
import AntTable, { type TableProps } from 'ant-design-vue/es/table'
import type { ColumnsType } from 'ant-design-vue/es/table/interface'
import AntTag from 'ant-design-vue/es/tag'
import { useI18n } from 'vue-i18n'
import promoAPI from '@/api/admin/promo'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import type { PromoCode } from '@/types'
import { formatCurrency, formatDateTimeToMinute } from '@/utils/format'
import CodeText from './CodeText.vue'
import CodeToolbar from './CodeToolbar.vue'
import PromoBatchEditDrawer from './PromoBatchEditDrawer.vue'
import PromoEditorDrawer from './PromoEditorDrawer.vue'
import PromoRecordsDrawer from './PromoRecordsDrawer.vue'
import { errorMessage, promoRegisterLink, promoStatus, promoUsage } from './codePresentation'
import { useCodeList } from './useCodeList'

type Panel = { kind: 'editor'; code?: PromoCode } | { kind: 'records'; code: PromoCode } | { kind: 'batch'; ids: number[] }
type ViewRow = { id: number; item: PromoCode }

const { t, locale } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()
const compact = useMediaQuery('(max-width: 640px)')
const status = ref<PromoCode['status']>()
const selected = ref<number[]>([])
const batchLimit = 1000
const { rows, loading, failed, search, searchTerm, page, size, total, load, changePage, changeSize, applyFilters, updateSearch, sortable, changeSort } =
  useCodeList<PromoCode>('created_at', (page, size, query, signal) => promoAPI.list(page, size, { ...query, status: status.value }, { signal }),
    () => { selected.value = [] })
const tableRows = computed<ViewRow[]>(() => rows.value.map(item => ({ id: item.id, item })))
const hasFilters = computed(() => Boolean(status.value || searchTerm.value))
const statusOptions = computed(() => [
  { value: 'active', label: t('admin.promo.statusActive') },
  { value: 'disabled', label: t('admin.promo.statusDisabled') },
])
const dateLabel = (date?: string | null) => formatDateTimeToMinute(date, locale.value)
const columns = computed<ColumnsType<ViewRow>>(() => [
  { key: 'code', title: t('admin.promo.columns.code') },
  ...(!compact.value ? [
    { ...sortable('bonus_amount'), title: t('admin.codes.registrationBonus'), width: 102 },
    { key: 'usage', title: t('admin.codes.useCount'), width: 105 },
    { ...sortable('status'), title: t('admin.promo.columns.status'), width: 92 },
    { ...sortable('expires_at'), title: t('admin.promo.columns.expiresAt'), width: 133 },
    { ...sortable('created_at'), title: t('admin.promo.columns.createdAt'), width: 133 },
  ] : []),
  { key: 'actions', title: t('common.actions'), align: 'center', width: compact.value ? 126 : 153 },
])
const selection = computed<TableProps<ViewRow>['rowSelection']>(() => ({
  columnWidth: 38,
  preserveSelectedRowKeys: true,
  selectedRowKeys: selected.value,
  getCheckboxProps: () => ({ disabled: loading.value }),
  onChange: keys => { selected.value = keys.filter(key => typeof key === 'number') },
}))

function resetFilters() {
  status.value = undefined
  search.value = ''
  applyFilters()
}

const panel = shallowRef<Panel>()
const panelOpen = ref(false)
function openPanel(next: Panel) { panel.value = next; panelOpen.value = true }
function closePanel() { panelOpen.value = false }
function clearPanel() { if (!panelOpen.value) panel.value = undefined }
function afterSave(created: boolean) {
  if (created) {
    changePage(1)
  } else {
    appStore.showSuccess(t('admin.promo.codeUpdated'))
    closePanel()
    void load()
  }
}
function afterBatchSave(updated: number) {
  selected.value = []
  closePanel()
  appStore.showSuccess(t('admin.codes.promoBatchSaved', { count: updated }))
  void load()
}

const deleting = ref<number>()
async function remove(code: PromoCode) {
  if (deleting.value != null) return
  deleting.value = code.id
  try {
    await promoAPI.delete(code.id)
    selected.value = selected.value.filter(id => id !== code.id)
    appStore.showSuccess(t('admin.promo.codeDeleted'))
    void load()
  } catch (error) {
    appStore.showError(errorMessage(error, t('admin.promo.failedToDelete')))
  } finally {
    deleting.value = undefined
  }
}

function copyLink(code: PromoCode) {
  return copyToClipboard(promoRegisterLink(code), t('admin.promo.registerLinkCopied'))
}
</script>

<template>
  <CodeToolbar :search="search" :placeholder="t('admin.promo.searchCodes')" :loading="loading" :selected-count="selected.length"
    :batch-disabled="failed" :batch-limit="batchLimit" @search="updateSearch" @submit-search="applyFilters" @refresh="load"
    @clear-selection="selected = []" @edit-selection="openPanel({ kind: 'batch', ids: [...selected] })">
    <template #filters>
      <AntSelect class="code-filter code-filter--promo" v-model:value="status" :options="statusOptions"
        :placeholder="t('admin.codes.promoStatusFilter')" :aria-label="t('admin.codes.promoStatusFilter')" allow-clear @change="applyFilters" />
    </template>
    <template #actions>
      <AntButton type="primary" @click="openPanel({ kind: 'editor' })">
        <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('admin.promo.createCode') }}
      </AntButton>
    </template>
  </CodeToolbar>

  <AntAlert v-if="failed" class="code-list-error" type="warning" show-icon :message="t('admin.promo.failedToLoad')">
    <template #action><AntButton type="link" size="small" @click="load">{{ t('common.tryAgain') }}</AntButton></template>
  </AntAlert>
  <template v-else>
    <AntTable class="code-table" row-key="id" size="middle" :columns="columns" :data-source="tableRows" :row-selection="selection"
      :loading="loading" :pagination="false" table-layout="fixed" :scroll="{ x: compact ? '100%' : 930 }"
      :show-sorter-tooltip="false" @change="changeSort">
      <template #bodyCell="{ column, record: { item: row } }">
        <div v-if="column.key === 'code'" class="code-identity">
          <CodeText :value="row.code" />
          <span v-if="row.notes" class="code-caption code-notes" :title="row.notes">{{ row.notes }}</span>
          <div v-if="compact" class="code-inline-meta">
            <AntTag :color="promoStatus(row).color">{{ t('admin.promo.' + promoStatus(row).label) }}</AntTag>
            <span class="code-money">{{ formatCurrency(row.bonus_amount) }}</span>
            <AntButton type="link" size="small" class="code-inline-link" :aria-label="t('admin.codes.usagesFor', { code: row.code })"
              @click="openPanel({ kind: 'records', code: row })">{{ promoUsage(row) }}</AntButton>
          </div>
        </div>
        <span v-else-if="column.key === 'bonus_amount'" class="code-money">{{ formatCurrency(row.bonus_amount) }}</span>
        <AntButton v-else-if="column.key === 'usage'" type="link" size="small" class="code-inline-link"
          :aria-label="t('admin.codes.usagesFor', { code: row.code })" :title="t('admin.promo.viewUsages')"
          @click="openPanel({ kind: 'records', code: row })">{{ promoUsage(row) }}</AntButton>
        <AntTag v-else-if="column.key === 'status'" :color="promoStatus(row).color">{{ t('admin.promo.' + promoStatus(row).label) }}</AntTag>
        <time v-else-if="column.key === 'expires_at' && row.expires_at" class="code-date" :datetime="row.expires_at">{{ dateLabel(row.expires_at) }}</time>
        <span v-else-if="column.key === 'expires_at'" class="code-caption">{{ t('admin.promo.neverExpires') }}</span>
        <time v-else-if="column.key === 'created_at'" class="code-date" :datetime="row.created_at">{{ dateLabel(row.created_at) }}</time>
        <div v-else-if="column.key === 'actions'" class="code-row-actions">
          <AntButton type="text" size="small" :aria-label="t('admin.promo.copyRegisterLink')" :title="t('admin.promo.copyRegisterLink')" @click="copyLink(row)">
            <template #icon><LinkOutlined aria-hidden="true" /></template>{{ t('admin.codes.link') }}
          </AntButton>
          <AntButton type="text" size="small" @click="openPanel({ kind: 'editor', code: row })">
            <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('common.edit') }}
          </AntButton>
          <AntPopconfirm placement="topRight" :title="t('admin.promo.deleteCode')" :description="t('admin.promo.deleteCodeConfirm')"
            :ok-text="t('common.delete')" :ok-button-props="{ danger: true }" :cancel-text="t('common.cancel')" @confirm="remove(row)">
            <AntButton type="text" size="small" danger :loading="deleting === row.id" :disabled="deleting !== undefined && deleting !== row.id">
              <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('common.delete') }}
            </AntButton>
          </AntPopconfirm>
        </div>
      </template>
      <template #emptyText>
        <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
          :description="t(hasFilters ? 'admin.codes.noMatches' : 'admin.promo.createFirstCode')">
          <AntButton v-if="hasFilters" size="small" @click="resetFilters">{{ t('admin.codes.resetFilters') }}</AntButton>
        </AntEmpty>
        <span v-else aria-hidden="true" />
      </template>
    </AntTable>
    <UsagePagination :page="page" :page-size="size" :total="total" :loading="loading"
      @update:page="changePage" @update:page-size="changeSize" />
  </template>
  <PromoEditorDrawer v-if="panel?.kind === 'editor'" :key="panel.code?.id ?? 'new'" :open="panelOpen" :code="panel.code"
    @close="closePanel" @closed="clearPanel" @saved="afterSave" />
  <PromoRecordsDrawer v-else-if="panel?.kind === 'records'" :key="panel.code.id" :open="panelOpen" :code="panel.code"
    @close="closePanel" @closed="clearPanel" />
  <PromoBatchEditDrawer v-else-if="panel?.kind === 'batch'" :open="panelOpen" :ids="panel.ids"
    @close="closePanel" @closed="clearPanel" @saved="afterBatchSave" />
</template>
