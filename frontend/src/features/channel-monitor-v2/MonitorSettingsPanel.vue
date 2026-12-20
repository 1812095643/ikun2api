<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckOutlined, DeleteOutlined, EditOutlined, EyeOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import { getConfig, updateConfig, MONITOR_ERROR_CATEGORIES, type MonitorConfig } from '@/api/channelMonitorV2'
import { adminAPI } from '@/api/admin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import { useAppStore } from '@/stores/app'
import type { AdminGroup } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t, te } = useI18n()
const appStore = useAppStore()
const loading = ref(true)
const saving = ref(false)
const loadError = ref('')
const saveError = ref('')
const saveConflict = ref(false)
const visibilityAvailable = ref(false)
const draft = ref<MonitorConfig>()
const saved = shallowRef<MonitorConfig>()
const modelInputs = ref<Record<string, string>>({})
const platformChoice = ref<string>()
const groups = shallowRef<AdminGroup[]>([])
const groupsLoading = ref(false)
const groupsError = ref(false)

const featureOff = computed(() => appStore.cachedPublicSettings?.channel_monitor_enabled === false)
const availablePlatforms = computed(() => CONCRETE_PLATFORM_OPTIONS.filter(option =>
  !draft.value?.platforms.some(platform => platform.platform === option.value)))
const intervalOptions = computed(() => ([60, 300] as const).map(value => ({
  value, label: t('channelMonitorV2.settings.minutes', { count: value / 60 }),
})))

function setIntervalSeconds(value: string | number) {
  if (draft.value && (value === 60 || value === 300)) draft.value.refresh_interval_seconds = value
}
const enabledPlatformCount = computed(() => draft.value?.platforms.filter(platform => platform.enabled).length ?? 0)
const groupOptions = computed(() => {
  const knownIds = new Set(groups.value.map(group => group.id))
  return [
    ...groups.value.map(group => ({
      value: group.id, label: group.name, platform: group.platform, search: `${group.name} ${platformLabel(group.platform)} #${group.id}`,
    })),
    ...(draft.value?.group_ids ?? []).filter(id => !knownIds.has(id)).map(id => ({
      value: id, label: `#${id}`, platform: '', search: `#${id}`,
    })),
  ]
})

// 默认值必须和服务端一致，尤其不能把未启用的缓存率阈值变成非零。
const DEFAULT_THRESHOLDS: MonitorConfig['health_thresholds'] = {
  minimum_sample: 50, warning_error_rate: 0.05, critical_error_rate: 0.2,
  target_ttft_ms: 3000, warning_ttft_ms: 3000, critical_ttft_ms: 10000,
  warning_cache_rate: 0, critical_cache_rate: 0, error_weight: 0.6, ttft_weight: 0.2, cache_weight: 0.2,
}
const DEFAULT_IGNORED = [
  'authentication', 'client_cancelled', 'content_policy', 'context_limit', 'group_access',
  'model_unsupported', 'not_found', 'quota_or_balance',
]

function normalizeConfig(config: MonitorConfig): MonitorConfig {
  return {
    ...config,
    hide_throughput: config.hide_throughput !== false,
    hide_user_ranking: config.hide_user_ranking === true,
    platforms: (config.platforms ?? []).map(platform => ({
      ...platform, models: [...new Set(platform.models ?? [])].sort(),
    })),
    group_ids: [...new Set(config.group_ids ?? [])].sort((a, b) => a - b),
    health_thresholds: { ...DEFAULT_THRESHOLDS, ...config.health_thresholds },
    ignored_error_categories: [...new Set(config.ignored_error_categories ?? DEFAULT_IGNORED)].sort(),
  }
}

function loadDraft(config: MonitorConfig) {
  draft.value = normalizeConfig(config)
  modelInputs.value = Object.fromEntries(draft.value.platforms.map(item => [item.platform, item.models.join(', ')]))
  platformChoice.value = undefined
}

