<script setup lang="ts" generic="Value extends string | number | boolean | null | undefined">
import { computed, ref } from 'vue'
import AntSelect from 'ant-design-vue/es/select'
import { useI18n } from 'vue-i18n'
import type { SelectOption } from '@/components/common/Select.vue'

type FilterValue = SelectOption['value']
const props = defineProps<{
  options: readonly SelectOption[]
  searchable?: boolean
  creatable?: boolean
  label: string
  placeholder?: string
}>()
const value = defineModel<Value>({ required: true })
const emit = defineEmits<{ change: [] }>()
const { t } = useI18n()
const query = ref('')
const selected = computed(() => {
  if (props.options.some(option => option.value === value.value)) return JSON.stringify(value.value)
  if (value.value == null && props.options.some(option => option.value === null)) return 'null'
  return value.value == null || value.value === '' ? undefined : JSON.stringify(value.value)
})
const choices = computed(() => {
  const options = props.options.map(option => ({ ...option, value: JSON.stringify(option.value) }))
  const keyword = query.value.trim()
  if (selected.value !== undefined && !options.some(option => option.value === selected.value)) {
    options.push({ value: JSON.stringify(value.value), label: String(value.value) })
  }
  if (props.creatable && keyword && !options.some(option => option.value === JSON.stringify(keyword))) {
    options.unshift({ value: JSON.stringify(keyword), label: `${t('common.search')} “${keyword}”` })
  }
  return options
})

function select(next: unknown) {
  if (typeof next !== 'string' && next !== undefined) return
  value.value = (next === undefined ? null : JSON.parse(next) as FilterValue) as Value
  query.value = ''
  emit('change')
}
</script>

<template>
  <AntSelect
    :value="selected"
    :options="choices"
    :aria-label="label"
    :placeholder="placeholder"
    :show-search="searchable || creatable"
    :allow-clear="creatable"
    option-filter-prop="label"
    @search="props.creatable && (query = $event)"
    @change="select"
  />
</template>
