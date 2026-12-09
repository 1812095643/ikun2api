<script setup lang="ts">
import { computed, shallowRef, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group, GroupPlatform } from '@/types'
import { listPlatformIds } from '@/constants/platformCatalog'
import GroupPriceChangeBadge from '@/components/common/GroupPriceChangeBadge.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCollapse, { CollapsePanel as AntCollapsePanel } from 'ant-design-vue/es/collapse'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import { SearchOutlined } from '@ant-design/icons-vue'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformLabel } from '@/utils/platformColors'

const props = defineProps<{
  groups: Group[]
  userRates: Record<number, number>
  loading: boolean
  failed: boolean
  ratesFailed: boolean
  utcOffset?: string
}>()
const emit = defineEmits<{ close: []; retry: [] }>()
const { t, locale } = useI18n()
const query = shallowRef('')
const headingId = useId()
const currency = computed(() =>
  new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', maximumFractionDigits: 6 })
)
const number = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 8 }))
const timezone = computed(() => serverTimezoneLabel(props.utcOffset))
const limitPeriods = [
  { label: 'keys.groupCatalog.daily', field: 'daily_limit_usd' },
  { label: 'keys.groupCatalog.weekly', field: 'weekly_limit_usd' },
  { label: 'keys.groupCatalog.monthly', field: 'monthly_limit_usd' },
] as const

function getVendor(platform: GroupPlatform): GroupPlatform {
  return platform === 'openai_bps' ? 'openai' : platform
}

function groupLimits(group: Group) {
  const limits: string[] = []
  if (group.rpm_limit && group.rpm_limit > 0) {
    limits.push(t('keys.groupCatalog.perMinute', { value: number.value.format(group.rpm_limit) }))
  }
  for (const { label, field } of limitPeriods) {
    const amount = group[field]
    if (amount != null && amount > 0) limits.push(t(label) + ' ' + currency.value.format(amount))
  }
  if (group.max_reasoning_effort) {
    limits.push(t('keys.groupCatalog.reasoningCap', { value: group.max_reasoning_effort }))
  }
  return limits
}

function groupAccess(group: Group) {
  const claudeOnly = group.claude_code_only
    ? t(group.platform === 'anthropic' && group.allow_claude_desktop
      ? 'keys.groupCatalog.claudeCodeAndDesktop'
      : 'keys.groupCatalog.claudeCodeOnly')
    : ''
  return {
    label: group.bridge_required
      ? t('keys.groupCatalog.bridgeRequired')
      : claudeOnly || t('keys.groupCatalog.externalAllowed'),
    restricted: !!group.bridge_required || !!claudeOnly,
    additional: group.bridge_required ? claudeOnly : '',
    fallback: !!claudeOnly && group.fallback_group_id != null,
  }
}

const catalog = computed(() => {
  const term = query.value.trim().toLocaleLowerCase(locale.value)
  const items = props.groups.flatMap((group) => {
    const vendor = getVendor(group.platform)
    const vendorName = vendor === 'composite' ? t('keys.groupCatalog.compositeVendor') : platformLabel(vendor)
    const searchable = [group.name, group.description, group.platform, platformLabel(group.platform), vendorName]
    if (term && !searchable.some((text) => text?.toLocaleLowerCase(locale.value).includes(term))) return []
    const personalRate = props.ratesFailed ? null : props.userRates[group.id] ?? null
    return [{
      group, vendor, vendorName, personalRate,
      rate: personalRate ?? group.rate_multiplier,
      peak: formatPeakRateWindow(group, timezone.value),
      access: groupAccess(group),
      limits: groupLimits(group),
    }]
  })
  const sections = new Map<GroupPlatform, { vendor: GroupPlatform; name: string; entries: typeof items }>()
  for (const entry of items) {
    const section = sections.get(entry.vendor)
    if (section) section.entries.push(entry)
    else sections.set(entry.vendor, { vendor: entry.vendor, name: entry.vendorName, entries: [entry] })
  }
  const vendorOrder = [...new Set(listPlatformIds().map(getVendor)), 'composite']
  const rank = (vendor: GroupPlatform) => {
    const index = vendorOrder.indexOf(vendor)
    return index === -1 ? vendorOrder.length : index
  }
  for (const section of sections.values()) {
    section.entries.sort((a, b) => a.rate - b.rate ||
      a.group.name.localeCompare(b.group.name, locale.value) || a.group.id - b.group.id)
  }
  return {
    count: items.length,
    sections: [...sections.values()].sort((a, b) =>
      rank(a.vendor) - rank(b.vendor) || a.name.localeCompare(b.name, locale.value)),
  }
})
const collapsedVendors = shallowRef(new Set<string>())
watch(query, value => {
  if (value.trim()) collapsedVendors.value = new Set()
})
const activeVendors = computed<string[]>({
  get: () => catalog.value.sections.filter(section => !collapsedVendors.value.has(section.vendor)).map(section => section.vendor),
  set: values => {
    const next = new Set(collapsedVendors.value)
    for (const section of catalog.value.sections) {
      if (values.includes(section.vendor)) next.delete(section.vendor)
      else next.add(section.vendor)
    }
    collapsedVendors.value = next
  },
})
</script>


