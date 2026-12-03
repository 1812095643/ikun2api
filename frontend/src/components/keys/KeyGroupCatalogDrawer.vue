<script setup lang="ts">
import { computed, shallowRef, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group, GroupPlatform } from '@/types'
import { listPlatformIds } from '@/constants/platformCatalog'
import GroupPriceChangeBadge from '@/components/common/GroupPriceChangeBadge.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformIconClass, platformLabel } from '@/utils/platformColors'
import '@/styles/workspace.css'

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
</script>

<template>
  <WorkspaceDialog open drawer class="key-group-drawer" :title="t('keys.groupCatalog.title')" @update:open="emit('close')">
    <div class="group-catalog">
      <div class="group-catalog-search">
        <div class="relative min-w-0 flex-1">
          <Icon name="search" size="md" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
          <input v-model="query" type="search" class="input !pl-9"
            :placeholder="t('keys.groupCatalog.search')" :aria-label="t('keys.groupCatalog.search')" />
        </div>
        <span v-if="!loading && !failed" class="group-catalog-muted shrink-0 text-xs tabular-nums" role="status">
          {{ t('keys.groupCatalog.count', { count: catalog.count }) }}
        </span>
      </div>

      <p v-if="loading" class="group-catalog-muted py-10 text-center text-sm" role="status">{{ t('common.loading') }}</p>
      <div v-else-if="failed" class="flex flex-wrap items-center justify-between gap-2" role="alert">
        <span class="group-catalog-muted text-sm">{{ t('keys.groupCatalog.loadFailed') }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="emit('retry')">{{ t('common.refresh') }}</button>
      </div>
      <template v-else>
        <p v-if="ratesFailed" class="group-catalog-muted px-1 text-xs" role="status">
          {{ t('keys.groupCatalog.ratesUnavailable') }}
          <button type="button" class="ms-2 underline underline-offset-2" @click="emit('retry')">{{ t('common.refresh') }}</button>
        </p>
        <p v-if="!catalog.count" class="group-catalog-muted py-10 text-center text-sm">
          {{ t(query.trim() ? 'keys.groupCatalog.noResults' : 'keys.groupCatalog.none') }}
        </p>

        <div v-else class="group-catalog-list">
          <div class="group-catalog-grid group-catalog-head group-catalog-muted" aria-hidden="true">
            <span>{{ t('keys.group') }}</span>
            <span>{{ t('keys.groupCatalog.baseRate') }}</span>
            <span>{{ t('keys.groupCatalog.externalAccess') }}</span>
            <span>{{ t('keys.groupCatalog.limits') }}</span>
          </div>
          <section v-for="section in catalog.sections" :key="section.vendor"
            :aria-labelledby="headingId + '-' + section.vendor">
            <h3 :id="headingId + '-' + section.vendor" class="group-catalog-vendor">
              <PlatformIcon :platform="section.vendor" :class="platformIconClass(section.vendor)" size="md" aria-hidden="true" />
              <span>{{ section.name }}</span>
              <small class="group-catalog-muted font-normal tabular-nums">{{ section.entries.length }}</small>
            </h3>
            <ul class="divide-y divide-gray-100 dark:divide-dark-700">
              <li v-for="entry in section.entries" :key="entry.group.id" class="group-catalog-grid group-catalog-row">
                <div class="group-catalog-identity min-w-0">
                  <p class="text-sm font-semibold [overflow-wrap:anywhere]">{{ entry.group.name }}</p>
                  <p v-if="entry.group.description" class="group-catalog-muted mt-1 whitespace-pre-line text-xs leading-relaxed [overflow-wrap:anywhere]">
                    {{ entry.group.description }}
                  </p>
                  <p v-if="entry.group.is_exclusive || entry.group.subscription_type === 'subscription'"
                    class="group-catalog-muted mt-1.5 flex flex-wrap gap-x-3 text-xs">
                    <span v-if="entry.group.is_exclusive">{{ t('keys.groupCatalog.exclusive') }}</span>
                    <span v-if="entry.group.subscription_type === 'subscription'">{{ t('groups.subscription') }}</span>
                  </p>
                </div>

                <dl class="group-catalog-metrics">
                  <div class="group-catalog-rate min-w-0">
                    <dt class="sr-only">{{ t('keys.groupCatalog.baseRate') }}</dt>
                    <dd class="flex flex-wrap items-baseline gap-x-1.5 gap-y-0.5 tabular-nums">
                      <span class="font-semibold text-gray-900 dark:text-dark-50">{{ number.format(entry.rate) }}×</span>
                      <del v-if="entry.personalRate != null && entry.personalRate !== entry.group.rate_multiplier"
                        class="group-catalog-muted text-xs" :title="t('keys.groupCatalog.standardRate')">
                        {{ number.format(entry.group.rate_multiplier) }}×
                      </del>
                      <GroupPriceChangeBadge class="group-catalog-price-change"
                        :rate-multiplier="entry.group.rate_multiplier" :user-rate-multiplier="entry.personalRate"
                        :previous-rate-multiplier="entry.group.previous_rate_multiplier"
                        :rate-multiplier-changed-at="entry.group.rate_multiplier_changed_at" :created-at="entry.group.created_at" />
                    </dd>
                    <dd v-if="entry.peak" class="group-catalog-muted mt-1 text-xs [overflow-wrap:anywhere]"
                      :title="t('common.peakRateTooltip', { window: entry.peak })">{{ entry.peak }}</dd>
                  </div>
                  <div class="group-catalog-access">
                    <dt class="group-catalog-field-label">{{ t('keys.groupCatalog.externalAccess') }}</dt>
                    <dd class="font-medium" :class="entry.access.restricted ? 'text-amber-700 dark:text-amber-300' : 'text-gray-700 dark:text-dark-100'">
                      {{ entry.access.label }}
                    </dd>
                    <dd v-if="entry.access.additional" class="group-catalog-muted">{{ entry.access.additional }}</dd>
                    <dd v-if="entry.access.fallback" class="group-catalog-muted">{{ t('keys.groupCatalog.clientFallback') }}</dd>
                  </div>
                  <div class="group-catalog-limits tabular-nums">
                    <dt class="group-catalog-field-label">{{ t('keys.groupCatalog.limits') }}</dt>
                    <dd v-for="limit in entry.limits" :key="limit">{{ limit }}</dd>
                    <dd v-if="!entry.limits.length" class="group-catalog-muted">{{ t('keys.groupCatalog.noGroupLimits') }}</dd>
                  </div>
                </dl>
              </li>
            </ul>
          </section>
        </div>
      </template>
    </div>
  </WorkspaceDialog>
</template>

<style scoped>
.key-group-drawer.workspace-dialog.workspace-dialog-drawer {
  width: min(51rem, 100%);
}

.group-catalog {
  @apply space-y-3 text-gray-900 dark:text-dark-100;
  container: group-catalog / inline-size;
}

.group-catalog-search {
  @apply flex items-center gap-3;
}

.group-catalog-muted {
  @apply text-gray-500 dark:text-dark-200;
}

.group-catalog-list {
  @apply overflow-hidden rounded-xl border border-gray-200 dark:border-dark-600;
}

.group-catalog-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.9fr) minmax(6rem, 0.8fr) minmax(7rem, 1fr) minmax(7.25rem, 0.95fr);
  gap: 0.875rem;
  padding-inline: 0.875rem;
}

