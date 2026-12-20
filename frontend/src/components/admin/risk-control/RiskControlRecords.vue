<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { EyeOutlined, FilterOutlined, SearchOutlined, UnlockOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import { useRiskControlWorkspace } from './useRiskControl'

const { t } = useI18n()
const props = defineProps<{ active: boolean }>()
const {
  filters, logs, logsLoading, logsError, pagination, resultOptions, groupFilterOptions, endpointOptions,
  loadLogs, reloadLogsFromFirstPage, onPageChange, onPageSizeChange, openInputDetail, resultColor, resultLabel,
  moderationCategoryLabel, inputSummaryText, formatDateTime, percent, violationCountText,
  latencyText, canUnbanRow, unbanningUserID, unbanUser,
} = useRiskControlWorkspace()
const advanced = shallowRef(false)
const activeFilters = computed(() => Object.values(filters).some(Boolean))
let searchTimer: ReturnType<typeof setTimeout> | undefined
const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('admin.riskControl.table.time'), width: 138, class: 'audit-numeric' },
  { key: 'result', label: t('admin.riskControl.table.result'), width: 112 },
  { key: 'user', label: t('admin.riskControl.table.user'), width: 142 },
  { key: 'route', label: t('admin.riskControl.table.endpoint'), width: 145 },
  { key: 'input', label: t('admin.riskControl.table.input') },
  { key: 'action', label: t('admin.riskControl.table.actionMeta'), width: 110 },
  { key: 'latency', label: t('admin.riskControl.table.latency'), width: 92, class: 'audit-numeric' },
  { key: 'actions', label: t('common.actions'), width: 108, align: 'center' },
])

function refresh() {
  clearTimeout(searchTimer)
  reloadLogsFromFirstPage()
}

function search(value: string) {
  filters.search = value.trim()
  clearTimeout(searchTimer)
  searchTimer = setTimeout(refresh, 300)
}

function reset() {
  Object.assign(filters, { result: '', group_id: 0, endpoint: '', search: '', from: '', to: '' })
  refresh()
}

function turnPage(page: number, size: number) {
  clearTimeout(searchTimer)
  if (size !== pagination.page_size) onPageSizeChange(size)
  else onPageChange(page)
}

onBeforeUnmount(() => clearTimeout(searchTimer))
watch(() => props.active, active => { if (!active) clearTimeout(searchTimer) })
</script>

