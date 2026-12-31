<template>
  <div class="account-model-picker">
    <div class="model-selection">
      <AntPopover v-model:open="showDropdown" trigger="click" placement="bottomLeft" :arrow="false"
        :overlay-style="{ width: '100%' }" :get-popup-container="popupContainer">
        <div class="model-selection-field">
          <div v-if="modelValue.length" class="model-tags">
            <AntTag v-for="model in modelValue" :key="model">
              <span class="model-tag-label">
                <ModelIcon :model="model" size="15px" />
                <span class="truncate" :title="model">{{ model }}</span>
              </span>
              <AntButton type="text" size="small" :aria-label="`${t('common.remove')} ${model}`" @click.stop="removeModel(model)">
                <template #icon><CloseOutlined /></template>
              </AntButton>
            </AntTag>
          </div>
          <AntButton ref="pickerTrigger" type="text" class="model-picker-trigger" data-testid="open-model-picker" :aria-expanded="showDropdown">
            {{ t('admin.accounts.modelCount', { count: modelValue.length }) }}
            <DownOutlined :rotate="showDropdown ? 180 : 0" aria-hidden="true" />
          </AntButton>
        </div>
        <template #content>
          <div v-if="showDropdown" class="model-options" @keydown.esc.stop="closeModelPicker">
            <AntInput v-model:value="searchQuery" allow-clear autofocus :placeholder="t('admin.accounts.searchModels')"
              :aria-label="t('admin.accounts.searchModels')">
              <template #prefix><SearchOutlined /></template>
            </AntInput>
            <div class="model-rows">
              <div v-for="model in filteredModels" :key="model.value" class="model-row" data-testid="model-option">
                <AntButton type="text" data-testid="select-model" :aria-pressed="modelValue.includes(model.value)" @click="toggleModel(model.value)">
                  <CheckSquareFilled v-if="modelValue.includes(model.value)" class="model-checked" aria-hidden="true" />
                  <BorderOutlined v-else class="model-unchecked" aria-hidden="true" />
                  <ModelIcon :model="model.value" size="16px" />
                  <span class="truncate" :title="model.value">{{ model.value }}</span>
                </AntButton>
                <AntButton type="text" size="small" data-testid="copy-model-id" :aria-label="`${t('common.copy')} ${model.value}`"
                  :title="`${t('common.copy')} ${model.value}`" @click="copyModelId(model.value)"><CopyOutlined /></AntButton>
              </div>
              <p v-if="!filteredModels.length" class="input-hint">{{ t('admin.accounts.noMatchingModels') }}</p>
            </div>
          </div>
        </template>
      </AntPopover>
    </div>
    <div class="model-tools">
      <AntButton class="model-action-catalog" @click="fillRelated">{{ t('admin.accounts.fillRelatedModels') }}</AntButton>
      <AntButton v-if="supportsSync && showSyncButton" class="model-action-upstream" data-testid="sync-upstream-models"
        :title="missingPreviewKey ? t('admin.accounts.syncUpstreamModelsNeedsKey') : undefined"
        :loading="isSyncingUpstream" :disabled="isSyncingUpstream || missingPreviewKey" @click="syncUpstreamModels">
        {{ isSyncingUpstream ? t('admin.accounts.syncUpstreamModelsLoading') : t('admin.accounts.syncUpstreamModels') }}
      </AntButton>
      <AntButton danger :disabled="!modelValue.length" @click="clearAll">{{ t('admin.accounts.clearAllModels') }}</AntButton>
    </div>
    <div>
      <label :for="customModelId" class="input-label">{{ t('admin.accounts.customModelName') }}</label>
      <div class="model-custom">
        <AntInput :id="customModelId" v-model:value="customModel"
          :placeholder="t('admin.accounts.enterCustomModelName')" @keydown.enter.prevent="handleEnter"
          @compositionstart="isComposing = true" @compositionend="isComposing = false" />
        <AntButton @click="addCustom">{{ t('admin.accounts.addModel') }}</AntButton>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onUnmounted, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { accountsAPI } from '@/api/admin/accounts'
