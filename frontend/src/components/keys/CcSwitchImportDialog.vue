<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApiKey } from '@/types'
import KeySetupFrame from './KeySetupFrame.vue'
import KeySetupSteps from './KeySetupSteps.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntCollapse, { CollapsePanel as AntCollapsePanel } from 'ant-design-vue/es/collapse'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { CopyOutlined, ExportOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { useCcSwitchImport } from '@/composables/useCcSwitchImport'
import { CC_SWITCH_FORMATS, CC_SWITCH_VERSION, type CcSwitchClientType } from '@/utils/ccswitchImport'
import { maskApiKey } from '@/utils/maskApiKey'

const props = defineProps<{ apiKey: ApiKey | null; baseUrl: string; siteName: string; showBack?: boolean; embedded?: boolean; preferredClient?: CcSwitchClientType }>()
const emit = defineEmits<{ close: []; back: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()
const {
  group, clients, client, formats, format, providerName, model, models, modelsState,
  haikuModel, sonnetModel, opusModel, usageEnabled, usageAvailable, disableTelemetry,
  automaticModel, isClaude, needsRouting, endpoint, importResult, opened, refreshModels
} = useCcSwitchImport({ apiKey: () => props.apiKey, baseUrl: () => props.baseUrl, siteName: () => props.siteName })
const formatOptions = computed(() => CC_SWITCH_FORMATS.filter(item => formats.value.includes(item.value)))
const modelOptions = computed(() => models.value.map(value => ({ value, label: value })))
const primaryModelOptions = computed(() => automaticModel.value
  ? [{ value: '', label: t('keys.ccsImport.automaticModel') }, ...modelOptions.value] : modelOptions.value)
const aliasOptions = computed(() => [{ value: '', label: t('keys.ccsImport.aliasDefault') }, ...modelOptions.value])
const formatLabel = computed(() => CC_SWITCH_FORMATS.find(item => item.value === format.value)?.label || '')
const clientLabel = computed(() => clients.value.find(item => item.value === client.value)?.label || '')
const filterModel = (input: string, option?: { value?: string | number }) =>
  String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())
watch(() => props.preferredClient, value => {
  if (value && clients.value.some(item => item.value === value)) client.value = value
}, { immediate: true })
function openImport() {
  if (!importResult.value.url) return
  try {
    // 客户端唤起保留在点击事件内，导入结果由目标客户端确认。
    window.open(importResult.value.url, '_self')
    opened.value = true
  } catch { appStore.showError(t('keys.ccsImport.openFailed')) }
}
function copyImport() {
  if (importResult.value.url) void copyToClipboard(importResult.value.url)
}
</script>