.group-catalog-head {
  @apply py-2.5 text-xs font-medium;
}

.group-catalog-vendor {
  @apply flex items-center gap-2 border-y border-gray-200 bg-gray-50 px-3.5 py-2 text-sm font-semibold dark:border-dark-700 dark:bg-dark-800;
}

.group-catalog-row {
  @apply py-3 text-xs leading-relaxed;
}

.group-catalog-metrics {
  display: contents;
}

.group-catalog-rate {
  @apply text-sm leading-snug;
}

.group-catalog-access,
.group-catalog-limits {
  @apply min-w-0 space-y-0.5 [overflow-wrap:anywhere];
}

.group-catalog-field-label {
  @apply sr-only;
}

@container group-catalog (max-width: 34rem) {
  .group-catalog-head {
    display: none;
  }

  .group-catalog-grid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.625rem;
  }

  .group-catalog-identity {
    grid-column: span 3;
  }

  .group-catalog-access,
  .group-catalog-limits {
    grid-column: span 2;
  }

  .group-catalog-rate {
    text-align: end;
  }

  .group-catalog-rate dd {
    justify-content: flex-end;
  }

  .group-catalog-field-label {
    @apply not-sr-only mb-0.5 text-gray-500 dark:text-dark-200;
  }
}
</style>