import type { SyncUpstreamPreviewParams } from '@/api/admin/accounts'
import { useClipboard } from '@/composables/useClipboard'
import ModelIcon from '@/components/common/ModelIcon.vue'
import AntInput from 'ant-design-vue/es/input'
import AntTag from 'ant-design-vue/es/tag'
import AntButton from 'ant-design-vue/es/button'
import AntPopover from 'ant-design-vue/es/popover'
import { BorderOutlined, CheckSquareFilled, CloseOutlined, CopyOutlined, DownOutlined, SearchOutlined } from '@ant-design/icons-vue'
import { miniMaxVideoModels, isMiniMaxVideo } from './videoSettings'
import { allModels, getModelsByPlatform } from '@/composables/useModelWhitelist'
import { supportsUpstreamModelSync } from '@/constants/platformCatalog'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  modelValue: string[]
  modelMappings?: { from: string; to: string }[]
  platform?: string
  platforms?: string[]
  accountId?: number
  modelCandidates?: string[]
  useUpstreamCatalog?: boolean
  syncCredentials?: SyncUpstreamPreviewParams
  videoOnly?: boolean
  miniMaxVideo?: boolean
  showSyncButton?: boolean
}>(), { showSyncButton: true })

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
  'upstream-synced': []
  'upstream-sync-finished': []
}>()

const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const showDropdown = ref(false)
const pickerTrigger = ref<{ $el: HTMLButtonElement } | null>(null)
const customModelId = useId()
const searchQuery = ref('')
const customModel = ref('')
const isComposing = ref(false)
const isSyncingUpstream = ref(false)
const upstreamCatalog = ref<string[]>([])
let upstreamSyncVersion = 0
let catalogVersion = 0

watch(
  [() => props.accountId, () => props.syncCredentials?.platform, () => props.syncCredentials?.base_url, () => props.syncCredentials?.api_key],
  () => {
    upstreamSyncVersion += 1
    isSyncingUpstream.value = false
  }
)

watch([() => props.accountId, () => props.useUpstreamCatalog], async ([accountId, live]) => {
  const version = ++catalogVersion
  upstreamCatalog.value = []
  if (!live || !accountId) return
  try {
    const models = await accountsAPI.getAvailableModels(accountId)
    if (version === catalogVersion) upstreamCatalog.value = models.map(model => model.id)
  } catch (error) {
    if (version === catalogVersion) appStore.showError(extractApiErrorMessage(error, t('admin.accounts.web.modelCatalogUnavailable')))
  }
}, { immediate: true })

onUnmounted(() => {
  upstreamSyncVersion += 1
  catalogVersion += 1
})

const normalizedPlatforms = computed(() => {
  const rawPlatforms =
    props.platforms && props.platforms.length > 0
      ? props.platforms
      : props.platform
        ? [props.platform]
        : []

  return Array.from(
    new Set(
      rawPlatforms
        .map(platform => platform?.trim())
        .filter((platform): platform is string => Boolean(platform))
    )
  )
})

const supportsSync = computed(() => {
  if (props.accountId) {
    if (normalizedPlatforms.value.length === 0) return true
    return normalizedPlatforms.value.some(supportsUpstreamModelSync)
  }
  if (props.syncCredentials) {
    return supportsUpstreamModelSync(props.syncCredentials.platform)
  }
  return false
})
const missingPreviewKey = computed(() => !props.accountId && !props.syncCredentials?.api_key.trim())

const availableOptions = computed(() => {
  if (props.miniMaxVideo) {
    const supported = props.videoOnly ? [] : getModelsByPlatform('minimax')
    return [...new Set([...miniMaxVideoModels,...supported])].map(value => ({ value, label:value }))
  }
  const candidates = props.modelCandidates ?? (props.useUpstreamCatalog ? upstreamCatalog.value : undefined)
  if (candidates !== undefined) {
    return [...new Set(candidates)].map(model => ({ value: model, label: model }))
  }
  if (normalizedPlatforms.value.length === 0) {
    return allModels
  }

  const allowedModels = new Set<string>()
  for (const platform of normalizedPlatforms.value) {
    for (const model of getModelsByPlatform(platform)) {
      allowedModels.add(model)
    }
  }

  return allModels.filter(model => allowedModels.has(model.value))
})

