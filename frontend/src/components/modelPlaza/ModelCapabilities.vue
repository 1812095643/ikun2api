<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaModel } from '@/api/modelPlaza'
import { plazaCapabilityKeys, plazaDisplayTags } from '@/utils/modelPlazaMetadata'

const props = defineProps<{ metadata?: PlazaModel['metadata']; language?: 'zh' | 'en' }>()
const { t, locale } = useI18n()
const chinese = computed(() => (props.language ?? locale.value).startsWith('zh'))
const description = computed(() => chinese.value ? props.metadata?.description_zh || props.metadata?.description_en : props.metadata?.description_en || props.metadata?.description_zh)
const tags = computed(() => plazaDisplayTags(props.metadata, props.language ?? locale.value))
const capabilities = computed(() => (props.metadata?.capabilities ?? []).filter(value => plazaCapabilityKeys.includes(value)))
function tokens(value: number) {
  return new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 2 }).format(value)
}
</script>

<template>
  <div v-if="metadata" class="min-w-0 space-y-2 [overflow-wrap:anywhere]" data-testid="model-capabilities">
    <p v-if="metadata.vendor || description" class="capability-description text-xs leading-relaxed text-gray-600 dark:text-dark-300">
      <span v-if="metadata.vendor" class="capability-vendor font-medium text-gray-800 dark:text-dark-100">{{ metadata.vendor }}</span>
      <span v-if="metadata.vendor && description" aria-hidden="true"> · </span>{{ description }}
    </p>
    <div v-if="capabilities.length || tags.length" class="flex flex-wrap gap-1.5">
      <span v-for="capability in capabilities" :key="capability"
        class="capability-chip rounded bg-gray-100 px-1.5 py-0.5 text-[10px] text-gray-600 dark:bg-dark-700 dark:text-dark-300">
        {{ t('modelPlaza.capabilities.' + capability) }}
      </span>
      <span v-for="tag in tags" :key="'tag-'+tag" class="capability-chip capability-tag rounded bg-gray-50 px-1.5 py-0.5 text-[10px] text-gray-600 dark:bg-dark-800 dark:text-dark-300">
        {{ tag }}
      </span>
    </div>
    <div class="capability-specs flex flex-wrap gap-x-3 gap-y-1 text-[11px] text-gray-500 dark:text-dark-400">
      <span v-if="metadata.context_window" :title="metadata.context_window.toLocaleString() + ' tokens'">
        {{ t('modelPlaza.contextWindow') }} {{ tokens(metadata.context_window) }}
      </span>
      <span v-else-if="metadata.catalog_context" :title="t('modelPlaza.catalogSpec')">
        {{ t('modelPlaza.contextWindow') }} {{ tokens(metadata.catalog_context) }}
      </span>
      <span v-if="metadata.catalog_endpoints?.length" :title="t('modelPlaza.catalogSpec')">
        {{ t('modelPlaza.catalogEndpoints') }} {{ metadata.catalog_endpoints.join('、') }}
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
