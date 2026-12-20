<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CopyOutlined, DeleteOutlined, EyeOutlined, FilterOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import { useClipboard } from '@/composables/useClipboard'
import type { PromptAuditEvent, PromptEventFilters } from '../types'
import { cloneData, emptyEventFilters, SCANNER_CATALOG } from '../viewModel'

const props = defineProps<{
  events: PromptAuditEvent[]; total: number; page: number; pageSize: number
  filters: PromptEventFilters; selectedIds: number[]; loading: boolean; error: string; deleting?: boolean; active?: boolean
}>()
const emit = defineEmits<{
  'filters-change': [value: PromptEventFilters]
  search: [value: PromptEventFilters]
  selection: [value: number[]]
  page: [value: number]
  'page-size': [value: number]
  view: [id: number]
  delete: [id: number]
  'batch-delete': []
  'preview-delete': []
}>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const local = reactive(cloneData(props.filters))
watch(() => props.filters, value => Object.assign(local, value))
const advanced = shallowRef(false)
let searchTimer: ReturnType<typeof setTimeout> | undefined
const DECISIONS = ['pass', 'flag', 'critical']
const LEVELS = ['low', 'medium', 'high', 'critical']
const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('admin.promptAudit.events.time'), width: 150, class: 'audit-numeric' },
  { key: 'result', label: t('admin.promptAudit.events.result'), width: 152 },
  { key: 'identity', label: t('admin.promptAudit.events.identity'), width: 194 },
  { key: 'route', label: t('admin.promptAudit.events.route'), width: 174 },
  { key: 'preview', label: t('admin.promptAudit.events.preview') },
  { key: 'actions', label: t('admin.promptAudit.common.actions'), width: 92, align: 'center' },
])
const filtersActive = computed(() => Object.values(local).some(Boolean))
const advancedFields = [
  { key: 'endpoint', name: 'endpoint' }, { key: 'group_id', name: 'groupId' },
  { key: 'user_id', name: 'userId' }, { key: 'api_key_id', name: 'apiKeyId' },
  { key: 'request_id', name: 'requestId' }, { key: 'prompt_hash', name: 'promptHash' },
  { key: 'start_at', name: 'startAt', type: 'datetime-local' }, { key: 'end_at', name: 'endAt', type: 'datetime-local' },
] as const
const advancedActive = computed(() => advancedFields.some(field => local[field.key]))
const decisions = computed(() => [
  { value: '', label: t('admin.promptAudit.events.allDecisions') },
  ...DECISIONS.map(value => ({ value, label: t('admin.promptAudit.decisions.' + value) })),
])
const levels = computed(() => [
  { value: '', label: t('admin.promptAudit.events.allRiskLevels') },
  ...LEVELS.map(value => ({ value, label: t('admin.promptAudit.riskLevels.' + value) })),
])

function apply() {
  clearTimeout(searchTimer)
  searchTimer = undefined
  if (props.active === false) return
  const value = cloneData(local)
  emit('filters-change', value)
  emit('search', value)
}
function reset() {
  Object.assign(local, emptyEventFilters())
  apply()
}
function setText(key: keyof PromptEventFilters, value: string) {
  local[key] = value
  clearTimeout(searchTimer)
  searchTimer = setTimeout(apply, 300)
}
function turnPage(page: number, size: number) {
  if (searchTimer) {
    apply()
    return
  }
  if (size !== props.pageSize) emit('page-size', size)
  else emit('page', page)
}
function select(keys: (string | number)[]) {
  emit('selection', keys.map(Number))
}
function formatDate(value: string) {
  const date = new Date(value)
  return Number.isFinite(date.getTime()) ? new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'medium' }).format(date) : '—'
}
function formatDecision(event: PromptAuditEvent) {
  const decision = DECISIONS.includes(event.decision) ? t('admin.promptAudit.decisions.' + event.decision) : event.decision
  const level = LEVELS.includes(event.risk_level) ? t('admin.promptAudit.riskLevels.' + event.risk_level) : event.risk_level
  return [decision, level].filter(Boolean).join(' · ')
}
function formatCategories(categories: string[]) {
  return categories.map(category => SCANNER_CATALOG.some(scanner => scanner.id === category) ? t('admin.promptAudit.scanners.' + category) : category).join(' · ')
}
function identities(event: PromptAuditEvent) {
  return [
    { name: 'user', value: event.snapshot.username },
    { name: 'email', value: event.snapshot.user_email },
    { name: 'apiKey', value: event.snapshot.api_key_name },
  ].filter(item => item.value)
}
function requestFilterDelete() {
  if (searchTimer) apply()
  emit('preview-delete')
}
watch(() => props.active, active => {
  if (!active) {
    clearTimeout(searchTimer)
    searchTimer = undefined
    Object.assign(local, props.filters)
  }
})
onBeforeUnmount(() => clearTimeout(searchTimer))
</script>

