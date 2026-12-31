<script setup lang="ts">
import { computed, shallowRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSelect from 'ant-design-vue/es/select'
import type { UserPricingInterval } from '@/api/channels'
import { useAppStore } from '@/stores/app'
import { modelPlazaBillingUnit, modelPlazaOriginalPricing, modelPlazaUnitLevels, type ModelPlazaCurrency } from '@/utils/modelPlazaPricing'
import { formatPeakRateWindow, hasPeakRate, serverTimezoneLabel } from '@/utils/peak-rate'
import { modelOfferRate, modelOfferTokenLevels, modelTokenFields, offerPaidPrice, offerReferencePrice, type ModelOffer } from './modelOfferPricing'

const props = defineProps<{ offer: ModelOffer; currency: ModelPlazaCurrency; creditsPerCny?: number; effectiveRate?: number }>()
const { t, locale } = useI18n()
const app = useAppStore()
const controlsId = useId()
const actualIndex = shallowRef(0), referenceIndex = shallowRef(0), timeIndex = shallowRef(-1)
watch(() => props.offer, () => { actualIndex.value = 0; referenceIndex.value = 0; timeIndex.value = -1 })
const model = computed(() => props.offer.model)
const group = computed(() => props.offer.group)
const mode = computed(() => model.value.pricing?.billing_mode || 'token')
const unit = computed(() => t('modelPlaza.table.' + modelPlazaBillingUnit(mode.value).suffix))
// 对话报价已包含高峰和分时倍率，保留计费规则说明，但不能再叠加一次时段倍率。
const pricedOffer = computed(() => props.effectiveRate == null ? props.offer : {
  ...props.offer, group: { ...group.value, user_rate_multiplier: props.effectiveRate },
})
const rate = computed(() => modelOfferRate(pricedOffer.value))
const paidLevels = computed(() => mode.value === 'token' ? modelOfferTokenLevels(model.value) : [])
const references = computed(() => mode.value === 'token' ? modelOfferTokenLevels(model.value, true) : [])
const referenceRates = computed(() => mode.value === 'video' ? (model.value.video_tiers ?? []).filter(row => row.input_price != null || row.image_price != null) : [])
const singlePrices = computed(() => mode.value === 'token' ? [] : modelPlazaUnitLevels(model.value))
const hasQuality = computed(() => singlePrices.value.some(price => price.quality))
const hasResolution = computed(() => singlePrices.value.some(price => price.resolution))
const periods = computed(() => mode.value === 'token' ? model.value.time_pricing?.periods ?? [] : [])
const previewPeriods = computed(() => props.effectiveRate == null && periods.value.length > 0)
const peakWindow = computed(() => hasPeakRate(group.value) ? formatPeakRateWindow(group.value, serverTimezoneLabel(app.cachedPublicSettings?.server_utc_offset)) : '')
const reasoning = computed(() => mode.value === 'image' && model.value.platform === 'openai' ? []
  : Object.entries(model.value.pricing?.reasoning_effort_multipliers ?? {})
    .filter(([, value]) => Number.isFinite(value) && value !== 1))
const referenceLabel = computed(() => t(modelPlazaOriginalPricing(model.value) ? 'modelPlaza.workspace.reference' : 'modelPlaza.workspace.channelBase'))
const showTerms = computed(() => paidLevels.value.length || references.value.length || singlePrices.value.some(price => price.value != null))
const terms = computed(() => {
  const actual = paidLevels.value[actualIndex.value]?.terms
  const ref = references.value[referenceIndex.value]?.terms
  const image = model.value.image_token_pricing
  const imageReference = model.value.official_pricing?.image_token_pricing ?? (modelPlazaOriginalPricing(model.value) ? undefined : image)
  const textRows = modelTokenFields.filter(({ key }, i) => {
    if (key === 'output_price' && image && !actual?.[key] && !ref?.[key]) return false
    return i < 2 || actual?.[key] != null || ref?.[key] != null
  }).map(({ key, label }) => ({ label, paid: paid(actual?.[key], 1_000_000), reference: offerReferencePrice(ref?.[key]) }))
  const imageRows = [
    { key: 'input_price', label: 'workspace.imageTokenInput' },
    { key: 'output_price', label: 'workspace.imageTokenOutput' },
    { key: 'cache_read_price', label: 'workspace.imageTokenCacheRead' },
  ] as const
  return [...textRows, ...imageRows.filter(({ key }) => image?.[key] != null || imageReference?.[key] != null)
    .map(({ key, label }) => ({ label, paid: paid(image?.[key], 1_000_000), reference: offerReferencePrice(imageReference?.[key]) }))]
})
function paid(value: number | null | undefined, scale: number) {
  const multiplier = previewPeriods.value ? periods.value[timeIndex.value]?.multiplier : undefined
  return offerPaidPrice(pricedOffer.value, value, scale, props.currency, props.creditsPerCny, multiplier)
}
function tierLabel(tier?: UserPricingInterval, index = 0) {
  if (!tier) return t('modelPlaza.workspace.baseTier')
  if (tier.tier_label) return tier.tier_label
  const number = new Intl.NumberFormat(locale.value)
  if (tier.max_tokens == null) return tier.min_tokens ? '>' + number.format(tier.min_tokens) : t('modelPlaza.workspace.baseTier')
  const max = number.format(tier.max_tokens)
  return index && tier.min_tokens ? number.format(tier.min_tokens) + ' – ' + max : '≤' + max
}
const paidOptions = computed(() => paidLevels.value.map((level, index) => ({ label: tierLabel(level.tier, index), value: index })))
const referenceOptions = computed(() => references.value.map((level, index) => ({ label: tierLabel(level.tier, index), value: index })))
const timeOptions = computed(() => [
  { label: t('modelPlaza.workspace.standardWindow'), value: -1 },
  ...periods.value.map((period, index) => ({
    label: period.start_time.slice(0, 5) + ' – ' + period.end_time.slice(0, 5),
    value: index,
  })),
])
const hasRules = computed(() => peakWindow.value || periods.value.length || reasoning.value.length || model.value.short_context_reply)
</script>

<template>
  <div class="offer-pricing">
    <div v-if="showTerms" class="offer-unit"><span>{{ unit.replace(/^\s*\/\s*/, '') }}</span><span>{{ t('modelPlaza.workspace.appliedRate', { rate }) }}</span></div>

    <div v-if="mode === 'token' && showTerms">
      <div v-if="paidLevels.length > 1 || references.length > 1 || previewPeriods" class="pricing-controls">
        <div v-if="paidLevels.length > 1">
          <label :for="controlsId + '-paid'">{{ t('modelPlaza.workspace.paidTier') }}</label>
          <AntSelect :id="controlsId + '-paid'" v-model:value="actualIndex" :options="paidOptions" />
        </div>
        <div v-if="references.length > 1">
          <label :for="controlsId + '-reference'">{{ t('modelPlaza.workspace.referenceTier') }}</label>
          <AntSelect :id="controlsId + '-reference'" v-model:value="referenceIndex" :options="referenceOptions" />
        </div>
        <div v-if="previewPeriods">
          <label :for="controlsId + '-time'">{{ t('modelPlaza.workspace.priceWindow') }}</label>
          <AntSelect :id="controlsId + '-time'" v-model:value="timeIndex" :options="timeOptions" />
        </div>
      </div>
      <table class="breakdown-table">
        <thead><tr>
          <th scope="col">{{ t('modelPlaza.workspace.priceItem') }}</th>
          <th scope="col">{{ t('modelPlaza.workspace.paid') }}</th>
          <th v-if="references.length" scope="col">{{ referenceLabel }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="term in terms" :key="term.label">
            <th scope="row">{{ t('modelPlaza.' + term.label) }}</th>
            <td class="paid-amount">{{ term.paid }}</td>
            <td v-if="references.length" class="reference-amount">{{ term.reference }}</td>
          </tr>
        </tbody>
      </table>
      <p v-if="paidLevels.length > 1" class="pricing-note">
        {{ t(model.long_context_basis === 'marginal' ? 'modelPlaza.table.tierHintMarginal' : 'modelPlaza.table.tierHint') }}
      </p>
    </div>

    <table v-else-if="showTerms" class="breakdown-table">
      <thead>
        <tr>
          <th v-if="hasResolution" scope="col">{{ t('modelPlaza.workspace.imageResolution') }}</th>
          <th v-if="hasQuality" scope="col">{{ t('modelPlaza.workspace.imageQuality') }}</th>
          <th v-if="!hasResolution && !hasQuality" scope="col">{{ t('modelPlaza.workspace.priceItem') }}</th>
          <th scope="col">{{ t('modelPlaza.workspace.paid') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(level, index) in singlePrices" :key="index">
          <th v-if="hasResolution" scope="row">{{ level.resolution }}</th>
          <component :is="hasResolution ? 'td' : 'th'" v-if="hasQuality" :scope="hasResolution ? undefined : 'row'" class="quality-cell">
            {{ t('modelPlaza.workspace.imageQualityLevels.' + (level.quality || 'fixed')) }}
          </component>
          <th v-if="!hasResolution && !hasQuality" scope="row">{{ singlePrices.length === 1 && !level.tier ? t('modelPlaza.workspace.unitPrice') : tierLabel(level.tier, index) }}</th>
          <td class="paid-amount">{{ paid(level.value, 1) }}</td>
        </tr>
      </tbody>
    </table>
    <p v-else class="pricing-note">{{ t('modelPlaza.detail.noPricing') }}</p>
    <p v-for="(row,i) in referenceRates" :key="i" class="pricing-note">
      {{ row.resolution?.toUpperCase() }} {{ row.seconds ? row.seconds + ' 秒' : '' }}{{ row.audio == null ? '' : row.audio ? ' 有声' : ' 静音' }}{{ row.reference == null ? '' : row.reference ? ' 有参考' : ' 无参考' }}
      · 参考视频 {{ paid(row.input_price ?? row.price,1) }}/秒
      <template v-if="row.image_price != null"> · 超额图片 {{ paid(row.image_price,1) }}/张</template>
    </p>

    <details v-if="hasRules" class="pricing-rules">
      <summary>{{ t('modelPlaza.workspace.billingRules') }}</summary>
      <ul class="mt-2 space-y-1">
        <li v-if="model.short_context_reply">{{ t('modelPlaza.table.shortReplyRule', { ...model.short_context_reply }) }}</li>
        <li v-if="peakWindow">{{ t('modelPlaza.detail.peakNote', { window: peakWindow, multiplier: group.peak_rate_multiplier }) }}</li>
        <li v-if="periods.length && model.time_pricing">
          {{ model.time_pricing.timezone }} · {{ t(model.time_pricing.weekdays_only ? 'modelPlaza.weekdayPricing' : 'modelPlaza.timePricing') }}：
          {{ periods.map(period => period.start_time.slice(0, 5) + '–' + period.end_time.slice(0, 5) + ' ×' + period.multiplier).join(' · ') }}
          <span v-if="model.time_pricing.exclude_china_holidays"> · {{ t('modelPlaza.table.holidayOffPeak') }}</span>
        </li>
        <li v-if="reasoning.length">{{ t('modelPlaza.workspace.reasoningRate') }}：{{ reasoning.map(([level, value]) => level + ' ×' + value).join(' · ') }}</li>
      </ul>
    </details>
  </div>
</template>

<style scoped>
.offer-unit { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 5px 12px; margin-bottom: 9px; color: var(--ws-muted); font-size: 12px; }
.pricing-controls { display: flex; flex-wrap: wrap; gap: 9px 12px; margin-bottom: 12px; }
.pricing-controls > div { display: grid; grid-template-columns: minmax(0, 1fr); flex: 1 1 115px; gap: 4px; color: var(--ws-muted); font-size: 12px; }
.breakdown-table { width: 100%; border: 1px solid var(--ws-line); border-collapse: collapse; }
.breakdown-table th, .breakdown-table td { padding: 8px 11px; font-size: 13px; font-weight: 500; text-align: right; }
.breakdown-table th:first-child, .breakdown-table .quality-cell { text-align: left; }
.breakdown-table thead { background: var(--ws-soft); color: var(--ws-muted); }
.breakdown-table thead th { font-size: 12px; }
.breakdown-table tbody tr + tr { border-top: 1px solid var(--ws-line); }
.breakdown-table .paid-amount, .breakdown-table .reference-amount { white-space: nowrap; font-family: ui-monospace, monospace; font-variant-numeric: tabular-nums; }
.breakdown-table .paid-amount { font-weight: 650; }
.reference-amount, .pricing-note, .pricing-rules { color: var(--ws-muted); }
.pricing-note, .pricing-rules { margin-top: 10px; font-size: 12px; line-height: 1.65; }
.pricing-rules summary { cursor: pointer; color: var(--ws-text); }
</style>
