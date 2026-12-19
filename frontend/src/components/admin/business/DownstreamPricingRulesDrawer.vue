<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntTag from 'ant-design-vue/es/tag'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { useAppStore } from '@/stores/app'
import DownstreamDiscountTools from './DownstreamDiscountTools.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { businessAPI, type DownstreamPricingConfig, type DownstreamRateTier, type DownstreamPricingUpdate, type PricingImpact } from '@/api/admin/business'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const app = useAppStore()
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const config = ref<DownstreamPricingConfig | null>(null)
const groupRates = reactive<Record<number, number | null>>({})
const tiers = ref<DownstreamRateTier[]>([])
const selectedGroups = ref<number[]>([])
const savedSnapshot = ref('')
const initialGroupRates = ref<Record<number, number | null>>({})
const { data: preview, error: previewError, load: loadPreview, clear: clearPreview } = useBusinessRequest<PricingImpact>()

function formatField(value: number | string, info: { userTyping: boolean; input: string }) {
  return info.userTyping ? info.input : String(value ?? '')
}

function currentSnapshot() {
  return JSON.stringify({
    groupRates: Object.entries(groupRates).sort(([a], [b]) => Number(a) - Number(b)),
    tiers: tiers.value.map(tier => ({
      id: tier.id ?? null,
      name: tier.name,
      spend_threshold: tier.spend_threshold,
      discount_percent: tier.discount_percent,
    })),
  })
}
const isDirty = computed(() => !!savedSnapshot.value && currentSnapshot() !== savedSnapshot.value)
const groupIDs = computed(() => config.value?.groups.map(group => group.group_id) ?? [])
const allGroupsSelected = computed(() => groupIDs.value.length > 0 && groupIDs.value.every(id => selectedGroups.value.includes(id)))
const valid = computed(() => {
  if (!config.value || loading.value || !!error.value) return false
  if (Object.values(groupRates).some(rate => rate != null && (!Number.isFinite(rate) || rate <= 0 || rate > 100000 || Number(rate.toFixed(4)) !== rate))) return false
  const sorted = [...tiers.value].sort((a, b) => a.spend_threshold - b.spend_threshold)
  for (let i = 0; i < sorted.length; i++) {
    const tier = sorted[i]
    if (!tier.name.trim() || tier.name.trim().length > 32 || !Number.isFinite(tier.spend_threshold) || tier.spend_threshold <= 0 || tier.spend_threshold > 999_999_999_999 || !Number.isFinite(tier.discount_percent) || tier.discount_percent <= 0 || tier.discount_percent > 100 || Number(tier.discount_percent.toFixed(2)) !== tier.discount_percent) return false
    if (i > 0 && (tier.spend_threshold === sorted[i - 1].spend_threshold || tier.discount_percent > sorted[i - 1].discount_percent)) return false
    if (sorted.slice(0, i).some(previous => previous.name.trim().toLocaleLowerCase() === tier.name.trim().toLocaleLowerCase())) return false
  }
  return true
})

