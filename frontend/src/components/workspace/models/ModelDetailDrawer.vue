<script setup lang="ts">
import { computed, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { isMiniMaxVideo, videoSizes } from '@/components/account/videoSettings'
import { useChatModels } from '@/composables/workspace/chat/useChatModels'
import InfiniteCanvasLink from '@/components/common/InfiniteCanvasLink.vue'
import { useRouter } from 'vue-router'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAuthStore } from '@/stores/auth'
import { useI18n } from 'vue-i18n'
import { CloseOutlined, CopyOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSelect from 'ant-design-vue/es/select'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { useClipboard } from '@/composables/useClipboard'
import type { ModelEntry } from '@/composables/workspace/useModelSquare'
import type { ModelPlazaCurrency } from '@/utils/modelPlazaPricing'
import { platformLabel } from '@/utils/platformColors'
import { plazaDisplayTags } from '@/utils/modelPlazaMetadata'
import ModelOfferPricing from './ModelOfferPricing.vue'
import { modelGatewayProtocols } from './modelGatewayProtocols'

const props = defineProps<{ entry: ModelEntry | null; groupId?: number; currency: ModelPlazaCurrency; creditsPerCny?: number }>()
const emit = defineEmits<{ close: []; chat: [groupId: number] }>()
const { t, locale } = useI18n()
const router = useRouter()
const { menuVisible } = useMenuVisibility()
const auth = useAuthStore()
const { copyToClipboard } = useClipboard()
const chatModels = useChatModels(() => !!props.entry)
const selectedId = shallowRef<number>()
const drawer = useTemplateRef<HTMLElement>('drawer')
const titleId = useId()
const groupSelectId = useId()
const offerOptions = computed(() => props.entry?.offers.map(({ group }) => ({
  value: group.id,
  label: group.name,
  platform: group.platform,
})) ?? [])
let drawerTrigger: HTMLElement | undefined
watch(() => !!props.entry, (open) => {
  if (open && document.activeElement instanceof HTMLElement) drawerTrigger = document.activeElement
})
function afterOpenChange(open: boolean) {
  if (open) drawer.value?.focus({ preventScroll: true })
  if (!open && !props.entry) {
    drawerTrigger?.focus({ preventScroll: true })
    drawerTrigger = undefined
  }
}
function containTab(event: KeyboardEvent) {
  const dialog = drawer.value
  if (!dialog) return
  const focusable = Array.from(dialog.querySelectorAll<HTMLElement>('button:not([disabled]), input:not([disabled]), summary'))
    .filter(element => element.getClientRects().length && element.getAttribute('tabindex') !== '-1')
  const first = focusable[0]
  const last = focusable.at(-1)
  const focused = document.activeElement
  if (event.shiftKey ? focused === first || focused === dialog : focused === last) {
    event.preventDefault()
    const target = event.shiftKey ? last : first
    target?.focus()
  }
}
watch(() => [props.entry, props.groupId] as const, ([entry, groupId]) => {
  selectedId.value = entry?.offers.find(offer => offer.group.id === groupId)?.group.id ?? entry?.offers[0]?.group.id
}, { immediate: true })
const offer = computed(() => props.entry?.offers.find(item => item.group.id === selectedId.value) ?? props.entry?.offers[0])
const metadata = computed(() => offer.value?.model.metadata ?? props.entry?.offers.find(item => item.model.metadata)?.model.metadata)
const description = computed(() => locale.value.startsWith('zh')
  ? metadata.value?.description_zh || metadata.value?.description_en : metadata.value?.description_en || metadata.value?.description_zh)
const tags = computed(() => plazaDisplayTags(metadata.value, locale.value))
const isDeprecation = (tag: string) => ['已弃用', 'deprecated'].includes(tag.trim().toLowerCase())
const deprecated = computed(() => tags.value.some(isDeprecation))
const capabilities = computed(() => {
  const meta = metadata.value
  if (!meta) return []
  const labels = (meta.capabilities ?? []).map(key => t('modelPlaza.capabilities.' + key)).filter(label => !label.startsWith('modelPlaza.'))
  return [...new Set([...labels, ...tags.value.filter(tag => !isDeprecation(tag))])]
})
const endpoints = computed(() => offer.value ? modelGatewayProtocols(offer.value) : [])
const context = computed(() => metadata.value?.context_window || metadata.value?.catalog_context)
const formatTokens = (value: number) => new Intl.NumberFormat(locale.value).format(value) + ' tokens'
</script>

<template>
  <AntDrawer :open="!!entry" width="min(41rem, 100vw)" :closable="false"
    :body-style="{ padding: 0, overflow: 'hidden' }" root-class-name="model-square-drawer" destroy-on-close
    @close="emit('close')" @after-open-change="afterOpenChange">
    <div v-if="entry && offer" ref="drawer" class="model-detail" role="dialog" aria-modal="true"
      :aria-labelledby="titleId" tabindex="-1" @keydown.tab="containTab">
      <header class="detail-header">
        <h2 :id="titleId">{{ entry.name }}</h2>
          <AntButton v-if="auth.isAdmin && !auth.isSimpleMode && menuVisible('/admin/channels/metadata')" type="link" size="small"
            class="metadata-link" @click="router.push({ path: '/admin/channels/metadata', query: { model: entry.name } })">
            {{ t('admin.channels.metadata.edit') }}
          </AntButton>
        <AntButton class="model-icon-button" type="text" :aria-label="t('common.close')" @click="emit('close')">
          <template #icon><CloseOutlined /></template>
        </AntButton>
      </header>
      <div class="detail-body">
        <header class="identity">
          <div class="identity-marker"><PlatformBrandIcon :platform="entry.platform" :size="21" /></div>
          <div class="min-w-0 flex-1">
            <div class="identity-provider">
              {{ metadata?.vendor || platformLabel(entry.platform) }}
              <span v-if="deprecated" class="feature-chip identity-lifecycle">{{ t('modelPlaza.workspace.deprecated') }}</span>
            </div>
            <div v-if="entry.billingMode==='video'" class="identity-description">
              <div v-if="isMiniMaxVideo(entry.name)">首尾帧 · 多模态参考 · {{ videoSizes(entry.name).join(' / ').toUpperCase() }} · {{ entry.name.toLowerCase()==='minimax-h3-max' ? 5 : 4 }}–15 秒</div>
              <div v-else-if="entry.name.startsWith('muse-video-2')">文生视频 · 多图参考 · 720p · 4–30 秒</div>
              <div v-else-if="entry.name.includes('seedance')">文生视频 · 图生视频 · 首尾帧</div>
              <div v-else-if="entry.name.startsWith('grok-imagine-video')">文生视频 · 图生视频 · 1–15 秒</div>
              <code>POST /v1/videos</code><pre class="whitespace-pre-wrap">{{JSON.stringify({model:entry.name,prompt:'海边日落',duration:8,resolution:isMiniMaxVideo(entry.name)?'768P':'720p'},null,2)}}</pre>
            </div>
            <p v-if="description" class="identity-description">{{ description }}</p>
          </div>
          <AntButton class="model-icon-button copy-name" :aria-label="t('modelPlaza.table.copyModelId', { model: entry.name })"
            :title="t('modelPlaza.table.copyModelId', { model: entry.name })" @click="copyToClipboard(entry.name)">
            <template #icon><CopyOutlined /></template>
          </AntButton>
        </header>

        <div class="offer-selector">
          <div v-if="entry.offers.length > 1" class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1">
            <label :for="groupSelectId">{{ t('modelPlaza.filters.groupLabel') }}</label>
            <AntSelect :id="groupSelectId" v-model:value="selectedId" class="offer-select" :options="offerOptions">
              <template #optionLabel>
                <span class="offer-platform" :title="offer.group.name">
                  <PlatformBrandIcon :platform="offer.group.platform" :size="15" />
                  <span>{{ offer.group.name }}</span>
                </span>
              </template>
              <template #option="option">
                <span class="offer-platform" :title="option.label">
                  <PlatformBrandIcon :platform="option.platform" :size="15" />
                  <span>{{ option.label }}</span>
                </span>
              </template>
            </AntSelect>
          </div>
          <span v-else class="break-words font-medium">{{ offer.group.name }}</span>
          <span class="billing-chip">{{ t('modelPlaza.billingSections.' + (entry.billingMode || 'token')) }}</span>
          <InfiniteCanvasLink v-if="entry.billingMode === 'image' || offer.model.image_token_pricing" />
          <AntButton v-else-if="chatModels.has(`${offer.group.id}:${entry.name}`)" size="small"
            @click="emit('chat', offer.group.id); router.push({path:'/chat',query:{model:entry.name,group:offer.group.id}})">{{ t('nav.tryChat') }}</AntButton>
            <AntButton v-if="menuVisible('/keys')" type="primary" size="small"
              @click="router.push({ path: '/keys', query: { setup: 'connect', group: String(offer.group.id), model: entry.name } })">
              {{ t('keys.startWithModel') }}
            </AntButton>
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
    </div>
  </AntDrawer>
</template>

<style scoped>
.model-detail { display: flex; flex-direction: column; height: 100%; color: var(--ws-text); outline: none; }
.detail-header { display: flex; flex-shrink: 0; align-items: center; justify-content: space-between; gap: 12px; padding: 14px 20px; border-bottom: 1px solid var(--ws-line); }
.detail-header h2 { min-width: 0; font-size: 16px; font-weight: 600; overflow-wrap: anywhere; }
.detail-header .metadata-link { flex: none; margin-inline-start: auto; font-size: 13px; border-color: transparent; box-shadow: none; }
.detail-body { min-height: 0; overflow: auto; overscroll-behavior: contain; padding: 18px 20px; }
.model-icon-button { display: inline-grid; place-items: center; flex-shrink: 0; }
.model-icon-button :deep(.anticon) { display: flex; }
.identity { display: flex; align-items: flex-start; gap: 12px; }
.identity-marker { display: grid; width: 36px; height: 36px; place-items: center; flex-shrink: 0; border-radius: 9px; background: var(--ws-soft); }
.identity-provider { font-weight: 650; font-size: 14px; padding-top: 2px; }
.identity-lifecycle { display: inline-block; margin-inline-start: 5px; font-weight: 500; color: var(--ws-muted); }
.identity-description { margin-top: 4px; color: var(--ws-muted); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.copy-name { width: 36px; height: 36px; }
.offer-selector { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 12px; margin: 15px 0 0; padding: 9px 11px; border-radius: 8px; background: var(--ws-soft); font-size: 13px; }
.offer-select { min-width: 100px; max-width: 100%; flex: 1; }
.offer-platform { display: flex; align-items: center; gap: 6px; min-width: 0; }
.offer-platform > span:last-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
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