function parseModels(text: string) {
  return [...new Set(text.split(/[,，\n;；]+/).map(model => model.trim()).filter(Boolean))].sort()
}

const payload = computed(() => draft.value && normalizeConfig({
  ...draft.value,
  platforms: draft.value.platforms.map(platform => ({
    ...platform, models: parseModels(modelInputs.value[platform.platform] ?? ''),
  })),
}))
const dirty = computed(() => !!saved.value && JSON.stringify(payload.value) !== JSON.stringify(saved.value))

function platformLabel(platform: string) {
  const key = `admin.groups.platforms.${platform}`
  return te(key) ? t(key) : CONCRETE_PLATFORM_OPTIONS.find(option => option.value === platform)?.label ?? platform
}

function addPlatform(value: unknown) {
  if (typeof value !== 'string' || !draft.value || !availablePlatforms.value.some(option => option.value === value)) return
  draft.value.platforms.push({ platform: value, enabled: true, models: [] })
  modelInputs.value[value] = ''
  platformChoice.value = undefined
}

function removePlatform(platform: string) {
  if (!draft.value) return
  draft.value.platforms = draft.value.platforms.filter(item => item.platform !== platform)
  delete modelInputs.value[platform]
}

function categoryLabel(category: string) {
  const key = `channelMonitorV2.errorCategories.${category}`
  return te(key) ? t(key) : category
}

type AdvancedPane = 'errors' | 'health'
type ThresholdKey = Exclude<keyof MonitorConfig['health_thresholds'], 'error_weight' | 'ttft_weight' | 'cache_weight'>
const thresholdSections: Array<{ title: string; fields: Array<{ key: ThresholdKey; label: string; unit?: string; max?: number }> }> = [
  { title: 'sampleRule', fields: [{ key: 'minimum_sample', label: 'minimumSample', max: 10000 }] },
  { title: 'errorRule', fields: [
    { key: 'warning_error_rate', label: 'warningLevel', unit: '%' },
    { key: 'critical_error_rate', label: 'criticalLevel', unit: '%' },
  ] },
  { title: 'latencyRule', fields: [
    { key: 'target_ttft_ms', label: 'targetLevel', unit: 'ms' },
    { key: 'warning_ttft_ms', label: 'warningLevel', unit: 'ms' },
    { key: 'critical_ttft_ms', label: 'criticalLevel', unit: 'ms' },
  ] },
  { title: 'cacheRule', fields: [
    { key: 'warning_cache_rate', label: 'warningLevel', unit: '%' },
    { key: 'critical_cache_rate', label: 'criticalLevel', unit: '%' },
  ] },
]
const thresholdFields = thresholdSections.flatMap(section => section.fields)
const advancedPane = ref<AdvancedPane>()
const thresholdDraft = ref<Partial<Record<ThresholdKey, number | null>>>({})
const ignoredDraft = ref<string[]>([])
const countedDraft = computed(() => MONITOR_ERROR_CATEGORIES.filter(category => !ignoredDraft.value.includes(category)).length)
const thresholdValid = computed(() => thresholdFields.every(({ key, unit, max }) => {
  const value = thresholdDraft.value[key]
  if (typeof value !== 'number' || !Number.isFinite(value)) return false
  return unit === '%' ? value >= 0 && value <= 100 : Number.isInteger(value) && value >= 1 && (max == null || value <= max)
}))

function openAdvanced(pane: AdvancedPane) {
  if (!draft.value || saving.value) return
  ignoredDraft.value = [...(draft.value.ignored_error_categories ?? [])]
  thresholdDraft.value = Object.fromEntries(thresholdFields.map(({ key, unit }) => {
    const value = draft.value!.health_thresholds[key]
    return [key, unit === '%' ? Number((value * 100).toPrecision(12)) : value]
  }))
  advancedPane.value = pane
}

function toggleIgnored(category: string, checked: boolean) {
  const next = new Set(ignoredDraft.value)
  if (checked) next.add(category)
  else next.delete(category)
  ignoredDraft.value = [...next]
}

