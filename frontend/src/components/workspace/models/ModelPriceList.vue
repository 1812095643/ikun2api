<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import Icon from '@/components/icons/Icon.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import type { BillingMode } from '@/constants/channel'
import { modelPlazaBillingUnit, modelPlazaUnitLevels, modelPlazaImageLevelLabel, modelPlazaUnitLevelKey, type ModelPlazaCurrency } from '@/utils/modelPlazaPricing'
import { modelOfferReferenceSummary, modelOfferSummary, offerPaidPrice } from './modelOfferPricing'
import ModelToolPrices from './ModelToolPrices.vue'

const props = defineProps<{ groups: ModelPlazaGroup[]; currency: ModelPlazaCurrency; creditsPerCny?: number }>()
const emit = defineEmits<{ detail: [group: ModelPlazaGroup, model: PlazaModel] }>()
const { t } = useI18n()
const billingModes: BillingMode[] = ['token', 'per_request', 'image', 'video']
const tokenColumns = [
  { key: 'input', label: 'table.input' },
  { key: 'output', label: 'table.output' },
  { key: 'cacheRead', label: 'workspace.cacheRead' },
  { key: 'cacheWrite', label: 'workspace.cacheWrite5m' },
] as const
function sectionImageLevels(mode: BillingMode, model: PlazaModel) {
  const levels = mode === 'image' ? modelPlazaUnitLevels(model) : []
  return levels.length <= 6 && levels.every(level => level.resolution || level.quality) ? levels : []
}

const list = computed(() => props.groups.map(group => ({
  group,
  rate: group.user_rate_multiplier ?? group.rate_multiplier,
  sections: billingModes.flatMap(mode => {
    const models = group.models.filter(model => (model.pricing?.billing_mode || 'token') === mode)
    if (!models.length) return []
    return [{ mode, rows: models.sort((a, b) => a.name.localeCompare(b.name)).map(model => {
      const price = modelOfferSummary(group, model, props.currency, props.creditsPerCny)
      const reference = modelOfferReferenceSummary(model)
      const token = 'input' in price
      const levels = sectionImageLevels(mode, model)
      return {
        model,
        imagePrices: levels.map(level => ({
          key: modelPlazaUnitLevelKey(level),
          label: modelPlazaImageLevelLabel(level, t),
          price: offerPaidPrice({ group, model }, level.value, 1, props.currency, props.creditsPerCny),
        })),
        amounts: [
          { label: 'paid', values: token ? tokenColumns.map(({ key }) => price[key]) : [price.unit],
            from: !token && price.hasLevels && price.unit !== '—' },
          { label: reference.source, values: token ? tokenColumns.map(({ key }) => reference[key]) : ['—'], from: false },
        ],
      }
    }) }]
  }),
})))
</script>

<template>
  <div class="price-list">
    <section v-for="{ group, rate, sections } in list" :key="group.id" class="price-group" :aria-label="group.name">
      <header class="price-group-head">
        <PlatformBrandIcon :platform="group.platform" />
        <h3>{{ group.name }}</h3>
        <span class="rate-pill">{{ rate }}×</span>
      </header>
      <section v-for="section in sections" :key="section.mode" :data-billing-mode="section.mode" class="price-section">
        <table class="compact-table" :class="{ 'token-table': section.mode === 'token' }">
          <caption>
            {{ t('modelPlaza.billingSections.' + section.mode) }}
            <span v-if="section.mode!=='video'">{{ t('modelPlaza.table.' + modelPlazaBillingUnit(section.mode).suffix) }}</span>
          </caption>
          <thead>
            <tr>
              <th scope="col" class="model-cell">{{ t('modelPlaza.table.model') }}</th>
              <th scope="col" class="kind-cell">{{ t('modelPlaza.workspace.priceType') }}</th>
              <template v-if="section.mode === 'token'">
                <th v-for="column in tokenColumns" :key="column.key" scope="col" :class="{ 'cache-cell': column.key.startsWith('cache') }">
                  {{ t('modelPlaza.' + column.label) }}
                </th>
              </template>
              <th v-else scope="col">{{ t('modelPlaza.workspace.unitPrice') }}</th>
              <th scope="col" class="action-cell"><span class="sr-only">{{ t('modelPlaza.workspace.details') }}</span></th>
            </tr>
          </thead>
          <tbody v-for="{ model, amounts, imagePrices } in section.rows" :key="model.platform + ':' + model.name">
            <tr v-for="(line, index) in amounts" :key="line.label" :class="index === 0 ? 'paid-line' : 'reference-line'">
              <th v-if="index === 0" scope="rowgroup" :rowspan="amounts.length" class="model-cell">
                <button type="button" class="name-button" @click="emit('detail', group, model)">
                  <PlatformBrandIcon v-if="model.platform && model.platform !== group.platform" :platform="model.platform" :size="16" />
                  <span>{{ model.name }}</span>
                </button>
              </th>
              <th scope="row" class="kind-cell" :title="line.label === 'original' ? t('modelPlaza.workspace.reference') : line.label === 'channelBaseShort' ? t('modelPlaza.workspace.channelBase') : undefined">
                {{ t('modelPlaza.workspace.' + line.label) }}
              </th>
              <td v-for="(amount, col) in line.values" :key="col" :class="{ 'cache-cell': col > 1 }">
                <dl v-if="index === 0 && imagePrices.length" class="unit-tiers">
                  <div v-for="tier in imagePrices" :key="tier.key"><dt>{{ tier.label }}</dt><dd>{{ tier.price }}</dd></div>
                </dl>
                <template v-else><span v-if="line.from" class="unit-prefix">{{ t('modelPlaza.workspace.from') }}</span>{{ amount }}<small v-if="section.mode==='video' && index===0"> / {{model.video_unit==='token'?'百万 Token':model.video_unit==='request'?'次':'秒'}}</small></template>
              </td>
              <td v-if="index === 0" :rowspan="amounts.length" class="action-cell">
                <AntButton type="text" size="small" class="detail-button" :aria-label="t('modelPlaza.workspace.detailsFor', { model: model.name })" @click="emit('detail', group, model)">
                  <span>{{ t('modelPlaza.workspace.details') }}</span><Icon name="chevronRight" size="xs" aria-hidden="true" />
                </AntButton>
              </td>
            </tr>
          </tbody>
        </table>
      </section>
      <ModelToolPrices v-if="group.tool_prices?.length" class="price-section" :group="group" :currency="currency"
        :credits-per-cny="creditsPerCny" embedded />
    </section>
  </div>
