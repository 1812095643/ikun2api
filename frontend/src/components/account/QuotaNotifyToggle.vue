<script setup lang="ts">
import AntInput from 'ant-design-vue/es/input'
import AntSelect, { SelectOption as AntSelectOption } from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import { QUOTA_THRESHOLD_TYPE_FIXED, QUOTA_THRESHOLD_TYPE_PERCENTAGE, type QuotaThresholdType } from '@/constants/account'

defineProps<{
  enabled: boolean | null
  threshold: number | null
  thresholdType: QuotaThresholdType | null
}>()

const emit = defineEmits<{
  'update:enabled': [value: boolean | null]
  'update:threshold': [value: number | null]
  'update:thresholdType': [value: QuotaThresholdType | null]
}>()
</script>

<template>
  <div class="flex items-center gap-1.5">
    <AntSwitch :checked="!!enabled" @change="emit('update:enabled', !enabled)" />
    <template v-if="enabled">
      <AntInput :value="threshold ?? undefined"
        @input="emit('update:threshold', parseFloat(($event.target as HTMLInputElement).value) || null)"
        type="number"
        min="0"
        :max="thresholdType === QUOTA_THRESHOLD_TYPE_PERCENTAGE ? 100 : undefined"
        :step="thresholdType === QUOTA_THRESHOLD_TYPE_PERCENTAGE ? 1 : 0.01"
        class="flex-1 min-w-0" />
      <AntSelect :value="thresholdType || QUOTA_THRESHOLD_TYPE_FIXED"
        @change="emit('update:thresholdType', String($event) as QuotaThresholdType)" class="w-[4.5rem]">
        <AntSelectOption :value="QUOTA_THRESHOLD_TYPE_FIXED">$</AntSelectOption>
        <AntSelectOption :value="QUOTA_THRESHOLD_TYPE_PERCENTAGE">%</AntSelectOption>
      </AntSelect>
    </template>
  </div>
</template>
