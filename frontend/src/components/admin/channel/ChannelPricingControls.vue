<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import VideoTiers from '@/components/account/VideoTiers.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import channelsAPI, { type ChannelPricingOptions } from '@/api/admin/channels'
import { extractApiErrorMessage } from '@/utils/apiError'
import { perTokenToMTok } from './types'
import type { PricingFormEntry } from './types'

const props = defineProps<{ entry: PricingFormEntry }>()
const emit = defineEmits<{ update: [entry: PricingFormEntry] }>()
const { t } = useI18n()
const options = computed(() => props.entry.pricing_options ?? {})
const currency = computed(() => options.value.currency ?? 'USD')
const video = computed(() => options.value.video)
const units = computed(() => ['legacy', 'second', 'request','token'].map((value, i) => ({
  value, label: value==='token'?'百万 Token':t('admin.channels.form.' + ['videoLegacy', 'videoSecond', 'videoRequest'][i]),
})))
const currencyChoices = [{ value: 'USD', label: 'USD ($)' }, { value: 'CNY', label: 'CNY (¥)' }]
const converting = shallowRef(false)
const error = shallowRef('')
const isDeepseek = computed(() => props.entry.models.length > 0 && props.entry.models.every(id => /^(?:deepseek\/)?deepseek-/i.test(id)) && props.entry.billing_mode === 'token')

function change(patch: Partial<ChannelPricingOptions>) {
  emit('update', { ...props.entry, pricing_options: { ...options.value, ...patch } })
}
const priceFields = [
  'input_price', 'output_price', 'cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price',
  'cache_read_price', 'image_input_price', 'image_output_price', 'per_request_price',
] as const

function changeCurrency(value: unknown) {
  if ((value !== 'CNY' && value !== 'USD') || value === currency.value) return
  const rate = options.value.cny_per_usd || 7.14
  const factor = value === 'CNY' ? rate : 1 / rate
  const convertPrice = (price: number | string | null | undefined) => {
    if (price == null || price === '') return price
    return Number((Number(price) * factor).toPrecision(12))
  }
  const next = { ...props.entry }
  for (const field of priceFields) {
    if (next[field] != null) next[field] = convertPrice(next[field]) ?? null
  }
  next.intervals = next.intervals.map(tier => {
    const row = { ...tier }
    for (const field of priceFields) {
      if (field !== 'image_input_price' && field !== 'image_output_price' && row[field] != null) row[field] = convertPrice(row[field]) ?? null
    }
    return row
  })
  next.pricing_options = {
    ...options.value, currency: value, cny_per_usd: rate,
    video: video.value && { ...video.value, tiers: video.value.tiers?.map(tier => ({ ...tier, price: convertPrice(tier.price) as number, input_price: convertPrice(tier.input_price) as number | undefined, image_price: convertPrice(tier.image_price) as number | undefined })) },
  }
  emit('update', next)
}
function changeUnit(value: unknown) {
  if (value === 'request' || value === 'second' || value==='token') change({ video: { unit: value, max_tokens: value === 'token' ? video.value?.max_tokens : undefined, tiers: video.value?.tiers ?? [] } })
  if (value === 'legacy') change({ video: undefined })
}
function peak() {
  emit('update', { ...props.entry, time_pricing: {
    timezone: 'Asia/Shanghai', weekdays_only: true, periods: [
      { start_time: '09:00:00', end_time: '12:00:00', multiplier: '2.00' },
      { start_time: '14:00:00', end_time: '18:00:00', multiplier: '2.00' },
    ],
  } })
}
async function convert() {
  const { models } = props.entry
  const rate = options.value.cny_per_usd
  if (models.length !== 1 || !rate || rate <= 0 || converting.value) return
  converting.value = true
  error.value = ''
  try {
    const pricing = await channelsAPI.getModelDefaultPricing(models[0])
    if (!pricing.found) { error.value = t('admin.channels.workspace.noCatalogPrice'); return }
    if (props.entry.models[0] !== models[0] || options.value.cny_per_usd !== rate || currency.value !== 'CNY') return
    const converted = (price: number | undefined | null) => price == null ? null : perTokenToMTok(price * rate)
    emit('update', { ...props.entry,
      input_price: converted(pricing.input_price), output_price: converted(pricing.output_price),
      cache_write_price: converted(pricing.cache_write_price), cache_write_1h_price: converted(pricing.cache_write_1h_price),
      cache_write_12h_price: converted(pricing.cache_write_12h_price), cache_read_price: converted(pricing.cache_read_price),
      image_input_price: converted(pricing.image_input_price), image_output_price: converted(pricing.image_output_price),
    })
  } catch (err) { error.value = extractApiErrorMessage(err, t('common.tryAgain')) }
  finally { converting.value = false }
}
</script>

