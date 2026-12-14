<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRightOutlined, CheckOutlined, CopyOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import openAiSymbol from '@/assets/icons/providers/openai-symbol.svg'
import ModelCapabilities from '@/components/modelPlaza/ModelCapabilities.vue'
import { modelPrice, modelOfficialPrice, mediaPriceRows, type ModelEntry } from '@/composables/workspace/useModelSquare'
import { modelPlazaBillingUnit, modelPlazaImageLevelLabel, modelPlazaUnitLevelKey, type ModelPlazaCurrency, type ModelPlazaTokenPriceKey } from '@/utils/modelPlazaPricing'
import { platformLabel } from '@/utils/platformColors'
const props = defineProps<{ entry: ModelEntry; currency?: ModelPlazaCurrency; creditsPerCny?: number }>()
const emit = defineEmits<{ detail: [] }>()
const copied = ref(false), copyError = ref(false)
const isOpenAi = computed(() => props.entry.platform === 'openai' || props.entry.platform === 'openai_bps')
const { t } = useI18n()
const metadata = computed(() => props.entry.offers.find(offer => offer.model.metadata)?.model.metadata)
const rules = computed(() => [...new Set(props.entry.offers.flatMap(({ group, model }) => [
  ...(group.long_context_pricing_enabled && (model.pricing?.intervals?.length ?? 0) > 1 ? [t('modelPlaza.contextTiers')] : []),
  ...(model.time_pricing?.periods.length ? [t(model.time_pricing.weekdays_only ? 'modelPlaza.weekdayPricing' : 'modelPlaza.timePricing')] : []),
  ...(group.peak_rate_enabled ? [t('modelPlaza.peakPricing')] : [])
]))])
const hasTokenOffers = computed(() => !props.entry.offers.length || props.entry.offers.some(
  offer => (offer.model.pricing?.billing_mode || 'token') === 'token'
))
const mediaRows = computed(() => mediaPriceRows(props.entry, props.currency, props.creditsPerCny).map(row => ({
  ...row,
  tiers: row.tiers.map(tier => ({ ...tier, label: modelPlazaImageLevelLabel(tier.level, t), key: modelPlazaUnitLevelKey(tier.level) })),
  suffix: t('modelPlaza.table.' + modelPlazaBillingUnit(row.mode).suffix)
})))
const priceFields: { label: string; key: ModelPlazaTokenPriceKey }[] = [
  { label: '输入', key: 'input_price' },
  { label: '输出', key: 'output_price' },
  { label: '缓存读取', key: 'cache_read_price' },
  { label: '缓存创建', key: 'cache_write_price' },
  { label: '缓存创建（1h）', key: 'cache_write_1h_price' }
]
const rows = computed(() => priceFields.map(field => ({
  ...field,
  paid: modelPrice(props.entry, field.key, props.currency, props.creditsPerCny),
  official: modelOfficialPrice(props.entry, field.key)
})).filter(row => row.paid !== '—' || row.official !== '—'))
async function copy() {
  try {
    await navigator.clipboard.writeText(props.entry.name)
    copied.value = true
    copyError.value = false
  } catch {
    copyError.value = true
  }
}
</script>

<template>
  <AntCard class="model-card" role="article" :bordered="false" :data-platform="entry.platform">
    <header class="model-card-heading">
      <div class="model-icon" :class="{ 'model-icon-openai': isOpenAi }">
        <img v-if="isOpenAi" :src="openAiSymbol" alt="" width="30" height="30" />
        <PlatformBrandIcon v-else :platform="entry.platform" :size="29" />
      </div>
      <div class="model-identity"><span>{{ platformLabel(entry.platform) }}</span><button class="model-name" @click="emit('detail')">{{ entry.name }}</button></div>
      <AntButton class="copy-model" type="text" size="small" :aria-label="'复制模型名 ' + entry.name" @click="copy">
        <template #icon><CheckOutlined v-if="copied" /><CopyOutlined v-else /></template>
      </AntButton>
    </header>
    <ModelCapabilities class="mt-3" :metadata="metadata" />
    <div v-if="rules.length" class="mt-3 flex flex-wrap gap-2 text-[10px] text-amber-600 dark:text-amber-400">
      <button v-for="rule in rules" :key="rule" type="button" @click="emit('detail')">{{ rule }}</button>
    </div>
    <div v-if="hasTokenOffers" class="model-prices">
      <div v-if="rows.length" class="model-price-head"><span>/ 1M</span><span>实付价格</span><span>官方价格</span></div>
      <div v-for="row in rows" :key="row.key" class="model-price-row" :data-price-field="row.key"><span>{{ row.label }}</span><strong>{{ row.paid }}</strong><span class="model-original-price">{{ row.official }}</span></div>
      <p v-if="!rows.length" class="ws-muted">查看分组计价</p>
    </div>
    <div v-for="row in mediaRows" :key="row.mode" class="model-media" :data-billing-mode="row.mode">
      <template v-if="row.tiers.length">
        <div v-for="tier in row.tiers" :key="tier.key" class="model-image-tier" :data-resolution="tier.level.resolution" :data-quality="tier.level.quality">
          <span>{{ tier.label }}</span><strong>{{ tier.price }}</strong><span>{{ row.suffix }}</span>
        </div>
      </template>
      <template v-else><strong>{{ row.price }}</strong><span>{{ row.suffix }}</span><span v-if="row.from">{{ t('modelPlaza.workspace.from') }}</span></template>
    </div>
    <footer class="model-footer">
      <span v-if="copied" class="copy-feedback" role="status">模型名已复制</span>
      <span v-else-if="copyError" class="copy-feedback" role="alert">请手动复制模型名</span>
      <span v-else class="model-offers">{{ entry.offers.length }} 个分组<span class="price-caption"> · {{ rules.length ? '基础报价' : '最低实付价' }}</span></span>
      <AntButton class="model-detail-button" type="text" size="small" @click="emit('detail')">
        <span>计价详情</span><ArrowRightOutlined aria-hidden="true" />
      </AntButton>
    </footer>
  </AntCard>