const filteredModels = computed(() => {
  const query = searchQuery.value.toLowerCase().trim()
  if (!query) return availableOptions.value
  return availableOptions.value.filter(
    m => m.value.toLowerCase().includes(query) || m.label.toLowerCase().includes(query)
  )
})

function popupContainer(trigger: HTMLElement) {
  return trigger.parentElement ?? document.body
}

function closeModelPicker() {
  showDropdown.value = false
  pickerTrigger.value?.$el.focus()
}

watch(showDropdown, (open) => { if (!open) searchQuery.value = '' })

const removeModel = (model: string) => {
  emit('update:modelValue', props.modelValue.filter(m => m !== model))
}

const toggleModel = (model: string) => {
  if (props.modelValue.includes(model)) {
    removeModel(model)
  } else {
    emit('update:modelValue', [...props.modelValue, model])
  }
}

const copyModelId = async (model: string) => {
  await copyToClipboard(model)
}

const addCustom = () => {
  const model = customModel.value.trim()
  if (!model) return
  if (model.includes('*')) {
    appStore.showInfo(t('admin.accounts.modelWildcardNotSupported'))
    return
  }
  if (props.modelValue.includes(model)) {
    appStore.showInfo(t('admin.accounts.modelExists'))
    return
  }
  const conflict = props.modelMappings?.find(mapping => mapping.from.trim() === model && mapping.to.trim() && mapping.to.trim() !== model)
  if (conflict) {
    appStore.showInfo(t('admin.accounts.modelMappingConflict', { from: model, to: conflict.to.trim() }))
    return
  }
  emit('update:modelValue', [...props.modelValue, model])
  customModel.value = ''
}

const handleEnter = () => {
  if (!isComposing.value) addCustom()
}

const fillRelated = () => {
  const related = props.miniMaxVideo ? availableOptions.value.map(option=>option.value) : props.modelCandidates ?? (props.useUpstreamCatalog ? upstreamCatalog.value : normalizedPlatforms.value.flatMap(platform => getModelsByPlatform(platform)))
  emit('update:modelValue', [...new Set([...props.modelValue, ...related])])
}

const syncUpstreamModels = async () => {
  if (isSyncingUpstream.value || !supportsSync.value || missingPreviewKey.value) return

  // 手动同步的结果优先于打开编辑框时尚未返回的目录。
  catalogVersion += 1
  const syncVersion = upstreamSyncVersion
  const accountId = props.accountId
  const previewCredentials = props.syncCredentials
  const isCurrentSync = () => syncVersion === upstreamSyncVersion
  isSyncingUpstream.value = true
  try {
    let result
    if (accountId) {
      result = await accountsAPI.syncUpstreamModels(accountId)
    } else if (previewCredentials) {
      result = await accountsAPI.syncUpstreamModelsPreview(previewCredentials)
    } else {
      return
    }
    if (!isCurrentSync()) return

    if (result.discovery_source === 'configured_fallback') {
      appStore.showWarning(t('admin.accounts.grokModelDiagnostics.configuredFallback'))
      return
    }

    const upstreamModels = result.models.map(model => model.trim()).filter(Boolean)
    if (props.miniMaxVideo && props.videoOnly) {
      const supported = upstreamModels.filter(isMiniMaxVideo)
      if (!supported.length) { appStore.showInfo('上游未列出 H3 视频模型，保留现有选择'); return }
      emit('update:modelValue', [...new Set([...props.modelValue,...supported])])
      showDropdown.value = true
      return
    }
    if (props.useUpstreamCatalog) upstreamCatalog.value = upstreamModels
    if (upstreamModels.length === 0) {
      appStore.showInfo(t('admin.accounts.syncUpstreamModelsEmpty'))
      return
    }

    if (!accountId) {
      emit('upstream-synced')
    }

    if(props.videoOnly){
      upstreamCatalog.value=upstreamModels
      showDropdown.value=true
      return
    }
    const newModels = [...props.modelValue]
    let addedCount = 0
    for (const model of upstreamModels) {
      if (!newModels.includes(model)) {
        newModels.push(model)
        addedCount += 1
      }
    }

    emit('update:modelValue', newModels)
    const warnings = result.warnings ?? []
    const hasPartialMetadata = warnings.some(
      warning => warning.code === 'upstream_model_metadata_partial'
    )
    const hasIncompleteMetadata = warnings.some(
      warning => warning.code === 'upstream_model_metadata_incomplete'
    )
    if (hasIncompleteMetadata) {
      appStore.showWarning(t('admin.accounts.syncUpstreamModelsMetadataIncomplete'))
      return
    }
    if (addedCount > 0) {
      appStore.showSuccess(t('admin.accounts.syncUpstreamModelsSuccess', { count: addedCount, total: upstreamModels.length }))
    } else {
      appStore.showInfo(t('admin.accounts.syncUpstreamModelsNoChanges', { count: upstreamModels.length }))
    }
    if (hasPartialMetadata) {
      appStore.showWarning(t('admin.accounts.syncUpstreamModelsMetadataPartial'))
    }
  } catch (error) {
    if (!isCurrentSync()) return
    const message = extractApiErrorMessage(error, t('admin.accounts.syncUpstreamModelsFailed'))
    appStore.showError(t('admin.accounts.syncUpstreamModelsError', { message }))
  } finally {
    if (isCurrentSync()) {
      isSyncingUpstream.value = false
      if (accountId) {
        emit('upstream-sync-finished')
      }
    }
  }
}

