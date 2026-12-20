<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTabs from 'ant-design-vue/es/tabs'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AuditConfirmDrawer from '@/components/admin/business/AuditConfirmDrawer.vue'
import ModelWhitelistSelector from '@/components/account/ModelWhitelistSelector.vue'
import RiskControlExcludedAccountsSelector from '@/components/admin/RiskControlExcludedAccountsSelector.vue'
import AccountAuditAllowlist from './AccountAuditAllowlist.vue'
import RiskControlConnectionSettings from './RiskControlConnectionSettings.vue'
import RiskControlKeySettings from './RiskControlKeySettings.vue'
import RiskControlThresholdSettings from './RiskControlThresholdSettings.vue'
import { useRiskControlWorkspace } from './useRiskControl'

defineProps<{ active: boolean }>()
const { t } = useI18n()
const {
  activeSettingsTab, apiKeyTesting, blockedKeywordCount, blockedKeywordMax, clearFlaggedHashes, clearHashesOpen, closeSettings,
  configForm, deleteFlaggedHash, flaggedHashInput, formatNumber, groupsError, hashActionLoading, isFlaggedHashInputValid,
  keywordBlockingModeOptions, keywordNotice, modelFilterOptions, modelFilterSummary, moderationImageReading, saveConfig, saving,
  scopeGroupOptions, setModelFilterType, settingsOpen, settingsTabs, status,
} = useRiskControlWorkspace()

const AntFormItem = AntForm.Item
const AntTabPane = AntTabs.TabPane
const AntTextarea = AntInput.TextArea
const locked = computed(() => saving.value || apiKeyTesting.value || hashActionLoading.value || clearHashesOpen.value)
const groupModeOptions = computed(() => [
  { value: 'all', label: t('admin.riskControl.allGroups') },
  { value: 'selected', label: t('admin.riskControl.selectedGroups') },
])
const modelFilterHint = computed(() => modelFilterOptions.value.find(option => option.value === configForm.model_filter_type)?.description)
const responseSwitches = [
  { field: 'email_on_hit', label: 'emailOnHit', hint: 'emailOnHitHint' },
  { field: 'auto_ban_enabled', label: 'autoBan', hint: 'autoBanHint' },
  { field: 'cyber_policy_exclude_from_ban_count', label: 'cyberPolicyExcludeBan', hint: 'cyberPolicyExcludeBanHint' },
] as const

function changeSettingsTab(key: string | number) {
  const tab = settingsTabs.value.find(item => item.id === key)
  if (tab && !locked.value) activeSettingsTab.value = tab.id
}

function changeModelFilter(value: string | number) {
  const option = modelFilterOptions.value.find(item => item.value === value)
  if (option) setModelFilterType(option.value)
}

function changeKeywordMode(value: string | number) {
  const option = keywordBlockingModeOptions.value.find(item => item.value === value)
  if (option) configForm.keyword_blocking_mode = option.value
}
</script>

