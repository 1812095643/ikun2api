<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntModal from 'ant-design-vue/es/modal'
import AntMenu, { MenuDivider, MenuItem } from 'ant-design-vue/es/menu'
import {
  DeleteOutlined, DownOutlined, DownloadOutlined, EditOutlined, PauseCircleOutlined,
  PlayCircleOutlined, ReloadOutlined, SyncOutlined,
} from '@ant-design/icons-vue'

defineProps<{
  selectedIds: number[]
  totalResults: number
  selectingAll: boolean
  allResultsSelected: boolean
  loading?: boolean
  pending?: boolean
  filtered?: boolean
  pageSelected?: boolean
  previewing?: boolean
}>()
const emit = defineEmits<{
  delete: []
  'edit-selected': []
  'edit-filtered': []
  clear: []
  'select-page': []
  'select-all-results': []
  'toggle-schedulable': [value: boolean]
  'reset-status': []
  'refresh-token': []
  'probe-upstream-billing': []
  export: []
}>()
const { t } = useI18n()
const confirmations = {
  delete: { label: 'admin.accounts.bulkActions.delete', message: 'admin.accounts.bulkActions.confirmDelete' },
  'reset-status': { label: 'admin.accounts.bulkActions.resetStatus', message: 'admin.accounts.bulkActions.confirmResetStatus' },
  'refresh-token': { label: 'admin.accounts.bulkActions.refreshToken', message: 'admin.accounts.bulkActions.confirmRefreshToken' },
}
const confirming = ref<keyof typeof confirmations>()

function confirmAction() {
  if (confirming.value === 'delete') emit('delete')
  if (confirming.value === 'reset-status') emit('reset-status')
  if (confirming.value === 'refresh-token') emit('refresh-token')
  confirming.value = undefined
}
</script>

<template>
  <div class="bulk-bar" :class="{ 'has-selection': selectedIds.length }">
    <div class="bulk-scope">
      <strong v-if="selectedIds.length" aria-live="polite">
        <SyncOutlined v-if="pending" spin />
        {{ t(allResultsSelected ? 'admin.accounts.bulkActions.selectedAll' : 'admin.accounts.bulkActions.selected', { count: selectedIds.length }) }}
      </strong>
      <h2 v-else>{{ t('admin.accounts.listTitle') }}</h2>
      <AntButton v-if="!pageSelected && totalResults > 0" class="select-page" type="link" size="small"
        :disabled="loading || selectingAll" @click="emit('select-page')">
        {{ t('admin.accounts.bulkActions.selectCurrentPage') }}
      </AntButton>
      <AntButton v-if="!allResultsSelected && totalResults > selectedIds.length" type="link" size="small"
        :disabled="loading || previewing" :loading="selectingAll" @click="emit('select-all-results')">
        {{ selectingAll ? t('admin.accounts.bulkActions.selectingAll') : t('admin.accounts.bulkActions.selectAllResults', { count: totalResults }) }}
      </AntButton>
      <AntButton v-if="selectedIds.length || selectingAll" class="clear-selection" type="link" :disabled="pending" size="small" @click="emit('clear')">
        {{ t('admin.accounts.bulkActions.clear') }}
      </AntButton>
      <AntButton v-else type="link" size="small" :disabled="!totalResults || loading" :loading="previewing" @click="emit('edit-filtered')">
        {{ t(filtered ? 'admin.accounts.bulkActions.editResults' : 'admin.accounts.bulkActions.editAll') }}
      </AntButton>
    </div>
    <div v-if="selectedIds.length" class="bulk-commands" :aria-busy="pending">
      <AntButton type="primary" :disabled="selectingAll || loading" @click="emit('edit-selected')">
        <template #icon><EditOutlined /></template>{{ t('admin.accounts.bulkActions.edit') }}
      </AntButton>
      <AntButton :disabled="selectingAll || loading" @click="emit('toggle-schedulable', true)">
        <template #icon><PlayCircleOutlined /></template>{{ t('admin.accounts.bulkActions.enableScheduling') }}
      </AntButton>
      <AntButton :disabled="selectingAll || loading" @click="emit('toggle-schedulable', false)">
        <template #icon><PauseCircleOutlined /></template>{{ t('admin.accounts.bulkActions.disableScheduling') }}
      </AntButton>
      <AntButton :disabled="selectingAll || loading" @click="emit('probe-upstream-billing')">
        {{ t('admin.accounts.bulkActions.probeUpstreamBilling') }}
      </AntButton>
      <AntDropdown :trigger="['click']" placement="bottomRight" :disabled="selectingAll || loading">
        <AntButton :disabled="selectingAll || loading">{{ t('admin.accounts.moreActions') }}<DownOutlined /></AntButton>
        <template #overlay>
          <AntMenu :selectable="false">
            <MenuItem key="reset" @click="confirming = 'reset-status'"><ReloadOutlined /> {{ t('admin.accounts.bulkActions.resetStatus') }}</MenuItem>
            <MenuItem key="refresh" @click="confirming = 'refresh-token'"><SyncOutlined /> {{ t('admin.accounts.bulkActions.refreshToken') }}</MenuItem>
            <MenuItem key="export" @click="emit('export')"><DownloadOutlined /> {{ t('admin.accounts.dataExportSelected') }}</MenuItem>
            <MenuDivider />
            <MenuItem key="delete" danger @click="confirming = 'delete'"><DeleteOutlined /> {{ t('admin.accounts.bulkActions.delete') }}</MenuItem>
          </AntMenu>
        </template>
      </AntDropdown>
      <AntModal v-if="confirming" open centered :width="410" :title="t(confirmations[confirming].label)"
        :ok-text="t(confirmations[confirming].label)" :ok-button-props="{ danger: confirming === 'delete', disabled: loading }"
        :cancel-text="t('common.cancel')" @cancel="confirming = undefined" @ok="confirmAction">
        {{ t(confirmations[confirming].message, { count: selectedIds.length }) }}
      </AntModal>
    </div>
  </div>
</template>

<style scoped>
.bulk-bar, .bulk-scope, .bulk-commands { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.bulk-bar.has-selection { flex: 1; justify-content: space-between; gap: 8px; }
.bulk-scope h2 { margin: 0; color: var(--ikun-text); font-size: 16px; font-weight: 550; }
.bulk-scope strong { color: var(--ikun-accent); font-size: 14px; font-weight: 550; font-variant-numeric: tabular-nums; }
.bulk-scope .ant-btn { padding-inline: 4px; font-size: 13px; }
.bulk-scope .ant-btn.clear-selection:not(:disabled) { color: var(--ikun-muted); }
.bulk-scope .ant-btn + .ant-btn::after { content: ''; position: absolute; width: 1px; inset: 5px auto 5px -4px; background: var(--ikun-line); }
@media (min-width: 768px) { .select-page { display: none; } }
@container (max-width: 1040px) {
  .bulk-commands .ant-btn { padding-inline: 8px; }
}
@container (max-width: 345px) {
  .bulk-scope h2 { display: none; }
}
@container (max-width: 600px) {
  .bulk-scope { gap: 4px; }
  .bulk-scope .ant-btn { padding-inline: 2px; font-size: 12px; }
  .bulk-commands { flex: 1 0 100%; display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); }
  .bulk-commands .ant-btn { grid-column: span 2; font-size: 12px; padding: 0 2px; }
  .bulk-commands .ant-btn :deep(.anticon) { display: none; }
  .bulk-commands .ant-btn:nth-child(n+4) { grid-column: span 3; }
}
</style>