<template>
  <AntDrawer open root-class-name="keys-drawer keys-catalog-drawer" :title="t('keys.groupCatalog.title')"
    width="min(100%, 720px)" :body-style="{ padding: '0 20px 20px' }" @close="emit('close')">
    <div class="group-catalog">
      <div class="group-catalog-toolbar">
        <AntInput v-model:value="query" :placeholder="t('keys.groupCatalog.search')"
          :aria-label="t('keys.groupCatalog.search')" allow-clear>
          <template #prefix><SearchOutlined aria-hidden="true" /></template>
        </AntInput>
        <span v-if="!loading && !failed" class="group-catalog-muted group-catalog-count" role="status">
          {{ t('keys.groupCatalog.count', { count: catalog.count }) }}
        </span>
      </div>
      <AntSkeleton v-if="loading" active :paragraph="{ rows: 6 }" class="group-catalog-skeleton" />
      <AntEmpty v-else-if="failed" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('keys.groupCatalog.loadFailed')">
        <AntButton @click="emit('retry')">{{ t('common.refresh') }}</AntButton>
      </AntEmpty>
      <template v-else>
        <AntAlert v-if="ratesFailed" type="warning" show-icon :message="t('keys.groupCatalog.ratesUnavailable')">
          <template #action><AntButton type="link" size="small" @click="emit('retry')">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <AntEmpty v-if="!catalog.count" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
          :description="t(query.trim() ? 'keys.groupCatalog.noResults' : 'keys.groupCatalog.none')" />
        <AntCollapse v-else v-model:active-key="activeVendors" class="group-catalog-sections" expand-icon-position="end">
          <AntCollapsePanel v-for="section in catalog.sections" :key="section.vendor">
            <template #header>
              <div class="group-catalog-vendor">
                <PlatformBrandIcon :platform="section.vendor" aria-hidden="true" />
                <h3 :id="headingId + '-' + section.vendor">{{ section.name }}</h3>
                <span class="group-catalog-muted">{{ section.entries.length }}</span>
              </div>
            </template>
            <ul class="group-catalog-entries" :aria-labelledby="headingId + '-' + section.vendor">
              <li v-for="entry in section.entries" :key="entry.group.id" class="group-catalog-entry">
                <div class="group-catalog-entry-head">
                  <div class="group-catalog-identity">
                    <p class="group-catalog-name">{{ entry.group.name }}</p>
                    <span v-if="entry.group.is_exclusive || entry.group.subscription_type === 'subscription'" class="group-catalog-extra">
                      <span v-if="entry.group.is_exclusive">{{ t('keys.groupCatalog.exclusive') }}</span>
                      <span v-if="entry.group.subscription_type === 'subscription'">{{ t('groups.subscription') }}</span>
                    </span>
                  </div>
                  <div class="group-catalog-rate">
                    <span class="group-catalog-muted group-catalog-rate-label">{{ t('keys.groupCatalog.baseRate') }}</span>
                    <span class="group-catalog-rate-number">{{ number.format(entry.rate) }}<small>×</small></span>
                    <del v-if="entry.personalRate != null && entry.personalRate !== entry.group.rate_multiplier"
                      class="group-catalog-muted" :title="t('keys.groupCatalog.standardRate')">{{ number.format(entry.group.rate_multiplier) }}×</del>
                    <GroupPriceChangeBadge :rate-multiplier="entry.group.rate_multiplier" :user-rate-multiplier="entry.personalRate"
                      :previous-rate-multiplier="entry.group.previous_rate_multiplier" :rate-multiplier-changed-at="entry.group.rate_multiplier_changed_at"
                      :created-at="entry.group.created_at" />
                  </div>
                </div>
                <p v-if="entry.group.description" class="group-catalog-description">{{ entry.group.description }}</p>
                <dl class="group-catalog-details">
                  <div>
                    <dt>{{ t('keys.groupCatalog.externalAccess') }}</dt>
                    <dd :class="{ 'group-catalog-restricted': entry.access.restricted }">{{ entry.access.label }}</dd>
                    <dd v-if="entry.access.additional">{{ entry.access.additional }}</dd>
                    <dd v-if="entry.access.fallback" class="group-catalog-muted">{{ t('keys.groupCatalog.clientFallback') }}</dd>
                  </div>
                  <div>
                    <dt>{{ t('keys.groupCatalog.limits') }}</dt>
                    <dd v-for="limit in entry.limits" :key="limit">{{ limit }}</dd>
                    <dd v-if="!entry.limits.length" class="group-catalog-muted">{{ t('keys.groupCatalog.noGroupLimits') }}</dd>
                    <dd v-if="entry.peak" class="group-catalog-muted" :title="t('common.peakRateTooltip', { window: entry.peak })">{{ entry.peak }}</dd>
                  </div>
                </dl>
              </li>
            </ul>
          </AntCollapsePanel>
        </AntCollapse>
      </template>
    </div>
  </AntDrawer>