function rememberSnapshot() {
  savedSnapshot.value = currentSnapshot()
}
function buildRequest(): DownstreamPricingUpdate {
  const changedRates: Record<number, number | null> = {}
  for (const group of config.value?.groups ?? []) {
    const current = groupRates[group.group_id] ?? null
    const initial = initialGroupRates.value[group.group_id] ?? null
    if (current !== initial) changedRates[group.group_id] = current
  }
  return {
    group_rates: changedRates,
    tiers: [...tiers.value].sort((a, b) => a.spend_threshold - b.spend_threshold).map(tier => ({
      id: tier.id,
      name: tier.name.trim(),
      spend_threshold: tier.spend_threshold,
      discount_percent: tier.discount_percent,
    }))
  }
}
function previewPricing() {
  if (!valid.value || !isDirty.value || !props.open) return
  void loadPreview(signal => businessAPI.previewDownstreamPricing(buildRequest(), signal))
}
function toggleGroup(groupID: number) {
  selectedGroups.value = selectedGroups.value.includes(groupID)
    ? selectedGroups.value.filter(id => id !== groupID)
    : [...selectedGroups.value, groupID]
}
function toggleAllGroups() {
  selectedGroups.value = allGroupsSelected.value ? [] : [...groupIDs.value]
}
function applyDiscount(target: 'all' | 'selected', percent: number) {
  if (!config.value) return
  const targets = target === 'all' ? config.value.groups : config.value.groups.filter(group => selectedGroups.value.includes(group.group_id))
  for (const group of targets) {
    groupRates[group.group_id] = Number((group.group_rate_multiplier * percent / 100).toFixed(4))
  }
}
function addTier() {
  const sorted = [...tiers.value].sort((a, b) => a.spend_threshold - b.spend_threshold)
  const previous = sorted[sorted.length - 1]
  tiers.value.push({
    name: '',
    spend_threshold: previous ? previous.spend_threshold + 100 : 100,
    discount_percent: previous ? Math.max(1, previous.discount_percent - 5) : 95,
  })
}
function removeTier(index: number) {
  if (!tiers.value[index].pinned_count) tiers.value.splice(index, 1)
}
async function load() {
  loading.value = true
  error.value = ''
  savedSnapshot.value = ''
  try {
    const response = await businessAPI.downstreamPricing()
    config.value = response
    for (const key of Object.keys(groupRates)) delete groupRates[Number(key)]
    for (const group of response.groups) groupRates[group.group_id] = group.default_rate_multiplier
    initialGroupRates.value = Object.fromEntries(response.groups.map(group => [group.group_id, group.default_rate_multiplier]))
    tiers.value = response.tiers.map(tier => ({ ...tier }))
    clearPreview()
    selectedGroups.value = []
    rememberSnapshot()
  } catch (cause) {
    error.value = extractApiErrorMessage(cause, t('business.loadingFailed'))
  } finally {
    loading.value = false
  }
}
async function save() {
  if (!valid.value || !preview.value || !isDirty.value || saving.value) return
  saving.value = true
  try {
    await businessAPI.updateDownstreamPricing(buildRequest())
    app.showSuccess(t('business.pricingRulesSaved'))
    emit('saved')
    emit('close')
  } catch (cause) {
    app.showError(extractApiErrorMessage(cause, t('business.loadingFailed')))
  } finally {
    saving.value = false
  }
}
function close() {
  if (!saving.value) emit('close')
}
// 任何改动先撤销上次预览与保存资格，防止较慢的旧响应覆盖新结果。
watch(() => props.open && valid.value && isDirty.value ? JSON.stringify(buildRequest()) : '', (request, _, cleanup) => {
  clearPreview()
  if (!request) return
  const timer = setTimeout(previewPricing, 300)
  cleanup(() => clearTimeout(timer))
}, { flush: 'sync' })
watch(() => props.open, open => { if (open) void load() }, { immediate: true })
</script>

