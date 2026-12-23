<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckOutlined, DeleteOutlined, UndoOutlined } from '@ant-design/icons-vue'
import AntModal from 'ant-design-vue/es/modal'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import ModelCatalogPriceFields from './ModelCatalogPriceFields.vue'
import { displayPrices, priceUnit, storedPrices } from './catalogPrices'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import ModelCapabilities from '@/components/modelPlaza/ModelCapabilities.vue'
import { priceFields, saveCatalogPrice, resetModelMetadata, saveModelMetadata, type ModelMetadataItem, type PlazaMetadata } from '@/api/admin/modelMetadata'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { plazaCapabilityKeys } from '@/utils/modelPlazaMetadata'

const props = defineProps<{
  items: ModelMetadataItem[]
  vendors: string[]
  row?: ModelMetadataItem
  copy?: boolean
  name?: string
  template?: PlazaMetadata
}>()
const emit = defineEmits<{ close: []; edit: [row: ModelMetadataItem]; fill: [row: ModelMetadataItem, template: PlazaMetadata]; saved: [name?: string] }>()
const { t, locale } = useI18n()
const label = (key: string) => t('admin.channels.metadata.' + key)
const app = useAppStore()
const busy = ref(false)
const error = ref('')
const editing = props.copy ? undefined : props.row
const title = computed(() => label(props.copy ? 'copy' : !editing ? 'create' : editing.source === 'missing' ? 'complete' : 'edit'))
const language = ref<'zh' | 'en'>(locale.value.startsWith('zh') ? 'zh' : 'en')
const languages = [{ value: 'zh', label: '中文' }, { value: 'en', label: 'English' }]
const source = props.row?.metadata
const modelName = ref(editing?.name ?? props.name ?? '')
const form = reactive({
  vendor: source?.vendor ?? '',
  description_zh: source?.description_zh ?? '',
  description_en: source?.description_en ?? '',
  tags_zh: [...source?.tags_zh ?? []],
  tags_en: [...source?.tags_en ?? []],
  context_window: source?.context_window || source?.catalog_context || undefined,
  max_output_tokens: source?.max_output_tokens || undefined,
  capabilities: [...source?.capabilities ?? []],
  catalog_endpoints: [...source?.catalog_endpoints ?? []],
})
const key = computed(() => modelName.value.trim().toLowerCase())
const duplicate = computed(() => !editing && key.value ? props.items.find(item => item.name.toLowerCase() === key.value) : undefined)
const vendorOptions = computed(() => props.vendors.filter(name => name.toLowerCase().includes(form.vendor?.toLowerCase() ?? '')).map(value => ({ value })))
const capabilities = computed(() => plazaCapabilityKeys
  .map(value => ({ value, label: t('modelPlaza.capabilities.' + value) })))
const protocols = ['openai', 'openai-response', 'openai-images', 'anthropic', 'gemini'].map(value => ({ value }))
const preview = computed(() => ({
  ...form,
  tags_zh: form.tags_zh.length ? form.tags_zh : undefined,
  tags_en: form.tags_en.length ? form.tags_en : undefined,
  ultra_effort: editing?.metadata?.ultra_effort,
}))
const hasDetails = computed(() => !!(form.vendor || form.description_en || form.description_zh || form.tags_en.length
  || form.tags_zh.length || form.context_window || form.max_output_tokens || form.capabilities.length || form.catalog_endpoints.length))
