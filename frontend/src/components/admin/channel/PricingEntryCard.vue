<template>
  <article class="pricing-rule">
    <header class="pricing-rule-header">
      <button type="button" class="pricing-rule-toggle" :aria-expanded="!collapsed" :aria-controls="bodyId" @click="collapsed = !collapsed">
        <CaretDownOutlined class="pricing-rule-caret" :class="{ 'is-collapsed': collapsed }" aria-hidden="true" />
        <span class="pricing-rule-identity">
          <AntTag v-for="model in entry.models.slice(0, 2)" :key="model" :title="model" class="pricing-rule-model">{{ model }}</AntTag>
          <AntTooltip v-if="entry.models.length > 2" :title="entry.models.slice(2).join('、')">
            <span class="pricing-extra-models">+{{ entry.models.length - 2 }}</span>
          </AntTooltip>
          <span v-if="!entry.models.length">{{ t('admin.channels.workspace.unnamedRule') }}</span>
        </span>
        <span class="pricing-rule-mode">{{ billingModeLabel }}</span>
      </button>
      <AntButton size="small" type="text" danger :aria-label="t('common.remove')" :title="t('common.remove')" @click="emit('remove')">
        <template #icon><DeleteOutlined /></template>
      </AntButton>
    </header>
    <div v-if="collapsed" class="pricing-rule-preview">
      <span v-for="price in summaryPrices" :key="price.label" class="pricing-preview-item">
        <span>{{ t(price.label) }}</span>
        <span class="pricing-preview-value">{{ price.value == null || price.value === '' ? t('admin.channels.workspace.useDefault') : price.value }}</span>
      </span>
      <span v-if="summaryPrices.some(price => price.value != null && price.value !== '')" class="pricing-preview-unit">{{ priceUnit }}</span>
      <AntTag v-if="enableDownstreamScope && entry.apply_to_downstream === false" color="orange">{{ t('admin.channels.workspace.notForDownstream') }}</AntTag>
    </div>

    <div v-show="!collapsed" :id="bodyId" class="pricing-rule-fields">
      <div class="pricing-identity-fields">
        <div class="pricing-field">
          <label :for="modelId">{{ t('admin.channels.form.models') }}</label>
          <ModelTagInput :models="entry.models" :platform="props.platform" :input-id="modelId"
            :placeholder="t('admin.channels.form.modelsPlaceholder')" :hint="t('admin.channels.workspace.sharedModelPricing')" @update:models="onModelsUpdate" />
        </div>
        <label class="pricing-field">
          <span>{{ t('admin.channels.form.billingMode') }}</span>
          <AntSelect :value="entry.billing_mode" :options="billingModeOptions" :aria-label="t('admin.channels.form.billingMode')" @update:value="changeBillingMode" />
        </label>
      </div>

      <ChannelPricingControls v-if="enablePricingOptions" :entry="entry" @update="emit('update', $event)" />

      <div class="pricing-base">
        <div class="pricing-section-title">
          <span :title="t(basePricingLabel)">{{ t(entry.billing_mode === 'token' ? 'admin.channels.workspace.baseRates' : 'admin.channels.workspace.basePrice') }}</span>
          <span class="pricing-preview-unit">{{ priceUnit }}</span>
          <AntCheckbox v-if="enableDownstreamScope" :checked="entry.apply_to_downstream !== false" data-test="pricing-downstream-scope"
            @update:checked="emit('update', { ...entry, apply_to_downstream: $event })">
            {{ t('business.applyToDownstream') }}
          </AntCheckbox>
        </div>
        <div v-if="entry.billing_mode === 'token'" class="pricing-field-grid">
          <label v-for="{ key, label } in tokenPriceFields" :key="key" class="pricing-field">
            <span :title="key === 'cache_write_12h_price' ? t('admin.channels.form.cacheWrite12hHint') : undefined">{{ t(label) }}</span>
            <AntInput :value="entry[key] ?? ''" @update:value="emitField(key, $event)" type="number" inputmode="decimal" step="any" min="0"
              :placeholder="t('admin.channels.form.pricePlaceholder')" />
          </label>
        </div>
        <AntInput v-else :value="entry.per_request_price ?? ''" @update:value="emitField('per_request_price', $event)"
          class="pricing-single-price" type="number" inputmode="decimal" step="any" min="0" :aria-label="t(basePricingLabel)"
          :placeholder="t('admin.channels.form.pricePlaceholder')" />
      </div>

      <div v-if="enableTierMultipliers && entry.billing_mode === 'token'" class="pricing-field-grid">
        <label v-for="{ key, label } in tierMultiplierFields" :key="key" class="pricing-field">
          <span>{{ t(label) }}</span>
          <AntInput :value="entry[key] ?? ''" @update:value="emitField(key, $event)" type="number" inputmode="decimal" step="any" min="0"
            :placeholder="t('admin.channels.form.multiplierPlaceholder')" />
        </label>
      </div>

      <div v-if="showIntervals" class="pricing-option">
        <div class="pricing-section-title">
          <span>{{ t(intervalLabel) }}<span v-if="entry.intervals.length" class="pricing-preview-unit"> · {{ entry.intervals.length }}</span></span>
          <AntButton size="small" @click="entry.billing_mode === 'image' || entry.billing_mode === 'video' ? addMediaTier() : addInterval()">
            <template #icon><PlusOutlined /></template>{{ t(entry.billing_mode === 'token' ? 'admin.channels.form.addInterval' : 'admin.channels.form.addTier') }}
          </AntButton>
        </div>
        <IntervalRow v-for="(interval, index) in entry.intervals" :key="index" :interval="interval"
          :platform="props.platform" :mode="entry.billing_mode" :currency="currency" :enable-multipliers="enableTierMultipliers"
          @update="updateInterval(index, $event)" @remove="removeInterval(index)" />
      </div>

      <TimePricingSection v-if="enableTimePricing && entry.billing_mode === 'token'"
        :model-value="entry.time_pricing" @update:model-value="emit('update', { ...entry, time_pricing: $event })" />

      <div class="pricing-option" data-testid="reasoning-effort-multipliers">
        <div class="pricing-section-title">
          <AntButton type="text" size="small" class="pricing-effort-toggle" :aria-expanded="effortOpen" @click="effortOpen = !effortOpen">
            <template #icon><CaretDownOutlined class="pricing-rule-caret" :class="{ 'is-collapsed': !effortOpen }" /></template>
            {{ t('admin.channels.form.reasoningEffortMultipliers') }}
          </AntButton>
          <AntButton v-if="effortOpen && Object.keys(entry.reasoning_effort_multipliers || {}).length" type="text" size="small" danger
            @click="emit('update', { ...entry, reasoning_effort_multipliers: null })">
            {{ t('admin.channels.form.clearReasoningEffortMultipliers') }}
          </AntButton>
        </div>
        <div v-show="effortOpen || !!reasoningEffortMultiplierError" class="pricing-effort-panel">
          <p class="pricing-preview-unit">{{ t('admin.channels.form.reasoningEffortMultipliersHint') }}</p>
          <div class="pricing-field-grid pricing-field-grid-effort">
            <label v-for="effort in effortLevels" :key="effort" class="pricing-field">
              <span>{{ effort }}</span>
              <AntInput :value="entry.reasoning_effort_multipliers?.[effort] ?? ''"
                :aria-label="t('admin.channels.form.reasoningEffortMultiplierLabel', { effort })"
                :aria-invalid="!isValidPositiveMultiplier(entry.reasoning_effort_multipliers?.[effort])"
                :data-reasoning-effort="effort" @update:value="updateReasoningEffortMultiplier(effort, $event)"
                type="number" inputmode="decimal" step="any" min="0" :placeholder="t('admin.channels.form.reasoningEffortMultiplierDefault')" />
            </label>
          </div>
          <p v-if="reasoningEffortMultiplierError" role="alert" class="pricing-input-error">{{ reasoningEffortMultiplierError }}</p>
        </div>
      </div>
    </div>
  </article>
