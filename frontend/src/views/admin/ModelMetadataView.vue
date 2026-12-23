<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import { ArrowUpOutlined, CopyOutlined, EditOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import AppLayout from '@/components/layout/AppLayout.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import { displayPrices } from '@/components/admin/channel/catalogPrices'
import ModelMetadataEditor from '@/components/admin/channel/ModelMetadataEditor.vue'
import { listModelMetadata, type ModelMetadataItem, type PlazaMetadata } from '@/api/admin/modelMetadata'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { extractApiErrorMessage } from '@/utils/apiError'
import { matchesPlazaMetadata, plazaDisplayTags } from '@/utils/modelPlazaMetadata'
import { getConfiguredTablePageSizeOptions, normalizeTablePageSize } from '@/utils/tablePreferences'
import './channel-pricing.css'

const { t, locale } = useI18n()
const label = (key: string) => t('admin.channels.metadata.' + key)
const router = useRouter()
const route = useRoute()
const { menuVisible } = useMenuVisibility()
const mobile = useMediaQuery('(max-width: 760px)')
const compact = useMediaQuery('(max-width: 1050px)')
const wide = useMediaQuery('(min-width: 1420px)')
const items = shallowRef<ModelMetadataItem[]>([])
const loading = ref(false)
const error = ref('')
const search = ref('')
const vendor = ref<string>()
const filter = ref('all')
const page = ref(1)
const pageSize = ref(normalizeTablePageSize(null))
const pageOptions = getConfiguredTablePageSizeOptions().map(String)
const editor = shallowRef<{ row?: ModelMetadataItem; copy?: boolean; name?: string; template?: PlazaMetadata }>()
let request: AbortController | undefined

const vendorName = (row: ModelMetadataItem) => row.metadata?.vendor || row.pricing.provider
const vendors = computed(() => Array.from(new Set(items.value.map(vendorName).filter((v): v is string => !!v))).sort())
const isIncomplete = (row: ModelMetadataItem) => !row.metadata?.vendor || !(row.metadata.description_zh || row.metadata.description_en)
const criteria: Record<string, (row: ModelMetadataItem) => boolean> = {
  all: () => true, manual: row => row.pricing.source === 'manual', catalog: row => row.pricing.source === 'catalog',
  unpriced: row => row.pricing.source === 'missing', linked: row => !!row.groups.length, incomplete: isIncomplete,
  custom: row => row.source === 'custom', builtin: row => row.source === 'builtin', automatic: row => row.source === 'automatic',
}
const options = computed(() => Object.entries(criteria).map(([value, matches]) => ({
  value, label: label(value) + ' · ' + items.value.filter(matches).length,
})))
const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  return items.value.filter(row => {
    const m = row.metadata
    if (!criteria[filter.value](row) || (vendor.value && vendor.value !== vendorName(row))) return false
    return matchesPlazaMetadata(row.name, m, q) || row.pricing.provider?.toLowerCase().includes(q) || row.groups.some(group => group.toLowerCase().includes(q))
  })
})
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value)
  .map(item => ({ ...item, item, rates: displayPrices(item.pricing.prices), chips: features(item), context: item.metadata?.context_window || item.metadata?.catalog_context,
    output: item.metadata?.max_output_tokens })))
const columns = computed<ColumnsType<ModelMetadataItem>>(() => [
  { key: 'model', title: label('model') },
  { key: 'rates', title: label('rates'), width: mobile.value ? 102 : 128, align: 'right' },
  ...(wide.value ? [{ key: 'features', title: label('features'), width: '15%' }] : []),
  ...(!mobile.value ? [
    { key: 'cacheRates', title: label('cacheRates'), width: 120, align: 'right' as const },
    ...(!compact.value ? [{ key: 'limits', title: label('limits'), width: 134, align: 'right' as const }] : []),
    { key: 'groups', title: t('modelPlaza.title'), width: 106, align: 'center' as const },
  ] : []),
  ...(!mobile.value ? [{ key: 'source', title: label('priceSource'), width: 98, align: 'center' as const }] : []),
  { key: 'actions', title: t('common.actions'), width: compact.value ? 74 : 116, align: 'center' },
])