</template>

<style scoped>
.price-list { display: grid; gap: 20px; container-type: inline-size; }
.price-group { background: var(--ws-surface); border: 1px solid var(--ws-line); border-radius: 12px; overflow: hidden; }
.price-group-head { display: flex; align-items: center; gap: 9px; padding: 13px 15px; border-bottom: 1px solid var(--ws-line); }
.price-group-head h3 { min-width: 0; overflow-wrap: anywhere; font-weight: 650; font-size: 15px; }
.rate-pill { flex-shrink: 0; padding: 2px 6px; border-radius: 4px; background: var(--ws-soft); color: var(--ws-muted); font: 11px/1.5 ui-monospace, monospace; }
.price-section + .price-section { border-top: 1px solid var(--ws-line); }
.compact-table { table-layout: fixed; width: 100%; text-align: left; }
.compact-table caption { text-align: left; padding: 9px 15px; color: var(--ws-text); font-size: 12px; font-weight: 600; }
.compact-table caption span { color: var(--ws-muted); font-weight: 400; }
.compact-table thead { background: var(--ws-soft); }
.compact-table th, .compact-table td { padding: 2px 8px; text-align: right; vertical-align: middle; }
.compact-table thead th { padding-block: 8px; color: var(--ws-muted); font-size: 12px; font-weight: 550; }
.compact-table .model-cell { width: 36%; padding-left: 15px; text-align: left; }
.compact-table .kind-cell { width: 68px; text-align: left; }
.compact-table tbody .model-cell { font-size: 13px; font-weight: 600; }
.compact-table tbody .kind-cell { color: var(--ws-muted); font-size: 11px; font-weight: 500; line-height: 1.25; }
.compact-table tbody td:not(.action-cell) { color: var(--ws-text); font: 12px/1.5 ui-monospace, monospace; font-variant-numeric: tabular-nums; white-space: nowrap; }
.compact-table .paid-line > :not([rowspan]) { padding-top: 8px; }
.compact-table .paid-line td:not(.action-cell) { font-weight: 650; }
.compact-table .reference-line > * { padding-bottom: 8px; }
.compact-table .reference-line td:not(.action-cell) { color: var(--ws-muted); }
.compact-table tbody + tbody { border-top: 1px solid var(--ws-line); }
.compact-table tbody:hover { background: var(--ws-soft); }
.compact-table .action-cell { width: 60px; padding-right: 12px; }
.name-button { display: inline-flex; align-items: center; gap: 6px; max-width: 100%; text-align: left; }
.name-button > span:last-child { min-width: 0; overflow-wrap: anywhere; }
.name-button:hover, .detail-button.ant-btn:hover { color: var(--ws-primary); }
.name-button:focus-visible { outline: 2px solid var(--ws-primary); outline-offset: 3px; border-radius: 3px; }
.detail-button.ant-btn { display: inline-flex; gap: 2px; align-items: center; color: var(--ws-muted); font-size: 12px; min-height: 28px; padding-inline: 0; }
.unit-prefix { color: var(--ws-muted); font-family: system-ui, sans-serif; }
.unit-tiers { display: inline-grid; max-width: 100%; gap: 2px; padding-block: 2px; }
.unit-tiers > div { display: flex; justify-content: flex-end; align-items: baseline; flex-wrap: wrap; column-gap: 8px; }
.unit-tiers dt { color: var(--ws-muted); font: 11px/1.35 system-ui, sans-serif; white-space: normal; }
@container (max-width: 510px) {
  .compact-table .cache-cell { display: none; }
  .compact-table .action-cell { width: 49px; padding-right: 8px; }
  .detail-button :deep(svg) { display: none; }
}
@container (max-width: 390px) {
  .compact-table th, .compact-table td { padding-inline: 5px; }
  .compact-table .model-cell { width: 32%; padding-left: 9px; }
  .compact-table .kind-cell { width: 54px; }
  .compact-table .action-cell { width: 42px; }
}
</style>
