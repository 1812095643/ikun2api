<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiOutlined, DeleteOutlined, ExperimentOutlined, InfoCircleOutlined, UndoOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCollapse from 'ant-design-vue/es/collapse'
import AntEmpty from 'ant-design-vue/es/empty'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntList from 'ant-design-vue/es/list'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import AntTooltip from 'ant-design-vue/es/tooltip'
import { useRiskControlWorkspace } from './useRiskControl'
import RiskControlTrial from './RiskControlTrial.vue'

const { t } = useI18n()
const {
  configForm, apiKeyRows, apiKeyRowsExpanded, apiKeyStatusLabel, apiKeyStatusMeta, apiKeyRowKey, apiKeyTesting,
  apiKeyTestTarget, canToggleApiKeyRows, effectiveStoredApiKeyCount, hiddenApiKeyRowCount, inputApiKeyCount,
  isStoredApiKeyPendingDelete, moderationImageReading, moderationTestResult, pendingDeletedApiKeyCount,
  saving, setAPIKeysMode, storedApiKeyTestButtonText, testApiKeys, toggleClearApiKey, toggleDeleteStoredApiKey, visibleApiKeyRows,
} = useRiskControlWorkspace()
const AntTextarea = AntInput.TextArea
const AntFormItem = AntForm.Item
const AntCollapsePanel = AntCollapse.Panel
const AntListItem = AntList.Item
const trialPanels = shallowRef<string[]>([])
const keyColors = { ok: 'success', error: 'warning', frozen: 'error', unknown: 'default' }
const writeModes = computed(() => [
  { value: 'append', label: t('admin.riskControl.apiKeysModeAppend') },
  { value: 'replace', label: t('admin.riskControl.apiKeysModeReplace') },
])
const keyItems = computed(() => visibleApiKeyRows.value.map((key, index) => ({ ...key, listKey: apiKeyRowKey(key, index) })))
const keyEditorDisabled = computed(() => configForm.clear_api_key || saving.value || apiKeyTesting.value)

watch(moderationTestResult, result => {
  if (result) trialPanels.value = ['trial']
}, { immediate: true })
</script>

