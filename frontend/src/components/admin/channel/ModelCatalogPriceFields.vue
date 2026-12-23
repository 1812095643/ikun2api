<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import { UndoOutlined, RightOutlined } from '@ant-design/icons-vue'
import { imageFields, longFields, priorityFields, standardFields, type CatalogPrices, type CatalogPrice, type PriceField } from '@/api/admin/modelMetadata'
import { displayPrices, priceUnit } from './catalogPrices'

const props = defineProps<{ current?: CatalogPrice; busy: boolean; changed: boolean }>()
defineEmits<{ restore: [] }>()
const values = defineModel<CatalogPrices>('values', { required: true })
const provider = defineModel<string>('provider', { required: true })
const mode = defineModel<string>('mode', { required: true })
const pin = defineModel<boolean>('pin', { required: true })
const { t } = useI18n()
const label = (k: string) => t('admin.channels.metadata.' + k)
const base = computed(() => displayPrices(props.current?.base))
const peakWindows = computed(() => props.current?.peak_schedule?.periods
  .map(p => p.start_time.slice(0, 5) + '–' + p.end_time.slice(0, 5)).join('、'))
const preview = computed(() => {
  const v = values.value
  const calc = (value: number | undefined, multiplier?: number) => value == null ? '—' : Number((value * (multiplier ?? 1)).toPrecision(10))
  const row = (title: string, input = 1, output = 1, read = input) => ({
    title, input: calc(v.input_price, input), output: calc(v.output_price, output), read: calc(v.cache_read_price, read),
  })
  const result = []
  if (peakWindows.value && v.peak_multiplier && v.peak_multiplier > 1) {
    result.push(row(label('peakPrice'), v.peak_multiplier, v.peak_multiplier))
  }
  if (v.threshold) {
    const inclusive = ['xai', 'zhipu'].includes(provider.value)
    if (v.short_output_threshold) {
      result.push(row(label('longReply') + ' ≥ ' + v.short_output_threshold, v.short_input_multiplier, v.short_output_multiplier))
    }
    result.push(row((inclusive ? '≥ ' : '> ') + v.threshold.toLocaleString(), v.long_input_multiplier, v.long_output_multiplier, v.long_read_multiplier))
    if (v.second_threshold) result.push(row('> ' + v.second_threshold.toLocaleString(), v.second_input_multiplier, v.second_output_multiplier))
  }
  return result
})
const sets = computed<{ key: string; fields: readonly PriceField[] }[]>(() => [
  { key: 'contextTier', fields: longFields.filter(field => !field.startsWith('short_') || provider.value === 'zhipu' || !!values.value.short_output_threshold) },
  { key: 'priorityTier', fields: priorityFields },
  { key: 'imageTier', fields: [...imageFields, 'cache_storage_price'] },
])
const modes = ['chat', 'responses', 'completion', 'embedding', 'rerank', 'image_generation', 'audio_transcription'].map(value => ({ value }))
const providers = ['anthropic', 'openai', 'gemini', 'deepseek', 'dashscope', 'zhipu', 'minimax', 'moonshot', 'xai', 'typesafe', 'custom'].map(value => ({ value }))
</script>