function features(row: ModelMetadataItem) {
  const m = row.metadata
  return [...new Set([...(m?.capabilities ?? []).map(key => t('modelPlaza.capabilities.' + key)), ...plazaDisplayTags(m, locale.value)])]
}
const compactNumber = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 2 })
function formatLimit(value?: number) {
  return value ? compactNumber.format(value) : '—'
}
function edit(row?: ModelMetadataItem, copy = false) {
  editor.value = { row, copy, name: !row && !filtered.value.length ? search.value.trim() : undefined }
}
function fillMissing(row: ModelMetadataItem, template: PlazaMetadata) {
  editor.value = { row, template }
}
function clearFilters() {
  search.value = ''
  vendor.value = undefined
  filter.value = 'all'
  page.value = 1
}
watch([search, vendor, filter], () => { page.value = 1 })

async function load(openModel?: string) {
  request?.abort()
  const current = new AbortController()
  request = current
  loading.value = true
  error.value = ''
  try {
    const result = await listModelMetadata(current.signal)
    if (current.signal.aborted) return
    // 优先列出站内在用的模型，未接入的内置目录保留供检索和复制。
    items.value = result.sort((a, b) => Number(!!b.groups.length) - Number(!!a.groups.length)
      || Number(!!b.pricing.revision) - Number(!!a.pricing.revision)
      || Number(!!b.revision) - Number(!!a.revision)
      || a.name.localeCompare(b.name, 'en', { numeric: true }))
    if (openModel) {
      const row = result.find(item => item.name.toLowerCase() === openModel.toLowerCase())
      if (row) edit(row)
      else editor.value = { name: openModel }
    }
    page.value = Math.min(page.value, Math.ceil(filtered.value.length / pageSize.value) || 1)
  } catch (err) {
    if (!current.signal.aborted) error.value = extractApiErrorMessage(err, label('loadError'))
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

function closeEditor() {
  editor.value = undefined
  if (route.query.model) void router.replace({ path: route.path })
}
function onSaved(name?: string) {
  closeEditor()
  if (name) {
    clearFilters()
    search.value = name
  }
  void load()
}
onMounted(() => load(typeof route.query.model === 'string' ? route.query.model : undefined))
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <AppLayout>
    <AntCard class="channel-pricing-page metadata-page" :bordered="false">
      <div class="channel-toolbar">
        <div class="channel-filters">
          <AntInput v-model:value="search" allow-clear :maxlength="256" :placeholder="label('search')" :aria-label="label('search')">
            <template #prefix><SearchOutlined /></template>
          </AntInput>
          <AntSelect v-model:value="vendor" allow-clear show-search :options="vendors.map(value => ({ value }))"
            :placeholder="label('allVendors')" :aria-label="label('vendor')" :dropdown-match-select-width="220" />
          <AntSelect v-model:value="filter" class="metadata-scope" :options="options" :aria-label="label('filter')" />
        </div>
        <div class="channel-toolbar-actions">
          <AntButton :loading="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="load()">
            <template #icon><ReloadOutlined /></template>
          </AntButton>
          <AntButton v-if="menuVisible('/model-square')" @click="router.push('/model-square')">
            <template #icon><ArrowUpOutlined class="launch" /></template>{{ t('modelPlaza.title') }}
          </AntButton>
          <AntButton type="primary" :disabled="loading || !!error" @click="edit()">
            <template #icon><PlusOutlined /></template>{{ label('create') }}
          </AntButton>
        </div>
      </div>
      <AntAlert v-if="error" type="error" show-icon :message="error" class="channel-list-error" />
      <AntTable :columns="columns" :data-source="visible" :pagination="false" :loading="loading" size="small" row-key="name" table-layout="fixed">
        <template #headerCell="{ column }">
          <div v-if="column.key === 'rates' || column.key === 'cacheRates'" class="unit-heading">{{ column.title }}<small>USD / 1M</small></div>
        </template>
        <template #bodyCell="{ column, record: row }">
          <button v-if="column.key === 'model'" class="metadata-model" :title="row.name" @click="edit(row.item)">
            <ModelIcon :model="row.name" size="26px" />
            <span class="identity">
              <strong>{{ row.name }}</strong>
              <small>{{ vendorName(row.item) || label('unspecified') }} · {{ label(row.source) }}</small>
              <small v-if="compact && (row.context || row.output)" :title="t('modelPlaza.contextWindow') + ' / ' + t('modelPlaza.maxOutput')">
                {{ formatLimit(row.context) }} / {{ formatLimit(row.output) }} tokens
              </small>
            </span>
            <ArrowUpOutlined v-if="mobile && row.groups.length && menuVisible('/model-square')" class="launch"
              @click.stop="router.push({ path: '/model-square', query: { model: row.name } })" />
          </button>
          <div v-else-if="column.key === 'features'" class="feature-list" :title="row.chips.join(' · ')">
            <span v-for="tag in row.chips.slice(0, 2)" :key="tag">{{ tag }}</span>
            <small v-if="row.chips.length > 2">+{{ row.chips.length - 2 }}</small>
            <small v-else-if="!row.chips.length">—</small>
          </div>
          <button v-else-if="column.key === 'rates'" class="pair" @click="edit(row.item)">
            <template v-if="row.rates.input_price != null || row.rates.output_price != null">
              {{ row.rates.input_price ?? '—' }} <i>/</i> {{ row.rates.output_price ?? '—' }}
              <small v-if="row.rates.peak_multiplier > 1">{{ label('peakPrice') }} {{ row.rates.peak_multiplier }}×</small>
              <small v-if="row.rates.threshold">{{ label('contextTier') }} · {{ row.rates.second_threshold ? 3 : 2 }} {{ label('tiers') }}</small>
            </template>
            <small v-if="row.rates.image_price != null">{{ row.rates.image_price }} USD / {{ label('perImage') }}</small>
            <small v-else-if="row.rates.input_price == null && row.rates.output_price == null">—</small>
            <small v-if="mobile">{{ label(row.pricing.source === 'missing' ? 'unpriced' : row.pricing.source) }}</small>
          </button>
          <span v-else-if="column.key === 'cacheRates'" class="pair">
            {{ row.rates.cache_read_price ?? '—' }} <i>/</i> {{ row.rates.cache_write_price ?? '—' }}
          </span>
          <span v-else-if="column.key === 'limits'" class="pair" :title="[row.context?.toLocaleString(),row.output?.toLocaleString()].join(' / ')">
            {{ formatLimit(row.context) }} <i>/</i> {{ formatLimit(row.output) }}
          </span>
          <template v-else-if="column.key === 'groups'">
            <button v-if="row.groups.length && menuVisible('/model-square')" type="button" class="plaza-link"
              :title="row.groups.join(' · ')" :aria-label="label('open') + ' ' + row.name"
              @click="router.push({ path: '/model-square', query: { model: row.name } })">
              {{ t('admin.channels.metadata.groups', { count: row.groups.length }) }}<ArrowUpOutlined class="launch" />
            </button>
            <small v-else>{{ row.groups.length ? t('admin.channels.metadata.groups', { count: row.groups.length }) : label('unlinked') }}</small>
          </template>
          <template v-else-if="column.key === 'source'">
            <span class="source" :data-source="row.pricing.source">{{ label(row.pricing.source === 'missing' ? 'unpriced' : row.pricing.source) }}</span>
          </template>
          <div v-else-if="column.key === 'actions'" class="metadata-actions">
            <AntButton type="text" size="small" :aria-label="label('edit') + ' ' + row.name" :title="label('edit')" @click="edit(row.item)">
              <template #icon><EditOutlined /></template><span v-if="!compact">{{ t('common.edit') }}</span>
            </AntButton>
            <AntButton type="text" size="small" :aria-label="label('copy') + ' ' + row.name" :title="label('copy')" @click="edit(row.item, true)">
              <template #icon><CopyOutlined /></template>
            </AntButton>
          </div>
        </template>
        <template #emptyText>
          <AntEmpty v-if="!loading && !error" :description="label('empty')">
            <AntButton @click="clearFilters">{{ t('admin.channels.workspace.resetFilters') }}</AntButton>
          </AntEmpty>
        </template>
      </AntTable>
      <footer class="channel-list-footer">
        <span>{{ t('admin.channels.metadata.results', { count: filtered.length }) }}</span>
        <AntPagination v-model:current="page" v-model:page-size="pageSize" :total="filtered.length" :page-size-options="pageOptions"
          :disabled="loading" show-size-changer size="small" :simple="mobile" />
      </footer>
    </AntCard>
    <ModelMetadataEditor v-if="editor" :key="editor.copy ? 'copy:' + editor.row?.name : editor.row?.name" v-bind="editor" :items="items" :vendors="vendors"
      @close="closeEditor" @edit="edit" @fill="fillMissing" @saved="onSaved" />
  </AppLayout>
</template>

<style scoped>
.unit-heading small, .pair small { display: block; font-size: 11px; line-height: 1.25; }
.pair { font-variant-numeric: tabular-nums; line-height: 1.55; text-align: end; overflow-wrap: anywhere; }
button.pair { font-weight: 550; color: var(--ikun-text); }
button.pair:hover { color: var(--ikun-accent); }
.pair i { color: var(--ikun-muted); opacity: .6; margin: 0 3px; font-style: normal; }

.metadata-page .channel-filters { flex-basis: 470px; }
.metadata-page .channel-filters .metadata-scope { flex-basis: 156px; }
.metadata-page .channel-filters > .ant-input-affix-wrapper { max-width: 390px; }
.metadata-page :deep(.ant-table) { font-size: var(--ikun-text-sm, 13px); }
.metadata-page :deep(.ant-table-thead > tr > th) { color: var(--ikun-muted); font-weight: 500; }
.metadata-page :deep(.ant-table-tbody > tr > td) { padding-block: 10px; }
.metadata-model, .metadata-actions, .plaza-link, .feature-list, .source { display: flex; align-items: center; }
.metadata-model { width: 100%; gap: 12px; text-align: start; color: var(--ikun-text); }
.metadata-model:hover strong, .metadata-actions :deep(.ant-btn:first-child), .plaza-link { color: var(--ikun-accent); }
.metadata-model :deep(.model-icon-fallback) { color: var(--ikun-muted); background: color-mix(in srgb, var(--ikun-text) 7%, var(--ikun-panel)); }
:global(html.dark .metadata-model path[fill="#000000"]) { fill: var(--ikun-text); }
.identity { display: grid; min-width: 0; gap: 2px; line-height: 1.45; }
.identity strong { font-weight: 550; }
.identity > *, .feature-list > span { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.metadata-page small { color: var(--ikun-muted); font-size: 12px; }
.feature-list { gap: 5px; }
.feature-list span { font-size: 12px; padding: 2px 7px; border-radius: 5px; background: color-mix(in srgb, var(--ikun-text) 5%, var(--ikun-panel)); }
.amount { font-variant-numeric: tabular-nums; }
.source { justify-content: center; gap: 6px; font-size: 12px; }
.source::before { content: ''; width: 6px; height: 6px; border-radius: 50%; background: var(--ikun-muted); opacity: .6; }
.source[data-source=manual]::before { background: var(--ikun-accent); opacity: 1; }
.source[data-source=missing]::before { background: #db901d; opacity: 1; }
.source[data-source=catalog]::before { background: #23a480; opacity: 1; }
.plaza-link { margin: auto; font-size: 12px; gap: 4px; }
.plaza-link:hover { text-decoration: underline; }
.launch { transform: rotate(45deg); }
.metadata-actions { justify-content: center; gap: 4px; }
.metadata-actions :deep(.ant-btn) { gap: 4px; font-size: 13px; }
@media (max-width: 760px) {
  .metadata-page .channel-filters { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  .metadata-page .channel-filters > .ant-input-affix-wrapper { grid-column: 1/-1; max-width: none; }
  .metadata-page .channel-toolbar-actions { gap: 6px; width: 100%; flex-wrap: wrap; }
  .metadata-page .channel-toolbar-actions :deep(.ant-btn-primary) { margin-inline-start: auto; }
  .metadata-page .source { gap: 3px; line-height: 1.5; font-size: 11px; }
  .metadata-page .source::before { display: none; }
  .metadata-page .plaza-link { font-size: 11px; margin-top: 4px; white-space: nowrap; }
  .metadata-model { gap: 7px; }
  .metadata-page :deep(.ant-table .ant-table-cell) { padding-inline: 4px; }
  .metadata-page .identity small { white-space: normal; overflow-wrap: anywhere; font-size: 11px; }
  .identity strong { white-space: normal; overflow-wrap: anywhere; }
}
</style>
