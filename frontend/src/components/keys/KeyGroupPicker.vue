<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { AppstoreOutlined, CloseOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import { getKeyRecommendations, type KeyGroupRecommendation } from '@/api/groups'
import KeyRecommendationTag from './KeyRecommendationTag.vue'
import { getWorkspaceModels, type ModelPlazaGroup } from '@/api/modelPlaza'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { Group, GroupPlatform } from '@/types'
import { keyGroupCatalog, type KeyGroupEntry } from '@/utils/keyGroupCatalog'
import { platformLabel } from '@/utils/platformColors'
import KeyGroupDetails from './KeyGroupDetails.vue'

const props = defineProps<{
  groups: Group[]
  value: number | null
  routeIds?: number[]
  userRates: Record<number, number>
  loading: boolean
  failed?: boolean
  ratesFailed?: boolean
  disabled?: boolean
  utcOffset?: string
}>()
const emit = defineEmits<{ change: [id: number | null]; retry: [] }>()
const { t, locale } = useI18n()
const query = shallowRef('')
const vendor = shallowRef<GroupPlatform | 'all'>('all')
const lastAdded = shallowRef<number>()
const list = shallowRef<HTMLElement>()
const rail = shallowRef<HTMLElement>()
const offers = shallowRef(new Map<number, ModelPlazaGroup>())
const modelsLoading = shallowRef(true)
const modelsFailed = shallowRef(false)
const controller = new AbortController()
const number = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 8 }))

async function loadModels() {
  modelsLoading.value = true
  modelsFailed.value = false
  try {
    const { groups } = await getWorkspaceModels({ signal: controller.signal })
    offers.value = new Map(groups.map(group => [group.id, group]))
  } catch {
    if (!controller.signal.aborted) modelsFailed.value = true
  } finally {
    modelsLoading.value = false
  }
}
const recommendations = shallowRef<KeyGroupRecommendation[]>([])
const activeLabel = shallowRef('')

onMounted(() => {
  revealSelection()
  void loadModels()
  // 推荐是可选入口，加载异常时保留完整手动选组，不用任何预制规则替补。
  void getKeyRecommendations(controller.signal).then(items => {
    if (!controller.signal.aborted) recommendations.value = items
  }).catch(() => { recommendations.value = [] })
})
onUnmounted(() => controller.abort())

const catalog = computed(() => keyGroupCatalog(props.groups, offers.value, props.ratesFailed ? {} : props.userRates,
  id => id === 'composite' ? t('keys.groupCatalog.compositeVendor') : platformLabel(id)))
