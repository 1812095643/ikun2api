<script setup lang="ts">
import { computed } from 'vue'
import AntSegmented from 'ant-design-vue/es/segmented'
import { validModelPlazaRechargeRatio, type ModelPlazaCurrency } from '@/utils/modelPlazaPricing'

const props = defineProps<{ modelValue: ModelPlazaCurrency; creditsPerCny?: number }>()
const emit = defineEmits<{ 'update:modelValue': [value: ModelPlazaCurrency] }>()
const canUseCny = computed(() => validModelPlazaRechargeRatio(props.creditsPerCny))
const options = computed(() => [
  { value: 'usd', label: '美元' },
  {
    value: 'cny',
    label: '人民币',
    disabled: !canUseCny.value,
    title: canUseCny.value ? `1 元 = ${props.creditsPerCny} 额度` : '管理员尚未设置充值比例',
  },
])

function selectCurrency(value: string | number) {
  if (value === 'usd' || (value === 'cny' && canUseCny.value)) emit('update:modelValue', value)
}
</script>

<template>
  <AntSegmented class="plaza-currency-toggle ikun-page-switcher" :value="modelValue" :options="options"
    role="group" aria-label="实付价格币种" @update:value="selectCurrency" />
</template>

<style scoped>
.plaza-currency-toggle { flex-shrink: 0; font-size: 12px; }
.plaza-currency-toggle :deep(.ant-segmented-item-label) { padding-inline: 10px; }
</style>
