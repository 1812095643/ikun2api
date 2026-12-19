<script setup lang="ts">
import { useId } from 'vue'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import { RadioButton as AntRadioButton, RadioGroup as AntRadioGroup } from 'ant-design-vue/es/radio'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import KeyGroupSelect from '@/components/keys/KeyGroupSelect.vue'
import type { TeamField } from './TeamActionDialog.vue'

defineProps<{ field: TeamField; modelValue?: string | number | boolean; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: string | number | boolean] }>()
const id = useId()
function updateChoice(value: unknown) {
  if (typeof value === 'number' || typeof value === 'string') emit('update:modelValue', value)
}
</script>

<template>
  <div class="team-form-field" :class="{ 'team-form-wide': field.wide || field.type === 'textarea' || field.type === 'checkbox' || field.type === 'choice' }">
    <div v-if="field.type === 'checkbox'" class="team-form-switch">
      <label :for="id" class="team-form-label">{{ field.label }}</label>
      <AntSwitch :id="id" :aria-label="field.label" :checked="!!modelValue" :disabled="disabled"
        @update:checked="emit('update:modelValue', $event)" />
    </div>
    <fieldset v-else-if="field.type === 'choice'" :disabled="disabled">
      <legend class="team-form-label">{{ field.label }}</legend>
      <AntRadioGroup :id="id" :value="modelValue" :disabled="disabled" button-style="solid"
        @update:value="updateChoice">
        <AntRadioButton v-for="choice in field.choices" :key="choice.value" :value="choice.value">{{ choice.label }}</AntRadioButton>
      </AntRadioGroup>
    </fieldset>
    <template v-else>
      <label :for="id" class="team-form-label" :class="{ 'is-required': field.required }">{{ field.label }}</label>
      <AntTextarea v-if="field.type === 'textarea'" :id="id" :value="String(modelValue ?? '')"
        :maxlength="field.maxLength" :placeholder="field.placeholder" :disabled="disabled" :rows="3"
        @update:value="emit('update:modelValue', $event)" />
      <AntSelect v-else-if="field.type === 'select'" :id="id"
        :value="typeof modelValue === 'boolean' ? undefined : modelValue" :disabled="disabled"
        :options="field.choices" :aria-required="field.required"
        @update:value="updateChoice" />
      <KeyGroupSelect v-else-if="field.type === 'group'" :id="id" :value="typeof modelValue === 'number' ? modelValue : null"
        :groups="field.groups ?? []" :current-group="field.currentGroup" :user-rates="{}"
        :disabled="disabled" :placeholder="field.placeholder" :aria-required="field.required" @change="emit('update:modelValue', $event)" />
      <AntInput v-else :id="id" :value="String(modelValue ?? '')" :type="field.type || 'text'"
        :maxlength="field.maxLength" :placeholder="field.placeholder" :disabled="disabled"
        :autocomplete="field.autocomplete || 'off'" :inputmode="field.inputMode" :pattern="field.pattern"
        :required="field.required" :min="field.min" :max="field.max" :step="field.step"
        :aria-describedby="field.hint ? id + '-hint' : undefined"
        @update:value="emit('update:modelValue', $event)">
        <template v-if="field.unit" #addonAfter>{{ field.unit }}</template>
      </AntInput>
      <small v-if="field.hint" :id="id + '-hint'" class="team-caption">{{ field.hint }}</small>
    </template>
  </div>
</template>
