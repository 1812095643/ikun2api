<template>
  <div class="pricing-interval" :class="{ 'is-empty': isEmpty }">
    <div class="interval-fields">
      <label v-if="mode !== 'token'">
        <span>{{ t(mode === 'image' || mode === 'video' ? 'admin.channels.form.resolution' : 'admin.channels.form.tierLabel') }}</span>
        <AntInput :value="interval.tier_label" :placeholder="mode === 'image' ? '1K / 2K / 4K / 8K' : undefined"
          @update:value="emitField('tier_label', $event)" />
      </label>
      <label>
        <span>{{ t('admin.channels.form.minTokens') }}</span>
        <AntInput :value="interval.min_tokens" type="number" min="0" @update:value="emitField('min_tokens', toInt($event))" />
      </label>
      <label>
        <span>{{ t('admin.channels.form.maxTokens') }} {{ t('admin.channels.form.inclusive') }}</span>
        <AntInput :value="interval.max_tokens ?? ''" type="number" min="0" placeholder="∞" @update:value="emitField('max_tokens', toIntOrNull($event))" />
      </label>
      <label v-for="{ key, label, isPrice } in fields" :key="key">
        <span>{{ t(label) }}</span>
        <AntInput :value="interval[key] ?? ''" type="number" inputmode="decimal" step="any" min="0" :suffix="isPrice ? currencyUnit : '×'"
          @update:value="emitField(key, $event)" />
      </label>
    </div>
    <AntButton type="text" danger :aria-label="t('common.remove')" :title="t('common.remove')" @click="emit('remove')">
      <template #icon><DeleteOutlined /></template>
    </AntButton>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import type { IntervalFormEntry } from './types'
import type { BillingMode } from '@/api/admin/channels'

const { t } = useI18n()

const props = defineProps<{
  interval: IntervalFormEntry
  mode: BillingMode
  platform?: string
  enableMultipliers?: boolean
  currency?: 'USD' | 'CNY'
}>()

const emit = defineEmits<{
  update: [interval: IntervalFormEntry]
  remove: []
}>()

const currencyUnit = computed(() => (props.currency === 'CNY' ? '¥' : '$') + (props.mode === 'token' ? '/M' : ''))
const fields = computed(() => {
  const field = (key: keyof IntervalFormEntry, label: string, isPrice = true) => ({ key, label: `admin.channels.form.${label}`, isPrice })
  if (props.mode !== 'token') return [field('per_request_price', props.mode === 'video' ? 'videoTierPrice' : 'perRequestPrice')]
  const openai = props.platform === 'openai'
  return [
    field('input_price', 'inputPrice'),
    field('output_price', 'outputPrice'),
    field('cache_read_price', 'cacheReadPriceShort'),
    field('cache_write_price', openai ? 'cacheWrite30mPrice' : 'cacheWrite5mPriceShort'),
    openai ? field('cache_write_12h_price', 'cacheWrite12hPriceShort') : field('cache_write_1h_price', 'cacheWrite1hPriceShort'),
    ...(props.enableMultipliers ? [
      field('input_multiplier', 'inputMultiplier', false),
      field('output_multiplier', 'outputMultiplier', false),
      field('cache_write_multiplier', 'cacheWriteMultiplier', false),
      field('cache_read_multiplier', 'cacheReadMultiplier', false),
    ] : []),
  ]
})

// 检测所有价格字段是否都为空
const isEmpty = computed(() => {
  const iv = props.interval
  return (iv.input_price == null || iv.input_price === '') &&
    (iv.output_price == null || iv.output_price === '') &&
    (iv.cache_write_price == null || iv.cache_write_price === '') &&
    (iv.cache_write_1h_price == null || iv.cache_write_1h_price === '') &&
    (iv.cache_write_12h_price == null || iv.cache_write_12h_price === '') &&
    (iv.cache_read_price == null || iv.cache_read_price === '') &&
    (iv.input_multiplier == null || iv.input_multiplier === '') &&
    (iv.output_multiplier == null || iv.output_multiplier === '') &&
    (iv.cache_write_multiplier == null || iv.cache_write_multiplier === '') &&
    (iv.cache_read_multiplier == null || iv.cache_read_multiplier === '') &&
    (iv.per_request_price == null || iv.per_request_price === '')
})

function emitField(field: keyof IntervalFormEntry, value: string | number | null) {
  emit('update', { ...props.interval, [field]: value === '' ? null : value })
}

function toInt(val: string): number {
  const n = Math.trunc(Number(val))
  return isNaN(n) ? 0 : n
}

function toIntOrNull(val: string): number | null {
  if (val === '') return null
  const n = Math.trunc(Number(val))
  return isNaN(n) ? null : n
}
</script>

<style scoped>
.pricing-interval {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 7px;
  padding: 8px;
  border: 1px solid var(--ikun-card-border);
  border-radius: 6px;
}
.pricing-interval.is-empty { border-color: color-mix(in srgb, #d48806 55%, var(--ikun-card-border)); }
.interval-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 120px), 1fr));
  align-items: end;
  gap: 7px;
}
.interval-fields label { display: grid; gap: 4px; min-width: 0; color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); }
</style>
