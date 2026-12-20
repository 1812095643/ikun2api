<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import type { useUserRequestAudit } from './useUserRequestAudit'
import { formatAuditBytes, formatAuditTime } from './auditDisplay'

const props = defineProps<{ workspace: ReturnType<typeof useUserRequestAudit>; active: boolean }>()
const { t } = useI18n()
const {
  storageOpen, configDirty, savedConfig, configError, configLoading, configSaving, groups, groupsLoading, groupsLoadFailed,
  selectedGroupIDs, retention, cleanupInterval, status, statusError, statusLoading, cleanupLoading, clearConfirmVisible, clearing,
  exporting, downloadingJobIDs, closeStorage, resetConfig, saveConfig, loadConfig, loadGroups, refreshStatus, runCleanup,
} = props.workspace
const busy = computed(() => configSaving.value || cleanupLoading.value || clearConfirmVisible.value || clearing.value)
const groupOptions = computed(() => {
  const options = groups.value.map(group => ({
    value: group.id,
    label: [group.name, group.platform, group.status !== 'active' && t('admin.userRequestAudit.inactive')].filter(Boolean).join(' · '),
  }))
  const ids = new Set(options.map(option => option.value))
  return [...options, ...selectedGroupIDs.value.filter(id => !ids.has(id)).map(id => ({ value: id, label: '#' + id }))]
})
const storageFacts = computed(() => {
  if (!status.value) return []
  const value = status.value
  return [
    { label: 'totalBytes', value: formatAuditBytes(value.total_bytes) },
    { label: 'fileCount', value: value.file_count.toLocaleString() },
    { label: 'diskFree', value: formatAuditBytes(value.disk_free_bytes) + ' / ' + formatAuditBytes(value.disk_total_bytes) },
    { label: 'oldest', value: formatAuditTime(value.oldest_at) },
    { label: 'latest', value: formatAuditTime(value.latest_at) },
    { label: 'lastCleanup', value: formatAuditTime(value.last_cleanup_at) },
  ]
})
</script>

<template>
  <BusinessDrawer :open="active && storageOpen" :title="t('admin.securityAudit.archiveSettings')" :width="720" :busy="busy" class="audit-drawer" @close="closeStorage">
    <div class="audit-drawer-stack">
      <AntAlert v-if="configError" type="error" show-icon :message="configError">
        <template #action><AntButton size="small" :loading="configLoading" @click="loadConfig">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <div v-else-if="configLoading && !savedConfig" class="audit-loading"><AntSpin :tip="t('common.loading')" /></div>
      <section v-if="savedConfig" class="audit-section">
        <label class="audit-field" for="audit-capture-groups">
          <span>{{ t('admin.userRequestAudit.captureGroups') }}</span>
          <AntSelect id="audit-capture-groups" v-model:value="selectedGroupIDs" mode="multiple" show-search option-filter-prop="label"
            :options="groupOptions" :loading="groupsLoading" :disabled="busy || groupsLoading || groupsLoadFailed" allow-clear
            :placeholder="t('admin.userRequestAudit.capturePlaceholder')" />
        </label>
        <p class="audit-form-note">{{ t('admin.userRequestAudit.captureGroupsNote') }}</p>
        <AntAlert v-if="groupsLoadFailed" type="warning" show-icon :message="t('admin.userRequestAudit.groupsLoadFailed')">
          <template #action><AntButton size="small" :loading="groupsLoading" @click="loadGroups">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <div class="audit-fields">
          <label class="audit-field" for="audit-retention">
            <span>{{ t('admin.userRequestAudit.retention') }}</span>
            <AntInputNumber id="audit-retention" :value="retention ?? undefined" :min="1" :max="365" :precision="0" :disabled="busy"
              @update:value="retention = $event == null || $event === '' ? null : Number($event)" />
          </label>
          <label class="audit-field" for="audit-cleanup-interval">
            <span>{{ t('admin.userRequestAudit.cleanupInterval') }}</span>
            <AntInputNumber id="audit-cleanup-interval" :value="cleanupInterval ?? undefined" :min="1" :precision="0" :disabled="busy"
              @update:value="cleanupInterval = $event == null || $event === '' ? null : Number($event)" />
          </label>
        </div>
      </section>
      <section class="audit-section">
        <div class="audit-actions justify-between">
          <h3>{{ t('admin.userRequestAudit.storageStatus') }}</h3>
          <AntButton size="small" :loading="statusLoading" @click="refreshStatus">{{ t('admin.userRequestAudit.refreshStats') }}</AntButton>
        </div>
        <AntAlert v-if="status?.recording_paused" type="warning" show-icon :message="t('admin.userRequestAudit.recordingPaused') + ' ' + (status.pause_reason ?? '')" />
        <AntAlert v-if="statusError" type="error" show-icon :message="statusError" />
        <dl v-if="storageFacts.length" class="audit-facts">
          <div v-for="fact in storageFacts" :key="fact.label">
            <dt>{{ t('admin.userRequestAudit.' + fact.label) }}</dt><dd>{{ fact.value }}</dd>
          </div>
        </dl>
        <p class="audit-form-note">{{ t('admin.userRequestAudit.diskThreshold') }}</p>
        <div class="audit-actions">
          <AntButton :disabled="configSaving || clearing" :loading="cleanupLoading" @click="runCleanup">{{ t('admin.userRequestAudit.cleanupNow') }}</AntButton>
          <AntButton type="text" danger :disabled="busy || exporting || downloadingJobIDs.length > 0" @click="clearConfirmVisible = true">{{ t('admin.userRequestAudit.clearAll') }}</AntButton>
        </div>
      </section>
    </div>
    <template #footer>
      <div v-if="savedConfig" class="audit-footer-status">
        <AntTag :color="configDirty ? 'warning' : 'default'">{{ t(configDirty ? 'admin.promptAudit.saveBar.dirty' : 'admin.securityAudit.live') }}</AntTag>
      </div>
      <AntButton v-if="configDirty" :disabled="busy" @click="resetConfig">{{ t('common.reset') }}</AntButton>
      <AntButton type="primary" :loading="configSaving" :disabled="!configDirty || !savedConfig || groupsLoadFailed || groupsLoading || busy" @click="saveConfig">
        {{ t('common.save') }}
      </AntButton>
    </template>
  </BusinessDrawer>
</template>
