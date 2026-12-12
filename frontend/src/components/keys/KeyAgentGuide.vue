<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CopyOutlined, ExportOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import AntSelect from 'ant-design-vue/es/select'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSteps from 'ant-design-vue/es/steps'
import type { ApiKey } from '@/types'
import { fetchCcSwitchModels } from '@/api/ccswitch'
import { getKeyAgentGuides, type KeyGuideMethod } from '@/data/keyAgentGuides'
import {
  CC_SWITCH_FORMATS, getCcSwitchFormats, normalizeCcSwitchBaseUrl,
  resolveCcSwitchEndpoint, validCcSwitchModel, type CcSwitchApiFormat, type CcSwitchClientType,
} from '@/utils/ccswitchImport'
import { maskApiKey } from '@/utils/maskApiKey'
import { getKeyManualClients } from '@/utils/keyManualClients'
import { getMagpieFormats, MAGPIE_IMPORT_DOCS_URL } from '@/utils/magpieImport'
import { useClipboard } from '@/composables/useClipboard'
import KeySetupSteps from './KeySetupSteps.vue'
import UseKeyModal from './UseKeyModal.vue'

const props = defineProps<{ initialModel?: string; apiKey: ApiKey; baseUrl: string; allowImport?: boolean }>()
const emit = defineEmits<{ import: [client: CcSwitchClientType]; magpie: [] }>()
const selectedId = defineModel<string | null>('clientId', { default: null })
const preferredMethod = defineModel<KeyGuideMethod>('method', { default: 'manual' })
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const guides = computed(() => getKeyAgentGuides(locale.value))
const group = computed(() => props.apiKey.group ?? null)
const manualClients = computed(() => getKeyManualClients(group.value?.platform ?? null,
  group.value?.claude_code_only, group.value?.allow_messages_dispatch))
const clientGuides = computed(() => guides.value.filter(guide => !guide.manualClient || manualClients.value.includes(guide.manualClient)))
const profile = computed(() => clientGuides.value.find(guide => guide.id === selectedId.value)
  ?? clientGuides.value.find(guide => guide.manualClient && guide.manualClient === manualClients.value[0])
  ?? guides.value[0]!)
const guideOptions = computed(() => ['cli', 'editor', 'desktop', 'mobile'].map(category => ({
  label: t('keys.access.guide.categories.' + category),
  options: clientGuides.value.filter(guide => guide.category === category).map(guide => ({ value: guide.id, label: guide.name })),
})).filter(category => category.options.length))
const format = shallowRef<CcSwitchApiFormat>('openai_chat')
const formats = computed(() => getCcSwitchFormats(profile.value.importClient ?? 'opencode', props.apiKey.group ?? null)
  .filter(item => !profile.value.formats || profile.value.formats.includes(item)))
const formatOptions = computed(() => CC_SWITCH_FORMATS.filter(item => formats.value.includes(item.value)))
const available = computed(() => Boolean(props.apiKey.group) && formats.value.length > 0)
const canUseCcSwitch = computed(() => props.allowImport && profile.value.importClient && available.value)
const methodOptions = computed(() => [
  ...(profile.value.manualClient || !canUseCcSwitch.value
    ? [{ value: 'manual' as const, label: t('keys.access.guide.manualSetup') }] : []),
  ...(canUseCcSwitch.value
    ? [{ value: 'ccswitch' as const, label: 'CC Switch' }] : []),
  ...(props.allowImport && profile.value.magpieAgent && getMagpieFormats(group.value).length
    ? [{ value: 'magpie' as const, label: 'Magpie' }] : []),
])
const method = computed(() => methodOptions.value.find(option => option.value === preferredMethod.value)?.value
  ?? methodOptions.value[0]?.value ?? 'manual')
const introduction = computed(() => method.value === 'magpie'
  ? t('keys.access.guide.magpieDescription', { client: profile.value.magpieAgent }) : profile.value.description)
const docsUrl = computed(() => method.value === 'magpie' ? MAGPIE_IMPORT_DOCS_URL
  : method.value === 'ccswitch' && profile.value.manualClient ? 'https://github.com/farion1231/cc-switch' : profile.value.docs)
