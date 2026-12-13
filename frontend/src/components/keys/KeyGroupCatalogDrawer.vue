<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, shallowRef, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { chatCatalog } from '@/api/chat'
import { getWorkspaceModels } from '@/api/modelPlaza'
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
import { DownOutlined, SearchOutlined, UpOutlined } from '@ant-design/icons-vue'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformLabel } from '@/utils/platformColors'

const props = defineProps<{
  restoreGroup?: number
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
const previewCount = 3
const { menuVisible } = useMenuVisibility()
const chatModels = shallowRef(new Set<string>())
const modelsByGroup = shallowRef(new Map<number, string[]>())
const modelsLoading = shallowRef(true)
const modelsFailed = shallowRef(false)
const expandedGroups = reactive(new Set<number>())
const controller = new AbortController()

async function loadModels() {
  modelsLoading.value = true
  modelsFailed.value = false
  try {
    const { groups } = await getWorkspaceModels({ signal: controller.signal })
    // 按可绑定分组的 ID 查询用户目录，同厂商不同分组之间不能共享模型列表。
    modelsByGroup.value = new Map(groups.map(group => [group.id, [...new Set(group.models.map(model => model.name))]]))
  } catch {
    if (!controller.signal.aborted) modelsFailed.value = true
  } finally {
    modelsLoading.value = false
  }
}

onMounted(() => {
  void loadModels()
  if (props.restoreGroup) expandedGroups.add(props.restoreGroup)
  if (menuVisible('/chat')) void chatCatalog(controller.signal).then(({ offers }) => {
    chatModels.value = new Set(offers.map(o => `${o.group.id}:${o.model.name}`))
  }).catch(() => {})
})
onUnmounted(() => controller.abort())

function toggleModels(groupId: number) {
  if (expandedGroups.has(groupId)) expandedGroups.delete(groupId)
  else expandedGroups.add(groupId)
}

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
  const matches = (text: string | null) => text?.toLocaleLowerCase(locale.value).includes(term)
  const items = props.groups.flatMap((group) => {
    const vendor = getVendor(group.platform)
    const vendorName = vendor === 'composite' ? t('keys.groupCatalog.compositeVendor') : platformLabel(vendor)
    const searchable = [group.name, group.description, group.platform, platformLabel(group.platform), vendorName]
    const models = modelsByGroup.value.get(group.id) ?? []
    const matchingModels = term ? models.filter(matches) : []
    if (term && !searchable.some(matches) && !matchingModels.length) return []
    const ordered = matchingModels.length ? [...matchingModels, ...models.filter(name => !matches(name))] : models
    const expanded = expandedGroups.has(group.id)
    const personalRate = props.ratesFailed ? null : props.userRates[group.id] ?? null
    return [{
      group, vendor, vendorName, personalRate,
      modelCount: models.length, expanded,
      visibleModels: expanded ? ordered : ordered.slice(0, previewCount),
      matchingModels,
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
watch([modelsLoading, () => props.loading], async ([models, groups]) => {
  if (!props.restoreGroup || models || groups) return
  await nextTick()
  document.querySelector(`[data-catalog-group="${props.restoreGroup}"]`)?.scrollIntoView({ block: 'center' })
})
function rememberGroup(groupId: number) {
  window.history.replaceState({ ...window.history.state, chatReturnGroup: groupId }, '')
}
const collapsedVendors = shallowRef(new Set<string>())
watch(query, value => {
  expandedGroups.clear()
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
    width="min(100%, 640px)" :body-style="{ padding: '0 16px 16px' }" @close="emit('close')">
    <div class="group-catalog">
      <div class="group-catalog-toolbar">
        <AntInput v-model:value="query" :placeholder="t('keys.groupCatalog.search')"
          :aria-label="t('keys.groupCatalog.search')" allow-clear>
          <template #prefix><SearchOutlined aria-hidden="true" /></template>
        </AntInput>
        <span v-if="!loading && !failed && (!query.trim() || !modelsLoading)" class="group-catalog-muted group-catalog-count" role="status">
          {{ t('keys.groupCatalog.count', { count: catalog.count }) }}
        </span>
      </div>
      <AntSkeleton v-if="loading || (modelsLoading && query.trim() && !failed)" active :paragraph="{ rows: 6 }" class="group-catalog-skeleton" />
      <AntEmpty v-else-if="failed" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('keys.groupCatalog.loadFailed')">
        <AntButton @click="emit('retry')">{{ t('common.refresh') }}</AntButton>
      </AntEmpty>
      <template v-else>
        <AntAlert v-if="ratesFailed" type="warning" show-icon :message="t('keys.groupCatalog.ratesUnavailable')">
          <template #action><AntButton type="link" size="small" @click="emit('retry')">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <AntAlert v-if="modelsFailed" type="warning" show-icon :message="t('keys.groupCatalog.modelsUnavailable')">
          <template #action><AntButton type="link" size="small" @click="loadModels">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <AntEmpty v-if="!catalog.count" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
          :description="t(query.trim() ? 'keys.groupCatalog.noResults' : 'keys.groupCatalog.none')" />
        <AntCollapse v-else v-model:active-key="activeVendors" class="group-catalog-sections" expand-icon-position="end">
          <AntCollapsePanel v-for="section in catalog.sections" :key="section.vendor">
            <template #header>
              <div class="group-catalog-vendor">
                <PlatformBrandIcon :platform="section.vendor" aria-hidden="true" />
                <h3 :id="headingId + '-' + section.vendor">{{ section.name }}</h3>
                <span class="group-catalog-vendor-count">{{ section.entries.length }}</span>
              </div>
            </template>
            <ul class="group-catalog-entries" :aria-labelledby="headingId + '-' + section.vendor">
              <li v-for="entry in section.entries" :key="entry.group.id" class="group-catalog-entry" :data-catalog-group="entry.group.id">
                <div class="group-catalog-entry-head">
                  <div class="group-catalog-identity">
                    <p class="group-catalog-name">{{ entry.group.name }}</p>
                    <span v-if="entry.group.is_exclusive || entry.group.subscription_type === 'subscription'" class="group-catalog-extra">
                      <span v-if="entry.group.is_exclusive">{{ t('keys.groupCatalog.exclusive') }}</span>
                      <span v-if="entry.group.subscription_type === 'subscription'">{{ t('groups.subscription') }}</span>
                    </span>
                  </div>
                  <div class="group-catalog-rate">
                    <span class="group-catalog-muted group-catalog-rate-label">{{ t(entry.personalRate != null ? 'keys.groupCatalog.personalRate' : 'keys.groupCatalog.baseRate') }}</span>
                    <span class="group-catalog-rate-number">{{ number.format(entry.rate) }}<small>×</small></span>
                    <del v-if="entry.personalRate != null && entry.personalRate !== entry.group.rate_multiplier"
                      class="group-catalog-muted" :title="t('keys.groupCatalog.standardRate')">{{ number.format(entry.group.rate_multiplier) }}×</del>
                    <GroupPriceChangeBadge :rate-multiplier="entry.group.rate_multiplier" :user-rate-multiplier="entry.personalRate"
                      :previous-rate-multiplier="entry.group.previous_rate_multiplier" :rate-multiplier-changed-at="entry.group.rate_multiplier_changed_at"
                      :created-at="entry.group.created_at" />
                  </div>
                </div>
                <p v-if="entry.group.description" class="group-catalog-description">{{ entry.group.description }}</p>
                <div class="group-catalog-details">
                  <span :class="{ 'group-catalog-restricted': entry.access.restricted }">{{ entry.access.label }}</span>
                  <span v-if="entry.access.additional">{{ entry.access.additional }}</span>
                  <span v-if="entry.access.fallback">{{ t('keys.groupCatalog.clientFallback') }}</span>
                  <span v-for="limit in entry.limits" :key="limit">{{ limit }}</span>
                  <span v-if="!entry.limits.length">{{ t('keys.groupCatalog.noGroupLimits') }}</span>
                  <span v-if="entry.peak" :title="t('common.peakRateTooltip', { window: entry.peak })">{{ entry.peak }}</span>
                </div>
                <div v-if="!modelsFailed" class="group-catalog-models" :aria-busy="modelsLoading">
                  <AntSkeleton v-if="modelsLoading" active :title="false" :paragraph="{ rows: 1, width: '70%' }" />
                  <span v-else-if="!entry.modelCount" class="group-catalog-muted">{{ t('keys.groupCatalog.noModels') }}</span>
                  <template v-else>
                    <span class="group-catalog-model-label">{{ t('keys.groupCatalog.models') }} {{ entry.modelCount }}</span>
                    <code v-for="model in entry.visibleModels" :key="model" :class="{ 'is-match': entry.matchingModels.includes(model) }">{{ model }}<RouterLink v-if="chatModels.has(`${entry.group.id}:${model}`)" class="ml-1 text-blue-500" @click="rememberGroup(entry.group.id)" :to="{path:'/chat',query:{model,group:entry.group.id}}">{{ t('nav.tryChat') }}</RouterLink></code>
                    <AntButton v-if="entry.modelCount > previewCount" type="link" size="small"
                      :aria-expanded="entry.expanded" @click="toggleModels(entry.group.id)">
                      {{ entry.expanded ? t('keys.groupCatalog.fewerModels') : t('keys.groupCatalog.moreModels', { count: entry.modelCount - previewCount }) }}
                      <UpOutlined v-if="entry.expanded" /><DownOutlined v-else />
                    </AntButton>
                  </template>
                </div>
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
.group-catalog-toolbar { position: sticky; inset-block-start: 0; z-index: 4; display: flex; align-items: center; gap: 12px; padding-block: 12px; background: var(--ikun-panel); }
.group-catalog-toolbar > :first-child { flex: 1; min-width: 0; }
.group-catalog-toolbar :deep(.ant-input-prefix) { margin-inline-end: 7px; color: var(--ikun-muted); }
.group-catalog-count { flex: none; font-size: 12px; font-variant-numeric: tabular-nums; }
.group-catalog-muted { color: var(--ikun-muted); }
.group-catalog-sections { display: grid; gap: 6px; border: 0; background: transparent; }
.group-catalog-sections :deep(.ant-collapse-item) { min-width: 0; border: 0; }
.group-catalog-sections :deep(.ant-collapse-header) { align-items: center; padding: 7px 10px !important; border-radius: 6px !important; background: var(--ikun-nav-hover); }
.group-catalog-sections :deep(.ant-collapse-content) { border: 0; background: transparent; }
.group-catalog-sections :deep(.ant-collapse-content-box) { padding: 0 !important; }
.group-catalog-sections :deep(.ant-collapse-expand-icon) { align-self: center; color: var(--ikun-muted); }
.group-catalog-vendor { display: flex; align-items: center; gap: 8px; }
.group-catalog-vendor h3 { margin: 0; color: var(--ikun-text); font-size: 14px; font-weight: 600; }
.group-catalog-vendor-count { color: var(--ikun-muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.group-catalog-entries { padding: 0; margin: 0; list-style: none; }
.group-catalog-entry { padding: 12px 10px; }
.group-catalog-entry + .group-catalog-entry { border-block-start: 1px solid var(--ikun-line); }
.group-catalog-entry-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.group-catalog-identity { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 8px; min-width: 0; }
.group-catalog-name { margin: 0; color: var(--ikun-text); font-size: 14px; font-weight: 600; overflow-wrap: anywhere; }
.group-catalog-extra { display: flex; flex-wrap: wrap; gap: 6px; color: var(--ikun-muted); font-size: 11px; }
.group-catalog-rate { display: flex; flex: none; flex-wrap: wrap; align-items: baseline; justify-content: flex-end; gap: 3px 6px; max-width: 45%; font-variant-numeric: tabular-nums; }
.group-catalog-rate-label { font-size: 11px; }
.group-catalog-rate-number { color: var(--ikun-accent); font-size: 16px; line-height: 1.2; font-weight: 600; overflow-wrap: anywhere; }
.group-catalog-rate-number small { margin-inline-start: 2px; font-size: 12px; font-weight: 400; }
.group-catalog-rate del { font-size: 11px; }
.group-catalog-description { margin: 3px 0 0; color: var(--ikun-muted); font-size: 12px; line-height: 1.5; white-space: pre-line; overflow-wrap: anywhere; }
.group-catalog-details, .group-catalog-models { display: flex; align-items: center; flex-wrap: wrap; gap: 5px 7px; font-size: 12px; }
.group-catalog-details { margin-top: 4px; color: var(--ikun-muted); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.group-catalog-details > span + span::before { content: '·'; margin-inline-end: 7px; }
.group-catalog-models { margin-top: 8px; }
.group-catalog-model-label { color: var(--ikun-muted); white-space: nowrap; }
.group-catalog-models code { max-width: 100%; overflow-wrap: anywhere; padding: 2px 6px; background: var(--ikun-nav-hover); color: var(--ikun-text); border-radius: 4px; font-size: 12px; line-height: 1.5; }
.group-catalog-models code.is-match { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 10%, transparent); }
.group-catalog-models .ant-btn { display: inline-flex; align-items: center; gap: 4px; padding: 0 2px; font-size: 12px; }
.group-catalog-models .anticon { margin: 0; font-size: 10px; }
.group-catalog-restricted { color: #ad6800; }
:global(html.dark .group-catalog-restricted) { color: #ffc069; }
.group-catalog-skeleton { padding-block: 16px; }
@media (max-width: 480px) {
  .group-catalog-count { font-size: 11px; }
  .group-catalog-entry { padding: 12px 4px; }
  .group-catalog-rate-label { display: none; }
}
</style>