<template>
  <div class="pricing-control-area">
    <div class="pricing-currency-controls">
      <label><span>{{ t('admin.channels.form.pricingCurrency') }}</span>
        <AntSelect :value="currency" :options="currencyChoices" :aria-label="t('admin.channels.form.pricingCurrency')" @update:value="changeCurrency" />
      </label>
      <label v-if="currency === 'CNY'"><span>{{ t('admin.channels.form.pricingExchange') }}</span>
        <AntInput :value="options.cny_per_usd" type="number" inputmode="decimal" min="0.001" max="10000" step="any"
          @update:value="change({ cny_per_usd: Number($event) })" />
      </label>
      <label v-if="entry.billing_mode === 'video'"><span>{{ t('admin.channels.form.videoUnit') }}</span>
        <AntSelect :value="video?.unit ?? 'legacy'" :options="units" :aria-label="t('admin.channels.form.videoUnit')" @update:value="changeUnit" />
      </label>
    </div>
    <p v-if="currency === 'CNY'" class="pricing-currency-hint">{{ t('admin.channels.form.pricingCurrencyHint') }}</p>
    <div v-if="isDeepseek || (currency === 'CNY' && entry.billing_mode === 'token' && entry.models.length === 1)" class="flex flex-wrap gap-2">
      <AntButton v-if="currency === 'CNY' && entry.billing_mode === 'token' && entry.models.length === 1" size="small"
        :loading="converting" @click="convert">{{ t('admin.channels.form.convertOfficialPricing') }}</AntButton>
      <AntButton v-if="isDeepseek" size="small" @click="peak">{{ t('admin.channels.form.deepseekPeakPreset') }}</AntButton>
    </div>
    <AntAlert v-if="error" show-icon type="warning" :message="error" />
    <div v-if="entry.billing_mode === 'video' && video" class="space-y-2">
      <label v-if="video.unit === 'token'" class="flex flex-wrap items-center gap-2">
        <span>预留 Token 上限</span>
        <AntInput class="max-w-44" type="number" min="1" max="1000000000" step="1" :value="video.max_tokens" placeholder="可由分组指定"
          @update:value="change({ video: { ...video!, max_tokens: Number($event) || undefined } })" />
      </label>
      <VideoTiers :unit="video.unit" :model="entry.models.length===1 ? entry.models[0] : undefined" :model-value="video.tiers || []" @update:model-value="change({video:{...video!,tiers:$event}})" />
    </div>
  </div>
</template>

<style scoped>
.pricing-control-area { display: grid; gap: 8px; }
.pricing-currency-controls { display: flex; flex-wrap: wrap; gap: 8px 12px; }
.pricing-control-area label { display: grid; gap: 4px; min-width: 0; color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); }
.pricing-currency-controls label { flex: 0 1 176px; }
.pricing-control-area :deep(.ant-select) { width: 100%; }
.pricing-currency-hint { margin: 0; color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); }
.pricing-video-controls { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)) auto; gap: 8px; align-items: end; }
@media (max-width: 600px) {
  .pricing-currency-controls label { flex: 1 1 130px; }
  .pricing-video-controls { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .pricing-video-controls > .ant-btn { grid-column: -2 / -1; justify-self: end; }
}
</style>
