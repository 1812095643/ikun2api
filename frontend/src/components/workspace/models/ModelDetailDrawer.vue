<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import { useClipboard } from '@/composables/useClipboard'
import type { ModelEntry } from '@/composables/workspace/useModelSquare'
import type { ModelPlazaCurrency } from '@/utils/modelPlazaPricing'
import { platformLabel } from '@/utils/platformColors'
import ModelOfferPricing from './ModelOfferPricing.vue'
import { modelGatewayProtocols } from './modelGatewayProtocols'

const props = defineProps<{ entry: ModelEntry | null; groupId?: number; currency: ModelPlazaCurrency; creditsPerCny?: number }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const selectedId = shallowRef<number>()
watch(() => [props.entry, props.groupId] as const, ([entry, groupId]) => {
  selectedId.value = entry?.offers.find(offer => offer.group.id === groupId)?.group.id ?? entry?.offers[0]?.group.id
}, { immediate: true })
const offer = computed(() => props.entry?.offers.find(item => item.group.id === selectedId.value) ?? props.entry?.offers[0])
const metadata = computed(() => offer.value?.model.metadata ?? props.entry?.offers.find(item => item.model.metadata)?.model.metadata)
const description = computed(() => locale.value.startsWith('zh')
  ? metadata.value?.description_zh || metadata.value?.description_en : metadata.value?.description_en || metadata.value?.description_zh)
const tags = computed(() => (locale.value.startsWith('zh')
  ? metadata.value?.tags_zh ?? metadata.value?.tags_en
  : metadata.value?.tags_en ?? metadata.value?.tags_zh) ?? [])
const isDeprecation = (tag: string) => ['已弃用', 'deprecated'].includes(tag.trim().toLowerCase())
const deprecated = computed(() => tags.value.some(isDeprecation))
const capabilities = computed(() => {
  const meta = metadata.value
  if (!meta) return []
  const labels = (meta.capabilities ?? []).map(key => t('modelPlaza.capabilities.' + key)).filter(label => !label.startsWith('modelPlaza.'))
  const aliases = new Set((meta.capabilities ?? []).flatMap(key => ({
    tools: ['工具', 'tool', 'tools', 'function calling'], reasoning: ['推理', 'reasoning'],
    vision: ['视觉', 'vision'], cache: ['缓存', 'cache', 'caching'],
  } as Record<string, string[]>)[key] ?? []))
  return [...new Set([...labels, ...tags.value.filter(tag => !isDeprecation(tag) && !aliases.has(tag.trim().toLowerCase()))])]
})
const endpoints = computed(() => offer.value ? modelGatewayProtocols(offer.value) : [])
const context = computed(() => metadata.value?.context_window || metadata.value?.catalog_context)
const formatTokens = (value: number) => new Intl.NumberFormat(locale.value).format(value) + ' tokens'
</script>

