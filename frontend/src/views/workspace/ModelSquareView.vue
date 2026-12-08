<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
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
const billingFilters: readonly ModelBillingFilter[] = ['all', 'usage', 'per_request']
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
        <div v-if="mode === 'cards'" class="catalog-cover" :style="{ backgroundImage: 'linear-gradient(100deg, #153f68dd, #204f8ca6), url(' + coverImage + ')' }">
          <div><h2>{{ platform ? platformLabel(platform) : '全部模型' }}</h2><span class="cover-count">{{ t("modelPlaza.workspace.counts", { models: entries.length, groups: visibleGroups.length }) }}</span></div>
          <div class="cover-mark" aria-hidden="true">
            <ProviderIcon v-if="platform" :provider="platform" :size="35" />
            <Icon v-else name="sparkles" size="xl" />
          </div>
        </div>
        <header v-else class="catalog-list-title">
          <h2>{{ platform ? platformLabel(platform) : '全部模型' }}</h2>
          <span>{{ t('modelPlaza.workspace.counts', { models: entries.length, groups: visibleGroups.length }) }}</span>
        </header>
        <div class="catalog-toolbar">
          <label class="model-search"><Icon name="search" size="sm" /><input v-model="search" class="ws-input" :placeholder="t('modelPlaza.toolPrices.search')" :aria-label="t('modelPlaza.toolPrices.search')" /></label>
          <div class="catalog-preferences">
            <PlazaCurrencyToggle v-model="currency" :credits-per-cny="data?.credits_per_cny" />
            <div class="model-view-toggle billing-toggle" role="group" :aria-label="t('modelPlaza.workspace.billingFilter')">
              <button v-for="filter in billingFilters" :key="filter" type="button" :aria-pressed="billing === filter" @click="billing = filter">
                {{ t('modelPlaza.workspace.billing.' + filter) }}
              </button>
            </div>
          </div>
          <div class="catalog-actions">
            <div class="model-view-toggle view-toggle" role="group" :aria-label="t('modelPlaza.workspace.viewMode')">
              <button type="button" :aria-pressed="mode === 'cards'" @click="mode = 'cards'">
                <Icon name="grid" size="sm" aria-hidden="true" />{{ t('modelPlaza.workspace.cards') }}
              </button>
              <button type="button" :aria-pressed="mode === 'groups'" @click="mode = 'groups'">
                <Icon name="list" size="sm" aria-hidden="true" />{{ t('modelPlaza.workspace.priceList') }}
              </button>
            </div>
            <button type="button" class="ws-button catalog-refresh" :disabled="loading" @click="load">
              <Icon name="refresh" size="sm" :class="{ 'ws-spin': loading }" aria-hidden="true" />
              {{ t('common.refresh') }}
            </button>
          </div>
        </div>
        <div v-if="error" class="ws-error" role="alert">{{ error }}<button @click="load">重试</button></div>
        <div v-if="loading && !visibleGroups.length" class="ws-empty" role="status"><Icon name="refresh" class="ws-spin" /><p>正在读取模型…</p></div>
        <div v-else-if="!visibleGroups.length" class="ws-empty"><Icon name="search" size="lg" /><h2>{{ t('modelPlaza.toolPrices.noResults') }}</h2><button class="ws-button" @click="resetFilters">重置筛选</button></div>
        <div v-else-if="mode === 'cards'" class="space-y-6">
          <section v-for="section in billingSections" :key="section.mode" :data-billing-mode="section.mode">
            <h3 class="mb-3 text-sm font-medium">{{ t('modelPlaza.billingSections.' + section.mode) }} <span class="ml-1 text-xs text-gray-500">{{ section.entries.length }}</span></h3>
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
    <ModelDetailDrawer :entry="selected" :group-id="drawerGroup" :currency="currency" :credits-per-cny="data?.credits_per_cny" @close="selected = null" />
  </WorkspaceShell>
</template>

<style scoped>
.catalog-layout { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 26px; align-items: start; }
.catalog-content { min-width: 0; container-type: inline-size; }
.catalog-cover { display: flex; justify-content: space-between; align-items: center; gap: 20px; min-height: 116px; padding: 24px 28px; border-radius: 17px 17px 0 0; background-size: cover; background-position: center 48%; color: #f8fbff; }
.catalog-cover h2 { font-size: 23px; font-weight: 650; letter-spacing: -.5px; margin-bottom: 9px; }
.cover-count { font-size: 11px; padding: 4px 8px; background: #f1f6fc; color: #254665; border-radius: 6px; }
.cover-mark { display: grid; place-items: center; flex-shrink: 0; width: 63px; height: 63px; border-radius: 17px; color: #213b55; background: #f2f7f4eb; box-shadow: inset 0 1px #ffffffcc; }
.catalog-list-title { display: flex; align-items: baseline; flex-wrap: wrap; gap: 5px 12px; margin: 0 0 12px; }
.catalog-list-title h2 { font-size: 19px; font-weight: 650; color: var(--ws-text); }
.catalog-list-title span { font-size: 12px; color: var(--ws-muted); }
.catalog-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; padding: 12px; margin-bottom: 22px; background: var(--ws-surface); border-radius: 0 0 13px 13px; box-shadow: 0 1px 0 var(--ws-line); }
.catalog-list .catalog-toolbar { border: 1px solid var(--ws-line); border-radius: 10px; margin-bottom: 15px; box-shadow: none; }
.catalog-preferences { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 9px; }
.model-search { position: relative; flex: 1 1 120px; min-width: 0; }
.model-search > svg { position: absolute; top: 12px; left: 12px; color: var(--ws-muted); }
.model-search input { padding-left: 37px; background: var(--ws-soft); border-color: transparent; }
.model-view-toggle { display: flex; flex-shrink: 0; padding: 3px; background: var(--ws-soft); border-radius: 8px; }
.model-view-toggle button { display: flex; align-items: center; gap: 6px; padding: 7px 9px; color: var(--ws-muted); border-radius: 6px; font-size: 12px; white-space: nowrap; }
.model-view-toggle button[aria-pressed='true'] { color: var(--ws-text); background: var(--ws-surface); box-shadow: 0 1px 3px #00000012; }
.model-view-toggle button:focus-visible { outline: 2px solid var(--ws-primary); outline-offset: 2px; }
.billing-toggle button { min-height: 32px; white-space: nowrap; }
.catalog-actions { display: flex; align-items: center; gap: 5px; margin-inline-start: auto; }
.catalog-actions .catalog-refresh { min-height: 36px; padding: 6px 8px; font-size: 12px; white-space: nowrap; }
.model-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 17px; }
.model-grid-tools { grid-column: 1 / -1; }
@media (min-width: 1700px) { .model-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
@media (max-width: 1100px) { .catalog-layout { display: block; } }
@container (max-width: 680px) { .catalog-toolbar { gap: 7px; padding: 9px; } .model-search { flex-basis: 100%; } }
@container (max-width: 470px) { .model-view-toggle button { min-height: 36px; padding: 7px; } }
@media (max-width: 650px) { .model-grid { grid-template-columns: 1fr; } .catalog-cover { min-height: 105px; padding: 20px; } .catalog-cover h2 { font-size: 21px; } .cover-mark { width: 51px; height: 51px; border-radius: 13px; } }
</style>