<template>
  <AntDrawer
    :open="open"
    :title="t('business.pricingRules')"
    width="min(100vw, 960px)"
    root-class-name="downstream-pricing-rules-drawer"
    :body-style="{ padding: '0' }"
    :footer-style="{ padding: '12px 24px max(12px, env(safe-area-inset-bottom))' }"
    :mask-closable="false"
    :closable="!saving"
    :keyboard="!saving"
    @close="close"
  >
    <div class="downstream-pricing-rules">
      <p class="downstream-pricing-intro">{{ t('business.pricingRulesHint') }}</p>
      <AntAlert v-if="error" type="error" show-icon :message="error">
        <template #action><AntButton type="link" @click="load">{{ t('business.refresh') }}</AntButton></template>
      </AntAlert>
      <div v-else-if="loading" class="downstream-pricing-loading">{{ t('common.loading') }}</div>
      <div v-else-if="config" class="downstream-pricing-config" :inert="saving || undefined">
        <section class="downstream-pricing-section">
          <div class="downstream-pricing-heading">
            <div>
              <h3>{{ t('business.ordinaryDownstreamRate') }}</h3>
              <p>{{ t('business.ordinaryDownstreamRateHint') }}</p>
            </div>
          </div>
          <DownstreamDiscountTools input-id="downstream-pricing-discount" :selected-count="selectedGroups.length"
            :disabled="saving || !config.groups.length" @apply="applyDiscount" />
          <div class="downstream-pricing-groups">
            <div class="downstream-pricing-grid downstream-pricing-grid-heading">
              <AntCheckbox :aria-label="t('business.group')" :checked="allGroupsSelected" :indeterminate="selectedGroups.length > 0 && !allGroupsSelected" @change="toggleAllGroups" />
              <span>{{ t('business.group') }}</span>
              <span>{{ t('business.publicRate') }}</span>
              <span>{{ t('business.ordinaryRate') }}</span>
            </div>
            <div v-for="group in config.groups" :key="group.group_id" class="downstream-pricing-grid downstream-pricing-row" :class="{ selected: selectedGroups.includes(group.group_id) }">
              <AntCheckbox :aria-label="group.group_name" :checked="selectedGroups.includes(group.group_id)" @change="toggleGroup(group.group_id)" />
              <div class="downstream-pricing-group-name">
                <PlatformBrandIcon :platform="group.platform" :size="19" />
                <span>{{ group.group_name }}</span>
              </div>
              <span class="downstream-pricing-public-rate">{{ group.group_rate_multiplier }}×</span>
              <div class="downstream-pricing-rate-input">
                <AntInputNumber
                  :aria-label="`${group.group_name} ${t('business.ordinaryRate')}`"
                  :value="groupRates[group.group_id] ?? undefined"
                  :min="0.0001"
                  :max="100000"
                  :formatter="formatField" :precision="4"
                  :controls="false"
                  :placeholder="String(group.group_rate_multiplier)"
                  @update:value="groupRates[group.group_id] = $event == null ? null : Number($event)"
                />
                <span>×</span>
                <AntButton v-if="groupRates[group.group_id] != null" type="link" size="small" @click="groupRates[group.group_id] = null">
                  {{ t('business.followPublicRate') }}
                </AntButton>
              </div>
            </div>
            <div v-if="!config.groups.length" class="downstream-pricing-empty">{{ t('business.noPricingGroups') }}</div>
          </div>
        </section>

        <section class="downstream-pricing-section">
          <div class="downstream-pricing-heading">
            <div>
              <h3>{{ t('business.downstreamTiers') }}</h3>
              <p>{{ t('business.downstreamTiersHint') }}</p>
            </div>
            <AntButton :disabled="tiers.length >= 20" @click="addTier"><template #icon><PlusOutlined /></template>{{ t('business.addTier') }}</AntButton>
          </div>
          <div v-if="tiers.length" class="downstream-tier-list">
            <div class="downstream-tier-grid downstream-tier-grid-heading">
              <span>{{ t('business.tierName') }}</span>
              <span>{{ t('business.lifetimeSpendThreshold') }}</span>
              <span>{{ t('business.tierDiscountPercent') }}</span>
              <span></span>
            </div>
            <div v-for="(tier, index) in tiers" :key="tier.id ?? `new-${index}`" class="downstream-tier-grid downstream-tier-row">
              <AntInput :aria-label="t('business.tierName')" v-model:value="tier.name" :placeholder="t('business.tierNamePlaceholder')" />
              <AntInputNumber :aria-label="t('business.lifetimeSpendThreshold')" v-model:value="tier.spend_threshold" :min="0.00000001" :max="999999999999" :formatter="formatField" :precision="8" :controls="false" />
              <div class="downstream-pricing-rate-input">
                <AntInputNumber :aria-label="t('business.tierDiscountPercent')" v-model:value="tier.discount_percent" :min="0.01" :max="100" :formatter="formatField" :precision="2" :controls="false" />
                <span>%</span>
              </div>
              <span :title="tier.pinned_count ? t('business.pinnedTier', { count: tier.pinned_count }) : undefined">
                <AntButton danger type="text" :disabled="!!tier.pinned_count" :aria-label="t('business.removeTier')" @click="removeTier(index)"><template #icon><DeleteOutlined /></template></AntButton>
              </span>
            </div>
          </div>
          <div v-else class="downstream-pricing-empty">{{ t('business.noTiers') }}</div>
          <p v-if="!valid && tiers.length" class="downstream-pricing-validation" role="alert">{{ t('business.tierValidation') }}</p>
        </section>
      </div>
    </div>
    <template #footer>
      <div v-if="isDirty && valid" class="pricing-impact" role="status">
        <template v-if="previewError">
          <span class="downstream-pricing-validation">{{ previewError }}</span>
          <AntButton type="link" size="small" @click="previewPricing">{{ t('business.refresh') }}</AntButton>
        </template>
        <template v-else-if="preview">
          <strong>{{ t('business.pricingPreview') }}</strong>
          <span v-if="!preview.affected_users">{{ t('business.noCurrentImpact') }}</span>
          <template v-else>
            <AntTag color="blue">{{ t('business.affectedUsers', { count: preview.affected_users }) }}</AntTag>
            <AntTag>{{ t('business.affectedGroups', { count: preview.affected_groups }) }}</AntTag>
            <AntTag>{{ t('business.priceChanges', { count: preview.price_changes }) }}</AntTag>
            <AntTag v-if="preview.tier_changes">{{ t('business.tierChanges', { count: preview.tier_changes }) }}</AntTag>
          </template>
          <div v-if="preview.transitions.length" class="transitions">
            <div v-for="(change, i) in preview.transitions" :key="i">
              <span>{{ change.before || t('business.ordinaryDownstream') }} {{ change.old_discount }}% → {{ change.after || t('business.ordinaryDownstream') }} {{ change.new_discount }}%</span>
              <span>{{ t('business.tierPath', { count: change.users }) }}</span>
            </div>
          </div>
        </template>
        <span v-else>{{ t('business.previewingPricing') }}</span>
      </div>
      <div class="downstream-pricing-footer">
        <span v-if="isDirty" class="downstream-pricing-dirty" role="status">{{ Object.keys(buildRequest().group_rates).length ? t('business.changedGroups', { count: Object.keys(buildRequest().group_rates).length }) : t('admin.groups.unsavedChanges') }}</span>
        <div>
          <AntButton :disabled="saving" @click="close">{{ t('common.cancel') }}</AntButton>
          <AntButton type="primary" :disabled="!valid || !isDirty || !preview" :loading="saving" @click="save">{{ t('common.save') }}</AntButton>
        </div>
      </div>
    </template>
  </AntDrawer>
