<script setup lang="ts">
import { computed, onUnmounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { apiClient } from '@/api/client'
import { isVendorIncidentActive, VENDOR_STATUS_CATALOG, type VendorHealthStatus, type VendorStatusCategory, type VendorStatusItem, type VendorStatusSnapshot } from '@/api/vendorStatusCatalog'

const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const categories = ['all', 'overseas', 'domestic', 'gateway'] as const
const category = shallowRef<typeof categories[number]>('all')
const snapshot = shallowRef<VendorStatusSnapshot | null>(null)
const pending = shallowRef(false)
const waitingForSnapshot = shallowRef(false)
const requestFailed = shallowRef(false)
const controller = new AbortController()
let followUp: ReturnType<typeof setTimeout> | undefined

const vendors = computed(() => snapshot.value?.vendors ?? VENDOR_STATUS_CATALOG)
const modelIcons: Record<string, string> = {
  openai: 'gpt', anthropic: 'claude', google_ai_studio: 'gemini',
  google_vertex_ai: 'gemini', google_gemini_app: 'gemini', xai: 'grok',
  mistral: 'mistral', cohere: 'command', perplexity: 'perplexity', deepseek: 'deepseek',
  moonshot: 'kimi', zhipu: 'glm', aliyun: 'qwen', baidu: 'ernie', openrouter: 'openrouter',
}
const priority: Record<VendorHealthStatus, number> = { outage: 0, degraded: 1, maintenance: 2, operational: 3, unknown: 4 }
const vendorPriority = (vendor: VendorStatusItem) =>
  vendor.probe_mode === 'link_only' ? 5 : priority[vendor.stale ? 'unknown' : vendor.status]
const byCategory = computed(() => categories.slice(1).map(id => ({
  id,
  items: vendors.value.filter(vendor => vendor.category === id).sort((a, b) => vendorPriority(a) - vendorPriority(b)).map(vendor => {
    const page = safeURL(vendor.url)
    return {
      ...vendor,
      page,
      hostname: page ? new URL(page).hostname : '',
      incident: vendor.incident_url ? safeURL(vendor.incident_url) : undefined,
      attention: !vendor.stale && vendor.status !== 'operational' && vendor.status !== 'unknown' ? vendor.status : undefined,
    }
  }),
})))
const sections = computed(() => byCategory.value.filter(section => category.value === 'all' || category.value === section.id))
const refreshing = computed(() => pending.value || waitingForSnapshot.value)
const counts = computed(() => {
  const monitors = vendors.value.filter(vendor => vendor.probe_mode !== 'link_only')
  const current = monitors.filter(vendor => !vendor.stale && vendor.status !== 'unknown')
  return {
    healthy: current.filter(vendor => vendor.status === 'operational').length,
    incidents: current.filter(vendor => isVendorIncidentActive(vendor.status)).length,
    outage: current.some(vendor => vendor.status === 'outage'),
    maintenance: current.filter(vendor => vendor.status === 'maintenance').length,
    unknown: monitors.length - current.length,
    linkOnly: vendors.value.length - monitors.length,
  }
})
const overview = computed(() => {
  const { incidents, outage, maintenance, unknown, healthy } = counts.value
  if (incidents) return { tone: outage ? 'outage' : 'degraded', text: t('vendorStatus.summary.activeIncidents', { count: incidents }), icon: 'exclamationTriangle' } as const
  if (maintenance) return { tone: 'maintenance', text: t('vendorStatus.summary.maintenanceCount', { count: maintenance }), icon: 'clock' } as const
  if (unknown || !healthy) return {
    tone: 'unknown',
    text: t(!lastUpdated.value && refreshing.value ? 'vendorStatus.summary.checking' : 'vendorStatus.summary.incomplete'),
    icon: 'clock',
  } as const
  return { tone: 'operational', text: t('vendorStatus.summary.allOperational'), icon: 'checkCircle' } as const
})
const lastUpdated = computed(() => {
  if (!snapshot.value?.updated_at || !vendors.value.some(v => v.checked_at)) return ''
  const value = new Date(snapshot.value.updated_at)
  return Number.isFinite(value.getTime())
    ? value.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', second: '2-digit' })
    : ''
})

function count(id: VendorStatusCategory | 'all') {
  return id === 'all' ? vendors.value.length : byCategory.value.find(section => section.id === id)?.items.length ?? 0
}

async function refresh(force = false, retries = 4) {
  if (pending.value) return
  clearTimeout(followUp)
  pending.value = true
  requestFailed.value = false
  try {
    const { data } = await apiClient.get<VendorStatusSnapshot>('/vendor-status', {
      params: force ? { refresh: 1 } : undefined,
      signal: controller.signal,
      timeout: 10000,
    })
    snapshot.value = data
    waitingForSnapshot.value = data.refreshing && retries > 0
    if (waitingForSnapshot.value) followUp = setTimeout(() => void refresh(false, retries - 1), 2000)
  } catch {
    waitingForSnapshot.value = false
    if (!controller.signal.aborted) requestFailed.value = true
  } finally {
    pending.value = false
  }
}

function safeURL(value: string) {
  const url = sanitizeUrl(value)
  try {
    const parsed = new URL(url)
    return parsed.protocol === 'https:' && !parsed.username && !parsed.password ? parsed.href : undefined
  } catch {
    return undefined
  }
}

onUnmounted(() => {
  controller.abort()
  clearTimeout(followUp)
})
void refresh()
</script>

<template>
  <BaseDialog show :title="t('vendorStatus.drawerTitle')" width="extra-wide" content-class="vendor-status-dialog"
    body-class="vendor-status-scroll" @close="emit('close')">
    <template #header="{ titleId }">
      <div class="flex min-w-0 items-center gap-3">
        <span class="status-title-icon" aria-hidden="true"><Icon name="globe" size="md" /></span>
        <div class="min-w-0">
          <h3 :id="titleId" class="modal-title text-base">{{ t('vendorStatus.drawerTitle') }}</h3>
          <p class="mt-0.5 text-xs leading-relaxed text-gray-500 dark:text-dark-300">{{ t('vendorStatus.drawerDescription') }}</p>
        </div>
      </div>
      <button class="status-close -mr-1" type="button" :aria-label="t('common.close')" @click="emit('close')">
        <Icon name="x" size="md" />
      </button>
    </template>

    <div class="status-overview">
      <div class="status-overview-top">
        <div class="status-overview-metrics" aria-live="polite">
          <span class="status-pill summary-pill" :data-tone="overview.tone">
            <Icon :name="overview.icon" size="xs" />
            {{ overview.text }}
          </span>
          <span v-if="counts.healthy" class="status-tally" data-tone="operational"><i />{{ t('vendorStatus.summary.operationalCount', { count: counts.healthy }) }}</span>
          <span v-if="counts.maintenance && counts.incidents" class="status-tally" data-tone="maintenance"><i />{{ t('vendorStatus.summary.maintenanceCount', { count: counts.maintenance }) }}</span>
          <span v-if="counts.unknown && lastUpdated" class="status-tally" data-tone="unknown"><i />{{ t('vendorStatus.summary.unknownCount', { count: counts.unknown }) }}</span>
          <span v-if="counts.linkOnly" class="status-tally" data-tone="link"><i />{{ t('vendorStatus.summary.directoryOnlyCount', { count: counts.linkOnly }) }}</span>
        </div>
        <div class="status-controls">
          <span v-if="lastUpdated" class="tabular-nums">{{ t('vendorStatus.updatedAt', { time: lastUpdated }) }}</span>
          <button type="button" class="status-link-button" :disabled="refreshing" @click="refresh(true)">
            <Icon name="refresh" size="xs" :class="{ 'animate-spin motion-reduce:animate-none': refreshing }" />
            {{ t(refreshing ? 'vendorStatus.refreshing' : 'vendorStatus.refresh') }}
          </button>
        </div>
      </div>
      <div class="status-filters" role="group" :aria-label="t('vendorStatus.filterLabel')">
        <button v-for="id in categories" :key="id" type="button" :aria-pressed="id === category" @click="category = id">
          {{ t('vendorStatus.categoryTabs.' + id) }} <span>{{ count(id) }}</span>
        </button>
      </div>
    </div>

    <p v-if="requestFailed" class="status-refresh-note" role="status">{{ t('vendorStatus.liveUnavailableHint') }}</p>

    <section v-for="section in sections" :key="section.id" class="status-section" :aria-labelledby="'vendor-category-' + section.id">
      <h4 :id="'vendor-category-' + section.id" class="status-section-title">
        {{ t('vendorStatus.categories.' + section.id) }} <span>{{ section.items.length }}</span>
      </h4>
      <div class="status-grid">
        <article v-for="vendor in section.items" :key="vendor.id" class="vendor-card"
          :data-attention="vendor.attention">
          <div class="vendor-card-header">
            <div class="vendor-identity">
              <span class="vendor-icon" aria-hidden="true">
                <ModelIcon v-if="modelIcons[vendor.id]" :model="modelIcons[vendor.id]" size="17px" />
                <Icon v-else name="globe" size="sm" />
              </span>
              <div class="min-w-0">
                <h5>{{ locale.startsWith('zh') ? vendor.name_zh : vendor.name_en }}</h5>
                <span v-if="vendor.hostname" class="vendor-domain">{{ vendor.hostname }}</span>
              </div>
            </div>
            <span class="status-pill" :data-tone="vendor.probe_mode === 'link_only' ? 'link' : vendor.stale ? 'unknown' : vendor.status">
              <i />
              {{ t(vendor.probe_mode === 'link_only' ? 'vendorStatus.directLink' : 'vendorStatus.status.' + vendor.status) }}
              <span v-if="vendor.stale">· {{ t('vendorStatus.staleTag') }}</span>
            </span>
          </div>
          <p class="vendor-description">{{ locale.startsWith('zh') ? vendor.description_zh : vendor.description_en }}</p>
          <div v-if="vendor.attention && (vendor.incident_title || vendor.incident)" class="vendor-alert" :data-tone="vendor.attention">
            <Icon :name="vendor.attention === 'maintenance' ? 'clock' : 'exclamationCircle'" size="xs" class="mt-0.5 shrink-0" />
            <span v-if="vendor.incident_title" class="min-w-0 flex-1 break-words">{{ vendor.incident_title }}</span>
            <a v-if="vendor.incident" :href="vendor.incident" target="_blank" rel="noopener noreferrer" class="inline-flex shrink-0 items-center gap-1 hover:underline">
              {{ t('vendorStatus.viewIncident') }}<Icon name="externalLink" size="xs" />
            </a>
          </div>
          <div class="vendor-card-footer">
            <span v-if="vendor.status !== 'unknown' && vendor.status_description" class="vendor-detail">
              {{ vendor.status_description }}
            </span>
            <a v-if="vendor.page" :href="vendor.page" target="_blank" rel="noopener noreferrer"
              class="status-link-button vendor-official">{{ t('vendorStatus.openOfficialPage') }}<Icon name="externalLink" size="xs" /></a>
          </div>
        </article>
      </div>
    </section>
  </BaseDialog>
</template>

<style scoped>
:global(.vendor-status-dialog) {
  max-width: 60rem !important;
  overflow: hidden;
}
:global(.vendor-status-scroll) {
  scrollbar-gutter: stable;
  overscroll-behavior: contain;
}
.status-title-icon, .vendor-icon {
  @apply grid shrink-0 place-items-center rounded-lg border border-gray-200 bg-gray-50 dark:border-dark-600 dark:bg-dark-700/70;
}
.status-title-icon { @apply hidden h-9 w-9 text-primary-700 dark:text-primary-300 sm:grid; }
.status-close { @apply shrink-0 rounded-lg p-2 text-gray-500 hover:bg-gray-100 hover:text-gray-900 dark:text-dark-300 dark:hover:bg-dark-700 dark:hover:text-white; }
.status-overview { @apply rounded-xl border border-gray-200 bg-gray-50/80 dark:border-dark-600/70 dark:bg-dark-700/30; }
.status-overview-top { @apply flex flex-wrap items-center justify-between gap-x-3 gap-y-2 px-3 py-2.5; }
.status-overview-metrics { @apply flex flex-wrap items-center gap-x-2 gap-y-1.5; }
.status-controls { @apply ml-auto flex items-center gap-2 whitespace-nowrap text-xs text-gray-500 dark:text-dark-300; }
.status-pill, .status-tally { @apply inline-flex items-center gap-1.5 whitespace-nowrap text-xs; }
.status-pill {
  @apply rounded-full px-2 py-0.5 font-medium;
  border: 1px solid color-mix(in srgb, currentColor 20%, transparent);
  background: color-mix(in srgb, currentColor 6%, transparent);
}
.status-pill i, .status-tally i { @apply inline-block h-1.5 w-1.5 shrink-0 rounded-full bg-current; }
.status-tally { @apply tabular-nums; }
[data-tone='operational'] { @apply text-emerald-700 dark:text-emerald-300; }
[data-tone='degraded'] { @apply text-amber-700 dark:text-amber-300; }
[data-tone='outage'] { @apply text-red-700 dark:text-red-300; }
[data-tone='maintenance'] { @apply text-sky-700 dark:text-sky-300; }
[data-tone='link'], [data-tone='unknown'] { @apply text-gray-600 dark:text-dark-300; }
.status-link-button {
  @apply inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-md border border-gray-200 bg-white px-2 py-1 text-xs font-medium text-gray-700 hover:border-gray-300 hover:text-gray-900 disabled:cursor-wait disabled:opacity-60 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-200 dark:hover:border-dark-400 dark:hover:text-white;
}
.status-filters { @apply flex flex-wrap gap-1 border-t border-gray-200 px-2.5 py-2 dark:border-dark-600/70; }
.status-filters button { @apply inline-flex flex-none items-center gap-1.5 rounded-lg border border-transparent px-2 py-1 text-xs font-medium text-gray-600 hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-700; }
.status-filters button[aria-pressed='true'] { @apply border-gray-200 bg-white text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-white; }
.status-filters button span, .status-section-title span { @apply rounded-md bg-gray-200/60 px-1.5 py-0.5 text-[10px] font-medium leading-none tabular-nums text-gray-600 dark:bg-dark-600/70 dark:text-dark-200; }
.status-refresh-note { @apply mt-3 text-xs leading-relaxed text-gray-600 dark:text-dark-300; }
.status-section { @apply mt-4; }
.status-section + .status-section { @apply mt-6; }
.status-section-title { @apply mb-2 flex items-center gap-2 text-xs font-semibold text-gray-600 dark:text-dark-200; }
.status-grid { @apply grid gap-2.5 sm:grid-cols-2; }
.vendor-card { @apply relative flex min-w-0 flex-col overflow-hidden rounded-xl border border-gray-200 bg-white px-3 py-3 dark:border-dark-600/70 dark:bg-dark-700/25 sm:px-3.5; }
.vendor-card[data-attention='outage'] { @apply border-red-300 dark:border-red-500/35; --status-edge: #ef4444; }
.vendor-card[data-attention='degraded'] { @apply border-amber-300 dark:border-amber-500/35; --status-edge: #f59e0b; }
.vendor-card[data-attention='outage']::before, .vendor-card[data-attention='degraded']::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  background: var(--status-edge);
}
.vendor-card-header { @apply flex flex-wrap items-start gap-x-2 gap-y-2; }
.vendor-identity { @apply flex min-w-0 flex-1 items-center gap-2.5; }
.vendor-identity h5 { @apply break-words text-sm font-semibold leading-tight text-gray-900 dark:text-white; }
.vendor-icon { @apply h-8 w-8 text-gray-500 dark:text-dark-300; }
.vendor-domain { @apply mt-0.5 block break-all font-mono text-[11px] leading-tight text-gray-500 dark:text-dark-300; }
.vendor-description { @apply mb-3 mt-2.5 text-xs leading-relaxed text-gray-600 dark:text-dark-200; }
.vendor-alert {
  @apply mb-2 flex items-start gap-1.5 rounded-md px-2 py-1.5 text-xs leading-relaxed;
  background: color-mix(in srgb, currentColor 8%, transparent);
}
.vendor-card-footer { @apply mt-auto flex min-h-9 flex-wrap items-center gap-x-2 gap-y-1 border-t border-gray-100 pt-2 text-xs dark:border-dark-600/70; }
.vendor-detail { @apply min-w-0 flex-1 basis-36 break-words leading-relaxed text-gray-500 dark:text-dark-300; }
.vendor-official { @apply ml-auto; }
</style>