function applyAdvanced() {
  if (!draft.value) return
  if (advancedPane.value === 'errors') {
    draft.value.ignored_error_categories = [...ignoredDraft.value]
  } else if (advancedPane.value === 'health' && thresholdValid.value) {
    for (const { key, unit } of thresholdFields) {
      const value = thresholdDraft.value[key]!
      // 不重写仅因百分比展示而产生浮点尾差的原值。
      const current = draft.value.health_thresholds[key]
      if (unit !== '%' || value !== Number((current * 100).toPrecision(12))) {
        draft.value.health_thresholds[key] = unit === '%' ? value / 100 : value
      }
    }
  }
  advancedPane.value = undefined
}

async function loadGroups() {
  groupsLoading.value = true
  groupsError.value = false
  try {
    groups.value = await adminAPI.groups.getAllIncludingInactive()
  } catch {
    groupsError.value = true
  } finally {
    groupsLoading.value = false
  }
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const config = await getConfig()
    visibilityAvailable.value = typeof config.hide_throughput === 'boolean' && typeof config.hide_user_ranking === 'boolean'
    saved.value = normalizeConfig(config)
    loadDraft(saved.value)
    saveError.value = ''
    saveConflict.value = false
  } catch (error) {
    loadError.value = extractApiErrorMessage(error, t('channelMonitorV2.settings.loadFailed'))
  } finally {
    loading.value = false
  }
}

function discardChanges() {
  if (saved.value) loadDraft(saved.value)
  if (!saveConflict.value) saveError.value = ''
}

async function save() {
  if (!payload.value || !dirty.value || saving.value || loading.value || saveConflict.value) return
  saving.value = true
  saveError.value = ''
  try {
    saved.value = normalizeConfig(await updateConfig(payload.value))
    loadDraft(saved.value)
    appStore.showSuccess(t('channelMonitorV2.settings.saveSuccess'))
  } catch (error) {
    saveConflict.value = (error as { status?: number })?.status === 409
    saveError.value = saveConflict.value ? t('channelMonitorV2.settings.saveConflict')
      : extractApiErrorMessage(error, t('channelMonitorV2.settings.saveFailed'))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void load()
  void loadGroups()
})
</script>