defineExpose({ syncUpstreamModels, isSyncingUpstream })

const clearAll = () => {
  emit('update:modelValue', [])
}

</script>

<style scoped>
.account-model-picker { display: grid; gap: 12px; min-width: 0; grid-template-columns: minmax(0, 1fr); margin-block-end: 12px; }
.model-options { display: grid; gap: 8px; }
.model-selection { position: relative; min-width: 0; }
.model-selection-field { border: 1px solid var(--ikun-line, #d9d9d9); border-radius: 6px; cursor: pointer; }
.model-selection-field:hover, .model-selection-field:focus-within { border-color: var(--ikun-accent, #1677ff); }
.account-model-picker .model-picker-trigger.ant-btn {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  height: 36px;
  padding-inline: 12px;
  color: var(--ikun-muted, #595959);
}
.model-tags, .model-rows { max-height: 208px; overflow-y: auto; }
.model-tags {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  padding: 8px 10px;
  border-block-end: 1px solid var(--ikun-line, #d9d9d9);
}
.model-tags .ant-tag {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  margin: 0;
  padding: 2px 3px 2px 8px;
}
.model-tag-label { display: flex; align-items: center; gap: 5px; min-width: 0; }
.model-tags .ant-btn { flex: none; }
.model-row, .model-tools { display: flex; align-items: center; gap: 8px; }
.model-tools { flex-wrap: wrap; }
.model-row .ant-btn:first-child { flex: 1; min-width: 0; justify-content: flex-start; text-align: start; }
.model-checked { color: var(--ikun-accent, #1677ff); }
.model-unchecked { color: var(--ikun-muted, #595959); }
.model-custom { display: grid; grid-template-columns: minmax(0, 1fr) max-content; gap: 8px; }
.account-model-picker .model-custom .ant-btn { min-width: max-content; white-space: nowrap; }
.model-action-catalog { --model-action-color: var(--ikun-accent, #0958d9); }
.model-action-upstream { --model-action-color: var(--account-upstream-action, #137333); }
.model-tools :is(.model-action-catalog, .model-action-upstream).ant-btn:not(:disabled) {
  color: var(--model-action-color);
  border-color: color-mix(in srgb, var(--model-action-color) 46%, var(--ikun-line, #d9d9d9));
}
.model-tools :is(.model-action-catalog, .model-action-upstream).ant-btn:not(:disabled):hover {
  border-color: var(--model-action-color);
  background: color-mix(in srgb, var(--model-action-color) 9%, transparent);
}
</style>