<template>
  <section class="audit-section">
    <div class="moderation-section-heading">
      <h3>{{ t('admin.riskControl.apiKeys') }}</h3>
      <div class="audit-actions">
        <AntTag>{{ t('admin.riskControl.storedApiKeyCount', { count: configForm.api_key_count }) }}</AntTag>
        <AntButton v-if="configForm.api_key_configured" size="small" type="text" :danger="!configForm.clear_api_key" @click="toggleClearApiKey">
          <template #icon><component :is="configForm.clear_api_key ? UndoOutlined : DeleteOutlined" /></template>
          {{ t(configForm.clear_api_key ? 'admin.riskControl.keepApiKey' : 'admin.riskControl.clearApiKey') }}
        </AntButton>
      </div>
    </div>
    <div class="moderation-fields moderation-fields-keys">
      <AntFormItem :label="t('admin.riskControl.apiKeysInput')" html-for="moderation-keys">
        <AntTextarea id="moderation-keys" v-model:value="configForm.api_keys_text" autocomplete="new-password"
          :auto-size="{ minRows: 2, maxRows: 5 }" :placeholder="t('admin.riskControl.apiKeysPastePlaceholder')" :disabled="keyEditorDisabled" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.apiKeysWriteMode')">
        <AntSegmented class="ikun-page-switcher moderation-choice-control" :value="configForm.api_keys_mode" :options="writeModes"
          :disabled="keyEditorDisabled" :aria-label="t('admin.riskControl.apiKeysWriteMode')"
          @update:value="value => setAPIKeysMode(value === 'replace' ? 'replace' : 'append')" />
      </AntFormItem>
    </div>
    <AntAlert v-if="configForm.clear_api_key || configForm.api_keys_mode === 'replace'" type="warning" show-icon
      :message="t(configForm.clear_api_key ? 'admin.riskControl.apiKeyWillClear' : 'admin.riskControl.apiKeysModeReplaceHint')" />
    <AntCollapse v-model:active-key="trialPanels" ghost class="moderation-trial-collapse">
      <AntCollapsePanel key="trial" :header="t('admin.riskControl.auditTestInput')">
        <RiskControlTrial />
      </AntCollapsePanel>
    </AntCollapse>
    <div class="moderation-section-heading">
      <div class="audit-actions">
        <AntTag v-if="inputApiKeyCount">{{ t('admin.riskControl.inputApiKeyCount', { count: inputApiKeyCount }) }}</AntTag>
        <AntTag v-if="pendingDeletedApiKeyCount" color="warning">{{ t('admin.riskControl.apiKeyPendingDeleteCount', { count: pendingDeletedApiKeyCount }) }}</AntTag>
      </div>
      <div class="audit-actions">
        <AntButton :loading="apiKeyTestTarget === 'input'" :disabled="keyEditorDisabled || moderationImageReading || !inputApiKeyCount"
          @click="testApiKeys(true)">
          <template #icon><ExperimentOutlined /></template>{{ t('admin.riskControl.testInputApiKeys') }}
        </AntButton>
        <AntButton :loading="apiKeyTestTarget === 'saved'"
          :disabled="keyEditorDisabled || moderationImageReading || !effectiveStoredApiKeyCount || pendingDeletedApiKeyCount > 0 || configForm.api_keys_mode === 'replace'"
          @click="testApiKeys(false)">
          <template #icon><ApiOutlined /></template>{{ storedApiKeyTestButtonText }}
        </AntButton>
      </div>
    </div>
  </section>

  <section class="audit-section moderation-key-status" data-test="audit-key-statuses">
    <div class="moderation-section-heading">
      <div class="audit-actions">
        <h3>{{ t('admin.riskControl.apiKeyHealth') }}</h3>
        <AntTooltip :title="t('admin.riskControl.apiKeyFreezeRule')">
          <AntButton type="text" size="small" :aria-label="t('admin.riskControl.apiKeyFreezeRule')">
            <template #icon><InfoCircleOutlined /></template>
          </AntButton>
        </AntTooltip>
      </div>
      <AntButton v-if="canToggleApiKeyRows" type="link" size="small" :aria-expanded="apiKeyRowsExpanded" @click="apiKeyRowsExpanded = !apiKeyRowsExpanded">
        {{ apiKeyRowsExpanded ? t('admin.riskControl.collapseApiKeyRows') : t('admin.riskControl.expandApiKeyRows') + ' · ' + t('admin.riskControl.apiKeyRowsCollapsed', { count: hiddenApiKeyRowCount }) }}
      </AntButton>
    </div>
    <AntEmpty v-if="!apiKeyRows.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.riskControl.apiKeyHealthEmpty')" />
    <AntList v-else size="small" bordered :data-source="keyItems" :row-key="row => row.listKey" class="moderation-key-list"
      :class="{ 'moderation-key-list-scroll': apiKeyRowsExpanded }">
      <template #renderItem="{ item: key }">
        <AntListItem>
          <div class="moderation-key-entry">
            <div class="moderation-section-heading">
              <div class="audit-actions">
                <span class="audit-wrap">{{ key.masked || '—' }}</span>
                <AntTag v-if="isStoredApiKeyPendingDelete(key)" color="warning">{{ t('admin.riskControl.apiKeyPendingDelete') }}</AntTag>
                <AntTag v-else-if="!key.configured">{{ t('admin.riskControl.apiKeyTemporary') }}</AntTag>
              </div>
              <div class="audit-actions">
                <AntTag :color="keyColors[key.status as keyof typeof keyColors] ?? 'default'">{{ apiKeyStatusLabel(key.status) }}</AntTag>
                <AntButton v-if="key.configured && key.key_hash && !configForm.clear_api_key" type="text" size="small"
                  :danger="!isStoredApiKeyPendingDelete(key)"
                  :aria-label="t(isStoredApiKeyPendingDelete(key) ? 'admin.riskControl.undoDeleteApiKey' : 'admin.riskControl.deleteApiKey')"
                  :title="t(isStoredApiKeyPendingDelete(key) ? 'admin.riskControl.undoDeleteApiKey' : 'admin.riskControl.deleteApiKey')"
                  @click="toggleDeleteStoredApiKey(key)">
                  <template #icon><component :is="isStoredApiKeyPendingDelete(key) ? UndoOutlined : DeleteOutlined" /></template>
                </AntButton>
              </div>
            </div>
            <p class="audit-form-note audit-wrap">{{ apiKeyStatusMeta(key) }}</p>
            <AntAlert v-if="key.last_error" type="warning" show-icon :message="key.last_error" />
          </div>
        </AntListItem>
      </template>
    </AntList>
  </section>
</template>