const vendors = computed(() => {
  const sections = new Map<GroupPlatform, { id: GroupPlatform; label: string; count: number }>()
  for (const item of catalog.value) {
    const existing = sections.get(item.vendor)
    if (existing) existing.count++
    else sections.set(item.vendor, { id: item.vendor, label: item.vendorName, count: 1 })
  }
  return [...sections.values()]
})
const shortcuts = computed(() => {
  // 教程、模型广场等入口可能限定了可选范围，再与当前创建表单的候选取交集。
  const byID = new Map(catalog.value.map(entry => [entry.group.id, entry]))
  return recommendations.value.flatMap(tag => {
    if (!tag.enabled) return []
    const entries = tag.group_ids.flatMap(id => byID.get(id) ?? [])
    return entries.length ? [{ tag, entries }] : []
  })
})
const activePick = computed(() => shortcuts.value.find(item => item.tag.label === activeLabel.value))
const term = computed(() => query.value.trim().toLowerCase())
const visible = computed(() => activePick.value?.entries ?? catalog.value.filter(({ group, vendor: id, vendorName, models }) => {
  if (vendor.value !== 'all' && id !== vendor.value) return false
  if (!term.value) return true
  return [group.name, group.description, group.platform, vendorName, platformLabel(group.platform)]
    .some(text => text?.toLowerCase().includes(term.value)) ||
    models.some(name => name.toLowerCase().includes(term.value))
}))
const currentId = computed(() => {
  if (!props.routeIds) return props.value
  if (lastAdded.value != null && props.routeIds.includes(lastAdded.value)) return lastAdded.value
  return props.routeIds[0]
})
const preview = computed(() => visible.value.find(entry => entry.group.id === currentId.value) ?? visible.value[0])
function summary(entry: KeyGroupEntry) {
  const matched = term.value ? entry.models.find(name => name.toLowerCase().includes(term.value)) : undefined
  return matched || entry.group.description || entry.models[0] || entry.vendorName
}
function selected(id: number) {
  return props.routeIds ? props.routeIds.includes(id) : props.value === id
}
function select(entry: KeyGroupEntry) {
  if (props.disabled) return
  lastAdded.value = entry.group.id
  emit('change', entry.group.id)
}
function filterVendor(id: GroupPlatform | 'all') {
  activeLabel.value = ''
  vendor.value = id
  query.value = ''
  if (props.routeIds || id === 'all') return
  if (visible.value.length === 1) select(visible.value[0])
  else if (!visible.value.some(item => item.group.id === props.value)) emit('change', null)
}
function search(value: string) {
  query.value = value
  if (value.trim()) {
    activeLabel.value = ''
    vendor.value = 'all'
    // 搜索隐藏旧选择时，不让创建动作误绑到屏幕上看不见的分组。
    if (!props.routeIds && props.value != null && !visible.value.some(item => item.group.id === props.value)) {
      emit('change', null)
    }
  }
}
function revealSelection() {
  const row = list.value?.querySelector<HTMLElement>(`[data-catalog-group="${currentId.value}"]`)
  if (list.value) list.value.scrollTop = row ? row.offsetTop - (list.value.clientHeight - row.offsetHeight) / 2 : 0
}
function jump(label: string) {
  query.value = ''
  vendor.value = 'all'
  activeLabel.value = activeLabel.value === label ? '' : label
  const first = activePick.value?.entries[0]
  if (first) select(first)
  void nextTick(revealSelection)
}
watch(() => !!props.routeIds, routing => {
  lastAdded.value = undefined
  if (routing) return
  activeLabel.value = ''
  // 关闭路由时恢复第一顺位，不能让最后追加的厂商继续遮住主分组。
  query.value = ''
  vendor.value = catalog.value.find(item => item.group.id === props.value)?.vendor ?? 'all'
})
watch(vendor, () => {
  rail.value?.querySelector<HTMLElement>('[aria-pressed="true"]')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
}, { flush: 'post' })
watch(vendors, items => {
  if (!items.some(item => item.id === vendor.value)) vendor.value = 'all'
})
watch([vendor, term, () => props.loading], () => {
  if (list.value) list.value.scrollTop = 0
  if (!term.value) revealSelection()
}, { flush: 'post' })
</script>

