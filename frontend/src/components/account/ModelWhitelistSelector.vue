<template>
  <div class="account-model-picker">
    <div class="model-tools">
      <AntButton class="cursor-pointer" :aria-expanded="showDropdown" @click="toggleDropdown">
        {{ t('admin.accounts.modelCount', { count: modelValue.length }) }}
        <DownOutlined :rotate="showDropdown ? 180 : 0" />
      </AntButton>
      <AntButton size="small" type="link" @click="fillRelated">{{ t('admin.accounts.fillRelatedModels') }}</AntButton>
      <AntButton v-if="canSyncUpstream && showSyncButton" size="small" type="link" data-testid="sync-upstream-models"
        :loading="isSyncingUpstream" :disabled="isSyncingUpstream" @click="syncUpstreamModels">
        {{ isSyncingUpstream ? t('admin.accounts.syncUpstreamModelsLoading') : t('admin.accounts.syncUpstreamModels') }}
      </AntButton>
      <AntButton size="small" type="text" danger :disabled="!modelValue.length" @click="clearAll">{{ t('admin.accounts.clearAllModels') }}</AntButton>
    </div>
    <div v-if="modelValue.length" class="model-selection">
      <AntTag v-for="model in modelValue" :key="model" closable @close.prevent="removeModel(model)">
        <ModelIcon :model="model" size="15px" /> {{ model }}
      </AntTag>
    </div>
    <div v-if="showDropdown" class="model-options">
      <AntInput v-model:value="searchQuery" allow-clear :placeholder="t('admin.accounts.searchModels')">
        <template #prefix><SearchOutlined /></template>
      </AntInput>
      <div class="model-rows">
        <div v-for="model in filteredModels" :key="model.value" class="model-row" data-testid="model-option">
          <AntButton type="text" data-testid="select-model" :aria-pressed="modelValue.includes(model.value)" @click="toggleModel(model.value)">
            <CheckOutlined :style="{ visibility: modelValue.includes(model.value) ? 'visible' : 'hidden' }" />
            <ModelIcon :model="model.value" size="16px" /> {{ model.value }}
          </AntButton>
          <AntButton type="text" size="small" data-testid="copy-model-id" :aria-label="`${t('common.copy')} ${model.value}`"
            :title="`${t('common.copy')} ${model.value}`" @click="copyModelId(model.value)"><CopyOutlined /></AntButton>
        </div>
        <p v-if="!filteredModels.length" class="input-hint">{{ t('admin.accounts.noMatchingModels') }}</p>
      </div>
    </div>
    <div class="flex gap-2">
      <AntInput v-model:value="customModel" :aria-label="t('admin.accounts.customModelName')"
        :placeholder="t('admin.accounts.enterCustomModelName')" @keydown.enter.prevent="handleEnter"
        @compositionstart="isComposing = true" @compositionend="isComposing = false" />
      <AntButton @click="addCustom">{{ t('admin.accounts.addModel') }}</AntButton>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { accountsAPI } from '@/api/admin/accounts'
import type { SyncUpstreamPreviewParams } from '@/api/admin/accounts'
import { useClipboard } from '@/composables/useClipboard'
import ModelIcon from '@/components/common/ModelIcon.vue'
import AntInput from 'ant-design-vue/es/input'
import AntTag from 'ant-design-vue/es/tag'
import AntButton from 'ant-design-vue/es/button'
import { CopyOutlined, CheckOutlined, SearchOutlined, DownOutlined } from '@ant-design/icons-vue'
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
  syncCredentials?: {
    platform: string
    type: string
    base_url?: string
    api_key: string
  }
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
const searchQuery = ref('')
const customModel = ref('')
const isComposing = ref(false)
const isSyncingUpstream = ref(false)
const upstreamCatalog = ref<string[]>([])
let upstreamSyncVersion = 0
let catalogVersion = 0

watch(
  () => props.accountId,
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

const canSyncUpstream = computed(() => {
  if (props.accountId) {
    if (normalizedPlatforms.value.length === 0) return true
    return normalizedPlatforms.value.some(supportsUpstreamModelSync)
  }
  if (props.syncCredentials) {
    return supportsUpstreamModelSync(props.syncCredentials.platform)
  }
  return false
})

const availableOptions = computed(() => {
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

const toggleDropdown = () => {
  showDropdown.value = !showDropdown.value
  if (!showDropdown.value) searchQuery.value = ''
}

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
  const related = props.modelCandidates ?? (props.useUpstreamCatalog ? upstreamCatalog.value : normalizedPlatforms.value.flatMap(platform => getModelsByPlatform(platform)))
  emit('update:modelValue', [...new Set([...props.modelValue, ...related])])
}

const syncUpstreamModels = async () => {
  if (isSyncingUpstream.value || !canSyncUpstream.value) return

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
      result = await accountsAPI.syncUpstreamModelsPreview(previewCredentials as SyncUpstreamPreviewParams)
    } else {
      return
    }
    if (!isCurrentSync()) return

    if (result.discovery_source === 'configured_fallback') {
      appStore.showWarning(t('admin.accounts.grokModelDiagnostics.configuredFallback'))
      return
    }

    const upstreamModels = result.models.map(model => model.trim()).filter(Boolean)
    if (props.useUpstreamCatalog) upstreamCatalog.value = upstreamModels
    if (upstreamModels.length === 0) {
      appStore.showInfo(t('admin.accounts.syncUpstreamModelsEmpty'))
      return
    }

    if (!accountId) {
      emit('upstream-synced')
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
.account-model-picker { display: grid; gap: 10px; min-width: 0; grid-template-columns: minmax(0, 1fr); }
.model-options, .model-rows { display: grid; gap: 5px; }
.model-selection, .model-rows { max-height: 200px; overflow-y: auto; }
.model-selection:has(+ .model-options) { max-height: 74px; }
.model-tools, .model-selection, .model-row { display: flex; align-items: center; gap: 6px; }
.model-tools, .model-selection { flex-wrap: wrap; }
.model-selection .ant-tag { margin: 0; white-space: normal; overflow-wrap: anywhere; display: inline-flex; gap: 5px; align-items: center; }
.model-row .ant-btn:first-child { flex: 1; min-width: 0; justify-content: flex-start; text-align: left; }
</style>