<template>
  <section class="monitor-admin" :aria-label="t('channelMonitorV2.settings.title')" :aria-busy="loading">
    <AntAlert v-if="featureOff" type="warning" show-icon :message="t('channelMonitorV2.settings.featureOff')">
      <template #action><RouterLink :to="{ name: 'AdminSettings', query: { tab: 'features', section: 'feature-switches' } }">{{ t('admin.settings.tabs.features') }}</RouterLink></template>
    </AntAlert>

    <AntCard v-if="draft" class="monitor-panel monitor-toolbar" :bordered="false">
      <div class="monitor-toolbar-line">
        <div class="monitor-toolbar-controls">
          <label class="monitor-switch-label" for="monitor-aggregation">
            <AntSwitch id="monitor-aggregation" v-model:checked="draft.enabled" :disabled="saving || loading" :aria-label="t('channelMonitorV2.settings.enableTitle')" />
            {{ t('channelMonitorV2.settings.enableTitle') }}
          </label>
          <div class="monitor-interval">
            <span>{{ t('channelMonitorV2.settings.refreshTitle') }}</span>
            <AntSegmented :value="draft.refresh_interval_seconds" :options="intervalOptions" :disabled="saving || loading"
              :aria-label="t('channelMonitorV2.settings.refreshTitle')" @change="setIntervalSeconds" />
          </div>
        </div>
        <div class="monitor-toolbar-actions">
          <AntButton v-if="dirty" :disabled="saving || loading" @click="discardChanges">{{ t('channelMonitorV2.settings.discard') }}</AntButton>
          <RouterLink v-else-if="!featureOff && draft.enabled" to="/monitor" class="monitor-status-link">
            <EyeOutlined />{{ t('channelMonitorV2.settings.viewStatus') }}
          </RouterLink>
          <AntButton type="primary" :loading="saving" :disabled="!dirty || loading || saveConflict" @click="save">
            <template #icon><CheckOutlined /></template>{{ t('common.save') }}
          </AntButton>
        </div>
      </div>
      <AntAlert v-if="saveError" class="monitor-save-alert" :type="saveConflict ? 'warning' : 'error'" show-icon :message="saveError">
        <template v-if="saveConflict" #action>
          <AntPopconfirm :title="t('channelMonitorV2.settings.confirmReload')" :ok-text="t('common.confirm')" :cancel-text="t('common.cancel')" @confirm="load">
            <AntButton size="small" :loading="loading">{{ t('channelMonitorV2.settings.reload') }}</AntButton>
          </AntPopconfirm>
        </template>
      </AntAlert>
    </AntCard>

    <AntCard v-if="loading && !draft" class="monitor-panel monitor-loading" :bordered="false">
      <AntSpin size="small" /> {{ t('common.loading') }}
    </AntCard>
    <AntAlert v-if="loadError" type="error" show-icon :message="loadError">
      <template #action><AntButton size="small" :loading="loading" @click="load">{{ t('channelMonitorV2.settings.retry') }}</AntButton></template>
    </AntAlert>

    <div v-if="draft" class="monitor-workspace">
      <AntCard class="monitor-panel monitor-scope" :bordered="false">
        <header class="monitor-section-head">
          <h2>{{ t('channelMonitorV2.settings.platformsTitle') }}
            <AntTag :color="enabledPlatformCount ? 'blue' : undefined">{{ t('channelMonitorV2.settings.platformCount', { count: enabledPlatformCount }) }}</AntTag>
          </h2>
          <AntSelect v-if="availablePlatforms.length" v-model:value="platformChoice" class="monitor-platform-add" :options="availablePlatforms"
            :placeholder="t('channelMonitorV2.settings.addPlatform')" :aria-label="t('channelMonitorV2.settings.addPlatform')"
            :disabled="saving || loading" show-search option-filter-prop="label" @select="addPlatform">
            <template #option="{ value }"><span class="monitor-brand"><PlatformBrandIcon :platform="String(value)" :size="19" />{{ platformLabel(String(value)) }}</span></template>
          </AntSelect>
        </header>
        <p class="monitor-hint">{{ t('channelMonitorV2.settings.platformsHint') }}</p>
        <AntEmpty v-if="!draft.platforms.length" :description="t('channelMonitorV2.settings.platformsEmpty')" />
        <ul v-else class="monitor-platform-list">
          <li v-for="platform in draft.platforms" :key="platform.platform" class="monitor-platform-row" :class="{ 'is-paused': !platform.enabled }">
            <span class="monitor-brand"><PlatformBrandIcon :platform="platform.platform" :size="22" />{{ platformLabel(platform.platform) }}</span>
            <AntTextarea v-model:value="modelInputs[platform.platform]" class="monitor-model-input" :auto-size="{ minRows: 1, maxRows: 2 }"
              :placeholder="t('channelMonitorV2.settings.modelsPlaceholder')"
              :aria-label="t('channelMonitorV2.settings.platformModelsLabel', { platform: platformLabel(platform.platform) })" :disabled="loading || saving" />
            <AntSwitch v-model:checked="platform.enabled" class="monitor-platform-switch" size="small" :disabled="loading || saving"
              :aria-label="t('channelMonitorV2.settings.platformEnabledLabel', { platform: platformLabel(platform.platform) })" />
            <AntButton type="text" size="small" class="monitor-platform-remove" :disabled="loading || saving"
              :aria-label="t('channelMonitorV2.settings.removePlatform', { platform: platformLabel(platform.platform) })"
              :title="t('channelMonitorV2.settings.removePlatform', { platform: platformLabel(platform.platform) })" @click="removePlatform(platform.platform)">
              <template #icon><DeleteOutlined /></template>
            </AntButton>
          </li>
        </ul>
      </AntCard>

      <div class="monitor-secondary">
        <AntCard class="monitor-panel" :bordered="false">
          <header class="monitor-section-head"><h2>{{ t('channelMonitorV2.settings.visibilityTitle') }}</h2></header>
          <AntAlert v-if="!visibilityAvailable" type="info" show-icon :message="t('channelMonitorV2.settings.visibilityUnavailable')" />
          <div class="monitor-detail-row">
            <div>
              <label for="monitor-hide-throughput">{{ t('channelMonitorV2.settings.hideThroughput') }}</label>
              <p id="monitor-throughput-hint" class="monitor-hint">{{ t('channelMonitorV2.settings.hideThroughputHint') }}</p>
            </div>
            <AntSwitch id="monitor-hide-throughput" v-model:checked="draft.hide_throughput" :disabled="saving || loading || !visibilityAvailable"
              :aria-label="t('channelMonitorV2.settings.hideThroughput')" aria-describedby="monitor-throughput-hint" />
          </div>
          <div class="monitor-detail-row">
            <div>
              <label for="monitor-hide-ranking">{{ t('channelMonitorV2.settings.hideUserRanking') }}</label>
              <p id="monitor-ranking-hint" class="monitor-hint">{{ t('channelMonitorV2.settings.hideUserRankingHint') }}</p>
            </div>
            <AntSwitch id="monitor-hide-ranking" v-model:checked="draft.hide_user_ranking" :disabled="saving || loading || !visibilityAvailable"
              :aria-label="t('channelMonitorV2.settings.hideUserRanking')" aria-describedby="monitor-ranking-hint" />
          </div>
        </AntCard>
        <AntCard class="monitor-panel" :bordered="false">
          <header class="monitor-section-head">
            <h2 id="monitor-scope-heading">{{ t('channelMonitorV2.settings.groupsTitle') }}</h2>
            <AntButton v-if="draft.group_ids.length" type="link" size="small" :disabled="saving || loading" @click="draft.group_ids = []">
              {{ t('channelMonitorV2.settings.resetGroups') }}
            </AntButton>
          </header>
          <AntSelect v-model:value="draft.group_ids" class="monitor-group-select" mode="multiple" show-search option-filter-prop="search"
            :options="groupOptions" :loading="groupsLoading" :disabled="saving || loading" :placeholder="t('channelMonitorV2.settings.groupsAll')"
            :not-found-content="t('channelMonitorV2.settings.groupsEmpty')" aria-labelledby="monitor-scope-heading">
            <template #option="{ value, label, platform }">
              <span class="monitor-group-option">
                <PlatformBrandIcon v-if="platform" :platform="platform" :size="17" />
                <span>{{ label }}</span><small>#{{ value }}</small>
              </span>
            </template>
          </AntSelect>
          <p v-if="draft.group_ids.length" class="monitor-hint">{{ t('channelMonitorV2.settings.groupsSelected', { count: draft.group_ids.length }) }}</p>
          <AntAlert v-if="groupsError" class="monitor-group-error" type="warning" show-icon :message="t('channelMonitorV2.settings.groupsLoadError')">
            <template #action><AntButton type="link" size="small" @click="loadGroups">{{ t('channelMonitorV2.settings.retry') }}</AntButton></template>
          </AntAlert>
        </AntCard>

        <AntCard class="monitor-panel monitor-scoring" :bordered="false">
          <header class="monitor-section-head"><h2>{{ t('channelMonitorV2.settings.healthScoring') }}</h2></header>
          <div class="monitor-detail-row">
            <div>
              <span>{{ t('channelMonitorV2.settings.errorsTitle') }}</span>
              <p class="monitor-hint">{{ t('channelMonitorV2.settings.ignoredCount', { count: draft.ignored_error_categories?.length ?? 0 }) }}</p>
            </div>
            <AntButton type="text" size="small" :disabled="saving || loading" @click="openAdvanced('errors')">
              <template #icon><EditOutlined /></template>{{ t('common.edit') }}
            </AntButton>
          </div>
          <div class="monitor-detail-row">
            <div>
              <span>{{ t('channelMonitorV2.settings.healthTitle') }}</span>
              <p class="monitor-hint">{{ t('channelMonitorV2.settings.minimumSummary', { count: draft.health_thresholds.minimum_sample }) }}</p>
            </div>
            <AntButton type="text" size="small" :disabled="saving || loading" @click="openAdvanced('health')">
              <template #icon><EditOutlined /></template>{{ t('common.edit') }}
            </AntButton>
          </div>
        </AntCard>
      </div>
    </div>

    <BusinessDrawer :open="!!advancedPane" :width="700" :title="t(advancedPane === 'errors' ? 'channelMonitorV2.settings.errorsTitle' : 'channelMonitorV2.settings.healthTitle')"
      @close="advancedPane = undefined">
      <template v-if="advancedPane === 'errors'">
        <p class="monitor-hint monitor-drawer-hint">{{ t('channelMonitorV2.settings.errorsHint') }}</p>
        <div class="monitor-error-grid">
          <AntCheckbox v-for="category in MONITOR_ERROR_CATEGORIES" :key="category" :checked="ignoredDraft.includes(category)"
            @update:checked="toggleIgnored(category, $event)">{{ categoryLabel(category) }}</AntCheckbox>
        </div>
      </template>
      <template v-else-if="advancedPane === 'health'">
        <p class="monitor-hint monitor-drawer-hint">{{ t('channelMonitorV2.settings.healthHint') }}</p>
        <section v-for="section in thresholdSections" :key="section.title" class="monitor-threshold-section">
          <h3>{{ t(`channelMonitorV2.settings.${section.title}`) }}</h3>
          <div class="monitor-threshold-grid">
            <label v-for="field in section.fields" :key="field.key" :for="`monitor-threshold-${field.key}`">
              <span>{{ t(`channelMonitorV2.settings.${field.label}`) }}</span>
              <AntInputNumber :id="`monitor-threshold-${field.key}`" :value="thresholdDraft[field.key] ?? ''"
                @update:value="thresholdDraft[field.key] = typeof $event === 'number' ? $event : null"
                :min="field.unit === '%' ? 0 : 1" :max="field.unit === '%' ? 100 : field.max" :step="field.unit === '%' ? 0.1 : 1"
                :addon-after="field.unit" />
            </label>
          </div>
        </section>
      </template>
      <template #footer>
        <span v-if="advancedPane === 'errors'" class="monitor-footer-meta">{{ t('channelMonitorV2.settings.ignoredSummary', { ignored: ignoredDraft.length, counted: countedDraft }) }}</span>
        <AntButton @click="advancedPane = undefined">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :disabled="advancedPane === 'health' && !thresholdValid" @click="applyAdvanced">
          <template #icon><CheckOutlined /></template>{{ t('common.apply') }}
        </AntButton>
      </template>
    </BusinessDrawer>
  </section>