</template>

<style scoped>
.model-card.ant-card {
  --model-accent: var(--ws-primary);
  min-width: 0;
  border-radius: 17px;
  background: var(--ws-surface);
  color: var(--ws-text);
  box-shadow: 0 0 0 1px var(--ws-line), var(--ikun-card-shadow);
  transition: box-shadow .2s, transform .2s;
}
.model-card > :deep(.ant-card-body) { display: flex; flex-direction: column; height: 100%; padding: 21px; }
.model-card[data-platform='anthropic'] { --model-accent: #d18a6c; }
.model-card[data-platform='openai'], .model-card[data-platform='openai_bps'] { --model-accent: #4cab8c; }
.model-card[data-platform='gemini'] { --model-accent: #6b9cde; }
.model-card.ant-card:hover { transform: translateY(-2px); box-shadow: 0 0 0 1px color-mix(in srgb, var(--model-accent) 45%, var(--ws-line)), var(--ikun-card-hover-shadow); }
.model-card :deep(:is(.capability-description, .capability-specs, .capability-chip)) { color: var(--ws-muted); }
.model-card :deep(.capability-vendor) { color: var(--ws-text); }
.model-card :deep(.capability-chip) { background: var(--ws-soft); }
.model-card :deep(.capability-tag) { background: color-mix(in srgb, var(--ws-soft) 55%, var(--ws-surface)); }
.model-card-heading { display: flex; align-items: center; gap: 13px; min-width: 0; }
.model-icon { display: grid; place-items: center; width: 48px; height: 48px; flex-shrink: 0; background: color-mix(in srgb, var(--model-accent) 10%, var(--ws-surface)); color: var(--model-accent); border-radius: 13px; }
.model-icon-openai { border: 1px solid #1b1b1b; background: #fff; color: #111; border-radius: 13px; }
.model-icon-openai img { display: block; }
.model-identity { min-width: 0; flex: 1; }
.model-identity > span { display: block; color: var(--ws-muted); font-size: 10px; margin-bottom: 4px; }
.model-name { text-align: left; font-size: 17px; font-weight: 650; line-height: 1.45; overflow-wrap: anywhere; }
.model-name:hover { color: var(--ws-primary); }
.copy-model.ant-btn { display: inline-grid; place-items: center; flex-shrink: 0; align-self: flex-start; width: 28px; height: 28px; color: var(--ws-muted); }
.copy-model :deep(.anticon) { display: flex; }
.model-name:focus-visible { outline: 2px solid var(--ws-primary); outline-offset: 3px; }
.model-prices { display: grid; gap: 9px; margin: 21px 0 20px; }
.model-prices > div { display: grid; grid-template-columns: minmax(0, 1fr) minmax(65px, auto) minmax(65px, auto); align-items: baseline; gap: 9px; font-size: 12px; }
.model-prices span { color: var(--ws-muted); }
.model-prices strong, .model-original-price { text-align: right; font-variant-numeric: tabular-nums; }
.model-prices strong { font-weight: 600; }
.model-prices > .model-price-head { font-size: 10px; }
.model-price-head > span:not(:first-child) { text-align: right; }
.model-media { padding: 24px 0; }
.model-media strong { font-size: 26px; font-weight: 550; }
.model-media > span { color: var(--ws-muted); font-size: 11px; margin-left: 7px; }
.model-image-tier { display: grid; grid-template-columns: 1fr auto auto; align-items: baseline; gap: 8px; padding: 5px 0; font-variant-numeric: tabular-nums; }
.model-image-tier > span { color: var(--ws-muted); font-size: 11px; }
.model-image-tier > strong { font-size: 17px; }
.model-footer { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-top: auto; padding-top: 14px; border-top: 1px solid var(--ws-line); }
.model-offers { color: var(--ws-primary); font-size: 11px; white-space: nowrap; }
.price-caption, .copy-feedback { color: var(--ws-muted); font-size: 10px; }
.model-detail-button.ant-btn { display: inline-flex; align-items: center; gap: 4px; color: var(--ws-muted); font-size: 11px; height: auto; padding-inline: 4px; }
.model-detail-button.ant-btn:hover { color: var(--ws-primary); }
@media (max-width: 600px) { .model-card > :deep(.ant-card-body) { padding: 19px; } }
</style>