<template>
  <section>
    <div class="audit-toolbar">
      <AntInput :value="local.keyword" class="audit-search" allow-clear
        :placeholder="t('admin.promptAudit.events.keyword')" :aria-label="t('admin.promptAudit.events.keyword')"
        @update:value="setText('keyword', $event)" @press-enter="apply">
        <template #prefix><SearchOutlined aria-hidden="true" /></template>
      </AntInput>
      <AntSelect v-model:value="local.decision" class="audit-picker" :options="decisions" :aria-label="t('admin.promptAudit.events.decision')" @change="apply" />
      <AntSelect v-model:value="local.risk_level" class="audit-picker" :options="levels" :aria-label="t('admin.promptAudit.events.risk')" @change="apply" />
      <AntButton :type="advanced || advancedActive ? 'primary' : 'default'" :aria-expanded="advanced" aria-controls="prompt-event-filters" @click="advanced = !advanced">
        <template #icon><FilterOutlined aria-hidden="true" /></template>{{ t('admin.securityAudit.moreFilters') }}
      </AntButton>
      <AntButton v-if="filtersActive" type="text" @click="reset">{{ t('common.reset') }}</AntButton>
      <AntButton class="audit-toolbar-end" danger :disabled="deleting" data-test="filter-delete" @click="requestFilterDelete">
        {{ t('admin.promptAudit.events.deleteByFilter') }}
      </AntButton>
    </div>
    <div v-if="advanced" id="prompt-event-filters" class="audit-fields audit-advanced">
      <label v-for="field in advancedFields" :key="field.key" class="audit-field">
        <span>{{ t('admin.promptAudit.events.' + field.name) }}</span>
        <AntInput :value="local[field.key]" :type="'type' in field ? field.type : 'text'"
          :inputmode="field.key.endsWith('_id') && field.key !== 'request_id' ? 'numeric' : undefined"
          :aria-label="t('admin.promptAudit.events.' + field.name)"
          @update:value="setText(field.key, $event)" @press-enter="apply" />
      </label>
    </div>
    <div v-if="selectedIds.length" class="audit-batch">
      <span>{{ t('admin.securityAudit.selected', { count: selectedIds.length }) }}</span>
      <div class="audit-actions">
        <AntButton size="small" type="text" @click="$emit('selection', [])">{{ t('admin.securityAudit.discard') }}</AntButton>
        <AntButton size="small" danger :disabled="deleting || loading" @click="$emit('batch-delete')">
          {{ t('admin.promptAudit.events.deleteSelected', { count: selectedIds.length }) }}
        </AntButton>
      </div>
    </div>
    <AntAlert v-if="error" class="audit-alert" type="error" show-icon :message="error" />
    <DataTable :columns="columns" :data="error ? [] : events" :loading="loading" :fixed-width="995" selectable
      :selected-keys="selectedIds" :selection-label="row => t('admin.promptAudit.events.selectEvent', { id: row.id })"
      :sticky-first-column="false" :sticky-actions-column="false" @update:selected-keys="select">
      <template #cell-created_at="{ value }">{{ formatDate(value) }}</template>
      <template #cell-result="{ row }">
        <AntTag :color="row.decision === 'critical' ? 'error' : row.decision === 'flag' ? 'warning' : 'success'">{{ formatDecision(row) }}</AntTag>
        <small v-if="row.categories?.length" class="audit-cell-meta line-clamp-2">{{ formatCategories(row.categories) }}</small>
      </template>
      <template #cell-identity="{ row }">
        <div v-for="identity in identities(row)" :key="identity.name" class="audit-identity">
          <span class="audit-wrap" :title="t('admin.promptAudit.events.' + identity.name)">{{ identity.value }}</span>
          <AntButton type="text" size="small" :aria-label="t('common.copy') + ' ' + t('admin.promptAudit.events.' + identity.name)" @click="copyToClipboard(identity.value)">
            <template #icon><CopyOutlined aria-hidden="true" /></template>
          </AntButton>
        </div>
        <span v-if="!identities(row).length">—</span>
      </template>
      <template #cell-route="{ row }">
        <span class="audit-wrap">{{ row.snapshot.endpoint || '—' }}</span>
        <small class="audit-cell-meta">{{ [row.snapshot.model, row.snapshot.group_name].filter(Boolean).join(' · ') }}</small>
        <small class="audit-cell-meta">{{ [row.snapshot.protocol, row.snapshot.stage || 'http'].filter(Boolean).join(' · ') }}</small>
      </template>
      <template #cell-preview="{ row }">
        <AntButton type="link" class="audit-plain-link" @click="$emit('view', row.id)">
          <span class="line-clamp-2">{{ row.snapshot.redacted_preview || '—' }}</span>
        </AntButton>
      </template>
      <template #cell-actions="{ row }">
        <div class="audit-row-actions">
          <AntButton type="text" class="audit-row-action" @click="$emit('view', row.id)">
            <template #icon><EyeOutlined aria-hidden="true" /></template>{{ t('common.view') }}
          </AntButton>
          <AntButton type="text" danger class="audit-row-action" :disabled="deleting || loading" @click="$emit('delete', row.id)">
            <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('common.delete') }}
          </AntButton>
        </div>
      </template>
      <template #empty>
        <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="error ? t('admin.securityAudit.unavailable') : t('admin.promptAudit.events.empty')">
          <AntButton v-if="filtersActive && !error" type="link" @click="reset">{{ t('common.reset') }}</AntButton>
        </AntEmpty>
      </template>
    </DataTable>
    <footer v-if="!error && total" class="audit-table-footer">
      <span class="audit-form-note">{{ t('admin.securityAudit.resultCount', { count: total }) }}</span>
      <AntPagination size="small" :current="page" :page-size="pageSize" :total="total" show-less-items show-size-changer
        :page-size-options="['10', '20', '50', '100']" :disabled="loading" @change="turnPage" />
    </footer>
  </section>
</template>
