<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApiKey } from '@/types'
import KeySetupFrame from './KeySetupFrame.vue'
import KeySetupSteps from './KeySetupSteps.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { CheckOutlined, CopyOutlined, ExportOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { useClipboard } from '@/composables/useClipboard'
import { useMagpieImport } from '@/composables/useMagpieImport'
import { CC_SWITCH_FORMATS } from '@/utils/ccswitchImport'
import { MAGPIE_DOWNLOAD_URL, MAGPIE_IMPORT_DOCS_URL, type MagpieFormatSelection } from '@/utils/magpieImport'
import { maskApiKey } from '@/utils/maskApiKey'

const props = defineProps<{ apiKey: ApiKey | null; baseUrl: string; siteName: string; embedded?: boolean }>()
const emit = defineEmits<{ close: []; back: [] }>()
const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const { group, formats, format, providerName, selectedModels, models, modelsState,
  launchState, configuration, importResult, canRefreshModels, refreshModels, launchImport } = useMagpieImport({
  apiKey: () => props.apiKey, baseUrl: () => props.baseUrl, siteName: () => props.siteName
})
const formatOptions = computed(() => [
  ...(formats.value.length > 1 ? [{ value: 'auto', label: t('keys.magpieImport.allFormats') }] : []),
  ...CC_SWITCH_FORMATS.filter(item => formats.value.includes(item.value)),
])
const modelOptions = computed(() => models.value.map(value => ({ value, label: value })))
const endpointRows = computed(() => {
  const rows = new Map<string, string[]>()
  for (const { label, url } of configuration.value?.endpoints ?? []) {
    rows.set(url, [...(rows.get(url) ?? []), label])
  }
  return [...rows].map(([url, labels]) => ({ url, label: labels.join(' / ') }))
})
const errorMessage = computed(() => {
  const error = importResult.value.error
  if (!error) return ''
  return t(['unavailable', 'httpsRequired', 'invalidName', 'invalidModel'].includes(error)
    ? 'keys.magpieImport.' + error : 'keys.ccsImport.errors.' + error)
})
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
        <div class="keys-magpie-links">
          <a :href="MAGPIE_DOWNLOAD_URL" target="_blank" rel="noopener noreferrer">{{ t('keys.magpieImport.install') }} <ExportOutlined aria-hidden="true" /></a>
          <a :href="MAGPIE_IMPORT_DOCS_URL" target="_blank" rel="noopener noreferrer">{{ t('keys.magpieImport.docs') }} <ExportOutlined aria-hidden="true" /></a>
        </div>
      </div>
      <AntForm v-if="formats.length" layout="vertical" class="keys-form">
        <div class="keys-form-split">
          <AntFormItem :label="t('keys.ccsImport.name')"
            :validate-status="importResult.error === 'invalidName' ? 'warning' : undefined">
            <AntInput id="magpie-name" v-model:value="providerName" :maxlength="80" autocomplete="off" :aria-label="t('keys.ccsImport.name')" />
          </AntFormItem>
          <AntFormItem :label="t('keys.ccsImport.format')">
            <AntSelect id="magpie-format" :value="formats.length === 1 ? formats[0] : format" :options="formatOptions"
              :disabled="formats.length === 1" :aria-label="t('keys.ccsImport.format')" @update:value="format = $event as MagpieFormatSelection" />
          </AntFormItem>
        </div>
        <AntFormItem :validate-status="importResult.error === 'invalidModel' ? 'warning' : undefined">
          <template #label>
            <div class="keys-import-model-label">
              <label for="magpie-model">{{ t('keys.magpieImport.model') }}</label>
              <AntButton type="link" size="small" :disabled="!canRefreshModels" :loading="modelsState === 'loading'" :aria-label="t('keys.ccsImport.refreshModels')" data-test="refresh-models" @click="refreshModels">
                <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('keys.ccsImport.refreshModels') }}
              </AntButton>
            </div>
          </template>
          <AntSelect id="magpie-model" v-model:value="selectedModels" mode="tags" :options="modelOptions"
            :token-separators="[',']" :max-tag-count="3" :max-tag-text-length="24" option-filter-prop="label" allow-clear class="keys-model-input"
            :placeholder="t('keys.magpieImport.automaticModel')" :aria-label="t('keys.magpieImport.model')" />
          <p v-if="modelsState === 'error'" class="keys-form-hint" role="status">{{ t('keys.magpieImport.modelsFailed') }}</p>
        </AntFormItem>
        <dl v-if="endpointRows.length" class="keys-import-summary keys-magpie-endpoints">
          <div v-for="row in endpointRows" :key="row.url" class="keys-magpie-endpoint">
            <dt>{{ row.label }}</dt>
            <dd><code data-test="endpoint">{{ row.url }}</code></dd>
          </div>
        </dl>
      </AntForm>
      <AntAlert v-if="errorMessage" type="warning" show-icon :message="errorMessage" />
      <AntAlert v-if="launchState !== 'idle'" type="info" show-icon :data-test="launchState === 'confirm' ? 'opened' : 'magpie-fallback'"
        :message="t(launchState === 'confirm' ? 'keys.magpieImport.opened' : 'keys.magpieImport.fallback')">
        <template #description>
          <a :href="importResult.webUrl" target="_blank" rel="noopener noreferrer" class="keys-magpie-fallback-link" data-test="web-import">
            {{ t('keys.magpieImport.openWeb') }} <ExportOutlined aria-hidden="true" />
          </a>
        </template>
      </AntAlert>
    </div>
    <template #footer>
      <div class="keys-drawer-footer keys-magpie-footer">
        <AntButton v-if="!embedded" data-test="back" @click="emit('back')">{{ t('common.back') }}</AntButton>
        <AntButton :disabled="!importResult.url" :title="t('keys.ccsImport.linkHint')" data-test="copy" @click="copyImport">
          <template #icon><CheckOutlined v-if="copied" aria-hidden="true" /><CopyOutlined v-else aria-hidden="true" /></template>{{ t('keys.ccsImport.copyLink') }}
        </AntButton>
        <AntButton type="primary" :disabled="!importResult.url" data-test="import" @click="launchImport">
          <template #icon><ExportOutlined aria-hidden="true" /></template>
          {{ t(launchState === 'fallback' ? 'keys.magpieImport.retry' : 'keys.magpieImport.import') }}
        </AntButton>
      </div>
    </template>
  </KeySetupFrame>
</template>

<style scoped>
.keys-magpie-links, .keys-magpie-footer { display: flex; flex-wrap: wrap; gap: 8px 14px; }
.keys-magpie-endpoints { gap: 0; padding-block: 4px; }
.keys-magpie-endpoint { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); align-items: baseline; gap: 8px 12px; padding-block: 8px; }
.keys-magpie-endpoint + .keys-magpie-endpoint { border-block-start: 1px solid var(--ikun-line); }
.keys-magpie-endpoint dd { min-width: 0; margin: 0; }
.keys-magpie-fallback-link { display: inline-flex; align-items: center; gap: 6px; color: var(--ikun-accent); }
@media (max-width: 480px) {
  .keys-magpie-endpoint { grid-template-columns: minmax(0, 1fr); gap: 2px; }
}
</style>
