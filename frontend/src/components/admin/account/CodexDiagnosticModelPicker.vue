<template>
  <div>
    <AntInput v-model:value="query" type="search" allow-clear :placeholder="text('search')" :aria-label="text('search')" :disabled="disabled">
      <template #prefix><SearchOutlined /></template>
    </AntInput>
    <div class="flex min-h-12 items-center justify-between gap-3 py-1">
      <p class="text-xs text-gray-500 dark:text-dark-400">{{ text(query.trim() ? 'matchedCount' : 'modelCount', { count: matches.length }) }}</p>
      <AntButton type="link" size="small" :disabled="disabled || !modelValue.length" @click="emit('update:modelValue', [])">{{ text('clear') }}</AntButton>
    </div>
    <div class="overflow-hidden rounded-xl border border-gray-200 dark:border-dark-700" :aria-label="text('models')">
      <AntButton
        v-for="model in matches"
        :key="model"
        type="text" block class="model-choice"
        :aria-label="model"
        :aria-pressed="modelValue.includes(model)"
        :disabled="disabled"
        @click="toggle(model)"
      >
        <CheckOutlined :style="{ visibility: modelValue.includes(model) ? 'visible' : 'hidden' }" />
        <span class="min-w-0 flex-1 font-mono text-[13px] leading-6 text-gray-900 [overflow-wrap:anywhere] dark:text-dark-100">{{ model }}</span>
        <span v-if="modelValue.includes(model)" class="shrink-0 text-xs tabular-nums text-primary-700 dark:text-primary-300" :aria-label="text('order', { index: modelValue.indexOf(model) + 1 })">#{{ modelValue.indexOf(model) + 1 }}</span>
      </AntButton>
      <p v-if="!matches.length" class="px-4 py-8 text-center text-sm text-gray-500 dark:text-dark-400">{{ text('emptySearch') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { SearchOutlined, CheckOutlined } from '@ant-design/icons-vue'

const props = defineProps<{ models: string[]; modelValue: string[]; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [models: string[]] }>()
const { t } = useI18n()
const text = (key: string, values: Record<string, string | number> = {}) => t(`admin.accounts.codexDiagnosticDialog.${key}`, values)
const query = ref('')
const matches = computed(() => props.models.filter(model => model.toLowerCase().includes(query.value.trim().toLowerCase())))
function toggle(model: string) {
  if (props.disabled) return
  emit('update:modelValue', props.modelValue.includes(model)
    ? props.modelValue.filter(selected => selected !== model)
    : [...props.modelValue, model])
}
</script>

<style scoped>
.account-drawer .model-choice.ant-btn { justify-content: flex-start; text-align: left; padding: 8px; }
</style>