<template>
  <section id="key-form-group" class="group-picker" data-tour="key-form-group" :aria-label="t('keys.selectGroup')">
    <AntSkeleton v-if="loading" active :paragraph="{ rows: 6 }" />
    <AntEmpty v-else-if="failed || !groups.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
      :description="t(failed ? 'keys.groupCatalog.loadFailed' : 'keys.groupCatalog.none')">
      <AntButton :disabled="disabled" @click="emit('retry')">{{ t('common.refresh') }}</AntButton>
    </AntEmpty>
    <template v-else>
      <AntAlert v-if="ratesFailed" type="warning" show-icon :message="t('keys.groupCatalog.ratesUnavailable')">
        <template #action><AntButton type="link" size="small" @click="emit('retry')">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <div class="picker-tools">
        <AntInput :value="query" allow-clear :placeholder="t('keys.groupCatalog.search')" :aria-label="t('keys.groupCatalog.search')"
          @update:value="search" @press-enter.prevent>
          <template #prefix><SearchOutlined aria-hidden="true" /></template>
        </AntInput>
        <div v-if="shortcuts.length" class="picker-picks">
          <KeyRecommendationTag v-for="{ tag } in shortcuts" :key="tag.label" :tag="tag"
            :active="activeLabel === tag.label" :disabled="disabled" @click="jump(tag.label)" />
        </div>
      </div>
      <div v-if="activePick" class="picker-note">
        <strong>{{ activePick.tag.label }}</strong>
        <span>{{ activePick.tag.description }}</span>
        <button type="button" :disabled="disabled" @click="jump('')">
          <CloseOutlined /> {{ t('keys.groupCatalog.dismissTag') }}
        </button>
      </div>
      <div class="picker-grid">
        <nav ref="rail" class="picker-vendors" data-tour="key-form-provider" :aria-label="t('keys.providerLabel')">
          <h3>{{ t('keys.providerLabel') }}</h3>
          <button type="button" :disabled="disabled" :aria-pressed="!activePick && vendor === 'all'" @click="filterVendor('all')">
            <AppstoreOutlined class="picker-all" /><span>{{ t('keys.allGroups') }}</span><small>{{ catalog.length }}</small>
          </button>
          <button v-for="item in vendors" :key="item.id" type="button" :disabled="disabled" :data-vendor="item.id"
            :aria-pressed="vendor === item.id" @click="filterVendor(item.id)">
            <PlatformBrandIcon :platform="item.id" :size="16" />
            <span>{{ item.label }}</span><small>{{ item.count }}</small>
          </button>
        </nav>
        <div class="picker-results" :class="{ 'is-empty': !visible.length }">
          <div class="picker-caption">
            <h3>{{ t(activePick ? 'keys.groupCatalog.tagGroups' : 'keys.groupCatalog.title') }} <span role="status">{{ visible.length }}</span></h3>
            <span>{{ t('keys.groupCatalog.multiplier') }}</span>
          </div>
          <div ref="list" class="picker-list" :role="routeIds ? 'group' : 'radiogroup'" :aria-label="t('keys.groupLabel')">
            <AntSkeleton v-if="term && modelsLoading && !visible.length" active :paragraph="{ rows: 3 }" />
            <AntEmpty v-else-if="!visible.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('keys.groupCatalog.noResults')">
              <AntButton type="link" @click="search('')">{{ t('keys.groupCatalog.clear') }}</AntButton>
            </AntEmpty>
            <label v-for="entry in visible" :key="entry.group.id" class="picker-row" :data-catalog-group="entry.group.id"
              :class="{ 'is-selected': selected(entry.group.id), 'is-current': entry.group.id === currentId }">
              <button v-if="routeIds" type="button" class="picker-add" :aria-label="entry.group.name"
                :aria-pressed="selected(entry.group.id)" :disabled="disabled" @click="select(entry)">
                {{ selected(entry.group.id) ? routeIds.indexOf(entry.group.id) + 1 : '+' }}
              </button>
              <input v-else type="radio" name="key-group" :value="entry.group.id" :checked="selected(entry.group.id)"
                :disabled="disabled" @change="select(entry)" />
              <PlatformBrandIcon :platform="entry.group.platform" :size="20" />
              <span class="picker-info">
                <span class="picker-name" :title="entry.group.name">{{ entry.group.name }}</span>
                <span class="picker-summary">
                  <span>{{ summary(entry) }}</span>
                  <small v-if="!modelsLoading && !modelsFailed && entry.models.length">{{ t('keys.groupCatalog.modelCount', { count: entry.models.length }) }}</small>
                </span>
              </span>
              <span class="picker-rate">
                <strong>{{ number.format(entry.rate) }}<small>×</small></strong>
                <small v-if="entry.personalRate != null">{{ t('keys.groupCatalog.personalRate') }}</small>
                <small v-else-if="entry.group.subscription_type === 'subscription'">{{ t('groups.subscription') }}</small>
              </span>
            </label>
          </div>
        </div>
        <KeyGroupDetails v-if="preview" :entry="preview" :selected="selected(preview.group.id)"
          :term="term" :utc-offset="utcOffset" :loading="modelsLoading" :failed="modelsFailed" :disabled="disabled"
          @retry="loadModels" @choose="select(preview)" />
      </div>
    </template>
  </section>
