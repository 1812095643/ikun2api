<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApiKey } from '@/types'
import KeySetupFrame from './KeySetupFrame.vue'
import KeySetupSteps from './KeySetupSteps.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { CopyOutlined, ExportOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { useMagpieImport } from '@/composables/useMagpieImport'
import { CC_SWITCH_FORMATS } from '@/utils/ccswitchImport'
import { maskApiKey } from '@/utils/maskApiKey'

const props = defineProps<{ apiKey: ApiKey | null; baseUrl: string; siteName: string; embedded?: boolean }>()
const emit = defineEmits<{ close: []; back: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()
const { group, formats, format, providerName, model, models, modelsState, opened, endpoint, importResult, refreshModels } = useMagpieImport({
  apiKey: () => props.apiKey, baseUrl: () => props.baseUrl, siteName: () => props.siteName
})
const formatOptions = computed(() => CC_SWITCH_FORMATS.filter(item => formats.value.includes(item.value)))
const modelOptions = computed(() => [{ value: '', label: t('keys.magpieImport.automaticModel') }, ...models.value.map(value => ({ value, label: value }))])
const filterModel = (input: string, option?: { value?: string | number }) =>
  String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())
function openImport() {
  if (!importResult.value.url) return
  try { window.open(importResult.value.url, '_self'); opened.value = true }
  catch { appStore.showError(t('keys.magpieImport.openFailed')) }
}
function copyImport() {
  if (importResult.value.url) void copyToClipboard(importResult.value.url)
}
</script>

<template>
  <KeySetupFrame :show="Boolean(apiKey)" :embedded="embedded" :title="t('keys.magpieImport.title')" width="normal" @close="emit('close')">
    <div class="keys-import-pane">
      <KeySetupSteps v-if="embedded" mode="one-click" app="Magpie" magpie />
      <div class="keys-import-source">
        <span v-if="!embedded">{{ group?.name || t('keys.noGroup') }} · {{ maskApiKey(apiKey?.key || '') }}</span>
        <a href="https://usemagpie.ai" target="_blank" rel="noopener noreferrer">{{ t('keys.magpieImport.install') }} <ExportOutlined aria-hidden="true" /></a>
      </div>
      <AntForm v-if="formats.length" layout="vertical" class="keys-form">
        <AntFormItem :label="t('keys.ccsImport.name')">
          <AntInput id="magpie-name" v-model:value="providerName" :maxlength="80" autocomplete="off" :aria-label="t('keys.ccsImport.name')" />
        </AntFormItem>
        <AntFormItem :label="t('keys.ccsImport.format')">
          <AntSelect id="magpie-format" v-model:value="format" :options="formatOptions"
            :disabled="formatOptions.length === 1" :aria-label="t('keys.ccsImport.format')" />
        </AntFormItem>
        <AntFormItem>
          <template #label>
            <div class="keys-import-model-label">
              <label for="magpie-model">{{ t('keys.magpieImport.model') }}</label>
              <AntButton type="link" size="small" :loading="modelsState === 'loading'" :aria-label="t('keys.ccsImport.refreshModels')" data-test="refresh-models" @click="refreshModels">
                <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('keys.ccsImport.refreshModels') }}
              </AntButton>
            </div>
          </template>
          <AntAutoComplete id="magpie-model" v-model:value="model" :options="modelOptions" :filter-option="filterModel"
            :placeholder="t('keys.magpieImport.automaticModel')" :aria-label="t('keys.magpieImport.model')" allow-clear class="keys-model-input" />
          <p v-if="modelsState === 'error'" class="keys-form-hint" role="status">{{ t('keys.magpieImport.modelsFailed') }}</p>
        </AntFormItem>
        <div v-if="endpoint" class="keys-import-summary"><code data-test="endpoint">{{ endpoint }}</code></div>
      </AntForm>
      <AntAlert v-if="importResult.error" type="warning" show-icon
        :message="t(importResult.error === 'httpsRequired' ? 'keys.magpieImport.httpsRequired' : importResult.error === 'invalidName' ? 'keys.magpieImport.invalidName' : `keys.ccsImport.errors.${importResult.error}`)" />
      <AntAlert v-if="opened" type="info" :message="t('keys.magpieImport.opened')" show-icon data-test="opened" />
    </div>
    <template #footer>
      <div class="keys-drawer-footer">
        <AntButton v-if="!embedded" data-test="back" @click="emit('back')">{{ t('common.back') }}</AntButton>
        <AntButton :disabled="!importResult.url" :title="t('keys.ccsImport.linkHint')" data-test="copy" @click="copyImport">
          <template #icon><CopyOutlined aria-hidden="true" /></template>{{ t('keys.ccsImport.copyLink') }}
        </AntButton>
        <AntButton type="primary" :disabled="!importResult.url" data-test="import" @click="openImport">
          <template #icon><ExportOutlined aria-hidden="true" /></template>{{ t('keys.magpieImport.import') }}
        </AntButton>
      </div>
    </template>
  </KeySetupFrame>
</template>