<template>
  <KeySetupFrame :show="Boolean(apiKey)" :embedded="embedded" :title="t('keys.importToCcSwitch')" width="normal" @close="emit('close')">
    <div class="keys-import-pane">
      <KeySetupSteps v-if="embedded" mode="one-click" app="CC Switch" />
      <div class="keys-import-source">
        <span v-if="!embedded">{{ group?.name || t('keys.noGroup') }} · {{ maskApiKey(apiKey?.key || '') }}</span>
        <a href="https://github.com/farion1231/cc-switch/releases/latest" target="_blank" rel="noopener noreferrer">CC Switch {{ CC_SWITCH_VERSION }}+ <ExportOutlined aria-hidden="true" /></a>
      </div>
      <AntAlert v-if="!clients.length" type="info" :message="t('keys.ccsImport.unavailable')" show-icon />
      <AntForm v-else class="keys-form" layout="vertical">
        <div class="keys-form-split">
          <AntFormItem :label="t('keys.ccsImport.client')">
            <AntSelect id="ccs-client" v-model:value="client" :options="clients" :aria-label="t('keys.ccsImport.client')" />
          </AntFormItem>
          <AntFormItem :label="t('keys.ccsImport.format')">
            <AntSelect id="ccs-format" v-model:value="format" :options="formatOptions"
              :aria-label="t('keys.ccsImport.format')" :disabled="formatOptions.length === 1" />
          </AntFormItem>
        </div>
        <AntAlert v-if="client === 'claude-desktop'" type="info" :message="t('keys.ccsImport.desktopTitle')" show-icon data-test="desktop-help" class="keys-import-notice">
          <template #description>
            <ol class="keys-import-instructions">
              <li>{{ t('keys.ccsImport.desktopStep1') }}</li>
              <li>{{ t('keys.ccsImport.desktopStep2') }}</li>
              <li>{{ t('keys.ccsImport.desktopStep3') }}</li>
            </ol>
            <p>{{ t('keys.ccsImport.desktopExisting') }}</p>
          </template>
        </AntAlert>
        <p v-if="needsRouting" class="keys-form-hint">{{ t('keys.ccsImport.routing') }}</p>
        <p v-if="group?.claude_code_only" class="keys-form-hint">{{ t('keys.ccsImport.restricted') }}</p>
        <AntFormItem :label="t('keys.ccsImport.name')">
          <AntInput id="ccs-name" v-model:value="providerName" :maxlength="120" autocomplete="off" :aria-label="t('keys.ccsImport.name')" />
        </AntFormItem>
        <AntFormItem>
          <template #label>
            <div class="keys-import-model-label">
              <label for="ccs-model">{{ t('keys.ccsImport.model') }}</label>
              <AntButton type="link" size="small" :loading="modelsState === 'loading'" :aria-label="t('keys.ccsImport.refreshModels')" @click="refreshModels">
                <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('keys.ccsImport.refreshModels') }}
              </AntButton>
            </div>
          </template>
          <AntAutoComplete id="ccs-model" v-model:value="model" :options="primaryModelOptions" :filter-option="filterModel"
            :placeholder="automaticModel ? t('keys.ccsImport.automaticModel') : t('keys.ccsImport.modelPlaceholder')"
            :aria-label="t('keys.ccsImport.model')" allow-clear class="keys-model-input" />
          <p class="keys-form-hint" aria-live="polite">
            {{ modelsState === 'error' ? t('keys.ccsImport.modelsFailed') : modelsState === 'ready' ? t('keys.ccsImport.modelsLoaded', { count: models.length }) : t('keys.ccsImport.modelsHint') }}
          </p>
        </AntFormItem>
        <AntCollapse v-if="isClaude" ghost class="keys-import-aliases">
          <AntCollapsePanel key="aliases" :header="t('keys.ccsImport.aliases')">
            <p class="keys-form-hint">{{ t('keys.ccsImport.aliasHint') }}</p>
            <AntFormItem label="Haiku"><AntAutoComplete id="ccs-haiku" v-model:value="haikuModel" :options="aliasOptions" :filter-option="filterModel" :placeholder="t('keys.ccsImport.aliasDefault')" aria-label="Haiku" allow-clear class="keys-model-input" /></AntFormItem>
            <AntFormItem label="Sonnet"><AntAutoComplete id="ccs-sonnet" v-model:value="sonnetModel" :options="aliasOptions" :filter-option="filterModel" :placeholder="t('keys.ccsImport.aliasDefault')" aria-label="Sonnet" allow-clear class="keys-model-input" /></AntFormItem>
            <AntFormItem label="Opus"><AntAutoComplete id="ccs-opus" v-model:value="opusModel" :options="aliasOptions" :filter-option="filterModel" :placeholder="t('keys.ccsImport.aliasDefault')" aria-label="Opus" allow-clear class="keys-model-input" /></AntFormItem>
          </AntCollapsePanel>
        </AntCollapse>
        <div class="keys-import-toggles">
          <AntCheckbox v-model:checked="usageEnabled" :disabled="!usageAvailable">{{ t('keys.ccsImport.balance') }}</AntCheckbox>
          <p v-if="!usageAvailable" class="keys-form-hint">{{ t('keys.ccsImport.httpsUsage') }}</p>
          <AntCheckbox v-if="isClaude" v-model:checked="disableTelemetry">{{ t('keys.ccsImport.telemetry') }}</AntCheckbox>
        </div>
        <div class="keys-import-summary">
          <strong>{{ clientLabel }} · {{ formatLabel }}</strong>
          <code data-test="endpoint">{{ endpoint }}</code>
        </div>
        <AntAlert v-if="importResult.error" type="warning" :message="t(`keys.ccsImport.errors.${importResult.error}`)" show-icon />
        <AntAlert v-if="opened" type="info" :message="t('keys.ccsImport.opened')" show-icon data-test="opened" />
        <p class="keys-form-hint">{{ t('keys.ccsImport.linkHint') }}</p>
      </AntForm>
    </div>
    <template #footer>
      <div class="keys-drawer-footer">
        <AntButton v-if="showBack && !embedded" data-test="back" @click="emit('back')">{{ t('common.back') }}</AntButton>
        <AntButton v-if="!embedded" @click="emit('close')">{{ t('common.close') }}</AntButton>
        <AntButton v-if="clients.length" :disabled="!importResult.url" data-test="copy" @click="copyImport">
          <template #icon><CopyOutlined aria-hidden="true" /></template>{{ t('keys.ccsImport.copyLink') }}
        </AntButton>
        <AntButton v-if="clients.length" type="primary" :disabled="!importResult.url" data-test="import" @click="openImport">
          <template #icon><ExportOutlined aria-hidden="true" /></template>{{ client === 'claude-desktop' ? t('keys.ccsImport.importDesktop') : t('keys.ccsImport.import') }}
        </AntButton>
      </div>
    </template>
  </KeySetupFrame>
</template>
