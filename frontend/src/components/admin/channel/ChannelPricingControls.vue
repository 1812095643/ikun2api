<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import channelsAPI, { type ChannelPricingOptions, type ChannelVideoRateTier } from '@/api/admin/channels'
import { extractApiErrorMessage } from '@/utils/apiError'
import { perTokenToMTok } from './types'
import type { PricingFormEntry } from './types'

const props = defineProps<{ entry: PricingFormEntry; platform?: string }>()
const emit = defineEmits<{ update: [entry: PricingFormEntry] }>()
const { t } = useI18n()
const options = computed(() => props.entry.pricing_options ?? {})
const currency = computed(() => options.value.currency ?? 'USD')
const video = computed(() => options.value.video)
const units = computed(() => ['legacy', 'second', 'request'].map((value, i) => ({
  value, label: t('admin.channels.form.' + ['videoLegacy', 'videoSecond', 'videoRequest'][i]),
})))
const audio = computed(() => ['any','yes','no'].map((value, i) => ({
  value, label: t('admin.channels.form.' + ['anyVideoAudio','videoWithAudio','videoWithoutAudio'][i]),
})))
const sizes = computed(() => [{ value: '', label: t('admin.channels.form.anyVideoSize') }, ...['480p','720p','1080p'].map(value => ({ value, label: value }))])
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
    video: video.value && { ...video.value, tiers: video.value.tiers?.map(tier => ({ ...tier, price: convertPrice(tier.price) as number })) },
  }
  emit('update', next)
}
function changeUnit(value: unknown) {
  if (value === 'request' || value === 'second') change({ video: { unit: value, tiers: video.value?.tiers ?? [] } })
  if (value === 'legacy') change({ video: undefined })
}
function tier(index: number, value?: Partial<ChannelVideoRateTier>) {
  if (!video.value) return
  const tiers = [...(video.value.tiers ?? [])]
  if (index < 0) tiers.push({ price: 0 })
  else if (!value) tiers.splice(index, 1)
  else tiers[index] = { ...tiers[index], ...value }
  change({ video: { ...video.value, tiers } })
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
    if (!pricing.found) { error.value = t('admin.channels.form.pricePlaceholder'); return }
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
  <div class="mt-3 space-y-2 border-b border-gray-100 pb-3 dark:border-dark-600">
    <div class="grid gap-2 sm:grid-cols-3">
      <label><span class="input-label">{{ t('admin.channels.form.pricingCurrency') }}</span><Select :model-value="currency" :options="currencyChoices" @update:model-value="changeCurrency" /></label>
      <label v-if="currency === 'CNY'"><span class="input-label">{{ t('admin.channels.form.pricingExchange') }}</span>
        <input :value="options.cny_per_usd" type="number" min="0.001" max="10000" step="any" class="input"
          @input="change({ cny_per_usd: Number(($event.target as HTMLInputElement).value) })" />
      </label>
      <label v-if="entry.billing_mode === 'video'"><span class="input-label">{{ t('admin.channels.form.videoUnit') }}</span><Select :model-value="video?.unit ?? 'legacy'" :options="units" @update:model-value="changeUnit" /></label>
    </div>
    <p v-if="currency === 'CNY'" class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.pricingCurrencyHint') }}</p>
    <div class="flex flex-wrap gap-2">
      <button v-if="currency === 'CNY' && entry.billing_mode === 'token' && entry.models.length === 1" type="button" class="btn btn-secondary btn-sm"
        :disabled="converting" @click="convert">{{ t('admin.channels.form.convertOfficialPricing') }}</button>
      <button v-if="isDeepseek" type="button" class="btn btn-secondary btn-sm" @click="peak">{{ t('admin.channels.form.deepseekPeakPreset') }}</button>
    </div>
    <p v-if="error" role="alert" class="text-xs text-red-600">{{ error }}</p>
    <div v-if="entry.billing_mode === 'video' && video" class="space-y-2">
      <div class="flex items-center justify-between gap-2 text-sm">
        <span>{{ t('admin.channels.form.videoSpecific') }}</span>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="(video.tiers?.length ?? 0) >= 48" @click="tier(-1)">{{ t('admin.channels.form.addVideoRate') }}</button>
      </div>
      <div v-for="(item,i) in video.tiers" :key="i" class="grid grid-cols-2 items-end gap-2 sm:grid-cols-[1fr_.8fr_1fr_.8fr_auto]">
        <label><span class="input-label">{{ t('admin.channels.form.videoSize') }}</span><Select :model-value="item.resolution || ''" :options="sizes" @update:model-value="tier(i,{ resolution: String($event) })" /></label>
        <label><span class="input-label">{{ t('admin.channels.form.videoTime') }}</span>
          <input :value="item.seconds || ''" type="number" min="1" max="15" step="1" class="input" :placeholder="t('admin.channels.form.anyVideoTime')" @input="tier(i,{ seconds: Number(($event.target as HTMLInputElement).value) || undefined })" /></label>
        <label><span class="input-label">{{ t('admin.channels.form.videoAudio') }}</span><Select :model-value="item.audio == null ? 'any' : item.audio ? 'yes' : 'no'" :options="audio" @update:model-value="tier(i,{ audio: $event === 'any' ? undefined : $event === 'yes' })" /></label>
        <label><span class="input-label">{{ t('admin.channels.form.videoTierPrice') }} ({{ currency }})</span>
          <input :value="item.price" type="number" min="0" step="any" class="input" @input="tier(i,{ price: Number(($event.target as HTMLInputElement).value) })" /></label>
        <button type="button" class="btn btn-secondary" @click="tier(i)">{{ t('common.delete') }}</button>
      </div>
    </div>
  </div>
</template>