<template>
  <WorkspaceDialog :open="!!entry" :title="entry?.name || t('modelPlaza.workspace.details')" drawer @update:open="emit('close')">
    <div v-if="entry && offer" class="model-detail">
      <header class="identity">
        <div class="identity-marker"><ProviderIcon :provider="entry.platform" :size="21" /></div>
        <div class="min-w-0 flex-1">
          <div class="identity-provider">
            {{ metadata?.vendor || platformLabel(entry.platform) }}
            <span v-if="deprecated" class="feature-chip identity-lifecycle">{{ t('modelPlaza.workspace.deprecated') }}</span>
          </div>
          <p v-if="description" class="identity-description">{{ description }}</p>
        </div>
        <button type="button" class="ws-icon-btn copy-name" :aria-label="t('modelPlaza.table.copyModelId', { model: entry.name })"
          :title="t('modelPlaza.table.copyModelId', { model: entry.name })" @click="copyToClipboard(entry.name)">
          <Icon name="copy" size="sm" />
        </button>
      </header>

      <div class="offer-selector">
        <label v-if="entry.offers.length > 1" class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1">
          <span>{{ t('modelPlaza.filters.groupLabel') }}</span>
          <select v-model.number="selectedId" class="input !w-auto min-w-0 max-w-full flex-1 !py-1.5">
            <option v-for="item in entry.offers" :key="item.group.id" :value="item.group.id">{{ item.group.name }}</option>
          </select>
        </label>
        <span v-else class="break-words font-medium">{{ offer.group.name }}</span>
        <span class="billing-chip">{{ t('modelPlaza.billingSections.' + (entry.billingMode || 'token')) }}</span>
      </div>

      <section class="detail-section" aria-labelledby="model-detail-spec">
        <h3 id="model-detail-spec">{{ t('modelPlaza.workspace.specs') }}</h3>
        <dl class="spec-grid">
          <div>
            <dt>{{ t('modelPlaza.contextWindow') }}</dt>
            <dd>{{ context ? formatTokens(context) : '—' }}<span v-if="context && !metadata?.context_window" class="spec-note"> · {{ t('modelPlaza.workspace.catalogReference') }}</span></dd>
          </div>
          <div>
            <dt>{{ t('modelPlaza.maxOutput') }}</dt>
            <dd>{{ metadata?.max_output_tokens ? formatTokens(metadata.max_output_tokens) : '—' }}</dd>
          </div>
        </dl>
        <dl v-if="capabilities.length || metadata?.ultra_effort" class="features">
          <dt>{{ t('modelPlaza.workspace.features') }}</dt>
          <dd class="feature-list">
            <span v-for="capability in capabilities" :key="capability" class="feature-chip">{{ capability }}</span>
            <span v-if="metadata?.ultra_effort" class="feature-chip">{{ t('openaiServiceTiers.ultraWorkflow', { effort: metadata.ultra_effort }) }}</span>
          </dd>
        </dl>
      </section>

      <section class="detail-section" aria-labelledby="model-detail-protocols">
        <h3 id="model-detail-protocols">{{ t('modelPlaza.workspace.protocols') }}</h3>
        <ul v-if="endpoints.length" class="protocols-list">
          <li v-for="endpoint in endpoints" :key="endpoint.path">
            <span>{{ endpoint.label }}</span><code>POST {{ endpoint.path }}</code>
          </li>
        </ul>
        <p class="protocol-note">{{ t(endpoints.length ? 'modelPlaza.workspace.protocolHint' : 'modelPlaza.workspace.protocolUnknown') }}</p>
      </section>

      <section class="detail-section" aria-labelledby="model-detail-prices">
        <h3 id="model-detail-prices">{{ t('modelPlaza.workspace.prices') }}</h3>
        <ModelOfferPricing :key="offer.group.id" :offer="offer" :currency="currency" :credits-per-cny="creditsPerCny" />
      </section>
    </div>
  </WorkspaceDialog>
</template>

<style scoped>
.model-detail { padding-top: 3px; }
.identity { display: flex; align-items: flex-start; gap: 12px; }
.identity-marker { display: grid; width: 36px; height: 36px; place-items: center; flex-shrink: 0; border-radius: 9px; background: var(--ws-soft); }
.identity-provider { font-weight: 650; font-size: 14px; padding-top: 2px; }
.identity-lifecycle { display: inline-block; margin-inline-start: 5px; font-weight: 500; color: var(--ws-muted); }
.identity-description { margin-top: 4px; color: var(--ws-muted); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.copy-name { flex-shrink: 0; }
.offer-selector { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 12px; margin: 15px 0 0; padding: 9px 11px; border-radius: 8px; background: var(--ws-soft); font-size: 13px; }
.billing-chip { color: var(--ws-muted); font-size: 12px; white-space: nowrap; }
.detail-section { border-top: 1px solid var(--ws-line); margin-top: 18px; padding-top: 15px; }
.detail-section h3 { font-weight: 650; font-size: 14px; margin-bottom: 10px; }
.spec-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px 15px; }
.spec-grid dt, .features dt { color: var(--ws-muted); font-size: 12px; margin-bottom: 3px; }
.spec-grid dd { font: 13px/1.5 ui-monospace, monospace; }
.spec-note { color: var(--ws-muted); font: 11px/1.4 system-ui, sans-serif; }
.features { margin-top: 10px; }
.feature-list { display: flex; flex-wrap: wrap; gap: 5px; }
.feature-chip { background: var(--ws-soft); padding: 2px 6px; border-radius: 4px; font-size: 11px; }
.protocols-list li { display: flex; justify-content: space-between; gap: 4px 12px; flex-wrap: wrap; padding: 7px 0; font-size: 13px; }
.protocols-list li + li { border-top: 1px solid var(--ws-line); }
.protocols-list code { color: var(--ws-muted); font-size: 11px; overflow-wrap: anywhere; }
.protocol-note { margin-top: 5px; color: var(--ws-muted); font-size: 12px; }
</style>
