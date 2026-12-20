<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSelect from 'ant-design-vue/es/select'
import AntInputNumber from 'ant-design-vue/es/input-number'

const props = defineProps<{
  modelValue: number
  label: string
  allowForever?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: number] }>()
const { t } = useI18n()
const presets = [1, 3, 7, 14, 30, 60, 90, 180, 365]
const custom = ref(false)
const options = computed(() => [
  ...(props.allowForever ? [{ value: 0, label: t('admin.ops.systemLogs.retentionForever') }] : []),
  ...presets.map(days => ({ value: days, label: t('admin.ops.systemLogs.retentionDaysOption', { days }) })),
  { value: 'custom', label: t('admin.ops.systemLogs.retentionDaysCustom') }
])
const selection = computed(() => custom.value || !(presets.includes(props.modelValue) || (props.allowForever && props.modelValue === 0)) ? 'custom' : props.modelValue)

function select(value: unknown) {
  custom.value = value === 'custom'
  if (typeof value === 'number') emit('update:modelValue', value)
}
</script>

<template>
  <div class="space-y-2">
    <AntSelect :value="selection" :options="options" :aria-label="label" @update:value="select" />
    <AntInputNumber v-if="selection === 'custom'" :value="Number.isFinite(modelValue) ? modelValue : undefined"
      :min="1" :max="3650" :step="1" :controls="false" :aria-label="label + ': ' + t('admin.ops.systemLogs.retentionDaysCustom')"
      @update:value="emit('update:modelValue', $event == null ? NaN : Number($event))" />
  </div>
</template>
