<script setup lang="ts">
import { useId } from 'vue'
import Toggle from '@/components/common/Toggle.vue'
import type { TeamField } from './TeamActionDialog.vue'

const props = defineProps<{ field: TeamField; modelValue?: string | number | boolean; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: string | number | boolean] }>()
const id = useId()
function update(event: Event) {
  const value = (event.target as HTMLInputElement).value
  emit('update:modelValue', props.field.type === 'number' && value !== '' ? Number(value) : value)
}
</script>

<template>
  <div :class="{ 'sm:col-span-2': field.wide || field.type === 'textarea' || field.type === 'checkbox' || field.type === 'choice' }">
    <div v-if="field.type === 'checkbox'" class="flex items-center justify-between gap-3 rounded-lg bg-gray-50 px-3 py-2.5 dark:bg-dark-800/80">
      <label :for="id" class="text-sm font-medium">{{ field.label }}</label>
      <Toggle :id="id" :aria-label="field.label" :model-value="!!modelValue" :disabled="disabled" @update:model-value="emit('update:modelValue', $event)" />
    </div>
    <fieldset v-else-if="field.type === 'choice'" :disabled="disabled">
      <legend class="mb-1.5 text-sm font-medium">{{ field.label }}</legend>
      <div class="grid grid-cols-2 gap-2">
        <label v-for="choice in field.choices" :key="choice.value" class="select-choice">
          <input type="radio" :name="id" :value="choice.value" :checked="String(modelValue) === String(choice.value)" @change="emit('update:modelValue', choice.value)" />
          <span>{{ choice.label }}</span>
        </label>
      </div>
    </fieldset>
    <template v-else>
      <label :for="id" class="mb-1.5 block text-sm font-medium text-gray-800 dark:text-dark-100">{{ field.label }}</label>
      <textarea v-if="field.type === 'textarea'" :id="id" :value="String(modelValue ?? '')" :maxlength="field.maxLength"
        :placeholder="field.placeholder" :required="field.required" :disabled="disabled" rows="3" class="input resize-y" @input="update" />
      <select v-else-if="field.type === 'select'" :id="id" :value="modelValue" :required="field.required" :disabled="disabled" class="input" @change="update">
        <option v-for="choice in field.choices" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
      </select>
      <div v-else class="relative">
        <input :id="id" :value="String(modelValue ?? '')" :type="field.type || 'text'" :min="field.min" :max="field.max"
          :step="field.step" :maxlength="field.maxLength" :placeholder="field.placeholder" :required="field.required" :disabled="disabled"
          :autocomplete="field.autocomplete || 'off'" :inputmode="field.inputMode" :pattern="field.pattern" class="input"
          :class="{ '!pr-14': field.unit }" @input="update" />
        <span v-if="field.unit" class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-gray-500 dark:text-dark-400">{{ field.unit }}</span>
      </div>
    </template>
  </div>
</template>

<style scoped>
.select-choice { display: flex; align-items: center; gap: .5rem; border: 1px solid; border-radius: .55rem; padding: .55rem .65rem; cursor: pointer; font-size: .875rem; }
.select-choice { @apply border-gray-200 text-gray-700 dark:border-dark-600 dark:text-dark-200; }
.select-choice:has(:checked) { @apply border-primary-500 bg-primary-50 text-primary-800 dark:bg-primary-900/20 dark:text-primary-300; }
.select-choice input { @apply h-3.5 w-3.5 accent-primary-600; }
</style>