const initial = JSON.stringify(form)
// 复制到已接入但待补录的 ID 时，以该 ID 已识别的规格为准，避免沿用旧版本的限制。
if (props.template) {
  const data = props.template
  form.vendor ||= data.vendor || ''
  form.description_zh ||= data.description_zh || ''
  form.description_en ||= data.description_en || ''
  if (!form.tags_zh.length) form.tags_zh = [...data.tags_zh ?? []]
  if (!form.tags_en.length) form.tags_en = [...data.tags_en ?? []]
  if (!form.catalog_endpoints.length) form.catalog_endpoints = [...data.catalog_endpoints ?? []]
  if (!form.capabilities.length) form.capabilities = [...data.capabilities]
  form.context_window ||= data.context_window
  form.max_output_tokens ||= data.max_output_tokens
}
const stepUp = useStepUp()
const current = editing?.pricing
const values = ref(displayPrices(props.row?.pricing.prices))
const provider = ref(props.row?.pricing.provider || '')
const mode = ref(props.row?.pricing.mode || 'chat')
const pin = ref(false)
const reviewing = ref(false)
const restoring = ref(false)
const detailsChanged = computed(() => hasDetails.value && (!editing || JSON.stringify(form) !== initial))
const before = displayPrices(current?.prices)
const after = computed(() => restoring.value ? displayPrices(current?.base) : values.value)
const priceChanged = computed(() => pin.value || priceFields.some(k => (values.value[k] ?? undefined) !== before[k])
  || (!!current?.base_hash || !!current?.revision) && (mode.value !== (current?.mode || 'chat') || provider.value !== (current?.provider || '')))
const unchanged = computed(() => !detailsChanged.value && !priceChanged.value)
const changes = computed(() => priceFields.filter(k => before[k] != null || after.value[k] != null)
  .map(k => ({ key: k, old: before[k], next: after.value[k], unit: priceUnit(k) })))
const saveMode = computed(() => values.value.image_price && values.value.input_price == null ? 'image_generation' : mode.value)
const saveProvider = computed(() => provider.value.trim() || form.vendor?.trim().toLowerCase() || 'custom')

function reviewRestore() {
  restoring.value = true
  reviewing.value = true
}

function saveDone() {
  emit('saved', editing ? undefined : modelName.value.trim())
}

async function confirmPrice() {
  if (busy.value || !reviewing.value) return
  const reset = restoring.value
  const change = {
    name: modelName.value.trim(), revision: current?.revision, base_hash: current?.base_hash,
    reset, provider: saveProvider.value, mode: saveMode.value,
    prices: reset ? undefined : storedPrices(values.value, current?.prices),
    metadata: !reset && detailsChanged.value ? JSON.parse(JSON.stringify(form)) : undefined,
    metadata_revision: editing?.revision,
  }
  busy.value = true
  error.value = ''
  reviewing.value = false
  try {
    await stepUp.run(() => saveCatalogPrice(change))
    app.showSuccess(label(reset ? 'priceRestored' : 'priceSaved'))
    saveDone()
  } catch (err) {
    if (!isStepUpCancelled(err)) error.value = extractApiErrorMessage(err, label('saveError'))
  } finally {
    busy.value = false
  }
}

async function submit() {
  if (busy.value || duplicate.value || unchanged.value) return
  if (!key.value) {
    error.value = label('required')
    return
  }
  if ([form.context_window, form.max_output_tokens].some(n => n != null && (!Number.isInteger(n) || n < 1 || n > 1e9))) {
    error.value = label('invalidLimit')
    return
  }
  error.value = ''
  if (priceChanged.value) {
    const v = values.value
    if ((v.input_price == null || v.output_price == null) && !(v.image_price && v.input_price == null && v.output_price == null)) {
      error.value = label('priceRequired')
      return
    }
    if (v.fast_multiplier != null && priceFields.some(k => k.startsWith('priority_') && v[k] != null)) {
      error.value = label('fastHint')
      return
    }
    restoring.value = false
    reviewing.value = true
    return
  }
  busy.value = true
  try {
    await saveModelMetadata(modelName.value.trim(), form, editing?.revision)
    app.showSuccess(label('saved'))
    saveDone()
  } catch (err) {
    error.value = extractApiErrorMessage(err, label('saveError'))
  } finally {
    busy.value = false
  }
}