</template>

<style scoped>
.group-picker { --pick-tint: color-mix(in srgb, var(--ikun-accent) 7%, var(--ikun-panel)); color: var(--ikun-text); font-size: 13px; min-width: 0; container: key-picker / inline-size; }
.group-picker > .ant-alert { margin-bottom: 12px; }
.picker-tools, .picker-picks, .picker-vendors button, .picker-caption, .picker-summary { display: flex; align-items: center; }
.picker-tools { flex-wrap: wrap; gap: 8px 12px; margin-bottom: 14px; }
.picker-tools :deep(.ant-input-affix-wrapper) { flex: 1 1 300px; min-width: 0; }
.picker-tools :deep(.ant-input-prefix) { color: var(--ikun-muted); margin-inline-end: 7px; }
.picker-picks { flex-wrap: wrap; max-width: 100%; gap: 7px; }
.picker-note { display: flex; align-items: baseline; gap: 10px; padding: 0 0 12px; font-size: 12px; line-height: 1.65; overflow-wrap: anywhere; }
.picker-note strong { font-weight: 600; }
.picker-note span { flex: 1; color: var(--ikun-muted); white-space: pre-line; }
.picker-note button { color: var(--ikun-accent); white-space: nowrap; }
.picker-note button .anticon { font-size: 10px; }
.picker-grid {
  /* 普通分组保持紧凑，只有较长的分组说明和限制可以撑高面板。 */
  --pane-row: minmax(clamp(340px, 46dvh, 424px), auto);
  display: grid; grid-template-columns: clamp(154px, 17%, 190px) minmax(0, 1fr) minmax(315px, 36%);
  grid-template-rows: var(--pane-row); border-block: 1px solid var(--ikun-line);
}
.picker-grid > * { min-width: 0; min-height: 0; }
.picker-vendors, .picker-list { contain: size; overflow: auto; scrollbar-width: thin; }
.picker-vendors { padding-inline-end: 14px; border-inline-end: 1px solid var(--ikun-line); }
.picker-vendors h3, .picker-caption { display: flex; align-items: center; height: 42px; }
.picker-vendors h3, .picker-caption h3 { margin: 0; font-size: 12px; font-weight: 500; }
.picker-vendors h3 { padding-left: 9px; }
.picker-vendors button { gap: 9px; width: 100%; padding: 8px 10px; margin-bottom: 4px; min-height: 38px; text-align: start; border-radius: 6px; line-height: 1.4; overflow-wrap: anywhere; }
.picker-vendors button > :first-child { flex: none; }
.picker-vendors .picker-all { font-size: 16px; }
.picker-vendors small { margin-inline-start: auto; font-size: 11px; color: var(--ikun-muted); font-variant-numeric: tabular-nums; }
.picker-vendors button:hover, .picker-row:hover { background: var(--ikun-nav-hover); }
.picker-vendors [aria-pressed="true"] { color: var(--ikun-accent); background: var(--pick-tint); font-weight: 500; }
.picker-vendors [aria-pressed="true"] small { color: inherit; }
.picker-results { display: flex; flex-direction: column; padding-inline: 16px; }
.picker-results.is-empty { grid-column: 2 / -1; }
.picker-caption { flex: none; justify-content: space-between; padding-inline: 2px 12px; font-size: 12px; }
.picker-caption span { color: var(--ikun-muted); font-variant-numeric: tabular-nums; }
.picker-caption h3 span { margin-inline-start: 5px; font-size: 11px; }
.picker-list { position: relative; display: grid; align-content: start; gap: 7px; flex: 1; padding-block-end: 12px; }
.picker-row { display: grid; align-items: center; grid-template-columns: 15px 20px minmax(0, 1fr) auto; gap: 10px; padding: 12px; min-height: 68px; border: 1px solid var(--ikun-line); border-radius: 8px; font-size: var(--ikun-text-xs); cursor: pointer; transition: border-color var(--ikun-color-duration), background var(--ikun-color-duration); }
.picker-row.is-selected { background: var(--pick-tint); }
.picker-row.is-current { border-color: var(--ikun-accent); background: var(--pick-tint); }
.picker-row input { width: 15px; height: 15px; margin: 0; accent-color: var(--ikun-accent); cursor: pointer; }
.picker-add { display: grid; place-items: center; width: 18px; height: 18px; border: 1px solid var(--ikun-line); border-radius: 5px; font-size: inherit; line-height: 1; }
.picker-add[aria-pressed="true"] { color: white; border-color: var(--ikun-accent); background: var(--ikun-accent); font-size: var(--ikun-text-badge); }
.picker-info { min-width: 0; line-height: 1.45; }
.picker-name, .picker-summary > span { display: block; text-overflow: ellipsis; white-space: nowrap; overflow: hidden; }
.picker-name { font-weight: 600; }
.picker-summary { margin-top: 4px; color: var(--ikun-muted); font-size: var(--ikun-text-caption); gap: 6px; }
.picker-summary small { flex: none; font-size: var(--ikun-text-badge); }
.picker-summary small::before { content: '·'; margin-right: 5px; }
.picker-rate { display: grid; max-width: 105px; text-align: end; line-height: 1.45; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.picker-rate strong { font-size: inherit; font-weight: 600; }
.picker-row.is-selected strong { color: var(--ikun-accent); }
.picker-rate small { color: var(--ikun-muted); font-size: var(--ikun-text-badge); font-weight: 400; margin-inline-start: 2px; }
.group-picker button:focus-visible, .picker-row:has(input:focus-visible) { outline: 2px solid var(--ikun-accent); outline-offset: -2px; }
@container key-picker (max-width: 860px) {
  .picker-grid { grid-template-columns: minmax(0, 1fr) minmax(280px, 43%); grid-template-rows: auto var(--pane-row); }
  .picker-vendors { display: flex; contain: none; scrollbar-width: none; gap: 6px; padding: 9px 0; grid-column: 1 / -1; border-inline-end: 0; border-bottom: 1px solid var(--ikun-line); }
  .picker-vendors button { flex: none; width: auto; min-height: 33px; margin: 0; padding-block: 5px; }
  .picker-vendors h3 { display: none; }
  .picker-results { padding: 0 12px 0 0; }
  .picker-results.is-empty { grid-column: 1 / -1; }
}
@container key-picker (max-width: 640px) {
  .picker-tools { flex-direction: column; align-items: stretch; gap: 9px; margin-bottom: 9px; }
  .picker-vendors button { padding-inline: 6px; gap: 5px; font-size: 12px; }
  .picker-vendors { gap: 4px; }
  .picker-tools :deep(.ant-input-affix-wrapper) { flex: auto; }
  .picker-picks { flex-wrap: nowrap; overflow-x: auto; scrollbar-width: thin; }
  .picker-note { display: grid; grid-template-columns: 1fr auto; gap: 3px 8px; }
  .picker-note span { grid-row: 2; grid-column: 1 / -1; }
  .picker-grid { display: flex; flex-direction: column; }
  .picker-results { padding: 0; }
  .picker-list { contain: none; flex: auto; max-height: min(34dvh, 270px); }
  .picker-row { padding: 10px; gap: 8px; min-height: 62px; }
  .picker-caption { height: 36px; }
  .picker-rate { max-width: 72px; }
}
</style>