<template>
  <section class="price-sheet">
    <header>
      <strong>{{ label('defaultPrice') }}</strong>
      <small>USD / 1M Token</small>
      <AntButton v-if="current?.source === 'manual' && !changed" type="link" size="small" :disabled="busy" @click="$emit('restore')">
        <template #icon><UndoOutlined /></template>
        {{ label(current.base_hash ? 'restorePrice' : 'removePrice') }}
      </AntButton>
      <AntButton v-else-if="current?.source === 'catalog' && (!changed || pin)" type="link" size="small" @click="pin = !pin">
        {{ label(pin ? 'unpin' : 'pin') }}
      </AntButton>
    </header>
    <div class="price-grid">
      <label v-for="field in standardFields" :key="field" class="channel-field">
        <span>{{ label(field) }}</span>
        <AntInputNumber v-model:value="values[field]" :controls="false" :min="0" :placeholder="field === 'input_price' || field === 'output_price' ? '0.00' : '—'" />
        <small v-if="base[field] != null && values[field] !== base[field]">{{ label('catalog') }} {{ base[field] }}</small>
      </label>
    </div>
    <div v-if="peakWindows" class="peak-rule">
      <label class="channel-field">
        <span>{{ label('peak_multiplier') }} ×</span>
        <AntInputNumber v-model:value="values.peak_multiplier" :min="1" :max="1000" :controls="false" placeholder="1" />
      </label>
      <p>{{ label('peakWindows') }} {{ peakWindows }}<br>{{ label('peakHint') }}</p>
    </div>
    <table v-if="preview.length" class="tier-preview">
      <thead><tr>
        <th>{{ label('effectivePrice') }}</th><th>{{ label('input_price') }}</th>
        <th>{{ label('output_price') }}</th><th>{{ label('cache_read_price') }}</th>
      </tr></thead>
      <tbody>
        <tr v-for="row in preview" :key="row.title">
          <td>{{ row.title }}</td><td>{{ row.input }}</td><td>{{ row.output }}</td><td>{{ row.read }}</td>
        </tr>
      </tbody>
    </table>
    <details v-for="set in sets" :key="set.key">
      <summary>
        <RightOutlined />{{ label(set.key) }}
        <small>{{ set.fields.filter(k => values[k] != null).map(k => label(k) + ' ' + Number(values[k]?.toPrecision(7))).join(' · ') }}</small>
      </summary>
      <div class="price-grid">
        <label v-for="field in set.fields" :key="field" class="channel-field">
          <span>{{ label(field) }} <small v-if="priceUnit(field) !== 'USD / 1M'">{{ priceUnit(field) }}</small></span>
          <AntInputNumber v-model:value="values[field]" :min="0" :controls="false" placeholder="—" />
          <small v-if="base[field] != null && values[field] !== base[field]">{{ label('catalog') }} {{ base[field] }}</small>
        </label>
      </div>
      <p v-if="set.key === 'priorityTier'">{{ label('fastHint') }}</p>
      <p v-if="set.key === 'contextTier'">{{ label('contextHint') }}</p>
    </details>
    <details>
      <summary><RightOutlined />{{ label('priceModel') }} <small>{{ provider || 'custom' }} · {{ mode }}</small></summary>
      <div class="price-grid">
        <label class="channel-field">
          <span>{{ label('provider') }}</span>
          <AntAutoComplete v-model:value="provider" :options="providers" placeholder="custom" />
        </label>
        <label class="channel-field">
          <span>{{ label('mode') }}</span>
          <AntAutoComplete v-model:value="mode" :options="modes" />
        </label>
      </div>
    </details>
    <p>{{ label(changed || current?.source === 'manual' ? 'manualHint' : 'catalogHint') }}</p>
  </section>
</template>

<style scoped>
.price-sheet { padding: 14px 16px 10px; border: 1px solid var(--ikun-card-border); border-radius: 10px; background: color-mix(in srgb, var(--ikun-accent) 3%, var(--ikun-panel)); }
header, summary { display: flex; align-items: center; gap: 8px; }
header { min-height: 24px; }
header strong { font-size: 14px; font-weight: 600; }
header :deep(.ant-btn) { margin-inline-start: auto; padding: 0; font-size: 12px; }
.price-grid { display: grid; grid-template-columns: repeat(3,minmax(0,1fr)); gap: 9px 14px; margin-block: 10px 14px; }
.price-grid :deep(.ant-input-number) { width: 100%; font-variant-numeric: tabular-nums; }
.price-grid .channel-field { gap: 4px; min-width: 0; }
.peak-rule { display: flex; flex-wrap: wrap; align-items: end; gap: 4px 14px; margin-block: 10px; }
.peak-rule .channel-field { width: 124px; gap: 4px; }
.peak-rule :deep(.ant-input-number) { width: 100%; }
.tier-preview { width: 100%; margin: 8px 0 12px; font-size: 12px; text-align: end; font-variant-numeric: tabular-nums; }
.tier-preview :is(th,td) { padding: 4px 6px; text-align: end; }
.tier-preview :is(th,td):first-child { text-align: start; }
.tier-preview th { font-weight: 400; color: var(--ikun-muted); }
.tier-preview td { background: var(--ikun-nav-hover); }
details { border-top: 1px solid var(--ikun-card-border); }
summary { line-height: 34px; cursor: pointer; list-style: none; }
summary::-webkit-details-marker { display: none; }
summary :deep(.anticon) { font-size: 10px; transition: transform .18s ease; }
details[open] summary :deep(.anticon) { transform: rotate(90deg); }
small, p { font-size: 12px; color: var(--ikun-muted); }
summary small { margin-inline-start: auto; min-width: 0; flex: 0 1 auto; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; max-width: 58%; }
p { line-height: 1.6; margin: 4px 0; }
@media (max-width: 540px) {
  .price-grid { grid-template-columns: repeat(2, minmax(0,1fr)); }
  header { flex-wrap: wrap; }
  .price-sheet { padding-inline: 10px; }
  summary small { max-width: 43%; }
}
</style>