async function reset() {
  if (busy.value || !editing?.revision) return
  error.value = ''
  busy.value = true
  try {
    await resetModelMetadata(editing.name, editing.revision)
    app.showSuccess(label(editing.has_default ? 'resetDone' : 'removed'))
    emit('saved')
  } catch (err) {
    error.value = extractApiErrorMessage(err, label('saveError'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BusinessDrawer :open="true" :title="title" :busy="busy" :width="704" @close="emit('close')">
    <form id="metadata-form" class="metadata-editor" novalidate @submit.prevent="submit">
      <div class="fields">
        <label class="channel-field">
          <span>{{ label('model') }} ID <span class="channel-required">*</span></span>
          <AntInput v-model:value="modelName" :readonly="!!editing" :maxlength="256" :placeholder="label('nameHint')" required />
        </label>
        <label class="channel-field">
          <span>{{ label('vendor') }}</span>
          <AntAutoComplete v-model:value="form.vendor" :options="vendorOptions" :placeholder="label('vendorHint')" :aria-label="label('vendor')" />
        </label>
      </div>
      <AntAlert v-if="duplicate" type="warning" show-icon :message="label('duplicate')">
        <template #action>
          <AntButton v-if="hasDetails && ['missing','automatic'].includes(duplicate.source)" size="small"
            @click="emit('fill', duplicate, form)">{{ label('fillMissing') }}</AntButton>
          <AntButton v-else size="small" @click="emit('edit', duplicate)">{{ label('goEdit') }}</AntButton>
        </template>
      </AntAlert>
      <ModelCatalogPriceFields v-model:values="values" v-model:provider="provider" v-model:mode="mode" v-model:pin="pin"
        :current="current" :busy="busy" :changed="priceChanged" @restore="reviewRestore" />
      <p v-if="template" class="channel-hint">{{ label('filled') }}</p>
      <div class="fields">
        <label v-for="field in (['context_window', 'max_output_tokens'] as const)" :key="field" class="channel-field">
          <span>{{ t(field === 'context_window' ? 'modelPlaza.contextWindow' : 'modelPlaza.maxOutput') }} <small>tokens</small></span>
          <AntInputNumber v-model:value="form[field]" :controls="false" :placeholder="label('unspecified')" />
        </label>
      </div>
      <div class="channel-field">
        <span>{{ label('capabilities') }}</span>
        <AntSelect v-model:value="form.capabilities" mode="multiple" :options="capabilities" :placeholder="label('capabilities')"
          :aria-label="label('capabilities')" option-filter-prop="label" allow-clear />
      </div>
      <div class="channel-field">
        <span>{{ t('modelPlaza.catalogEndpoints') }}</span>
        <AntSelect v-model:value="form.catalog_endpoints" mode="tags" :options="protocols" :token-separators="[',', '，']"
          :placeholder="label('protocolHint')" :aria-label="t('modelPlaza.catalogEndpoints')" allow-clear />
      </div>
      <div class="language-row">
        <span>{{ label('description') }}</span>
        <AntSegmented v-model:value="language" size="small" :options="languages" />
      </div>
      <AntTextarea :key="language" v-model:value="form[language === 'zh' ? 'description_zh' : 'description_en']"
        :auto-size="{ minRows: 2, maxRows: 5 }" :maxlength="2000" :placeholder="label('descriptionHint')" :aria-label="label('description')" />
      <div class="channel-field">
        <span>{{ label('tags') }}</span>
        <AntSelect :key="language" v-model:value="form[language === 'zh' ? 'tags_zh' : 'tags_en']" mode="tags"
          :token-separators="[',', '，']" :placeholder="label('tagsHint')" :aria-label="label('tags')" allow-clear />
      </div>
      <section class="preview">
        <header>
          <ModelIcon v-if="key" :model="modelName" size="24px" />
          <strong>{{ modelName || label('model') }}</strong>
          <small>{{ label('preview') }}</small>
        </header>
        <ModelCapabilities v-if="hasDetails" :metadata="preview" :language="language" />
        <p v-else>{{ label('previewHint') }}</p>
      </section>
      <div class="notes">
        <p v-if="editing?.groups.length">{{ label('linkedHint') }} · {{ editing.groups.join('、') }}</p>
        <p v-else>{{ label('notPublished') }}</p>
        <p>{{ label('scope') }}</p>
      </div>
    </form>
    <template #footer>
      <AntAlert v-if="error" class="channel-form-error" type="error" show-icon :message="error" />
      <AntPopconfirm v-if="editing?.revision && !priceChanged" :title="label(editing.has_default ? 'resetConfirm' : 'removeConfirm')"
        :ok-text="t('common.confirm')" :cancel-text="t('common.cancel')" @confirm="reset">
        <AntButton class="editor-button reset-button" type="text" :danger="!editing.has_default" :disabled="busy">
          <template #icon><UndoOutlined v-if="editing.has_default" /><DeleteOutlined v-else /></template>
          {{ label(editing.has_default ? 'reset' : 'remove') }}
        </AntButton>
      </AntPopconfirm>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton class="editor-button" type="primary" form="metadata-form" html-type="submit" :loading="busy"
        :disabled="!key || !!duplicate || unchanged">
        <template #icon><CheckOutlined /></template>{{ t('common.save') }}
      </AntButton>
    </template>
  </BusinessDrawer>
  <AntModal v-model:open="reviewing" :title="label(restoring ? 'confirmRestore' : 'confirmPrice')" :width="540"
    :ok-text="label('applyPrice')" :cancel-text="t('common.cancel')" :confirm-loading="busy" @ok="confirmPrice">
    <div class="review">
      <strong>{{ modelName }}</strong>
      <span>{{ t('admin.channels.metadata.groups', { count: editing?.groups.length || 0 }) }}</span>
      <p v-if="!restoring">{{ saveProvider }} · {{ saveMode }}</p>
      <table>
        <thead><tr><th>{{ label('defaultPrice') }}</th><th>{{ label('before') }}</th><th>{{ label('after') }}</th></tr></thead>
        <tbody>
          <tr v-for="line in changes" :key="line.key" :class="{ changed: line.old !== line.next }">
            <td>{{ label(line.key) }} <small>{{ line.unit }}</small></td>
            <td>{{ line.old ?? '—' }}</td><td>{{ line.next ?? '—' }}</td>
          </tr>
        </tbody>
      </table>
      <AntAlert show-icon type="warning" :message="label(restoring ? (current?.base_hash ? 'restoreHint' : 'removePriceHint') : 'impact')" />
    </div>
  </AntModal>
  <TotpStepUpDialog :controller="stepUp" />
</template>

<style scoped>
.review { font-size: 13px; overflow-wrap: anywhere; }
.review > span, .review small, .review p { color: var(--ikun-muted); font-size: 12px; }
.review > span { margin-inline-start: 12px; }
.review table { margin-block: 12px; width: 100%; font-variant-numeric: tabular-nums; }
.review th, .review td { text-align: end; padding: 5px 6px; border-bottom: 1px solid var(--ikun-card-border); }
.review th:first-child, .review td:first-child { text-align: start; }
.review .changed td:last-child { color: var(--ikun-accent); font-weight: 600; }

.metadata-editor, .fields, .preview { display: grid; min-width: 0; gap: 14px; }
.metadata-editor { color: var(--ikun-text); font-size: var(--ikun-text-sm, 13px); }
.fields { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.channel-field :deep(.ant-input-number) { width: 100%; }
.metadata-editor :deep(.ant-select-selection-item) { max-width: 100%; }
.language-row, .preview header, .editor-button, .editor-button :deep(.anticon) { display: flex; align-items: center; }
.language-row { justify-content: space-between; gap: 10px; margin-bottom: -8px; }
.preview { border: 1px solid var(--ikun-card-border); background: color-mix(in srgb, var(--ikun-accent) 3%, var(--ikun-panel)); padding: 14px; border-radius: 10px; gap: 10px; overflow-wrap: anywhere; }
.preview header { gap: 9px; }
.preview header small { margin-inline-start: auto; flex-shrink: 0; color: var(--ikun-accent); }
.preview strong { font-size: 14px; font-weight: 600; }
.metadata-editor small, .metadata-editor p { color: var(--ikun-muted); font-size: 12px; }
.notes { line-height: 1.7; overflow-wrap: anywhere; }
.editor-button { justify-content: center; gap: 5px; }
.editor-button :deep(.anticon + span) { margin: 0; }
.reset-button { margin-inline-end: auto; box-shadow: none; border-color: transparent; }
@media (max-width: 560px) {
  .metadata-editor > .fields:first-child { grid-template-columns: minmax(0, 1fr); }
  .metadata-editor, .fields { gap: 11px; }
}
</style>
