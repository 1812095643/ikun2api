<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { getModelsByPlatform } from '@/composables/useModelWhitelist'
import { defaultUltrafastMultiplier, type OpenAIServiceTierDraft } from '@/utils/openaiServiceTiers'

const props = defineProps<{ modelValue: OpenAIServiceTierDraft; modelOptions?: string[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: OpenAIServiceTierDraft] }>()
const { t } = useI18n()
const options = computed(() => [...new Set([
  ...(props.modelOptions?.length ? props.modelOptions : getModelsByPlatform('openai')),
  ...props.modelValue.models.map(row => row.model).filter(Boolean)
])].sort().map(model => ({ value: model, label: model })))
function update(patch: Partial<OpenAIServiceTierDraft>) { emit('update:modelValue', { ...props.modelValue, ...patch }) }
function updateRow(index: number, field: 'model' | 'fast' | 'ultrafast', value: string) {
  update({ models: props.modelValue.models.map((row, i) => i === index ? { ...row, [field]: value } : row) })
}
const filterModel = (input: string, option?: { value?: unknown }) =>
  String(option?.value || '').toLowerCase().includes(input.trim().toLowerCase())
</script>

<template>
  <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-400" data-testid="openai-service-tier-settings">
    <h4 class="text-sm font-medium text-gray-900 dark:text-gray-100">{{ t('openaiServiceTiers.title') }}</h4>
    <div class="grid grid-cols-2 gap-3">
      <label class="flex items-center gap-2 text-sm"><AntCheckbox :checked="modelValue.fastEnabled" @change="update({ fastEnabled: ($event.target as HTMLInputElement).checked })" />{{ t('openaiServiceTiers.supportFast') }}</label>
      <label class="flex items-center gap-2 text-sm"><AntCheckbox :checked="modelValue.ultrafastEnabled" @change="update({ ultrafastEnabled: ($event.target as HTMLInputElement).checked })" />{{ t('openaiServiceTiers.supportUltrafast') }}</label>
      <label class="text-xs text-gray-500 dark:text-gray-400">{{ t('openaiServiceTiers.fastMultiplier') }}<AntInput type="number" min="0.0001" max="1000" step="0.0001" class="mt-1" :value="modelValue.fast" :placeholder="t('openaiServiceTiers.modelDefault')" @input="update({ fast: ($event.target as HTMLInputElement).value })" /></label>
      <label class="text-xs text-gray-500 dark:text-gray-400">{{ t('openaiServiceTiers.ultrafastMultiplier') }}<AntInput type="number" min="0.0001" max="1000" step="0.0001" class="mt-1" :value="modelValue.ultrafast" :placeholder="t('openaiServiceTiers.modelDefault')" @input="update({ ultrafast: ($event.target as HTMLInputElement).value })" /></label>
    </div>
    <div class="flex items-center justify-between gap-2">
      <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('openaiServiceTiers.modelOverrides') }}</span>
      <AntButton type="link" size="small" @click="update({ models: [...modelValue.models, { model: '', fast: '', ultrafast: '' }] })">{{ t('common.add') }}</AntButton>
    </div>
    <div v-if="modelValue.models.length" class="space-y-2">
      <div class="grid grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)_minmax(0,1fr)_1.5rem] gap-2 text-[11px] text-gray-500 dark:text-gray-400"><span>{{ t('openaiServiceTiers.model') }}</span><span>Fast ×</span><span>Ultrafast ×</span><span /></div>
      <div v-for="(row, index) in modelValue.models" :key="index" class="grid grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)_minmax(0,1fr)_1.5rem] items-center gap-2">
        <AntAutoComplete :value="row.model" :options="options" :filter-option="filterModel"
          :aria-label="t('openaiServiceTiers.model')" :placeholder="t('openaiServiceTiers.model')"
          @update:value="updateRow(index, 'model', String($event ?? ''))" class="w-full" />
        <AntInput :value="row.fast" type="number" min="0.0001" max="1000" step="0.0001" class="min-w-0" :aria-label="`${row.model} Fast`" :placeholder="modelValue.fast || t('openaiServiceTiers.modelDefault')" @input="updateRow(index, 'fast', ($event.target as HTMLInputElement).value)" />
        <AntInput :value="row.ultrafast" type="number" min="0.0001" max="1000" step="0.0001" class="min-w-0" :aria-label="`${row.model} Ultrafast`" :placeholder="modelValue.ultrafast || String(defaultUltrafastMultiplier(row.model) ?? t('openaiServiceTiers.modelDefault'))" @input="updateRow(index, 'ultrafast', ($event.target as HTMLInputElement).value)" />
        <AntButton type="text" size="small" danger :aria-label="t('common.delete')" @click="update({ models: modelValue.models.filter((_, i) => i !== index) })"><svg viewBox="0 0 20 20" fill="none" stroke="currentColor" class="h-4 w-4" aria-hidden="true"><path d="m6 6 8 8M6 14l8-8" stroke-width="1.5" stroke-linecap="round" /></svg></AntButton>
      </div>
    </div>
  </section>
</template>
