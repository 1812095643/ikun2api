<script setup lang="ts">
import { computed } from 'vue'
import AntSelect from 'ant-design-vue/es/select'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'

const props = defineProps<{
  value: string
  platforms?: string[]
  placeholder?: string
  allowClear?: boolean
  custom?: boolean
}>()
const emit = defineEmits<{ 'update:value': [value: string] }>()
const options = computed(() => {
  const result = CONCRETE_PLATFORM_OPTIONS.map(({ value, label }) => value === 'anthropic'
    ? { value: 'claude', label: 'Claude' } : { value, label })
  for (const id of [...(props.platforms || []), props.value]) {
    if (id && id !== 'anthropic' && !result.some(option => option.value === id)) result.push({ value: id, label: id })
  }
  if (props.custom) result.push({ value: '__custom__', label: '自定义平台' })
  return result
})
function filter(input: string, option: { value: string; label: string }) {
  const alias = option.value === 'claude' ? 'anthropic' : option.value === 'openai' ? 'gpt codex' : ''
  return `${option.value} ${option.label} ${alias}`.toLowerCase().includes(input.toLowerCase())
}
</script>

<template>
  <AntSelect :value="value === 'anthropic' ? 'claude' : value || undefined" show-search :options="options" :filter-option="filter"
    :dropdown-match-select-width="false" :allow-clear="allowClear" :placeholder="placeholder || '请选择平台'"
    @update:value="emit('update:value', String($event || ''))">
    <template #option="{ value: id, label }">
      <span class="brand"><PlatformBrandIcon v-if="id !== '__custom__'" :platform="id === 'claude' ? 'anthropic' : id" :size="18" />{{ label }}</span>
    </template>
    <template #optionLabel="{ label }">
      <span class="brand"><PlatformBrandIcon v-if="value" :platform="value === 'claude' ? 'anthropic' : value" :size="17" />{{ label }}</span>
    </template>
  </AntSelect>
</template>

<style scoped>
.brand { display: inline-flex; align-items: center; gap: 7px; vertical-align: middle; }
</style>