const model = shallowRef('')
const models = shallowRef<string[]>([])
const modelsState = shallowRef<'idle' | 'loading' | 'ready' | 'error'>('idle')
const refreshVersion = shallowRef(0)
const modelOptions = computed(() => models.value.map(value => ({ value, label: value })))
const filterModel = (input: string, option?: { value?: string | number }) =>
  String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())
const modelValid = computed(() => !model.value || validCcSwitchModel(model.value))
const showParameters = computed(() => method.value === 'manual' && !profile.value.manualClient && available.value)
const endpoint = computed(() => {
  try {
    const root = resolveCcSwitchEndpoint(props.baseUrl, 'claude', format.value, props.apiKey.group?.platform)
    return format.value === 'gemini_native' && profile.value.id !== 'chatbox' ? root + '/v1beta' : root
  } catch { return '' }
})
const protocolProvider = computed(() => ({
  anthropic: 'Anthropic', openai_chat: 'OpenAI Compatible', openai_responses: 'OpenAI Responses', gemini_native: 'Google Gemini',
})[format.value])
const fields = computed(() => [
  { id: 'provider', label: 'API Provider', value: protocolProvider.value, copy: false },
  { id: 'url', label: profile.value.id === 'cursor' ? 'Override OpenAI Base URL' : 'Base URL', value: endpoint.value, copy: Boolean(endpoint.value) },
  { id: 'key', label: profile.value.id === 'cursor' ? 'OpenAI API Key' : 'API Key', value: props.apiKey.key, copy: true },
])
const steps = computed(() => method.value === 'magpie' ? ['magpieInstall', 'magpieImport', 'magpieApply'].map(step => ({
  title: t('keys.access.guide.' + step, { client: profile.value.magpieAgent }),
})) : (profile.value.steps ?? []).map((title, index) => ({
  title: profile.value.importClient && method.value === 'manual' && index === 1 ? t('keys.access.guide.manualImportStep') : title,
})))

watch([() => profile.value.id, formats], () => {
  const preferred = props.apiKey.group?.platform === 'anthropic' ? 'anthropic'
    : ['gemini', 'antigravity'].includes(props.apiKey.group?.platform ?? '') ? 'gemini_native' : 'openai_chat'
  format.value = formats.value.includes(preferred) ? preferred : formats.value[0] ?? 'openai_chat'
}, { immediate: true })
watch([showParameters, () => props.apiKey.key, () => props.baseUrl, refreshVersion], async ([enabled], _, onCleanup) => {
  models.value = []
  model.value = ''
  modelsState.value = 'idle'
  if (!enabled) return
  const controller = new AbortController()
  let cancelled = false
  const timeout = setTimeout(() => controller.abort(), 15_000)
  onCleanup(() => { cancelled = true; controller.abort(); clearTimeout(timeout) })
  modelsState.value = 'loading'
  try {
    const platform = (props.apiKey.group_ids?.length ?? 0) > 1 ? undefined : props.apiKey.group?.platform
    const result = await fetchCcSwitchModels(props.baseUrl, props.apiKey.key, platform, controller.signal)
    if (controller.signal.aborted) return
    models.value = result
    const preferred = props.initialModel && result.includes(props.initialModel) ? props.initialModel : props.apiKey.group?.default_mapped_model
    model.value = preferred && result.includes(preferred) ? preferred : result[0] ?? ''
    modelsState.value = 'ready'
  } catch {
    if (!cancelled) modelsState.value = 'error'
  } finally {
    clearTimeout(timeout)
    if (!cancelled && controller.signal.aborted && modelsState.value === 'loading') modelsState.value = 'error'
  }
})

function copy(value: string) {
  void copyToClipboard(value, t('keys.copied'))
}

function copyRoot() {
  try { copy(normalizeCcSwitchBaseUrl(props.baseUrl)) } catch { /* 地址不可用时由参数区提示。 */ }
}
</script>

