<script setup lang="ts">
import { computed, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { CloseOutlined, GlobalOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import { useI18n } from 'vue-i18n'
import type { VendorStatusCategory, VendorStatusItem, VendorStatusSnapshot } from '@/api/vendorStatusCatalog'
import OfficialVendorStatusCard from './OfficialVendorStatusCard.vue'
import '@/styles/vendor-status.css'

const props = defineProps<{
  open: boolean
  snapshot: VendorStatusSnapshot | null
  vendors: readonly VendorStatusItem[]
  incidents: readonly VendorStatusItem[]
  unconfirmed: boolean
  refreshing: boolean
}>()
const emit = defineEmits<{ close: []; refresh: []; afterOpenChange: [open: boolean] }>()
const { t, locale } = useI18n()

const titleId = useId()
const content = useTemplateRef<HTMLElement>('content')
type Filter = 'all' | VendorStatusCategory
const groups = ['overseas', 'domestic', 'gateway'] as const
const filter = shallowRef<Filter>('all')
watch(() => props.open, open => {
  if (open) filter.value = 'all'
})

function priority(vendor: VendorStatusItem) {
  if (vendor.probe_mode === 'link_only') return 5
  if (vendor.stale || props.unconfirmed) return 4
  return { outage: 0, degraded: 1, maintenance: 2, operational: 3, unknown: 4 }[vendor.status]
}

const directory = computed(() => groups.map(id => ({
  id,
  items: props.vendors.filter(vendor => vendor.category === id).sort((a, b) => priority(a) - priority(b)),
})))
const sections = computed(() => directory.value.filter(section =>
  section.items.length && (filter.value === 'all' || filter.value === section.id),
))
const filterOptions = computed(() => [
  { value: 'all', label: `${t('vendorStatus.categoryTabs.all')} ${props.vendors.length}` },
  ...directory.value.map(({ id, items }) => ({
    value: id,
    label: `${t(`vendorStatus.categoryTabs.${id}`)} ${items.length}`,
  })),
])

const counts = computed(() => {
  const monitored = props.vendors.filter(vendor => vendor.probe_mode !== 'link_only')
  const confirmed = props.unconfirmed ? [] : monitored.filter(vendor => !vendor.stale && vendor.status !== 'unknown')
  return {
    healthy: confirmed.filter(vendor => vendor.status === 'operational').length,
    maintenance: confirmed.filter(vendor => vendor.status === 'maintenance').length,
    unknown: monitored.length - confirmed.length,
    linkOnly: props.vendors.length - monitored.length,
  }
})
const incidentColor = computed(() => props.incidents.some(vendor => vendor.status === 'outage') ? 'error' : 'warning')
const lastUpdated = computed(() => {
  if (!props.snapshot?.updated_at || !props.vendors.some(vendor => vendor.checked_at)) return ''
  const date = new Date(props.snapshot.updated_at)
  return Number.isFinite(date.getTime())
    ? date.toLocaleTimeString(locale.value, { hour: '2-digit', minute: '2-digit', second: '2-digit' })
    : ''
})

function afterOpenChange(open: boolean) {
  if (open) content.value?.focus({ preventScroll: true })
  emit('afterOpenChange', open)
}
</script>

<template>
  <AntDrawer :open="open" placement="right" width="min(880px, 100vw)" destroy-on-close :closable="false"
    root-class-name="official-vendor-drawer" @close="emit('close')" @after-open-change="afterOpenChange">
    <div ref="content" class="vendor-status-layout" role="dialog" aria-modal="true" :aria-labelledby="titleId" tabindex="-1">
      <header class="vendor-drawer-heading">
        <div class="vendor-drawer-title">
          <span class="vendor-drawer-icon" aria-hidden="true"><GlobalOutlined /></span>
          <h2 :id="titleId">{{ t('vendorStatus.drawerTitle') }}</h2>
        </div>
        <AntButton type="text" class="vendor-drawer-close" :aria-label="t('common.close')" @click="emit('close')">
          <template #icon><CloseOutlined /></template>
        </AntButton>
      </header>
      <header class="vendor-status-toolbar">
        <div class="vendor-status-summary" aria-live="polite">
          <AntTag v-if="incidents.length" :color="incidentColor">
            {{ t('vendorStatus.summary.activeIncidents', { count: incidents.length }) }}
          </AntTag>
          <AntTag v-if="counts.healthy" color="success">
            {{ t('vendorStatus.summary.operationalCount', { count: counts.healthy }) }}
          </AntTag>
          <AntTag v-if="counts.maintenance" color="processing">
            {{ t('vendorStatus.summary.maintenanceCount', { count: counts.maintenance }) }}
          </AntTag>
          <AntTag v-if="counts.unknown">
            {{ t('vendorStatus.summary.unknownCount', { count: counts.unknown }) }}
          </AntTag>
          <AntTag v-if="counts.linkOnly">{{ t('vendorStatus.summary.directoryOnlyCount', { count: counts.linkOnly }) }}</AntTag>
        </div>
        <div class="vendor-status-refresh">
          <span v-if="lastUpdated" class="vendor-updated">{{ t('vendorStatus.updatedAt', { time: lastUpdated }) }}</span>
          <AntButton size="small" :loading="refreshing" @click="emit('refresh')">
            <template #icon><ReloadOutlined /></template>{{ t('vendorStatus.refresh') }}
          </AntButton>
        </div>
        <div class="vendor-status-filters">
          <AntSegmented v-model:value="filter" :options="filterOptions" :aria-label="t('vendorStatus.filterLabel')" />
        </div>
      </header>
      <div class="vendor-status-scroll">
        <AntAlert v-if="unconfirmed && !refreshing" type="warning" show-icon
          class="vendor-status-source-note" :message="t('vendorStatus.liveUnavailableHint')" />
        <section v-for="section in sections" :key="section.id" class="vendor-status-section">
          <h3>{{ t(`vendorStatus.categories.${section.id}`) }}</h3>
          <div class="vendor-status-grid">
            <OfficialVendorStatusCard v-for="vendor in section.items" :key="vendor.id" :vendor="vendor" :unconfirmed="unconfirmed" />
          </div>
        </section>
      </div>
    </div>
  </AntDrawer>
</template>
