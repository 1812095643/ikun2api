<script setup lang="ts">
import { computed, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { DownloadOutlined, FileSearchOutlined, MessageOutlined, ReloadOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import type { UserRequestAuditGroupStat } from '@/api/admin/userRequestAudit'
import AuditConfirmDrawer from '@/components/admin/business/AuditConfirmDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import RequestAuditFilters from '@/components/admin/request-audit/RequestAuditFilters.vue'
import RequestAuditStorageDrawer from '@/components/admin/request-audit/RequestAuditStorageDrawer.vue'
import RequestAuditExportDrawer from '@/components/admin/request-audit/RequestAuditExportDrawer.vue'
import RequestAuditReadingDrawers from '@/components/admin/request-audit/RequestAuditReadingDrawers.vue'
import { useUserRequestAudit } from '@/components/admin/request-audit/useUserRequestAudit'
import { conversationTitle, formatAuditTime, requestStatus } from '@/components/admin/request-audit/auditDisplay'

const props = withDefaults(defineProps<{ active?: boolean }>(), { active: true })
const { t } = useI18n()
const workspace = useUserRequestAudit(toRef(props, 'active'))
const {
  section, setSection, items, loading, total, page, pageSize, changePage, listError, statsError,
  selectedConversationIDs, loadConversation, openDetail, protocolLabel, status, savedConfig,
  groupStats, groupLoading, filters, search, resetFilters, openStorage, openExports, clearArchives, clearConfirmVisible, clearing,
} = workspace
const sections = computed(() => [
  { value: 'records', label: t('admin.userRequestAudit.recordsTab') },
  { value: 'groups', label: t('admin.userRequestAudit.groupsTab') },
])
const columns = computed<Column[]>(() => [
  { key: 'conversation', label: t('admin.userRequestAudit.conversation') },
  { key: 'route', label: t('admin.userRequestAudit.filters.requested_model'), width: 190 },
  { key: 'request_count', label: t('admin.userRequestAudit.requestCount'), width: 82, align: 'right', class: 'audit-numeric' },
  { key: 'status', label: t('admin.userRequestAudit.status'), width: 96 },
  { key: 'created_at', label: t('admin.userRequestAudit.created'), width: 154, class: 'audit-numeric' },
  { key: 'actions', label: t('common.actions'), width: 108, align: 'center' },
])
const groupColumns = computed<Column[]>(() => [
  { key: 'group', label: t('admin.userRequestAudit.group') },
  ...([
    ['count', 'total'], ['completed', 'completed'], ['failed', 'failed'], ['input_total', 'inputTokens'], ['output_total', 'outputTokens'],
  ] as const).map(([key, label]) => ({ key, label: t('admin.userRequestAudit.' + label), width: 92, align: 'right' as const, class: 'audit-numeric', formatter: (value: number) => value.toLocaleString() })),
  { key: 'latest_at', label: t('admin.userRequestAudit.latest'), width: 160, class: 'audit-numeric' },
])
const hasFilters = computed(() => Object.values(filters).some(Boolean))
const activeCount = computed(() => savedConfig.value?.group_ids.length ?? 0)

function narrowToGroup(row: UserRequestAuditGroupStat) {
  if (!row.group_id && !row.group_name) return
  filters.group_id = row.group_id ? String(row.group_id) : ''
  filters.group_name = row.group_id ? '' : (row.group_name ?? '')
  setSection('records')
}

function groupKey(row: UserRequestAuditGroupStat) {
  return String(row.group_id ?? 'none') + '-' + (row.group_name ?? '')
}
</script>

<template>
  <section class="audit-surface">
    <header class="audit-toolbar">
      <AntSegmented :value="section" class="ikun-page-switcher" :options="sections" @update:value="setSection" />
      <div class="audit-actions audit-toolbar-end">
        <AntButton :loading="section === 'records' ? loading : groupLoading" @click="search()">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
        </AntButton>
        <AntButton @click="openExports">
          <template #icon><DownloadOutlined aria-hidden="true" /></template>{{ t('admin.userRequestAudit.exportTitle') }}
        </AntButton>
        <AntButton type="primary" @click="openStorage">
          <template #icon><SettingOutlined aria-hidden="true" /></template>{{ t('admin.securityAudit.archiveSettings') }}
        </AntButton>
      </div>
    </header>
    <RequestAuditFilters :workspace="workspace" :active="active" />
    <AntAlert v-if="status?.recording_paused" class="audit-alert" type="warning" show-icon :message="t('admin.userRequestAudit.recordingPaused') + ' ' + (status.pause_reason ?? '')">
      <template #action><AntButton type="link" size="small" @click="openStorage">{{ t('admin.securityAudit.archiveSettings') }}</AntButton></template>
    </AntAlert>
    <div v-else-if="savedConfig && section === 'records'" class="audit-capture-line">
      <AntTag :color="activeCount ? 'success' : 'default'">{{ t(activeCount ? 'admin.userRequestAudit.captureEnabled' : 'admin.userRequestAudit.captureDisabled') }}</AntTag>
      <AntButton type="link" class="audit-plain-link" @click="openStorage">{{ t('admin.userRequestAudit.captureCount', { count: activeCount }) }}</AntButton>
    </div>
    <template v-if="section === 'records'">
      <div v-if="selectedConversationIDs.length" class="audit-batch">
        <span>{{ t('admin.securityAudit.selected', { count: selectedConversationIDs.length }) }}</span>
        <div class="audit-actions">
          <AntButton type="text" size="small" @click="selectedConversationIDs = []">{{ t('admin.userRequestAudit.clearSelection') }}</AntButton>
          <AntButton size="small" @click="openExports">{{ t('admin.userRequestAudit.exportSelected', { count: selectedConversationIDs.length }) }}</AntButton>
        </div>
      </div>
      <AntAlert v-if="listError" class="audit-alert" type="error" show-icon :message="listError" />
      <DataTable :columns="columns" :data="listError ? [] : items" :loading="loading" :fixed-width="900" selectable
        :selected-keys="selectedConversationIDs" :selection-label="row => t('admin.userRequestAudit.selectConversation', { id: row.id })"
        :sticky-first-column="false" :sticky-actions-column="false" @update:selected-keys="selectedConversationIDs = $event.map(Number)">
        <template #cell-conversation="{ row }">
          <AntButton type="link" class="audit-plain-link" :title="row.conversation_key || conversationTitle(row)" @click="loadConversation(row.id)">
            <span class="line-clamp-2">{{ conversationTitle(row) }}</span>
          </AntButton>
          <small class="audit-cell-meta">{{ row.user_label || (row.user_id ? 'UID ' + row.user_id : '—') }}</small>
        </template>
        <template #cell-route="{ row }">
          <span class="audit-wrap">{{ row.requested_model || '—' }}</span>
          <small class="audit-cell-meta">{{ [protocolLabel(row.protocol), row.group_name].filter(Boolean).join(' · ') }}</small>
          <small v-if="row.endpoint" class="audit-cell-meta">{{ row.endpoint }}</small>
        </template>
        <template #cell-request_count="{ value }">{{ (value ?? 1).toLocaleString() }}</template>
        <template #cell-status="{ row }">
          <AntTag :color="requestStatus(row.status).color">{{ requestStatus(row.status).key ? t('admin.userRequestAudit.' + requestStatus(row.status).key) : row.status || '—' }}</AntTag>
        </template>
        <template #cell-created_at="{ value }">{{ formatAuditTime(value) }}</template>
        <template #cell-actions="{ row }">
          <div class="audit-row-actions">
            <AntButton type="text" class="audit-row-action" @click="loadConversation(row.id)">
              <template #icon><MessageOutlined aria-hidden="true" /></template>{{ t('admin.userRequestAudit.readConversation') }}
            </AntButton>
            <AntButton type="text" class="audit-row-action" @click="openDetail(row.id)">
              <template #icon><FileSearchOutlined aria-hidden="true" /></template>{{ t('admin.userRequestAudit.detail') }}
            </AntButton>
          </div>
        </template>
        <template #empty>
          <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t(listError ? 'admin.securityAudit.unavailable' : 'admin.userRequestAudit.empty')">
            <AntButton v-if="hasFilters && !listError" type="link" @click="resetFilters">{{ t('common.reset') }}</AntButton>
          </AntEmpty>
        </template>
      </DataTable>
      <footer v-if="!listError && total" class="audit-table-footer">
        <span class="audit-form-note">{{ t('admin.securityAudit.resultCount', { count: total }) }}</span>
        <AntPagination size="small" :current="page" :page-size="pageSize" :total="total" :disabled="loading"
          :page-size-options="['10', '20', '50', '100']" show-size-changer show-less-items @change="changePage" />
      </footer>
    </template>
    <template v-else>
      <AntAlert v-if="statsError" class="audit-alert" type="error" show-icon :message="statsError" />
      <DataTable :columns="groupColumns" :data="statsError ? [] : groupStats" :loading="groupLoading" :row-key="groupKey"
        :fixed-width="800" :sticky-first-column="false" :sticky-actions-column="false">
        <template #cell-group="{ row }">
          <AntButton v-if="row.group_id || row.group_name" type="link" class="audit-plain-link" @click="narrowToGroup(row)">{{ row.group_name || '#' + row.group_id }}</AntButton>
          <span v-else>—</span>
        </template>
        <template #cell-latest_at="{ value }">{{ formatAuditTime(value) }}</template>
        <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t(statsError ? 'admin.securityAudit.unavailable' : 'admin.userRequestAudit.emptyGroups')" /></template>
      </DataTable>
    </template>

    <RequestAuditReadingDrawers :active="active" :workspace="workspace" />
    <RequestAuditStorageDrawer :active="active" :workspace="workspace" />
    <RequestAuditExportDrawer :active="active" :workspace="workspace" />
    <AuditConfirmDrawer :open="active && clearConfirmVisible" :busy="clearing" :title="t('admin.userRequestAudit.clearAll')"
      :message="t('admin.userRequestAudit.clearConfirm')" :confirm-text="t('admin.userRequestAudit.clearAll')"
      @confirm="clearArchives" @close="clearConfirmVisible = false" />
  </section>
</template>