</template>

<style scoped>
.group-catalog { min-width: 0; font-family: var(--ikun-font-ui); }
.group-catalog-toolbar { position: sticky; inset-block-start: 0; z-index: 4; display: flex; align-items: center; gap: 12px; padding-block: 16px; background: var(--ikun-panel); }
.group-catalog-toolbar > :first-child { flex: 1; min-width: 0; }
.group-catalog-toolbar :deep(.ant-input-prefix) { margin-inline-end: 7px; color: var(--ikun-muted); }
.group-catalog-count { flex: none; font-size: 12px; font-variant-numeric: tabular-nums; }
.group-catalog-muted { color: var(--ikun-muted); }
.group-catalog-sections { display: grid; gap: 12px; margin-block-start: 4px; border: 0; border-radius: 0; background: transparent; }
.group-catalog-sections :deep(.ant-collapse-item) { min-width: 0; overflow: hidden; border: 1px solid var(--ikun-line); border-radius: 8px !important; }
.group-catalog-sections :deep(.ant-collapse-header) { align-items: center; padding: 12px 16px !important; background: var(--ikun-nav-hover); }
.group-catalog-sections :deep(.ant-collapse-content) { border-color: var(--ikun-line); }
.group-catalog-sections :deep(.ant-collapse-content-box) { padding: 0 !important; }
.group-catalog-sections :deep(.ant-collapse-expand-icon) { align-self: center; color: var(--ikun-muted); }
.group-catalog-vendor { display: flex; align-items: center; gap: 8px; }
.group-catalog-vendor h3 { margin: 0; color: var(--ikun-text); font-size: 14px; font-weight: 500; }
.group-catalog-vendor > span { margin-inline-start: auto; padding-inline: 7px; font-size: 12px; font-variant-numeric: tabular-nums; }
.group-catalog-entries { padding: 0; margin: 0; list-style: none; }
.group-catalog-entry { padding: 15px 16px; }
.group-catalog-entry + .group-catalog-entry { border-block-start: 1px solid var(--ikun-line); }
.group-catalog-entry-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.group-catalog-identity { min-width: 0; }
.group-catalog-name { margin: 0; color: var(--ikun-text); font-size: 14px; font-weight: 500; overflow-wrap: anywhere; }
.group-catalog-extra { display: flex; flex-wrap: wrap; gap: 6px; margin-block-start: 4px; color: var(--ikun-muted); font-size: 11px; }
.group-catalog-rate { display: flex; flex: none; flex-wrap: wrap; align-items: baseline; justify-content: flex-end; gap: 3px 6px; max-width: 45%; font-variant-numeric: tabular-nums; }
.group-catalog-rate-label { font-size: 11px; }
.group-catalog-rate-number { color: var(--ikun-accent); font-size: 20px; line-height: 1.2; font-weight: 500; white-space: nowrap; }
.group-catalog-rate-number small { margin-inline-start: 2px; font-size: 12px; font-weight: 400; }
.group-catalog-rate del { font-size: 11px; }
.group-catalog-description { margin: 6px 0 12px; color: var(--ikun-muted); font-size: 12px; line-height: 1.7; white-space: pre-line; overflow-wrap: anywhere; }
.group-catalog-details { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 10px 20px; margin: 12px 0 0; font-size: 12px; }
.group-catalog-details > div { min-width: 0; overflow-wrap: anywhere; }
.group-catalog-details dt { margin-block-end: 4px; color: var(--ikun-muted); font-size: 11px; }
.group-catalog-details dd { margin: 0; line-height: 1.8; font-variant-numeric: tabular-nums; }
.group-catalog-restricted { color: #ad6800; }
:global(html.dark .group-catalog-restricted) { color: #ffc069; }
.group-catalog-skeleton { padding-block: 16px; }
@media (max-width: 480px) {
  .group-catalog-count { font-size: 11px; }
  .group-catalog-sections :deep(.ant-collapse-header) { padding: 12px !important; }
  .group-catalog-entry { padding: 12px; }
  .group-catalog-rate-label { display: none; }
  .group-catalog-details { gap: 10px 12px; }
}
</style>
