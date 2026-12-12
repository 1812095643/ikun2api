<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import { modelPlazaPaidPrice, type ModelPlazaCurrency } from '@/utils/modelPlazaPricing'

const props = defineProps<{
  group: ModelPlazaGroup
  currency: ModelPlazaCurrency
  creditsPerCny?: number
  embedded?: boolean
}>()
const { t } = useI18n()
const titleId = useId()
const icons = { search: 'search', fetch: 'globe', ocr: 'document', tts: 'play', asr: 'chat' } as const
const rate = computed(() => Math.max(0, props.group.user_rate_multiplier ?? props.group.rate_multiplier))
const rows = computed(() => {
  const price = (amount: number) => modelPlazaPaidPrice(amount, 1, props.currency, props.creditsPerCny)
  return (props.group.tool_prices ?? []).map(tool => ({
    ...tool,
    name: t('modelPlaza.toolPrices.names.' + tool.tool),
    unitLabel: t('modelPlaza.toolPrices.units.' + tool.unit),
    base: price(tool.unit_price),
    paid: price(tool.unit_price * rate.value),
  }))
})
</script>

<template>
  <section class="tool-prices" :class="{ 'tool-prices-embedded': embedded }" :aria-labelledby="titleId">
    <header class="tool-price-head">
      <div class="tool-price-title">
        <span class="provider-mark"><PlatformBrandIcon platform="deepseek" :size="20" /></span>
        <component :is="embedded ? 'h4' : 'h3'" :id="titleId" class="tool-heading">{{ t('modelPlaza.toolPrices.title') }}</component>
      </div>
      <div v-if="!embedded" class="tool-group">
        <span class="group-name" :title="group.name">{{ group.name }}</span>
        <span class="group-rate">{{ rate }}×</span>
      </div>
    </header>
    <table class="tool-table" :aria-labelledby="titleId">
      <thead>
        <tr>
          <th scope="col" class="tool-cell">{{ t('modelPlaza.toolPrices.tool') }}</th>
          <th scope="col" class="unit-cell">{{ t('modelPlaza.toolPrices.unit') }}</th>
          <th scope="col" class="base-cell">{{ t('modelPlaza.toolPrices.base') }}</th>
          <th scope="col" class="paid-cell">{{ t('modelPlaza.toolPrices.paid') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.tool">
          <th scope="row" class="tool-cell">
            <div class="tool-name">
              <span class="tool-icon"><Icon :name="icons[row.tool]" size="sm" aria-hidden="true" /></span>
              <span class="tool-label">{{ row.name }}<code class="tool-endpoint">{{ row.path }}</code></span>
            </div>
          </th>
          <td class="unit-cell">{{ row.unitLabel }}</td>
          <td class="base-cell tool-amount">{{ row.base }}</td>
          <td class="paid-cell tool-amount">
            {{ row.paid }}<span class="mobile-unit">{{ row.unitLabel }}</span>
          </td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.tool-prices {
  container-type: inline-size;
  overflow: hidden;
  border: 1px solid var(--ws-line);
  border-radius: 12px;
  background: var(--ws-surface);
}
.tool-prices-embedded { border: 0; border-radius: 0; }
.tool-price-head, .tool-price-title, .tool-group, .tool-name { display: flex; align-items: center; gap: 10px; min-width: 0; }
.tool-price-head { justify-content: space-between; flex-wrap: wrap; padding: 12px 16px; }
.tool-heading { font-size: 15px; font-weight: 650; letter-spacing: -.15px; }
.provider-mark, .tool-icon { display: grid; place-items: center; flex-shrink: 0; background: var(--ws-soft); color: var(--ws-primary); }
.provider-mark { width: 34px; height: 34px; border-radius: 8px; }
.tool-group { max-width: 100%; gap: 7px; color: var(--ws-muted); font-size: 12px; }
.group-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 22ch; }
.group-rate { flex: 0 0 auto; padding: 3px 7px; border-radius: 5px; background: var(--ws-soft); color: var(--ws-text); font: 11px/1.4 ui-monospace, monospace; }
.tool-table { table-layout: fixed; width: 100%; text-align: left; }
.tool-table th, .tool-table td { padding: 7px 13px; vertical-align: middle; overflow-wrap: anywhere; }
.tool-table thead { background: var(--ws-soft); }
.tool-table thead th { font-weight: 550; font-size: 12px; color: var(--ws-muted); }
.tool-table tbody tr + tr { border-top: 1px solid var(--ws-line); }
.tool-table .tool-cell { width: 44%; padding-left: 16px; }
.tool-icon { width: 29px; height: 29px; border-radius: 6px; }
.tool-label { font-size: 13px; font-weight: 600; line-height: 1.35; }
.tool-endpoint { display: block; margin-top: 2px; color: var(--ws-muted); font-size: 11px; font-weight: 400; }
.tool-table .unit-cell, .tool-table .base-cell { color: var(--ws-muted); font-size: 12px; }
.tool-table .base-cell, .tool-table .paid-cell { text-align: right; }
.tool-table .paid-cell { padding-right: 16px; }
.tool-amount { font: 12px/1.4 ui-monospace, monospace; font-variant-numeric: tabular-nums; }
.tool-table tbody .paid-cell { background: color-mix(in srgb, var(--ws-soft) 45%, transparent); font-weight: 650; }
.mobile-unit { display: none; }
@container (max-width: 500px) {
  .tool-table th, .tool-table td { padding-inline: 8px; }
  .tool-table .tool-cell { width: 48%; padding-left: 10px; }
  .tool-table .paid-cell { padding-right: 10px; }
  .tool-icon, .tool-table .unit-cell { display: none; }
  .mobile-unit { display: block; margin-top: 2px; color: var(--ws-muted); font: 400 11px/1.25 system-ui, sans-serif; }
}
</style>
