<script setup lang="ts">
import { computed, shallowRef, toRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import RiskControlRecords from '@/components/admin/risk-control/RiskControlRecords.vue'
import RiskControlRecordDrawer from '@/components/admin/risk-control/RiskControlRecordDrawer.vue'
import RiskControlRuntime from '@/components/admin/risk-control/RiskControlRuntime.vue'
import RiskControlSettingsDrawer from '@/components/admin/risk-control/RiskControlSettingsDrawer.vue'
import { provideRiskControlWorkspace } from '@/components/admin/risk-control/useRiskControl'
import '@/styles/admin-audit.css'

const { t } = useI18n()
const props = withDefaults(defineProps<{ settingsMode?: boolean; active?: boolean }>(), { active: true })
const section = shallowRef<'records' | 'runtime'>('records')
const { savedConfig, loading, configError, status, statusError, statusLoading, logsLoading, pagination, logsError,
  loadAll, loadStatus, loadLogs, openSettings, runtimeMode, modeLabel, engineLabel, engineDefaults,
  closeInputDetail, closeSettings, settingsOpen, saving, apiKeyTesting, hashActionLoading } =
  provideRiskControlWorkspace(toRef(props, 'active'), computed(() => props.active && !props.settingsMode && section.value === 'records'))
watch(() => props.active, active => {
  if (active) return
  closeInputDetail()
  if (settingsOpen.value && !saving.value && !apiKeyTesting.value && !hashActionLoading.value) closeSettings()
})
const tabs = computed(() => [
  { value: 'records', label: t('admin.riskControl.records') },
  { value: 'runtime', label: t('admin.securityAudit.runtime') },
])
const noEngine = computed(() => !!status.value?.enabled && status.value.risk_control_enabled &&
  status.value.mode !== 'off' && status.value.pre_block_api_key_available_count === 0)
const enabled = computed(() => status.value ? status.value.enabled && status.value.risk_control_enabled : savedConfig.value?.enabled)
const activeEngine = computed(() => status.value?.engine ?? savedConfig.value?.engine ?? 'openai')
const providers = ['openai', 'typesafe', 'cloudflare'] as const
const showRuntime = shallowRef(false)

function refresh() {
  if (section.value === 'runtime') void loadStatus(false)
  else void loadLogs()
}
</script>

<template>
  <section class="audit-surface">
        <header class="audit-toolbar">
          <template v-if="settingsMode">
            <span class="audit-settings-title">{{ t('nav.contentModeration') }}</span>
            <span class="audit-form-note">{{ t('admin.securityAudit.moderationModels') }}</span>
            <AntTag v-if="savedConfig || status" :color="enabled && runtimeMode !== 'off' ? 'success' : 'default'">{{ modeLabel(enabled ? runtimeMode : 'off') }}</AntTag>
          </template>
          <AntSegmented v-else v-model:value="section" class="ikun-page-switcher" :options="tabs" :aria-label="t('nav.contentModeration')" />
          <div class="audit-actions audit-toolbar-end">
            <AntButton v-if="settingsMode" :aria-expanded="showRuntime" @click="showRuntime = !showRuntime">{{ t('admin.securityAudit.runtime') }}</AntButton>
            <AntButton v-if="!settingsMode" :loading="section === 'runtime' ? statusLoading : logsLoading" @click="refresh">
              <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
            </AntButton>
            <AntButton type="primary" :loading="loading && !savedConfig" :disabled="!savedConfig" @click="openSettings()">
              <template #icon><SettingOutlined aria-hidden="true" /></template>{{ t('admin.riskControl.openSettings') }}
            </AntButton>
          </div>
        </header>
        <AntAlert v-if="configError" type="error" show-icon class="audit-alert" :message="configError">
          <template #action><AntButton size="small" :loading="loading" @click="loadAll">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <div v-if="settingsMode && savedConfig" class="audit-provider-list">
          <AntButton v-for="engine in providers" :key="engine"
            :type="activeEngine === engine && enabled ? 'primary' : 'default'" :title="t('admin.riskControl.openSettings')"
            @click="openSettings('basic', engine)">
            {{ engineLabel(engine) }} · {{ savedConfig.engine_configs?.[engine]?.model || (savedConfig.engine === engine && savedConfig.model) || engineDefaults[engine].model }}
          </AntButton>
        </div>
        <dl v-if="!settingsMode && (savedConfig || status)" class="audit-summary border-y border-[var(--ikun-line)]">
          <div class="audit-stat">
            <dt>{{ t('admin.riskControl.overview.status') }}</dt>
            <dd><AntTag :color="enabled && runtimeMode !== 'off' ? 'success' : 'default'">{{ modeLabel(enabled ? runtimeMode : 'off') }}</AntTag></dd>
          </div>
          <div class="audit-stat">
            <dt>{{ t('admin.riskControl.overview.apiKey') }}</dt>
            <dd v-if="savedConfig">{{ t('admin.riskControl.apiKeyCount', { count: savedConfig.api_key_count || 0 }) }}</dd>
            <small class="audit-cell-meta" data-test="active-audit-engine">{{ t('admin.riskControl.activeEngine', { engine: engineLabel(activeEngine) }) }}</small>
          </div>
          <div class="audit-stat" v-if="savedConfig">
            <dt>{{ t('admin.riskControl.overview.groupScope') }}</dt>
            <dd><AntButton type="link" class="audit-plain-link" @click="openSettings('scope')">
              {{ savedConfig.all_groups ? t('admin.riskControl.allGroups') : t('admin.securityAudit.selectedGroups', { count: savedConfig.group_ids?.length ?? 0 }) }}
            </AntButton></dd>
            <small v-if="savedConfig.excluded_accounts?.length" class="audit-cell-meta" data-test="excluded-accounts-overview">
              {{ savedConfig.excluded_accounts.slice(0, 3).map(account => account.name).join(' · ') }}<span v-if="savedConfig.excluded_accounts.length > 3"> +{{ savedConfig.excluded_accounts.length - 3 }}</span>
            </small>
          </div>
          <div v-if="section === 'records'" class="audit-stat">
            <dt>{{ t('admin.riskControl.overview.logs') }}</dt>
            <dd>{{ logsError || logsLoading ? '—' : pagination.total.toLocaleString() }}</dd>
          </div>
        </dl>
        <AntAlert v-if="noEngine" class="audit-alert" type="warning" show-icon :message="t('admin.riskControl.engineUnavailable')" />
        <AntAlert v-if="statusError" class="audit-alert" type="warning" show-icon :message="statusError">
          <template #action><AntButton size="small" @click="loadStatus(false)">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <RiskControlRecords v-show="!settingsMode && section === 'records'" :active="active && !settingsMode && section === 'records'" />
        <div v-if="settingsMode ? showRuntime : section === 'runtime'" class="audit-runtime">
          <RiskControlRuntime v-if="enabled && runtimeMode !== 'off'" />
          <AntAlert v-else-if="!statusError && !loading" type="info" show-icon :message="modeLabel('off')" />
        </div>
      <RiskControlSettingsDrawer :active="active" />
      <RiskControlRecordDrawer />
  </section>
</template>
