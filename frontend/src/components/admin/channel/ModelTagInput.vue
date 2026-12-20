<template>
  <div class="model-tag-input">
    <AntInput
      :id="inputId"
      v-model:value="inputValue"
      type="text"
      :placeholder="placeholder || t('admin.channels.form.modelsPlaceholder')"
      :aria-describedby="hintId"
      @keydown="handleKeydown"
      @paste="handlePaste"
      @blur="addModel"
    />
    <div v-if="models.length" class="model-tag-list">
      <AntTag
        v-for="(model, idx) in models"
        :key="model"
        :class="getPlatformTagClass(props.platform || '')"
        closable
        @close.prevent="removeModel(idx)"
      >
        {{ model }}
      </AntTag>
    </div>
    <p :id="hintId" class="model-tag-hint">
      {{ hint ?? t('admin.channels.form.modelInputHint') }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntInput from 'ant-design-vue/es/input'
import AntTag from 'ant-design-vue/es/tag'
import { getPlatformTagClass } from './types'

const { t } = useI18n()

const props = defineProps<{
  models: string[]
  placeholder?: string
  platform?: string
  inputId?: string
  hint?: string
}>()

const emit = defineEmits<{
  'update:models': [models: string[]]
}>()

const inputValue = ref('')
const hintId = `model-tag-hint-${useId()}`

function addModel() {
  const val = inputValue.value.trim()
  if (!val) return
  if (!props.models.includes(val)) {
    emit('update:models', [...props.models, val])
  }
  inputValue.value = ''
}

function handleKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Enter' || (event.key === 'Tab' && inputValue.value.trim())) {
    event.preventDefault()
    addModel()
  } else if (event.key === 'Backspace' && !inputValue.value && props.models.length) {
    removeModel(props.models.length - 1)
  }
}

function removeModel(idx: number) {
  const newModels = [...props.models]
  newModels.splice(idx, 1)
  emit('update:models', newModels)
}

function handlePaste(e: ClipboardEvent) {
  e.preventDefault()
  const text = e.clipboardData?.getData('text') || ''
  const items = text.split(/[,\n;]+/).map(s => s.trim()).filter(Boolean)
  if (items.length === 0) return
  const unique = [...new Set([...props.models, ...items])]
  emit('update:models', unique)
  inputValue.value = ''
}
</script>

<style scoped>
.model-tag-input { display: grid; gap: 5px; min-width: 0; }
.model-tag-list { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
.model-tag-list :deep(.ant-tag) { margin: 0; max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
.model-tag-hint { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); margin: 0; }
</style>