<template>
  <div class="keys-agent-guide">
    <AntForm layout="vertical" class="keys-form">
      <AntFormItem :label="t('keys.access.guide.client')">
        <AntSelect :value="profile.id" :options="guideOptions" show-search option-filter-prop="label"
          :aria-label="t('keys.access.guide.client')" popup-class-name="keys-overlay" data-test="guide-client"
          @update:value="selectedId = $event as string" />
      </AntFormItem>
    </AntForm>
    <AntSegmented v-if="methodOptions.length > 1" :value="method" :options="methodOptions" class="keys-agent-methods"
      :aria-label="t('keys.access.guide.method')" data-test="guide-method" @update:value="preferredMethod = $event as KeyGuideMethod" />
    <div v-if="method !== 'manual' || !profile.manualClient || profile.category === 'editor'" class="keys-agent-intro">
      <p>{{ introduction }}</p>
      <a v-if="docsUrl" :href="docsUrl" target="_blank" rel="noopener noreferrer">
        {{ t('keys.access.guide.officialDocs') }}<ExportOutlined aria-hidden="true" />
      </a>
    </div>
    <AntAlert v-if="apiKey.group?.bridge_required" type="warning" :message="t('keys.access.guide.bridgeRequired')" show-icon class="keys-agent-notice" />
    <UseKeyModal v-if="method === 'manual' && profile.manualClient" :key="profile.id" embedded show :client="profile.manualClient"
      :hide-steps="profile.category === 'editor'" :api-key="apiKey.key" :base-url="baseUrl"
      :platform="apiKey.group?.platform ?? null" :claude-code-only="apiKey.group?.claude_code_only ?? false"
      :allow-messages-dispatch="apiKey.group?.allow_messages_dispatch ?? false" />
    <template v-else>
      <AntAlert v-if="!available && method !== 'magpie'" type="info" :message="t('keys.access.guide.unavailable')" show-icon class="keys-agent-notice" />
      <KeySetupSteps v-if="method === 'ccswitch' && profile.manualClient" mode="one-click" app="CC Switch" />
      <AntSteps v-else-if="steps.length && (available || method === 'magpie')" class="keys-agent-steps"
        direction="vertical" size="small" :current="-1" :items="steps" />
      <AntButton v-if="method === 'magpie'" type="primary" data-test="guide-magpie-import" @click="emit('magpie')">
        <template #icon><ExportOutlined aria-hidden="true" /></template>{{ t('keys.access.guide.openMagpie') }}
      </AntButton>
      <AntButton v-else-if="method === 'ccswitch' && profile.importClient" type="primary" @click="emit('import', profile.importClient)">
        <template #icon><ExportOutlined aria-hidden="true" /></template>{{ t('keys.access.guide.openImport') }}
      </AntButton>
      <section v-if="showParameters" class="keys-agent-parameters">
        <h4>{{ profile.location || t('keys.access.guide.parameters') }}</h4>
        <AntForm layout="vertical" class="keys-form">
          <AntFormItem :label="t('keys.ccsImport.format')">
            <AntSelect v-model:value="format" :options="formatOptions" :disabled="formats.length === 1" :aria-label="t('keys.ccsImport.format')" data-test="guide-format" />
          </AntFormItem>
          <dl class="keys-agent-fields">
            <div v-for="field in fields" :key="field.id">
              <dt>{{ field.label }}</dt>
              <dd>
                <code>{{ field.id === 'key' ? maskApiKey(field.value) : field.value }}</code>
                <AntButton v-if="field.copy" type="text" size="small" :aria-label="t('keys.access.guide.copyField', { field: field.label })" @click="copy(field.value)">
                  <template #icon><CopyOutlined aria-hidden="true" /></template>
                </AntButton>
              </dd>
            </div>
          </dl>
          <p class="keys-form-hint">{{ t(format === 'gemini_native' ? 'keys.access.guide.geminiAddress' : format === 'anthropic' ? 'keys.access.guide.anthropicAddress' : 'keys.access.guide.openaiAddress') }}</p>
          <AntButton v-if="profile.id === 'ccswitch-apps'" type="link" size="small" @click="copyRoot">{{ t('keys.access.guide.copyRoot') }}</AntButton>
          <AntFormItem :validate-status="modelValid ? undefined : 'warning'">
            <template #label>
              <span class="keys-agent-model-label">
                <label for="guide-model">Model ID</label>
                <AntButton type="link" size="small" :loading="modelsState === 'loading'" :aria-label="t('keys.ccsImport.refreshModels')" @click="refreshVersion++">
                  <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('keys.ccsImport.refreshModels') }}
                </AntButton>
              </span>
            </template>
            <div class="keys-agent-model-field">
              <AntAutoComplete id="guide-model" v-model:value="model" :options="modelOptions" :filter-option="filterModel"
                :placeholder="t('keys.ccsImport.modelPlaceholder')" aria-label="Model ID" allow-clear />
              <AntButton :disabled="!model || !modelValid" :aria-label="t('keys.access.guide.copyField', { field: 'Model ID' })" @click="copy(model)">
                <template #icon><CopyOutlined aria-hidden="true" /></template>
              </AntButton>
            </div>
            <p v-if="!modelValid || modelsState === 'error'" class="keys-form-hint" role="status">
              {{ t(!modelValid ? 'keys.ccsImport.errors.invalidModel' : 'keys.ccsImport.modelsFailed') }}
            </p>
          </AntFormItem>
        </AntForm>
      </section>
      <ul v-if="method === 'manual' && profile.tips?.length" class="keys-agent-tips">
        <li v-for="tip in profile.tips" :key="tip">{{ tip }}</li>
      </ul>
    </template>
  </div>