<template>
  <div>
    <div class="audit-toolbar">
      <AntInput class="audit-search" :value="filters.search" allow-clear
        :aria-label="t('admin.riskControl.filters.search')" :placeholder="t('admin.riskControl.filters.search')"
        @update:value="search" @press-enter="refresh">
        <template #prefix><SearchOutlined aria-hidden="true" /></template>
      </AntInput>
      <AntSelect v-model:value="filters.result" class="audit-picker" data-test="log-result-filter"
        :options="resultOptions" :aria-label="t('admin.riskControl.table.result')" @change="refresh" />
      <AntSelect v-model:value="filters.group_id" class="audit-picker" show-search option-filter-prop="label"
        :options="groupFilterOptions" :aria-label="t('admin.riskControl.table.group')" @change="refresh" />
      <AntButton :type="advanced || filters.endpoint || filters.from || filters.to ? 'primary' : 'default'"
        :aria-expanded="advanced" aria-controls="moderation-advanced" @click="advanced = !advanced">
        <template #icon><FilterOutlined aria-hidden="true" /></template>{{ t('admin.securityAudit.moreFilters') }}
      </AntButton>
      <AntButton v-if="activeFilters" type="text" @click="reset">{{ t('common.reset') }}</AntButton>
    </div>
    <div v-if="advanced" id="moderation-advanced" class="audit-fields audit-advanced">
      <label class="audit-field">
        <span>{{ t('admin.riskControl.table.endpoint') }}</span>
        <AntSelect v-model:value="filters.endpoint" :options="endpointOptions" :aria-label="t('admin.riskControl.table.endpoint')" @change="refresh" />
      </label>
      <label class="audit-field">
        <span>{{ t('admin.riskControl.filters.from') }}</span>
        <AntInput v-model:value="filters.from" type="datetime-local" @change="refresh" />
      </label>
      <label class="audit-field">
        <span>{{ t('admin.riskControl.filters.to') }}</span>
        <AntInput v-model:value="filters.to" type="datetime-local" @change="refresh" />
      </label>
    </div>
    <AntAlert v-if="logsError" class="audit-alert" type="error" show-icon :message="logsError">
      <template #action><AntButton size="small" @click="loadLogs">{{ t('common.refresh') }}</AntButton></template>
    </AntAlert>
    <DataTable :columns="columns" :data="logsError ? [] : logs" :loading="logsLoading"
      :fixed-width="970" :sticky-first-column="false" :sticky-actions-column="false">
      <template #cell-created_at="{ value }">{{ formatDateTime(value) }}</template>
      <template #cell-result="{ row }">
        <AntTag :color="resultColor(row)">{{ resultLabel(row) }}</AntTag>
        <small v-if="row.highest_category" class="audit-cell-meta">{{ moderationCategoryLabel(row.highest_category, row.engine_meta?.category_names) }} · {{ percent(row.highest_score) }}</small>
        <small v-if="row.matched_keyword" class="audit-cell-meta" :title="row.matched_keyword">{{ t('admin.riskControl.matchedKeyword') }}：{{ row.matched_keyword }}</small>
      </template>
      <template #cell-user="{ row }">
        <span class="audit-wrap">{{ row.user_email || '—' }}</span>
        <small v-if="row.user_id || row.api_key_name" class="audit-cell-meta">
          {{ [row.user_id && `UID ${row.user_id}`, row.api_key_name].filter(Boolean).join(' · ') }}
        </small>
      </template>
      <template #cell-route="{ row }">
        <span class="audit-wrap">{{ row.endpoint || '—' }}</span>
        <small class="audit-cell-meta">{{ [row.group_name, row.provider, row.model].filter(Boolean).join(' · ') || '—' }}</small>
      </template>
      <template #cell-input="{ row }">
        <AntButton type="link" class="audit-plain-link" :aria-label="t('admin.riskControl.inputDetailTitle')" @click="openInputDetail(row)">
          <span class="line-clamp-2">{{ inputSummaryText(row) }}</span>
        </AntButton>
      </template>
      <template #cell-action="{ row }">
        <span>{{ violationCountText(row) }}</span>
        <small class="audit-cell-meta">{{ row.email_sent ? t('admin.riskControl.emailSent') : t('admin.riskControl.emailNotSent') }}</small>
        <small v-if="row.auto_banned" class="audit-cell-meta">{{ t('admin.riskControl.autoBanned') }}</small>
      </template>
      <template #cell-latency="{ row }">
        <span>{{ latencyText(row.upstream_latency_ms) }}</span>
        <small v-if="row.queue_delay_ms != null" class="audit-cell-meta">{{ t('admin.riskControl.queueDelay', { ms: row.queue_delay_ms }) }}</small>
      </template>
      <template #cell-actions="{ row }">
        <div class="audit-row-actions">
          <AntButton type="text" class="audit-row-action" @click="openInputDetail(row)">
            <template #icon><EyeOutlined aria-hidden="true" /></template>{{ t('common.view') }}
          </AntButton>
          <AntButton v-if="canUnbanRow(row)" type="text" class="audit-row-action" :loading="unbanningUserID === row.user_id"
            :disabled="unbanningUserID !== null && unbanningUserID !== row.user_id" @click="unbanUser(row)">
            <template #icon><UnlockOutlined aria-hidden="true" /></template>{{ t('admin.riskControl.unbanUser') }}
          </AntButton>
        </div>
      </template>
      <template #empty>
        <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="logsError ? t('admin.securityAudit.unavailable') : t('admin.riskControl.emptyLogs')">
          <AntButton v-if="activeFilters && !logsError" type="link" @click="reset">{{ t('common.reset') }}</AntButton>
        </AntEmpty>
      </template>
    </DataTable>
    <footer v-if="!logsError && pagination.total" class="audit-table-footer">
      <span class="audit-form-note">{{ t('admin.securityAudit.resultCount', { count: pagination.total }) }}</span>
      <AntPagination size="small" :current="pagination.page" :page-size="pagination.page_size" :total="pagination.total"
        :page-size-options="['10', '20', '50', '100']" show-size-changer show-less-items :disabled="logsLoading" @change="turnPage" />
    </footer>
  </div>
</template>
