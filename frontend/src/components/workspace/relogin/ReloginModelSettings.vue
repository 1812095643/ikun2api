<script setup lang="ts">
import { shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelWhitelistSelector from '@/components/account/ModelWhitelistSelector.vue'
import AntInput from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import { ArrowRightOutlined, DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import { getPresetMappingsByPlatform, type ModelMappingEntry } from '@/composables/useModelWhitelist'
import { createStableObjectKeyResolver } from '@/utils/stableObjectKey'

const props = defineProps<{ disabled: boolean }>()
const allowedModels = defineModel<string[]>('allowedModels', { required: true })
const modelMappings = defineModel<ModelMappingEntry[]>('modelMappings', { required: true })
const { t } = useI18n()
const mode = shallowRef<'whitelist' | 'mapping'>(
  modelMappings.value.length > 0 && allowedModels.value.length === 0 ? 'mapping' : 'whitelist'
)
const presets = getPresetMappingsByPlatform('openai')
const mappingKey = createStableObjectKeyResolver<ModelMappingEntry>('relogin-model-mapping')

function addMapping(from = '', to = '') {
  if (props.disabled || (from && modelMappings.value.some(mapping => mapping.from.trim() === from))) return
  modelMappings.value = [...modelMappings.value, { from, to }]
}

function updateMapping(index: number, field: 'from' | 'to', value: string) {
  modelMappings.value[index][field] = value
  modelMappings.value = [...modelMappings.value]
}

function removeMapping(index: number) {
  modelMappings.value = modelMappings.value.filter((_, row) => row !== index)
}
</script>

<template>
  <div>
    <label class="input-label">{{ t('admin.accounts.modelRestriction') }}</label>
    <div class="mb-3 flex gap-2" role="group" aria-label="模型限制方式">
      <AntButton :aria-pressed="mode === 'whitelist'" :disabled="disabled" @click="mode = 'whitelist'">{{ t('admin.accounts.modelWhitelist') }}</AntButton>
      <AntButton :aria-pressed="mode === 'mapping'" :disabled="disabled" @click="mode = 'mapping'">{{ t('admin.accounts.modelMapping') }}</AntButton>
    </div>
    <ModelWhitelistSelector
      v-if="mode === 'whitelist'"
      v-model="allowedModels"
      :model-mappings="modelMappings"
      platform="openai"
    />
    <p v-if="mode === 'whitelist' && allowedModels.length === 0 && modelMappings.length === 0" class="input-hint">
      {{ t('admin.accounts.supportsAllModels') }}
    </p>
    <div v-if="mode === 'mapping'">
      <div class="mb-3 space-y-2">
        <div v-for="(mapping, index) in modelMappings" :key="mappingKey(mapping)" class="flex min-w-0 items-center gap-2">
          <AntInput
            :value="mapping.from"
            class="min-w-0 flex-1"
            type="text"
            :aria-label="`来源模型 ${index + 1}`"
            :placeholder="t('admin.accounts.requestModel')"
            @update:value="updateMapping(index, 'from', $event)"
          />
          <ArrowRightOutlined class="vault-muted" />
          <AntInput
            :value="mapping.to"
            class="min-w-0 flex-1"
            type="text"
            :aria-label="`上游模型 ${index + 1}`"
            :placeholder="t('admin.accounts.actualModel')"
            @update:value="updateMapping(index, 'to', $event)"
          />
          <AntButton type="text" danger :disabled="disabled" :aria-label="`删除映射 ${index + 1}`" @click="removeMapping(index)">
            <template #icon><DeleteOutlined /></template>
          </AntButton>
        </div>
      </div>
      <AntButton type="dashed" block class="mb-3" :disabled="disabled" @click="addMapping()"><template #icon><PlusOutlined /></template>{{ t('admin.accounts.addMapping') }}</AntButton>
      <div class="flex flex-wrap gap-2">
        <AntButton v-for="preset in presets" :key="preset.label" size="small" :disabled="disabled" @click="addMapping(preset.from, preset.to)">
          <template #icon><PlusOutlined /></template>{{ preset.label }}
        </AntButton>
      </div>
    </div>
  </div>
</template>