</template>

<script setup lang="ts">
import { ref, computed, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CaretDownOutlined, DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import AntTooltip from 'ant-design-vue/es/tooltip'
import IntervalRow from './IntervalRow.vue'
import ModelTagInput from './ModelTagInput.vue'
import ChannelPricingControls from './ChannelPricingControls.vue'
import TimePricingSection from './TimePricingSection.vue'
import type { PricingFormEntry, IntervalFormEntry } from './types'
import { perTokenToMTok, isValidPositiveMultiplier, validateReasoningEffortMultipliers } from './types'
import { REASONING_EFFORT_LEVELS, type ReasoningEffortLevel } from '@/constants/channel'
import type { BillingMode } from '@/api/admin/channels'
import channelsAPI from '@/api/admin/channels'

const { t } = useI18n()

const effortLevels = computed(() => REASONING_EFFORT_LEVELS.filter(level =>
  !['ultra', 'persistent'].includes(level) || props.platform === 'openai' || props.platform === 'composite'
))

const props = withDefaults(defineProps<{
  entry: PricingFormEntry
  platform?: string
  hideTokenIntervals?: boolean
  enableTimePricing?: boolean
  enableTierMultipliers?: boolean
  enableDownstreamScope?: boolean
  enablePricingOptions?: boolean
  autoFillDefault?: boolean
  reveal?: boolean
}>(), {
  autoFillDefault: true,
  hideTokenIntervals: false,
  enableTimePricing: false,
  enableTierMultipliers: false,
  enableDownstreamScope: false,
})

const emit = defineEmits<{
  update: [entry: PricingFormEntry]
  remove: []
}>()

const collapsed = ref(props.entry.models.length > 0 && !props.reveal)
const effortOpen = ref(Object.keys(props.entry.reasoning_effort_multipliers ?? {}).length > 0)
const bodyId = `pricing-body-${useId()}`
const modelId = `pricing-model-${useId()}`
watch(() => props.reveal, reveal => { if (reveal) collapsed.value = false })

const currency = computed(() => props.entry.pricing_options?.currency ?? 'USD')
const symbol = computed(() => currency.value === 'CNY' ? '¥' : '$')
const priceUnit = computed(() => {
  const mode = props.entry.billing_mode
  if (mode === 'token') return `${symbol.value} / 1M Token`
  if (mode === 'video' && props.entry.pricing_options?.video?.unit !== 'request') {
    return `${symbol.value} ${t('admin.availableChannels.pricing.unitPerSecond')}`
  }
  return `${symbol.value} ${t('admin.availableChannels.pricing.unitPerRequest')}`
})
const tokenPriceFields = computed(() => [
  { key: 'input_price', label: 'admin.channels.form.inputPrice' },
  { key: 'output_price', label: 'admin.channels.form.outputPrice' },
  { key: 'cache_read_price', label: 'admin.channels.form.cacheReadPrice' },
  { key: 'cache_write_price', label: props.platform === 'openai' ? 'admin.channels.form.cacheWrite30mPrice' : 'admin.channels.form.cacheWrite5mPrice' },
  props.platform === 'openai'
    ? { key: 'cache_write_12h_price', label: 'admin.channels.form.cacheWrite12hPrice' } as const
    : { key: 'cache_write_1h_price', label: 'admin.channels.form.cacheWrite1hPrice' } as const,
  { key: 'image_input_price', label: 'admin.channels.form.imageInputPrice' },
  { key: 'image_output_price', label: 'admin.channels.form.imageTokenPrice' },
] as const)
const tierMultiplierFields = computed(() => [
  { key: 'fast_multiplier', label: 'admin.channels.form.fastMultiplier' } as const,
  { key: 'flex_multiplier', label: 'admin.channels.form.flexMultiplier' } as const,
  ...(props.platform === 'openai' ? [{ key: 'ultrafast_multiplier', label: 'admin.channels.form.ultrafastMultiplier' } as const] : []),
])
const basePricingLabel = computed(() => {
  switch (props.entry.billing_mode) {
    case 'token': return 'admin.channels.form.defaultPrices'
    case 'image': return 'admin.channels.form.defaultImagePrice'
    case 'video': return props.entry.pricing_options?.video?.unit === 'request'
      ? 'admin.channels.form.defaultVideoPerRequest' : 'admin.channels.form.defaultVideoPrice'
    default: return 'admin.channels.form.defaultPerRequestPrice'
  }
})
const summaryPrices = computed(() => props.entry.billing_mode === 'token'
  ? [
    { label: 'admin.channels.form.inputPrice', value: props.entry.input_price },
    { label: 'admin.channels.form.outputPrice', value: props.entry.output_price },
  ]
  : [{ label: 'admin.channels.workspace.basePrice', value: props.entry.per_request_price }])
const showIntervals = computed(() => !props.entry.pricing_options?.video &&
  (props.entry.billing_mode !== 'token' || !props.hideTokenIntervals))
const intervalLabel = computed(() => {
  switch (props.entry.billing_mode) {
    case 'token': return 'admin.channels.form.intervals'
    case 'video': return 'admin.channels.form.videoTiers'
    case 'image': return 'admin.channels.form.imageTiers'
    default: return 'admin.channels.form.requestTiers'
  }
})

const billingModeOptions = computed(() => [
  { value: 'token', label: t('admin.channels.billingMode.token') },
  { value: 'per_request', label: t('admin.channels.billingMode.perRequest') },
  { value: 'image', label: t('admin.channels.billingMode.image') },
  { value: 'video', label: t('admin.channels.billingMode.video') }
])

const billingModeLabel = computed(() => {
  if (props.entry.billing_mode === 'video' && props.entry.pricing_options?.video?.unit === 'request') {
    return t('admin.channels.workspace.videoPerRequest')
  }
  const opt = billingModeOptions.value.find(o => o.value === props.entry.billing_mode)
  return opt ? opt.label : props.entry.billing_mode
})

function changeBillingMode(value: unknown) {
  const mode = value as BillingMode
  if (mode === props.entry.billing_mode || !billingModeOptions.value.some(option => option.value === mode)) return
  emit('update', {
    ...props.entry,
    billing_mode: mode,
    pricing_options: props.entry.pricing_options && { ...props.entry.pricing_options, video: undefined },
    intervals: [],
    time_pricing: { ...props.entry.time_pricing, periods: [] },
  })
}

const reasoningEffortMultiplierError = computed(() =>
  validateReasoningEffortMultipliers(props.entry.reasoning_effort_multipliers, t)
)

function updateReasoningEffortMultiplier(effort: ReasoningEffortLevel, value: string) {
  const multipliers = { ...props.entry.reasoning_effort_multipliers }
  if (value === '') delete multipliers[effort]
  else multipliers[effort] = value
  emit('update', {
    ...props.entry,
    reasoning_effort_multipliers: Object.keys(multipliers).length ? multipliers : null,
  })
}

function emitField(field: keyof PricingFormEntry, value: string) {
  emit('update', { ...props.entry, [field]: value === '' ? null : value })
}

function addInterval() {
  const intervals = [...(props.entry.intervals || [])]
  intervals.push({
    min_tokens: 0, max_tokens: null, tier_label: '',
    input_price: null, output_price: null, cache_write_price: null,
    cache_write_1h_price: null,
    cache_write_12h_price: null,
    cache_read_price: null, per_request_price: null,
    input_multiplier: null, output_multiplier: null,
    cache_write_multiplier: null, cache_read_multiplier: null,
    sort_order: intervals.length
  })
  emit('update', { ...props.entry, intervals })
}

function addMediaTier() {
  const intervals = [...(props.entry.intervals || [])]
  const labels = props.entry.billing_mode === 'video'
    ? ['480p', '720p', '1080p']
    : ['1K', '2K', '4K', '8K', 'HD']
  intervals.push({
    min_tokens: 0, max_tokens: null, tier_label: labels[intervals.length] || '',
    input_price: null, output_price: null, cache_write_price: null,
    cache_write_1h_price: null,
    cache_write_12h_price: null,
    cache_read_price: null, per_request_price: null,
    input_multiplier: null, output_multiplier: null,
    cache_write_multiplier: null, cache_read_multiplier: null,
    sort_order: intervals.length
  })
  emit('update', { ...props.entry, intervals })
}

function updateInterval(idx: number, updated: IntervalFormEntry) {
  const intervals = [...(props.entry.intervals || [])]
  intervals[idx] = updated
  emit('update', { ...props.entry, intervals })
}

function removeInterval(idx: number) {
  const intervals = [...(props.entry.intervals || [])]
  intervals.splice(idx, 1)
  emit('update', { ...props.entry, intervals })
}

function usesCNY() { return props.entry.pricing_options?.currency === 'CNY' }

async function onModelsUpdate(newModels: string[]) {
  const oldModels = props.entry.models
  emit('update', { ...props.entry, models: newModels })

  // 只为空条目首次加入的单个模型填充默认价，避免给多个模型套用同一个价格。
  if (!props.autoFillDefault || oldModels.length !== 0 || newModels.length !== 1 || usesCNY() || newModels[0].includes('*') ||
    props.entry.billing_mode !== 'token') return

  // 检查是否所有价格字段都为空
  const e = props.entry
  const hasPrice = [e.input_price, e.output_price, e.cache_write_price, e.cache_write_1h_price, e.cache_write_12h_price,
    e.cache_read_price, e.image_input_price, e.image_output_price].some(value => value != null && value !== '')
  if (hasPrice) return

  // 查询第一个新增模型的默认价格
  try {
    const result = await channelsAPI.getModelDefaultPricing(newModels[0])
    if (result.found && props.autoFillDefault && props.entry.billing_mode === 'token' &&
      (props.entry.models === oldModels || (props.entry.models.length === 1 && props.entry.models[0] === newModels[0])) && !usesCNY()) {
      // 管理员可能在查询期间刚填好价格，按提交时的草稿值逐项补空。
      const fill = (current: number | string | null | undefined, rate: number | null | undefined) =>
        current == null || current === '' ? perTokenToMTok(rate) : current
      emit('update', {
        ...props.entry,
        models: newModels,
        input_price: fill(props.entry.input_price, result.input_price),
        output_price: fill(props.entry.output_price, result.output_price),
        cache_write_price: fill(props.entry.cache_write_price, result.cache_write_price),
        cache_write_1h_price: fill(props.entry.cache_write_1h_price, result.cache_write_1h_price),
        cache_write_12h_price: fill(props.entry.cache_write_12h_price, result.cache_write_12h_price),
        cache_read_price: fill(props.entry.cache_read_price, result.cache_read_price),
        image_input_price: fill(props.entry.image_input_price, result.image_input_price),
        image_output_price: fill(props.entry.image_output_price, result.image_output_price),
        reasoning_effort_multipliers: props.entry.reasoning_effort_multipliers ?? result.reasoning_effort_multipliers ?? null,
      })
    }
  } catch {
    // 查询失败不影响用户操作
  }
}
</script>

<style scoped>
.pricing-rule {
  border: 1px solid var(--ikun-card-border);
  border-radius: 8px;
  min-width: 0;
}
.pricing-rule-header, .pricing-rule-preview, .pricing-section-title { display: flex; align-items: center; gap: 8px; }
.pricing-rule-header { padding: 7px 9px; }
.pricing-rule-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  padding: 3px 2px;
  text-align: start;
  color: var(--ikun-text);
  cursor: pointer;
}
.pricing-rule-toggle:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
.pricing-rule-caret { flex: none; color: var(--ikun-muted); transition: transform 160ms; }
.pricing-rule-caret.is-collapsed { transform: rotate(-90deg); }
.pricing-rule-identity { flex: 1; min-width: 0; display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
.pricing-rule-model { margin: 0; min-width: 0; max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
.pricing-rule-mode, .pricing-extra-models, .pricing-preview-unit { color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); }
.pricing-rule-mode { flex: none; white-space: nowrap; }
.pricing-rule-preview {
  padding: 0 12px 9px 29px;
  gap: 4px 13px;
  flex-wrap: wrap;
  color: var(--ikun-muted);
  font-size: var(--ikun-text-sm, 13px);
}
.pricing-preview-item { display: inline-flex; gap: 5px; white-space: nowrap; }
.pricing-preview-value { color: var(--ikun-text); font-variant-numeric: tabular-nums; }
.pricing-rule-preview :deep(.ant-tag) { margin: 0; }
.pricing-rule-fields { display: grid; gap: 13px; min-width: 0; padding: 12px; border-top: 1px solid var(--ikun-card-border); }
.pricing-identity-fields, .pricing-field-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 125px), 1fr));
  align-items: end;
  gap: 8px;
}
.pricing-identity-fields { grid-template-columns: minmax(0, 1fr) minmax(146px, 22%); align-items: start; gap: 12px; }
.pricing-field-grid-effort { grid-template-columns: repeat(auto-fit, minmax(min(100%, 90px), 1fr)); }
.pricing-field { display: grid; align-content: start; min-width: 0; gap: 4px; color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); }
.pricing-field :deep(.ant-select) { width: 100%; }
.pricing-base, .pricing-option, .pricing-effort-panel { display: grid; gap: 8px; }
.pricing-option { border-top: 1px solid var(--ikun-card-border); padding-top: 8px; }
.pricing-section-title { justify-content: space-between; flex-wrap: wrap; }
.pricing-base > .pricing-section-title { justify-content: flex-start; }
.pricing-base .ant-checkbox-wrapper { margin-inline-start: auto; }
.pricing-single-price { width: min(100%, 200px); }
.pricing-effort-toggle { padding-inline: 0; }
.pricing-input-error { margin: 0; color: var(--ant-color-error, #d4383c); }
@media (max-width: 600px) {
  .pricing-identity-fields { grid-template-columns: minmax(0, 1fr); }
  .pricing-rule-mode { font-size: 12px; }
  .pricing-base .ant-checkbox-wrapper { margin-inline-start: 0; }
}
</style>