</template>

<style scoped>
.keys-agent-guide { min-width: 0; }
.keys-agent-methods { max-width: 100%; margin-block-end: 8px; border: 1px solid var(--ikun-line); }
.keys-agent-intro { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 6px 12px; margin-block: 8px 14px; }
.keys-agent-intro p { margin: 0; color: var(--ikun-muted); line-height: 1.8; font-size: 13px; }
.keys-agent-intro a { display: inline-flex; align-items: center; gap: 5px; color: var(--ikun-accent); font-size: 12px; }
.keys-agent-notice { margin-block: 14px; }
.keys-agent-steps { margin-block: 16px; }
.keys-agent-steps :deep(.ant-steps-item-title) { color: var(--ikun-text) !important; font-size: 13px; font-weight: 400; white-space: normal; line-height: 1.8; }
.keys-agent-steps :deep(.ant-steps-item-content) { padding-block-end: 12px; min-height: 54px; }
.keys-agent-steps :deep(.ant-steps-item-icon) { border-color: var(--ikun-line); background: var(--ikun-nav-hover); }
.keys-agent-steps :deep(.ant-steps-item-tail::after) { background: var(--ikun-line) !important; }
.keys-agent-parameters { margin-block-start: 18px; padding-block-start: 16px; border-block-start: 1px solid var(--ikun-line); }
.keys-agent-parameters h4 { margin: 0 0 16px; color: var(--ikun-text); font-size: 13px; font-weight: 500; overflow-wrap: anywhere; }
.keys-agent-fields { margin: 0; border: 1px solid var(--ikun-line); border-radius: 6px; overflow: hidden; }
.keys-agent-fields > div { padding: 10px 12px; }
.keys-agent-fields > div + div { border-block-start: 1px solid var(--ikun-line); }
.keys-agent-fields dt { margin-block-end: 4px; color: var(--ikun-muted); font-size: 12px; }
.keys-agent-fields dd { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin: 0; font-size: 13px; }
.keys-agent-fields code { min-width: 0; color: var(--ikun-text); overflow-wrap: anywhere; }
.keys-agent-fields .ant-btn { flex: none; }
.keys-agent-model-label { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; }
.keys-agent-model-label .ant-btn { padding-inline: 0; font-size: 12px; }
.keys-agent-model-field { display: flex; gap: 8px; }
.keys-agent-model-field > :first-child { flex: 1; min-width: 0; }
.keys-agent-guide :deep(.ant-form-item:has(.keys-agent-model-label) .ant-form-item-label > label) { width: 100%; }
.keys-agent-tips { margin: 16px 0 0; padding: 12px 12px 12px 28px; border: 1px solid var(--ikun-line); border-radius: 6px; background: var(--ikun-nav-hover); color: var(--ikun-muted); font-size: 12px; line-height: 1.8; }
</style>