</template>

<style scoped>
.downstream-pricing-rules { display: grid; grid-template-columns: minmax(0, 1fr); gap: 20px; padding: 18px 24px 24px; color: var(--ikun-text); font-family: var(--ikun-font-ui); }
.downstream-pricing-section + .downstream-pricing-section { margin-top: 24px; }
.downstream-pricing-grid-heading, .downstream-tier-grid-heading { background: var(--ikun-nav-hover); }
.downstream-pricing-row.selected { background: color-mix(in srgb, var(--ikun-accent) 7%, transparent); }
.downstream-pricing-row .ant-btn-link { padding-inline: 5px; background: transparent; border-color: transparent; }
.downstream-pricing-heading > .ant-btn { flex: none; }
.downstream-pricing-section :deep(.ant-input-number-input) { font-variant-numeric: tabular-nums; }
.downstream-pricing-intro, .downstream-pricing-heading p { margin: 0; color: var(--ikun-muted); font-size: 13px; line-height: 1.5; }
.downstream-pricing-heading p { margin-block-start: 5px; }
.pricing-impact { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; max-height: 24vh; overflow: auto; margin-bottom: 10px; padding: 8px 12px; font-size: 13px; border: 1px solid var(--ikun-line); border-radius: 7px; background: color-mix(in srgb, var(--ikun-accent) 5%, transparent); color: var(--ikun-text); }