<template>
  <BusinessDrawer :open="active && settingsOpen" :title="t('admin.riskControl.settingsTitle')" :width="920" :busy="locked"
    class="audit-drawer moderation-settings-drawer" @close="closeSettings">
    <AntForm layout="vertical" :disabled="locked" class="moderation-settings">
      <AntTabs :active-key="activeSettingsTab" size="small" :tab-bar-gutter="20" destroy-inactive-tab-pane
        :aria-label="t('admin.riskControl.settingsTitle')" @update:active-key="changeSettingsTab">
        <AntTabPane v-for="tab in settingsTabs" :key="tab.id" :tab="tab.label" :disabled="locked && tab.id !== activeSettingsTab">
          <div class="audit-drawer-stack moderation-panel">
            <template v-if="tab.id === 'basic'">
              <RiskControlConnectionSettings />
              <RiskControlKeySettings />
            </template>

            <template v-else-if="tab.id === 'scope'">
              <AntAlert v-if="groupsError" type="warning" show-icon :message="groupsError" />
              <section class="audit-section">
                <AntFormItem :label="t('admin.riskControl.groupScope')">
                  <AntSegmented class="ikun-page-switcher moderation-choice-control" :value="configForm.all_groups ? 'all' : 'selected'"
                    :options="groupModeOptions" :disabled="locked" :aria-label="t('admin.riskControl.groupScope')"
                    @update:value="configForm.all_groups = $event === 'all'" />
                </AntFormItem>
                <AntFormItem v-if="!configForm.all_groups" :label="t('admin.riskControl.selectedGroups')" html-for="moderation-group-select">
                  <AntSelect id="moderation-group-select" v-model:value="configForm.group_ids" mode="multiple" show-search allow-clear
                    option-filter-prop="label" :options="scopeGroupOptions" :placeholder="t('admin.riskControl.searchGroups')" />
                </AntFormItem>
              </section>
              <section class="audit-section">
                <div class="moderation-section-heading">
                  <h3>{{ t('admin.riskControl.modelFilter') }}</h3>
                  <AntTag>{{ modelFilterSummary }}</AntTag>
                </div>
                <p class="audit-form-note">{{ t('admin.riskControl.modelFilterHint') }}</p>
                <AntSegmented class="ikun-page-switcher moderation-choice-control" :value="configForm.model_filter_type"
                  :options="modelFilterOptions" :aria-label="t('admin.riskControl.modelFilter')" :disabled="locked" @update:value="changeModelFilter" />
                <p class="audit-form-note">{{ modelFilterHint }}</p>
                <AntFormItem v-if="configForm.model_filter_type !== 'all'" :label="t('admin.riskControl.modelFilterModels')">
                  <ModelWhitelistSelector v-model="configForm.model_filter_models" />
                </AntFormItem>
              </section>
              <AccountAuditAllowlist v-model="configForm.exempt_account_ids" />
              <RiskControlExcludedAccountsSelector v-model="configForm.excluded_accounts" :all-groups="configForm.all_groups" :group-ids="configForm.group_ids" />
            </template>

            <RiskControlThresholdSettings v-else-if="tab.id === 'riskThresholds'" />

            <template v-else-if="tab.id === 'response'">
              <div class="moderation-fields moderation-fields-response">
                <AntFormItem :label="t('admin.riskControl.blockStatus')" html-for="moderation-block-status">
                  <AntInputNumber id="moderation-block-status" v-model:value="configForm.block_status" :min="400" :max="599" :precision="0" />
                </AntFormItem>
                <AntFormItem :label="t('admin.riskControl.blockMessage')" html-for="moderation-block-message">
                  <AntInput id="moderation-block-message" v-model:value.trim="configForm.block_message" />
                </AntFormItem>
              </div>
              <section class="audit-section">
                <div v-for="item in responseSwitches" :key="item.field" class="moderation-switch-row">
                  <div>
                    <label :for="'moderation-' + item.field">{{ t('admin.riskControl.' + item.label) }}</label>
                    <p class="audit-form-note">{{ t('admin.riskControl.' + item.hint) }}</p>
                  </div>
                  <AntSwitch :id="'moderation-' + item.field" v-model:checked="configForm[item.field]" :aria-label="t('admin.riskControl.' + item.label)" />
                </div>
              </section>
              <div class="moderation-fields moderation-fields-two">
                <AntFormItem :label="t('admin.riskControl.banThreshold')" html-for="moderation-ban-threshold">
                  <AntInputNumber id="moderation-ban-threshold" v-model:value="configForm.ban_threshold" :min="1" :max="1000" :precision="0" />
                </AntFormItem>
                <AntFormItem :label="t('admin.riskControl.violationWindowHours')" html-for="moderation-ban-window">
                  <AntInputNumber id="moderation-ban-window" v-model:value="configForm.violation_window_hours" :min="1" :max="8760" :precision="0" />
                </AntFormItem>
              </div>
            </template>

            <template v-else-if="tab.id === 'keywords'">
              <AntFormItem :label="t('admin.riskControl.keywordBlockingMode')">
                <AntSegmented class="ikun-page-switcher moderation-choice-control" :options="keywordBlockingModeOptions"
                  :value="configForm.keyword_blocking_mode" :aria-label="t('admin.riskControl.keywordBlockingMode')" :disabled="locked" @update:value="changeKeywordMode" />
              </AntFormItem>
              <AntAlert :type="keywordNotice.type" :message="keywordNotice.title" :description="keywordNotice.description" show-icon />
              <AntFormItem html-for="moderation-keywords" :extra="t('admin.riskControl.blockedKeywordsLimit', { max: blockedKeywordMax })">
                <template #label>{{ t('admin.riskControl.blockedKeywords') }} <AntTag>{{ t('admin.riskControl.blockedKeywordCount', { count: blockedKeywordCount }) }}</AntTag></template>
                <AntTextarea id="moderation-keywords" v-model:value="configForm.blocked_keywords_text" :auto-size="{ minRows: 6, maxRows: 18 }"
                  :placeholder="t('admin.riskControl.blockedKeywordsPlaceholder')" :disabled="configForm.keyword_blocking_mode === 'api_only'" />
              </AntFormItem>
            </template>

            <template v-else-if="tab.id === 'runtime'">
              <div class="moderation-fields moderation-fields-two">
                <AntFormItem :label="t('admin.riskControl.workerCount')" html-for="moderation-workers">
                  <AntInputNumber id="moderation-workers" v-model:value="configForm.worker_count" :min="1" :max="32" :precision="0" />
                </AntFormItem>
                <AntFormItem :label="t('admin.riskControl.queueSize')" html-for="moderation-queue">
                  <AntInputNumber id="moderation-queue" v-model:value="configForm.queue_size" :min="100" :max="100000" :precision="0" />
                </AntFormItem>
              </div>
              <section class="audit-section">
                <div class="moderation-switch-row">
                  <div>
                    <label for="moderation-record-non-hits">{{ t('admin.riskControl.recordNonHits') }}</label>
                    <p class="audit-form-note">{{ t('admin.riskControl.recordNonHitsHint') }}</p>
                  </div>
                  <AntSwitch id="moderation-record-non-hits" v-model:checked="configForm.record_non_hits" :aria-label="t('admin.riskControl.recordNonHits')" />
                </div>
                <div class="moderation-switch-row">
                  <div>
                    <label for="moderation-hash-check">{{ t('admin.riskControl.preHashCheck') }}</label>
                    <p class="audit-form-note">{{ t('admin.riskControl.preHashCheckHint') }}</p>
                  </div>
                  <AntSwitch id="moderation-hash-check" v-model:checked="configForm.pre_hash_check_enabled" :aria-label="t('admin.riskControl.preHashCheck')" />
                </div>
              </section>
              <section class="audit-section">
                <div class="moderation-section-heading">
                  <h3>{{ t('admin.riskControl.flaggedHashCount', { count: status ? formatNumber(status.flagged_hash_count) : '—' }) }}</h3>
                  <AntButton size="small" danger type="text" :disabled="locked || !status?.flagged_hash_count" @click="clearHashesOpen = true">
                    <template #icon><DeleteOutlined /></template>{{ t('admin.riskControl.clearFlaggedHashes') }}
                  </AntButton>
                </div>
                <div class="moderation-hash-controls">
                  <AntInput v-model:value.trim="flaggedHashInput" :aria-label="t('admin.riskControl.flaggedHashPlaceholder')" :placeholder="t('admin.riskControl.flaggedHashPlaceholder')" />
                  <AntButton :loading="hashActionLoading" :disabled="!isFlaggedHashInputValid" @click="deleteFlaggedHash">{{ t('admin.riskControl.deleteFlaggedHash') }}</AntButton>
                </div>
                <p class="audit-form-note">{{ t('admin.riskControl.flaggedHashHint') }}</p>
              </section>
            </template>

            <template v-else>
              <div class="moderation-fields moderation-fields-two">
                <AntFormItem :label="t('admin.riskControl.hitRetentionDays')" html-for="moderation-retain-hit">
                  <AntInputNumber id="moderation-retain-hit" v-model:value="configForm.hit_retention_days" :min="1" :max="3650" :precision="0" />
                </AntFormItem>
                <AntFormItem :label="t('admin.riskControl.nonHitRetentionDays')" html-for="moderation-retain-pass">
                  <AntInputNumber id="moderation-retain-pass" v-model:value="configForm.non_hit_retention_days" :min="1" :max="3" :precision="0" />
                </AntFormItem>
              </div>
              <AntAlert v-if="status" type="info" show-icon :message="t('admin.riskControl.cleanupStats', { hit: status.last_cleanup_deleted_hit, nonHit: status.last_cleanup_deleted_non_hit })" />
            </template>
          </div>
        </AntTabPane>
      </AntTabs>
    </AntForm>
    <template #footer>
      <AntButton :disabled="locked" @click="closeSettings">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" :loading="saving" :disabled="locked || moderationImageReading" @click="saveConfig">{{ t('admin.riskControl.saveConfig') }}</AntButton>
    </template>
  </BusinessDrawer>
  <AuditConfirmDrawer :open="active && clearHashesOpen" :title="t('admin.riskControl.clearFlaggedHashes')"
    :message="t('admin.riskControl.clearFlaggedHashesConfirm')" :confirm-text="t('admin.riskControl.clearFlaggedHashes')"
    :busy="hashActionLoading" @close="clearHashesOpen = false" @confirm="clearFlaggedHashes" />
</template>
