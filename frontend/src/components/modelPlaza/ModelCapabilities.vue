<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaModel } from '@/api/modelPlaza'

const props = defineProps<{ metadata?: PlazaModel['metadata'] }>()
const { t } = useI18n()
const capabilities = computed(() => (props.metadata?.capabilities ?? []).filter(value =>
  ['vision', 'audio_input', 'audio_output', 'tools', 'reasoning', 'json', 'cache'].includes(value)))
function tokens(value: number) {
  return new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 2 }).format(value)
}
</script>

<template>
  <div v-if="metadata" class="space-y-2" data-testid="model-capabilities">
    <div v-if="capabilities.length" class="flex flex-wrap gap-1.5">
      <span v-for="capability in capabilities" :key="capability"
        class="rounded bg-gray-100 px-1.5 py-0.5 text-[10px] text-gray-600 dark:bg-dark-700 dark:text-dark-300">
        {{ t('modelPlaza.capabilities.' + capability) }}
      </span>
    </div>
    <div class="flex flex-wrap gap-x-3 gap-y-1 text-[11px] text-gray-500 dark:text-dark-400">
      <span v-if="metadata.context_window" :title="metadata.context_window.toLocaleString() + ' tokens'">
        {{ t('modelPlaza.contextWindow') }} {{ tokens(metadata.context_window) }}
      </span>
      <span v-if="metadata.max_output_tokens" :title="metadata.max_output_tokens.toLocaleString() + ' tokens'">
        {{ t('modelPlaza.maxOutput') }} {{ tokens(metadata.max_output_tokens) }}
      </span>
      <span v-if="metadata.ultra_effort" :title="t('openaiServiceTiers.ultraWorkflowHint', { effort: metadata.ultra_effort })">
        {{ t('openaiServiceTiers.ultraWorkflow', { effort: metadata.ultra_effort }) }}
      </span>
    </div>
  </div>
</template>
