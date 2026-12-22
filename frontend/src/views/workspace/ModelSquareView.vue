<script setup lang="ts">
import { nextTick, watch, computed, shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSpin from 'ant-design-vue/es/spin'
import Icon from '@/components/icons/Icon.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import WorkspaceShell from '@/components/workspace/WorkspaceShell.vue'
import ModelFilters from '@/components/workspace/models/ModelFilters.vue'
import PlazaCurrencyToggle from '@/components/modelPlaza/PlazaCurrencyToggle.vue'
import { useModelPlazaCurrency } from '@/composables/useModelPlazaCurrency'
import ModelCard from '@/components/workspace/models/ModelCard.vue'
import ModelPriceList from '@/components/workspace/models/ModelPriceList.vue'
import ModelToolPrices from '@/components/workspace/models/ModelToolPrices.vue'
import ModelDetailDrawer from '@/components/workspace/models/ModelDetailDrawer.vue'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { useModelSquare, type ModelEntry, type ModelBillingFilter } from '@/composables/workspace/useModelSquare'
import { platformLabel } from '@/utils/platformColors'
import coverImage from '@/assets/workspace/model-cover.webp'

const { data, loading, error, search, platform, group, mode, billing, selected, platforms,
  platformCounts, totalModels, groups, selectedGroups, entries, filteredGroups, load } = useModelSquare()
const { currency } = useModelPlazaCurrency(() => data.value?.credits_per_cny)
const { t } = useI18n()
const drawerGroup = shallowRef<number>()
// 试聊返回时只恢复当前历史条目的视图，不把筛选内容写入网址或跨账号偏好。
function rememberCatalog(groupId: number) {
  const top = document.querySelector('.ikun-console-content')?.scrollTop || window.scrollY
  const catalog = { search: search.value, platform: platform.value, group: group.value, mode: mode.value,
    billing: billing.value, name: selected.value?.name, groupId, top }
  window.history.replaceState({ ...window.history.state, chatReturnCatalog: catalog }, '')
}
const savedCatalog = window.history.state?.chatReturnCatalog
const requestedModel = useRoute().query.model
if (savedCatalog) {
  window.history.replaceState({ ...window.history.state, chatReturnCatalog: null }, '')
  search.value = savedCatalog.search
  platform.value = savedCatalog.platform
  group.value = savedCatalog.group
  mode.value = savedCatalog.mode
  billing.value = savedCatalog.billing
  watch(data, async () => {
    await nextTick()
    const entry = entries.value.find(e => e.name === savedCatalog.name && e.offers.some(o => o.group.id === savedCatalog.groupId))
    const container = document.querySelector('.ikun-console-content')
    if (container && container.scrollHeight > container.clientHeight) container.scrollTop = savedCatalog.top
    else window.scrollTo(0, savedCatalog.top)
    if (entry) openEntry(entry, savedCatalog.groupId)
  }, { once: true })
} else if (typeof requestedModel === 'string' && requestedModel) {
  // 管理目录的链接只定位当前用户本来就能看到的报价，不绕过分组可见性。
  search.value = requestedModel
  watch(data, () => {
    const entry = entries.value.find(item => item.name.toLowerCase() === requestedModel.toLowerCase())
    if (entry) openEntry(entry)
  }, { once: true })
}
const billingFilters: readonly ModelBillingFilter[] = ['all', 'usage', 'per_request']
const billingOptions = computed(() => billingFilters.map(value => ({
  value, label: t('modelPlaza.workspace.billing.' + value),
})))
const viewOptions = [{ value: 'cards' }, { value: 'groups' }]
function openEntry(entry: ModelEntry, groupId?: number) {
  drawerGroup.value = groupId
  selected.value = entry
}
function openOffer(group: ModelPlazaGroup, model: PlazaModel) {
  const platform = model.platform || group.platform
  const billingMode = model.pricing?.billing_mode || 'token'
  const entry = entries.value.find(item => item.name === model.name && item.platform === platform && item.billingMode === billingMode)
  openEntry(entry ?? { name: model.name, platform, billingMode, offers: [{ group, model }] }, group.id)
}
const billingSections = computed(() => ['token', 'per_request', 'image', 'video'].map(mode => ({
  mode, entries: entries.value.filter(entry => (entry.billingMode || 'token') === mode)
})).filter(section => section.entries.length))
const visibleGroups = computed(() => {
  const query = search.value.trim().toLowerCase()
  const modelsByGroup = new Map(filteredGroups.value.map(group => [group.id, group.models]))
  return selectedGroups.value.map(group => ({
    ...group,
    models: modelsByGroup.get(group.id) ?? [],
    tool_prices: (group.tool_prices ?? []).filter(tool => (
      (billing.value === 'all' || (billing.value === 'per_request') === (tool.unit === 'request')) &&
      (!query || [tool.path, 'deepseek-tools-' + tool.tool, t('modelPlaza.toolPrices.names.' + tool.tool)]
        .some(text => text.toLowerCase().includes(query)))
    )),
  })).filter(group => group.models.length || group.tool_prices.length)
})
const cardToolPlacement = computed(() => {
  // 模型卡片仍合并同模型的报价，工具跟在各自分组最后一张可见卡片后。
  const lastCardByGroup = new Map<number, ModelEntry>()
  for (const section of billingSections.value) {
    for (const entry of section.entries) {
      for (const { group } of entry.offers) lastCardByGroup.set(group.id, entry)
    }
  }
  const afterCard = new Map<ModelEntry, ModelPlazaGroup[]>()
  const toolOnlyGroups: ModelPlazaGroup[] = []
  for (const group of visibleGroups.value) {
    if (!group.tool_prices.length) continue
    const entry = lastCardByGroup.get(group.id)
    if (!entry) {
      toolOnlyGroups.push(group)
    } else {
      const groups = afterCard.get(entry) ?? []
      groups.push(group)
      afterCard.set(entry, groups)
    }
  }
  return { afterCard, toolOnlyGroups }
})
function selectPlatform(value: string) {
  platform.value = value
  group.value = ''
}
function resetFilters() {
  platform.value = ''
  group.value = ''
  search.value = ''
  billing.value = 'all'
}
</script>

<template>
  <WorkspaceShell class="workspace-discovery">
    <div class="catalog-layout">
      <ModelFilters :platforms="platforms" :counts="platformCounts" :total="totalModels"
        :groups="groups" :platform="platform" :group="group"
        @platform="selectPlatform" @group="group = $event" @reset="resetFilters" />
      <section class="catalog-content" :class="{ 'catalog-list': mode === 'groups' }">
        <div v-if="mode === 'cards'" class="catalog-cover" :style="{ '--catalog-cover-image': 'url(' + coverImage + ')' }">
          <div><h2>{{ platform ? platformLabel(platform) : '全部模型' }}</h2><span class="cover-count">{{ t("modelPlaza.workspace.counts", { models: entries.length, groups: visibleGroups.length }) }}</span></div>
          <div class="cover-mark" aria-hidden="true">
            <PlatformBrandIcon v-if="platform" :platform="platform" :size="35" />
            <Icon v-else name="sparkles" size="xl" />
          </div>
        </div>
        <header v-else class="catalog-list-title">
          <h2>{{ platform ? platformLabel(platform) : '全部模型' }}</h2>
          <span>{{ t('modelPlaza.workspace.counts', { models: entries.length, groups: visibleGroups.length }) }}</span>
        </header>
        <div class="catalog-toolbar" data-tour="model-catalog-toolbar">
          <AntInput v-model:value="search" class="model-search" size="large"
            :placeholder="t('modelPlaza.toolPrices.search')" :aria-label="t('modelPlaza.toolPrices.search')">
            <template #prefix><SearchOutlined aria-hidden="true" /></template>
          </AntInput>
          <div class="catalog-preferences">
            <PlazaCurrencyToggle v-model="currency" :credits-per-cny="data?.credits_per_cny" />
            <AntSegmented v-model:value="billing" class="ikun-page-switcher catalog-switch" :options="billingOptions"
              role="group" :aria-label="t('modelPlaza.workspace.billingFilter')" />
          </div>
          <div class="catalog-actions">
            <AntSegmented v-model:value="mode" class="ikun-page-switcher catalog-switch" :options="viewOptions"
              role="group" :aria-label="t('modelPlaza.workspace.viewMode')">
              <template #label="{ value }">
                <span class="catalog-view-label">
                  <Icon :name="value === 'cards' ? 'grid' : 'list'" size="sm" aria-hidden="true" />
                  {{ t(value === 'cards' ? 'modelPlaza.workspace.cards' : 'modelPlaza.workspace.priceList') }}
                </span>
              </template>
            </AntSegmented>
            <AntButton class="catalog-refresh" :loading="loading" @click="load">
              <template #icon><ReloadOutlined aria-hidden="true" /></template>
              {{ t('common.refresh') }}
            </AntButton>
          </div>
        </div>
        <AntAlert v-if="error" class="catalog-error" type="error" show-icon :message="error">
          <template #action><AntButton size="small" @click="load">重试</AntButton></template>
        </AntAlert>
        <div v-if="loading && !visibleGroups.length" class="catalog-state" role="status">
          <AntSpin /><span>正在读取模型…</span>
        </div>
        <AntEmpty v-else-if="!visibleGroups.length" class="catalog-state" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
          :description="t('modelPlaza.toolPrices.noResults')">
          <AntButton @click="resetFilters">重置筛选</AntButton>
        </AntEmpty>
        <div v-else-if="mode === 'cards'" class="space-y-6">
          <section v-for="section in billingSections" :key="section.mode" :data-billing-mode="section.mode">
            <h3 class="catalog-section-heading mb-3 text-sm font-medium">{{ t('modelPlaza.billingSections.' + section.mode) }} <span class="ml-1 text-xs">{{ section.entries.length }}</span></h3>
            <div class="model-grid">
              <template v-for="entry in section.entries" :key="entry.platform + ':' + entry.name + ':' + entry.billingMode">
                <ModelCard :entry="entry" :currency="currency" :credits-per-cny="data?.credits_per_cny" @detail="openEntry(entry)" />
                <ModelToolPrices v-for="toolGroup in cardToolPlacement.afterCard.get(entry)" :key="toolGroup.id"
                  class="model-grid-tools" :group="toolGroup" :currency="currency" :credits-per-cny="data?.credits_per_cny" />
              </template>
            </div>
          </section>
          <ModelToolPrices v-for="toolGroup in cardToolPlacement.toolOnlyGroups" :key="toolGroup.id"
            :group="toolGroup" :currency="currency" :credits-per-cny="data?.credits_per_cny" />
        </div>
        <ModelPriceList v-else :groups="visibleGroups" :currency="currency" :credits-per-cny="data?.credits_per_cny" @detail="openOffer" />
      </section>
    </div>
    <ModelDetailDrawer :entry="selected" :group-id="drawerGroup" :currency="currency" :credits-per-cny="data?.credits_per_cny" @chat="rememberCatalog" @close="selected = null" />
  </WorkspaceShell>
</template>

<style scoped>
.catalog-layout { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 26px; align-items: start; }
.catalog-content { min-width: 0; container-type: inline-size; }
.catalog-cover {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 20px;
  min-height: 116px;
  padding: 24px 28px;
  border-radius: 17px 17px 0 0;
  background: linear-gradient(100deg, rgb(17 25 34 / .88), rgb(20 30 44 / .66)), var(--catalog-cover-image);
  background-size: cover;
  background-position: center 48%;
  color: #f8fbff;
}
.catalog-cover h2 { font-size: 23px; font-weight: 650; letter-spacing: -.5px; margin-bottom: 9px; }
.cover-count { font-size: 11px; padding: 4px 8px; background: var(--ws-soft); color: var(--ws-text); border-radius: 6px; }
.cover-mark { display: grid; place-items: center; flex-shrink: 0; width: 63px; height: 63px; border-radius: 17px; color: var(--ws-primary); background: var(--ws-surface); box-shadow: inset 0 0 0 1px var(--ws-line); }
.catalog-list-title { display: flex; align-items: baseline; flex-wrap: wrap; gap: 5px 12px; margin: 0 0 12px; }
.catalog-list-title h2 { font-size: 19px; font-weight: 650; color: var(--ws-text); }
.catalog-list-title span { font-size: 12px; color: var(--ws-muted); }
.catalog-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; padding: 12px; margin-bottom: 22px; background: var(--ws-surface); border-radius: 0 0 13px 13px; box-shadow: 0 1px 0 var(--ws-line); }
.catalog-list .catalog-toolbar { border: 1px solid var(--ws-line); border-radius: 10px; margin-bottom: 15px; box-shadow: none; }
.catalog-preferences { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 9px; }
.model-search.ant-input-affix-wrapper { flex: 1 1 120px; min-width: 0; height: 38px; font-size: 13px; }
.model-search :deep(.ant-input-prefix) { color: var(--ws-muted); margin-inline-end: 7px; }
.catalog-switch { flex-shrink: 0; font-size: 12px; }
.catalog-switch :deep(.ant-segmented-item-label) { padding-inline: 9px; }
.catalog-toolbar :deep(.ant-segmented-item:has(:focus-visible)) { outline: 2px solid var(--ws-primary); outline-offset: -1px; }
.catalog-view-label { display: inline-flex; align-items: center; gap: 6px; vertical-align: top; }
.catalog-actions { display: flex; align-items: center; gap: 5px; margin-inline-start: auto; }
.catalog-refresh.ant-btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; height: 38px; padding-inline: 8px; font-size: 12px; }
.catalog-refresh :deep(:is(.anticon, .ant-btn-loading-icon) + span) { margin-inline-start: 0; }
.catalog-error { margin-bottom: 16px; }
.catalog-state { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; min-height: 230px; margin: 0; padding: 36px; color: var(--ws-muted); }
.catalog-state :deep(.ant-empty-footer) { margin-top: 0; }
.catalog-section-heading span { color: var(--ws-muted); }
.model-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 17px; }
.model-grid-tools { grid-column: 1 / -1; }
@container (min-width: 620px) { .model-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@container (min-width: 1040px) { .model-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
@media (max-width: 1100px) { .catalog-layout { display: block; } }
@container (max-width: 680px) { .catalog-toolbar { gap: 7px; padding: 9px; } .model-search.ant-input-affix-wrapper { flex-basis: 100%; } }
@container (max-width: 470px) { .catalog-switch :deep(.ant-segmented-item-label) { padding-inline: 7px; } }
@media (max-width: 650px) { .catalog-cover { min-height: 105px; padding: 20px; } .catalog-cover h2 { font-size: 21px; } .cover-mark { width: 51px; height: 51px; border-radius: 13px; } }
</style>