.transitions { flex-basis: 100%; }
.transitions > div { display: flex; justify-content: space-between; gap: 12px; }
.transitions > div span:last-child { flex: none; }
.downstream-pricing-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 14px; margin-block-end: 16px; }
.downstream-pricing-heading h3 { margin: 0; color: var(--ikun-text); font-size: 16px; font-weight: 600; }
.downstream-pricing-grid { display: grid; grid-template-columns: 28px minmax(200px, 1fr) 120px minmax(230px, 1.2fr); align-items: center; gap: 12px; }
.downstream-pricing-grid-heading { padding: 9px 12px; border-block-end: 1px solid var(--ikun-line); color: var(--ikun-muted); font-size: 13px; }
.downstream-pricing-row { min-height: 58px; padding: 8px 12px; border-block-end: 1px solid var(--ikun-line); }
.downstream-pricing-row:last-child { border-block-end: 0; }
.downstream-pricing-group-name { display: flex; align-items: center; gap: 9px; min-width: 0; color: var(--ikun-text); font-size: 14px; }
.downstream-pricing-group-name span { overflow-wrap: anywhere; }
.downstream-pricing-public-rate { color: var(--ikun-muted); font-variant-numeric: tabular-nums; }
.downstream-pricing-rate-input { display: flex; align-items: center; gap: 8px; min-width: 0; }
.downstream-pricing-rate-input :deep(.ant-input-number) { width: 140px; }
.downstream-pricing-rate-input > span { color: var(--ikun-muted); }
.downstream-pricing-groups, .downstream-tier-list { overflow: hidden; border: 1px solid var(--ikun-line); border-radius: 7px; }
.downstream-pricing-empty, .downstream-pricing-loading { padding: 26px 14px; color: var(--ikun-muted); text-align: center; }
.downstream-tier-grid { display: grid; grid-template-columns: minmax(130px, 1fr) minmax(170px, 1fr) minmax(150px, 0.8fr) 36px; align-items: center; gap: 12px; }
.downstream-tier-grid-heading { padding: 9px 12px; border-block-end: 1px solid var(--ikun-line); color: var(--ikun-muted); font-size: 13px; }
.downstream-tier-row { min-height: 56px; padding: 8px 12px; border-block-end: 1px solid var(--ikun-line); }
.downstream-tier-row:last-child { border-block-end: 0; }
.downstream-tier-row :deep(.ant-input-number) { width: 100%; }
.downstream-pricing-validation { margin: 12px 0 0; color: var(--ikun-error, #cf1322); font-size: 13px; }
.downstream-pricing-footer { display: flex; align-items: center; justify-content: space-between; gap: 12px; font-family: var(--ikun-font-ui); }
.downstream-pricing-footer > div { display: flex; gap: 8px; margin-inline-start: auto; }
.downstream-pricing-footer .ant-btn { min-width: 80px; }
.downstream-pricing-dirty { color: var(--ikun-vendor-warning); font-size: 13px; }
:global(.downstream-pricing-rules-drawer .ant-drawer-content) { background: var(--ikun-panel); color: var(--ikun-text); }
:global(.downstream-pricing-rules-drawer .ant-drawer-header), :global(.downstream-pricing-rules-drawer .ant-drawer-footer) { border-color: var(--ikun-line); }
:global(.downstream-pricing-rules-drawer .ant-drawer-header) { padding: 16px 24px; }
:global(.downstream-pricing-rules-drawer .ant-drawer-header-title) { flex-direction: row-reverse; gap: 12px; }
:global(.downstream-pricing-rules-drawer .ant-drawer-close) { margin: 0; }
:global(.downstream-pricing-rules-drawer .ant-drawer-body) { overscroll-behavior: contain; }
:global(.downstream-pricing-rules-drawer .ant-drawer-footer) { background: var(--ikun-panel); }
:global(.downstream-pricing-rules-drawer .ant-btn) { font-family: var(--ikun-font-ui); }
@media (max-width: 760px) {
  .downstream-pricing-rules { padding: 16px 14px 20px; }
  .downstream-pricing-heading { flex-wrap: wrap; gap: 8px; }
  .downstream-pricing-grid { grid-template-columns: 26px minmax(130px, 1fr) 78px minmax(150px, 1fr); gap: 8px; }
  .downstream-tier-grid { grid-template-columns: minmax(100px, 1fr) minmax(120px, 1fr) minmax(110px, 0.8fr) 30px; gap: 7px; }
  .downstream-pricing-rate-input :deep(.ant-input-number) { width: 100%; }
  .downstream-pricing-footer { flex-wrap: wrap; }
  :global(.downstream-pricing-rules-drawer .ant-drawer-header) { padding: 14px; }
  :global(.downstream-pricing-rules-drawer .ant-drawer-footer) { padding-inline: 14px !important; }
}
@media (max-width: 660px) {
  .downstream-pricing-grid { grid-template-columns: 22px minmax(0, 1fr) auto; gap: 8px; }
  .downstream-pricing-grid-heading > span:last-child { display: none; }
  .downstream-pricing-row .downstream-pricing-rate-input { grid-column: 2 / -1; flex-wrap: wrap; }
  .downstream-pricing-row :deep(.ant-input-number) { width: 102px; }
  .downstream-pricing-grid > div, .downstream-tier-grid > * { min-width: 0; }
  .downstream-tier-grid { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 32px; }
  .downstream-tier-grid-heading > :first-child { display: none; }
  .downstream-tier-row > .ant-input { grid-column: 1 / 3; }
  .downstream-tier-row > span { grid-column: 3; grid-row: 1; }
  .downstream-tier-row { padding-block: 12px; }
}
</style>