</template>

<style scoped>
.monitor-admin { container-type: inline-size; display: grid; gap: 14px; min-width: 0; }
.monitor-panel { background: var(--ikun-panel); box-shadow: inset 0 0 0 1px var(--ikun-card-border); }
.monitor-panel :deep(.ant-card-body) { padding: 15px; }
.monitor-toolbar { position: sticky; inset-block-start: calc(var(--ikun-masthead-height, 55px) + 8px); z-index: 5; }
.monitor-toolbar-line, .monitor-toolbar-controls, .monitor-toolbar-actions, .monitor-switch-label, .monitor-interval,
.monitor-section-head, .monitor-section-head h2, .monitor-brand, .monitor-group-option, .monitor-detail-row, .monitor-status-link {
  display: flex; align-items: center; min-width: 0; gap: 8px;
}
.monitor-toolbar-line, .monitor-section-head, .monitor-detail-row { justify-content: space-between; }
.monitor-toolbar-line, .monitor-toolbar-controls, .monitor-toolbar-actions, .monitor-section-head, .monitor-section-head h2 { flex-wrap: wrap; }
.monitor-toolbar-controls, .monitor-toolbar-line { gap: 12px; }
.monitor-toolbar-actions { margin-inline-start: auto; }
.monitor-toolbar-actions .ant-btn { white-space: nowrap; }
.monitor-switch-label, .monitor-interval { white-space: nowrap; }
.monitor-status-link { color: var(--ikun-accent); }
.monitor-save-alert { margin-top: 10px; }
.monitor-loading :deep(.ant-card-body) { display: flex; align-items: center; gap: 9px; }
.monitor-workspace { display: grid; gap: 14px; align-items: start; min-width: 0; }
.monitor-secondary { display: grid; gap: 14px; min-width: 0; }
.monitor-section-head { margin-bottom: 8px; }
.monitor-section-head h2 { font-size: var(--ikun-text-base, 15px); margin: 0; }
.monitor-section-head :deep(.ant-tag) { margin: 0; }
.monitor-platform-add { width: 174px; max-width: 100%; }
.monitor-platform-list { list-style: none; margin: 12px 0 0; padding: 0; border-top: 1px solid var(--ikun-card-border); }
.monitor-platform-row { display: grid; grid-template-columns: minmax(116px, 26%) minmax(0, 1fr) auto 28px; gap: 8px; align-items: center; padding: 9px 0; }
.monitor-platform-row + .monitor-platform-row { border-top: 1px solid var(--ikun-card-border); }
.monitor-platform-row.is-paused .monitor-brand { color: var(--ikun-muted); }
.monitor-brand, .monitor-group-option { overflow-wrap: anywhere; white-space: normal; }
.monitor-group-option small { color: var(--ikun-muted); margin-inline-start: auto; white-space: nowrap; }
.monitor-group-select { width: 100%; }
.monitor-group-select + .monitor-hint { margin-top: 7px; }
.monitor-group-error { margin-top: 9px; }
.monitor-hint { color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); margin: 0; line-height: 1.5; }
.monitor-detail-row { padding: 9px 0; }
.monitor-detail-row + .monitor-detail-row { border-top: 1px solid var(--ikun-card-border); }
.monitor-detail-row .ant-btn { flex: none; }
.monitor-detail-row :deep(.ant-switch) { flex-shrink: 0; }
.monitor-error-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px 14px; }
.monitor-error-grid :deep(.ant-checkbox-wrapper) { margin: 0; padding: 9px 0; overflow-wrap: anywhere; }
.monitor-drawer-hint { margin: 0 0 14px; }
.monitor-footer-meta { margin-inline-end: auto; color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); }
.monitor-threshold-section { padding: 12px 0; border-top: 1px solid var(--ikun-card-border); }
.monitor-threshold-section h3 { font-size: var(--ikun-text-base, 15px); margin: 0 0 8px; }
.monitor-threshold-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.monitor-threshold-grid label { display: grid; gap: 5px; align-content: start; min-width: 0; color: var(--ikun-muted); }
.monitor-threshold-grid :deep(.ant-input-number) { width: 100%; }
.monitor-admin :deep(.ant-btn:has(> .anticon)) { display: inline-flex; align-items: center; justify-content: center; gap: 5px; }
.monitor-admin :deep(.ant-btn > .anticon) { margin: 0; display: inline-flex; line-height: 1; }
.monitor-admin :deep(.ant-btn > .anticon + span) { margin-inline-start: 0; }
@container (min-width: 840px) {
  .monitor-workspace { grid-template-columns: minmax(0, 2fr) minmax(260px, 1fr); }
}
@container (max-width: 500px) {
  .monitor-toolbar { position: static; }
  .monitor-platform-row { grid-template-columns: minmax(0, 1fr) auto 28px; }
  .monitor-model-input { grid-row: 2; grid-column: 1 / -1; }
}
@media (max-width: 520px) {
  .monitor-threshold-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
