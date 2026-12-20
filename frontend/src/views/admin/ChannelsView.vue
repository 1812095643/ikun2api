<template>
  <AppLayout>
    <AntCard class="channel-pricing-page" :bordered="false">
      <div class="channel-toolbar">
        <div class="channel-filters">
          <AntInput :value="searchQuery" allow-clear :maxlength="100" :placeholder="t('admin.channels.workspace.search')"
            :aria-label="t('admin.channels.workspace.search')" @update:value="searchChannels" @press-enter="applyFilters">
            <template #prefix><SearchOutlined /></template>
          </AntInput>
          <AntSelect v-model:value="filters.status" :options="statusFilterOptions" :aria-label="t('admin.channels.columns.status')" @change="applyFilters" />
        </div>
        <div class="channel-toolbar-actions">
          <AntButton :loading="loading" @click="loadChannels()"><template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}</AntButton>
          <AntButton type="primary" @click="openCreateDialog"><template #icon><PlusOutlined /></template>{{ t('admin.channels.createChannel') }}</AntButton>
        </div>
      </div>

      <AntAlert v-if="listError" class="channel-list-error" type="error" show-icon :message="listError">
        <template #action><AntButton size="small" @click="loadChannels()">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <ChannelPricingTable :items="channels" :groups="groupById" :loading="loading" :busy-ids="busyIds"
        :sort-by="sortState.sort_by" :sort-order="sortState.sort_order"
        @edit="openEditDialog" @status="toggleChannelStatus" @remove="confirmDelete" @sort="handleSort">
        <template #empty>
          <AntEmpty v-if="!loading && !listError" :description="t(filtering ? 'admin.channels.workspace.noMatches' : 'admin.channels.noChannelsYet')">
            <AntButton v-if="filtering" @click="clearFilters">{{ t('admin.channels.workspace.resetFilters') }}</AntButton>
            <AntButton v-else type="primary" @click="openCreateDialog">{{ t('admin.channels.createChannel') }}</AntButton>
          </AntEmpty>
          <span v-else aria-hidden="true">—</span>
        </template>
      </ChannelPricingTable>
      <footer v-if="pagination.total > 0" class="channel-list-footer">
        <span>{{ t('admin.channels.workspace.results', { count: pagination.total }) }}</span>
        <AntPagination :current="pagination.page" :total="pagination.total" :page-size="pagination.page_size" :disabled="loading"
          :page-size-options="pageSizeOptions" show-size-changer size="small" @change="handlePageChange" />
      </footer>
    </AntCard>

    <BusinessDrawer :open="showDialog" :title="editorTitle" :busy="submitting" :width="1020" @close="closeDialog">
      <div v-if="editorLoading" class="channel-editor-loading" role="status"><AntSpin />{{ t('common.loading') }}</div>
      <AntAlert v-else-if="editorLoadError" show-icon type="error" :message="editorLoadError">
        <template #action><AntButton size="small" @click="prepareEditor()">{{ t('admin.channels.workspace.retry') }}</AntButton></template>
      </AntAlert>
      <form v-else-if="showDialog" id="channel-form" class="channel-editor" novalidate @submit.prevent="handleSubmit">
        <AntTabs id="channel-platform-tabs" v-model:active-key="activeTab" :animated="false" :aria-label="t('admin.channels.form.platformConfig')">
          <AntTabs.TabPane key="basic" :tab="t('admin.channels.form.basicSettings')">
            <div class="channel-basic-grid">
              <label class="channel-field">
                <span>{{ t('admin.channels.form.name') }} <span class="channel-required">*</span></span>
                <AntInput v-model:value="form.name" required :maxlength="100" :placeholder="t('admin.channels.form.namePlaceholder')" />
              </label>
              <label v-if="editingChannel" class="channel-field">
                <span>{{ t('admin.channels.form.status') }}</span>
                <AntSelect v-model:value="form.status" :options="statusEditOptions" :aria-label="t('admin.channels.form.status')" />
              </label>
              <label class="channel-field channel-span">
                <span>{{ t('admin.channels.form.description') }}</span>
                <AntTextarea v-model:value="form.description" :rows="2" :placeholder="t('admin.channels.form.descriptionPlaceholder')" />
              </label>
            </div>

            <section class="channel-section">
              <h3>{{ t('admin.channels.form.platformConfig') }}</h3>
              <div class="channel-platform-choices">
                <AntButton v-for="platform in availablePlatforms" :key="platform" :type="activePlatforms.includes(platform) ? 'primary' : 'default'"
                  :aria-pressed="activePlatforms.includes(platform)" @click="togglePlatform(platform)">
                  <template #icon><PlatformBrandIcon :platform="platform" :size="21" /></template>{{ platformLabel(platform) }}
                </AntButton>
              </div>
              <label v-if="compositeGroupOptions.length" class="channel-field">
                <span>{{ t('admin.channels.workspace.compositeGroups') }}</span>
                <AntSelect v-model:value="form.composite_group_ids" mode="multiple" show-search option-filter-prop="searchText"
                  :options="compositeGroupOptions" :placeholder="t('admin.channels.form.searchGroups')" :aria-label="t('admin.channels.workspace.compositeGroups')">
                  <template #option="{ label, detail, platform }">
                    <span class="channel-group-option"><PlatformBrandIcon :platform="platform" :size="17" /><span>{{ label }}</span><small>{{ detail }}</small></span>
                  </template>
                </AntSelect>
              </label>
              <p v-if="activePlatforms.length" class="channel-hint">{{ t('admin.channels.workspace.platformNext') }}</p>
            </section>

            <section class="channel-section">
              <label class="channel-field channel-billing-source">
                <span>{{ t('admin.channels.form.billingModelSource') }}</span>
                <AntSelect v-model:value="form.billing_model_source" :options="billingModelSourceOptions" :aria-label="t('admin.channels.form.billingModelSource')" />
              </label>
              <div class="channel-setting">
                <div><label for="channel-restrict-models">{{ t('admin.channels.form.restrictModels') }}</label><p>{{ t('admin.channels.form.restrictModelsHint') }}</p></div>
                <AntSwitch id="channel-restrict-models" v-model:checked="form.restrict_models" :aria-label="t('admin.channels.form.restrictModels')" />
              </div>
              <div class="channel-setting">
                <div><label for="channel-expose-response">{{ t('admin.channels.form.exposeResponseModel') }}</label><p>{{ t('admin.channels.form.exposeResponseModelHint') }}</p></div>
                <AntSwitch id="channel-expose-response" v-model:checked="form.expose_response_model" data-testid="channel-expose-response-model" :aria-label="t('admin.channels.form.exposeResponseModel')" />
              </div>
              <div class="channel-setting">
                <div><label for="channel-account-pricing">{{ t('admin.channels.form.applyPricingToAccountStats') }}</label><p>{{ t('admin.channels.form.applyPricingToAccountStatsDesc') }}</p></div>
                <AntSwitch id="channel-account-pricing" v-model:checked="form.apply_pricing_to_account_stats" :aria-label="t('admin.channels.form.applyPricingToAccountStats')" />
              </div>
            </section>
          </AntTabs.TabPane>

          <AntTabs.TabPane v-for="section in enabledSections" :key="section.platform">
            <template #tab><span class="channel-platform-tab"><PlatformBrandIcon :platform="section.platform" :size="20" />{{ platformLabel(section.platform) }}</span></template>
            <div class="channel-platform-editor">
              <label class="channel-field">
                <span>{{ t('admin.channels.form.groups') }} <span v-if="!hasCompositeCoverage(section)" class="channel-required">*</span></span>
                <AntSelect v-model:value="section.group_ids" mode="multiple" show-search option-filter-prop="searchText"
                  :options="groupOptions(section)" :placeholder="t('admin.channels.form.searchGroups')" :not-found-content="t('admin.channels.form.noGroupsAvailable')"
                  :aria-label="t('admin.channels.form.groups')">
                  <template #option="{ label, detail, platform }">
                    <span class="channel-group-option"><PlatformBrandIcon v-if="platform" :platform="platform" :size="17" /><span>{{ label }}</span><small v-if="detail">{{ detail }}</small></span>
                  </template>
                </AntSelect>
                <small v-if="hasCompositeCoverage(section)" class="channel-hint">{{ t('admin.channels.workspace.compositeCoverage', { count: form.composite_group_ids.length }) }}</small>
              </label>

              <section class="channel-section">
                <div class="channel-section-head">
                  <h3>{{ t('admin.channels.form.modelPricing') }} <span v-if="section.model_pricing.length" class="channel-count">{{ section.model_pricing.length }}</span></h3>
                  <div class="channel-section-actions">
                    <AntButton v-if="supportsPricingModelSync(section.platform)" :loading="syncingPlatform === section.platform" :disabled="!!syncingPlatform"
                      @click="syncLatestModels(section)">
                      <template #icon><SyncOutlined /></template>{{ t('admin.channels.form.syncLatestModels') }}
                    </AntButton>
                    <AntButton type="primary" @click="addPricingEntry(section)">
                      <template #icon><PlusOutlined /></template>{{ t('admin.channels.workspace.addPricing') }}
                    </AntButton>
                  </div>
                </div>
                <AntInput v-if="section.model_pricing.length > 1 || pricingQuery[section.platform]" v-model:value="pricingQuery[section.platform]"
                  class="channel-model-search" allow-clear :placeholder="t('admin.channels.workspace.searchRules')" :aria-label="t('admin.channels.workspace.searchRules')">
                  <template #prefix><SearchOutlined /></template>
                </AntInput>
                <AntigravityReferencePrices v-if="section.platform === 'antigravity' && section.model_pricing.length"
                  :entries="section.model_pricing" @update:entries="applyReferencePrices(section, $event)" />
                <p v-if="!section.model_pricing.length" class="channel-section-empty">{{ t(form.restrict_models ? 'admin.channels.workspace.restrictedPricingHint' : 'admin.channels.workspace.defaultPricingHint') }}</p>
                <p v-else-if="!visiblePricing(section).length" class="channel-section-empty">{{ t('admin.channels.workspace.noRuleMatches') }}</p>
                <div v-else class="channel-pricing-entries">
                  <PricingEntryCard v-for="entry in visiblePricing(section)" :key="entry.draftKey" :entry="entry" :platform="section.platform"
                    :data-draft-key="entry.draftKey" :reveal="revealedEntry === entry.draftKey" :auto-fill-default="section.platform !== 'antigravity'"
                    enable-downstream-scope enable-pricing-options enable-time-pricing enable-tier-multipliers
                    @update="updatePricingEntry(section.model_pricing, entry.draftKey, $event)" @remove="removePricingEntry(section.model_pricing, entry.draftKey)" />
                </div>
              </section>

              <AntCollapse v-model:active-key="openPanels[section.platform]" ghost class="channel-extra-panels">
                <AntCollapse.Panel key="mapping" :header="sectionHeading('admin.channels.form.modelMapping', section.model_mapping.length)">
                  <div class="channel-section-head channel-panel-tools">
                    <p class="channel-hint">{{ t('admin.channels.form.modelMappingHint') }}</p>
                    <AntButton @click="addMappingEntry(section)"><template #icon><PlusOutlined /></template>{{ t('admin.channels.workspace.addMapping') }}</AntButton>
                  </div>
                  <div v-if="section.model_mapping.length" class="channel-mapping-entries">
                    <div v-for="mapping in section.model_mapping" :key="mapping.draftKey" :data-draft-key="mapping.draftKey" class="channel-mapping-row">
                      <AntInput v-model:value="mapping.source" :placeholder="t('admin.channels.form.mappingSource')" :aria-label="t('admin.channels.form.mappingSource')" />
                      <ArrowRightOutlined aria-hidden="true" />
                      <AntInput v-model:value="mapping.target" :placeholder="t('admin.channels.form.mappingTarget')" :aria-label="t('admin.channels.form.mappingTarget')" />
                      <AntButton danger type="text" :aria-label="t('common.remove')" @click="section.model_mapping = section.model_mapping.filter(row => row.draftKey !== mapping.draftKey)">
                        <template #icon><DeleteOutlined /></template>
                      </AntButton>
                    </div>
                  </div>
                </AntCollapse.Panel>

                <AntCollapse.Panel key="rules" :header="sectionHeading('admin.channels.form.accountStatsPricingRules', section.account_stats_pricing_rules.length)">
                  <div class="channel-section-head channel-panel-tools">
                    <p class="channel-hint">{{ t('admin.channels.workspace.accountRulesHint') }}</p>
                    <AntButton @click="addAccountStatsRule(section)"><template #icon><PlusOutlined /></template>{{ t('admin.channels.form.addRule') }}</AntButton>
                  </div>
                  <div v-for="rule in section.account_stats_pricing_rules" :key="rule.draftKey" :data-draft-key="rule.draftKey" class="channel-account-rule">
                    <div class="channel-section-head">
                      <AntInput v-model:value="rule.name" :placeholder="t('admin.channels.form.ruleName')" :aria-label="t('admin.channels.form.ruleName')" />
                      <AntButton danger type="text" @click="removeAccountStatsRule(section, rule)">
                        <template #icon><DeleteOutlined /></template>{{ t('common.delete') }}
                      </AntButton>
                    </div>
                    <div class="channel-rule-scope">
                      <label class="channel-field">
                        <span>{{ t('admin.channels.form.ruleGroups') }}</span>
                        <AntSelect v-model:value="rule.group_ids" mode="multiple" show-search option-filter-prop="label"
                          :options="ruleGroupOptions(section, rule)" :placeholder="t('admin.channels.form.searchGroups')" :aria-label="t('admin.channels.form.ruleGroups')" />
                      </label>
                      <label class="channel-field">
                        <span>{{ t('admin.channels.form.ruleAccounts') }}</span>
                        <AntSelect v-model:value="rule.account_ids" mode="multiple" show-search :filter-option="false"
                          :options="ruleAccountOptions(section, rule)" :placeholder="t('admin.channels.form.searchAccountPlaceholder')" :aria-label="t('admin.channels.form.ruleAccounts')"
                          :loading="accountSearchLoading[ruleSearchKey(section, rule)]" @dropdown-visible-change="$event && openAccountSearch(section, rule)" @search="searchRuleAccounts(section, rule, $event)">
                          <template #notFoundContent>
                            <AntSpin v-if="accountSearchLoading[ruleSearchKey(section, rule)]" size="small" />
                            <span v-else-if="accountSearchErrors[ruleSearchKey(section, rule)]">{{ t('admin.channels.workspace.accountSearchError') }}</span>
                            <span v-else>{{ t('common.noOptionsFound') }}</span>
                          </template>
                        </AntSelect>
                        <small class="channel-hint">{{ t('admin.channels.form.ruleAccountsHint') }}</small>
                      </label>
                    </div>
                    <div class="channel-section-head">
                      <span>{{ t('admin.channels.form.ruleModelPricing') }}</span>
                      <AntButton @click="addRulePricingEntry(section, rule)"><template #icon><PlusOutlined /></template>{{ t('admin.channels.workspace.addPricing') }}</AntButton>
                    </div>
                    <PricingEntryCard v-for="entry in rule.pricing" :key="entry.draftKey" :entry="entry" :platform="section.platform"
                      :data-draft-key="entry.draftKey" :reveal="revealedEntry === entry.draftKey"
                      @update="updatePricingEntry(rule.pricing, entry.draftKey, $event)" @remove="removePricingEntry(rule.pricing, entry.draftKey)" />
                  </div>
                </AntCollapse.Panel>

                <AntCollapse.Panel v-if="supportsWebSearchEmulation(section.platform) || section.platform === 'openai' || section.platform === 'anthropic'"
                  key="advanced" :header="t('admin.channels.workspace.platformFeatures')">
                  <div v-if="supportsWebSearchEmulation(section.platform)" class="channel-setting">
                    <div><span>{{ t('admin.channels.form.webSearchEmulation') }}</span><p>{{ t('admin.channels.form.webSearchEmulationHint') }}</p></div>
                    <AntSwitch v-model:checked="section.web_search_emulation" :aria-label="t('admin.channels.form.webSearchEmulation')" :disabled="webSearchGlobalState !== 'enabled'" />
                  </div>
                  <div v-if="supportsWebSearchEmulation(section.platform) && webSearchGlobalState !== 'enabled'" class="channel-feature-notice">
                    <AntSpin v-if="webSearchGlobalState === 'loading'" size="small" />
                    <AntAlert v-else-if="webSearchGlobalState === 'disabled'" type="info" show-icon :message="t('admin.channels.form.webSearchEmulationGlobalDisabled')" />
                    <AntAlert v-else type="warning" show-icon :message="t('admin.channels.form.webSearchEmulationLoadError')">
                      <template #action><AntButton size="small" @click="loadWebSearchGlobalState">{{ t('admin.channels.form.webSearchEmulationRetry') }}</AntButton></template>
                    </AntAlert>
                  </div>
                  <template v-if="section.platform === 'openai'">
                    <div class="channel-setting">
                      <div><span>{{ t('admin.channels.form.codexImageGenerationBridge') }}</span><p>{{ t('admin.channels.form.codexImageGenerationBridgeHint') }}</p></div>
                      <AntSwitch v-model:checked="section.codex_image_generation_bridge" :aria-label="t('admin.channels.form.codexImageGenerationBridge')" />
                    </div>
                    <div class="channel-setting">
                      <div><span>{{ t('admin.channels.form.codexVideoReadBridge') }}</span><p>{{ t('admin.channels.form.codexVideoReadBridgeHint') }}</p></div>
                      <AntSelect v-model:value="section.codex_video_read_bridge" data-testid="channel-codex-video-read-bridge-select"
                        :options="codexVideoReadBridgeOptions" :aria-label="t('admin.channels.form.codexVideoReadBridge')" class="channel-feature-select" />
                    </div>
                  </template>
                  <div v-if="section.platform === 'anthropic'" class="channel-setting">
                    <div><span>{{ t('admin.channels.form.bedrockCCCompat') }}</span><p>{{ t('admin.channels.form.bedrockCCCompatHint') }}</p></div>
                    <AntSwitch v-model:checked="section.bedrock_cc_compat" :aria-label="t('admin.channels.form.bedrockCCCompat')" />
                  </div>
                </AntCollapse.Panel>
              </AntCollapse>
            </div>
          </AntTabs.TabPane>
        </AntTabs>
      </form>
      <template #footer>
        <AntAlert v-if="formError" class="channel-form-error" type="error" show-icon :message="formError" />
        <AntButton :disabled="submitting" @click="closeDialog">{{ t('common.cancel') }}</AntButton>
        <AntButton form="channel-form" html-type="submit" type="primary" :disabled="editorLoading || !!editorLoadError || !!syncingPlatform" :loading="submitting">
          <template #icon><CheckOutlined /></template>{{ t(editingChannel ? 'common.save' : 'common.create') }}
        </AntButton>
      </template>
    </BusinessDrawer>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, nextTick, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRightOutlined, CheckOutlined, DeleteOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, SyncOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntCollapse from 'ant-design-vue/es/collapse'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTabs from 'ant-design-vue/es/tabs'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { adminAPI } from '@/api/admin'
import type { Channel, ChannelModelPricing, CreateChannelRequest, UpdateChannelRequest, AccountStatsPricingRule } from '@/api/admin/channels'
import type { PricingFormEntry } from '@/components/admin/channel/types'
import { apiIntervalsToForm, apiTimePricingToForm, createDefaultTimePricingForm, findModelConflict, formIntervalsToAPI, formReasoningEffortMultipliersToAPI, formTimePricingToAPI, isValidPositiveMultiplier, mTokToPerToken, perTokenToMTok, uncoveredPricingModels, validateIntervals, validateReasoningEffortMultipliers, validateTimePricing } from '@/components/admin/channel/types'
import type { AdminGroup, GroupPlatform } from '@/types'
import { platformLabel as catalogPlatformLabel } from '@/utils/platformColors'
import { supportsWebSearchEmulation } from '@/utils/webSearchEmulation'
import { listPlatformIds, supportsPricingModelSync } from '@/constants/platformCatalog'
import AppLayout from '@/components/layout/AppLayout.vue'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import ChannelPricingTable, { type ChannelSortKey } from '@/components/admin/channel/ChannelPricingTable.vue'
import PricingEntryCard from '@/components/admin/channel/PricingEntryCard.vue'
import AntigravityReferencePrices from '@/components/admin/channel/AntigravityReferencePrices.vue'
import { getPersistedPageSize, setPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useKeyedDebouncedSearch } from '@/composables/useKeyedDebouncedSearch'
import { getConfiguredTablePageSizeOptions } from '@/utils/tablePreferences'
import './channel-pricing.css'

const { t } = useI18n()
const appStore = useAppStore()

const webSearchGlobalState = ref<'loading' | 'enabled' | 'disabled' | 'error'>('loading')
let webSearchGlobalRequest = 0
async function loadWebSearchGlobalState() {
  const request = ++webSearchGlobalRequest
  webSearchGlobalState.value = 'loading'
  try {
    const cfg = await adminAPI.settings.getWebSearchEmulationConfig()
    if (request !== webSearchGlobalRequest) return
    webSearchGlobalState.value = cfg?.enabled === true && (cfg?.providers?.length ?? 0) > 0 ? 'enabled' : 'disabled'
  } catch (err: unknown) {
    if (request !== webSearchGlobalRequest) return
    console.warn('Failed to load web search global state:', err)
    webSearchGlobalState.value = 'error'
  }
}

// ── Form-level pricing rule type (per-platform) ──
type DraftPricingEntry = PricingFormEntry & { draftKey: number; platform?: string }
interface DraftMapping { draftKey: number; source: string; target: string }
interface FormPricingRule {
  draftKey: number
  name: string
  group_ids: number[]
  account_ids: number[]
  pricing: DraftPricingEntry[]
}

// ── Platform Section type ──
type CodexVideoReadBridgeChannelMode = 'inherit' | 'enabled' | 'disabled'

interface PlatformSection {
  platform: GroupPlatform
  enabled: boolean
  group_ids: number[]
  model_mapping: DraftMapping[]
  model_pricing: DraftPricingEntry[]
  web_search_emulation: boolean
  codex_image_generation_bridge: boolean
  codex_video_read_bridge: CodexVideoReadBridgeChannelMode
  bedrock_cc_compat: boolean
  account_stats_pricing_rules: FormPricingRule[]
}

const statusFilterOptions = computed(() => [
  { value: '', label: t('admin.channels.allStatus', 'All Status') },
  { value: 'active', label: t('admin.channels.statusActive', 'Active') },
  { value: 'disabled', label: t('admin.channels.statusDisabled', 'Disabled') }
])

const statusEditOptions = computed(() => [
  { value: 'active', label: t('admin.channels.statusActive', 'Active') },
  { value: 'disabled', label: t('admin.channels.statusDisabled', 'Disabled') }
])

const billingModelSourceOptions = computed(() => [
  { value: 'channel_mapped', label: t('admin.channels.form.billingModelSourceChannelMapped', 'Bill by channel-mapped model') },
  { value: 'requested', label: t('admin.channels.form.billingModelSourceRequested', 'Bill by requested model') },
  { value: 'upstream', label: t('admin.channels.form.billingModelSourceUpstream', 'Bill by final upstream model') },
  { value: 'response_model', label: t('admin.channels.form.billingModelSourceResponse', 'Bill by upstream response model') }
])

const codexVideoReadBridgeOptions = computed(() => [
  { value: 'inherit' as CodexVideoReadBridgeChannelMode, label: t('admin.channels.form.codexVideoReadBridgeInherit', 'Follow global') },
  { value: 'enabled' as CodexVideoReadBridgeChannelMode, label: t('admin.channels.form.codexVideoReadBridgeEnabled', 'Enable') },
  { value: 'disabled' as CodexVideoReadBridgeChannelMode, label: t('admin.channels.form.codexVideoReadBridgeDisabled', 'Disable') }
])

// ── State ──
const channels = ref<Channel[]>([])
const loading = ref(false)
const listError = ref('')
const searchQuery = ref('')
const filters = reactive({ status: '' })
const filtering = computed(() => !!(searchQuery.value.trim() || filters.status))
const busyIds = reactive(new Set<number>())
const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0
})
const sortState = reactive({
  sort_by: 'created_at' as ChannelSortKey,
  sort_order: 'desc' as 'asc' | 'desc'
})
const pageSizeOptions = computed(() => [...new Set([...getConfiguredTablePageSizeOptions(), pagination.page_size])].sort((a, b) => a - b).map(String))

// Dialog state
const showDialog = ref(false)
const editingChannel = ref<Channel | null>(null)
const submitting = ref(false)
const editorLoading = ref(false)
const editorLoadError = ref('')
const formError = ref('')
const activeTab = ref<string>('basic')
const openPanels = ref<Record<string, string[]>>({})
const pricingQuery = ref<Record<string, string>>({})
const revealedEntry = ref<number>()
const editorTitle = computed(() => editingChannel.value
  ? `${t('admin.channels.editChannel')} · ${editingChannel.value.name}` : t('admin.channels.createChannel'))
let editorSession = 0
let requestedPlatform: string | undefined
let draftSequence = 0
const nextDraftKey = () => ++draftSequence

// Groups
const allGroups = ref<AdminGroup[]>([])
const groupById = computed(() => new Map(allGroups.value.map(group => [group.id, group])))
let groupsRequest: Promise<void> | undefined

// All channels for group-conflict detection (independent of current page)
const allChannelsForConflict = ref<Channel[]>([])

// Form data
const form = reactive({
  name: '',
  description: '',
  status: 'active',
  restrict_models: false,
  expose_response_model: false,
  billing_model_source: 'channel_mapped' as string,
  platforms: [] as PlatformSection[],
  composite_group_ids: [] as number[],
  unresolved_group_ids: [] as number[],
  apply_pricing_to_account_stats: false,
})

let abortController: AbortController | null = null

// ── Platform config ──
// 平台清单中的全部具体平台（展示顺序）。
const platformOrder = computed<GroupPlatform[]>(() => listPlatformIds())
// Composite pricing/mapping may target every concrete schedulable provider.
const compositePlatforms = platformOrder

function platformLabel(platform: string): string {
  return t(`admin.groups.platforms.${platform}`, catalogPlatformLabel(platform))
}

// ── Platform section helpers ──
const availablePlatforms = computed(() => [...new Set([...platformOrder.value, ...form.platforms.map(section => section.platform)])])
const enabledSections = computed(() => form.platforms.filter(section => section.enabled))
const activePlatforms = computed(() => enabledSections.value.map(section => section.platform))

function addPlatformSection(platform: GroupPlatform) {
  form.platforms.push({
    platform,
    enabled: true,
    group_ids: [],
    model_mapping: [],
    model_pricing: [],
    web_search_emulation: false,
    codex_image_generation_bridge: false,
    codex_video_read_bridge: 'inherit',
    bedrock_cc_compat: false,
    account_stats_pricing_rules: [],
  })
}

function togglePlatform(platform: GroupPlatform) {
  const section = form.platforms.find(s => s.platform === platform)
  if (section) {
    section.enabled = !section.enabled
    if (!section.enabled && activeTab.value === platform) {
      activeTab.value = 'basic'
    }
  } else {
    addPlatformSection(platform)
  }
}

// ── Group helpers ──
const groupToChannelMap = computed(() => {
  const map = new Map<number, Channel>()
  for (const ch of allChannelsForConflict.value) {
    if (editingChannel.value && ch.id === editingChannel.value.id) continue
    for (const gid of ch.group_ids || []) {
      map.set(gid, ch)
    }
  }
  return map
})

function optionsForGroups(platform: GroupPlatform, selected: number[]) {
  return allGroups.value.filter(group => group.platform === platform).map(group => {
    const other = groupToChannelMap.value.get(group.id)
    const inactive = group.status !== undefined && group.status !== 'active'
    return {
      value: group.id, label: group.name, platform: group.platform,
      detail: other ? t('admin.channels.form.inOtherChannel', { name: other.name })
        : inactive ? t('admin.channels.statusDisabled') : `${group.rate_multiplier}×`,
      searchText: `${group.name} #${group.id}`,
      disabled: !selected.includes(group.id) && (!!other || inactive),
    }
  })
}
const compositeGroupOptions = computed(() => optionsForGroups('composite', form.composite_group_ids))

function groupOptions(section: PlatformSection) {
  return optionsForGroups(section.platform, section.group_ids)
}

function hasCompositeCoverage(section: PlatformSection) {
  return form.composite_group_ids.length > 0 && compositePlatforms.value.includes(section.platform)
}

function ruleGroupOptions(section: PlatformSection, rule: FormPricingRule) {
  const compositeIds = hasCompositeCoverage(section) ? form.composite_group_ids : []
  return [...new Set([...section.group_ids, ...compositeIds, ...rule.group_ids])].map(id => ({
    value: id, label: groupById.value.get(id)?.name ?? `#${id}`,
  }))
}

function sectionHeading(key: string, count: number) {
  return count ? `${t(key)} · ${count}` : t(key)
}

// 草稿键不随删除或筛选改变，避免异步参考价写到另一条规则。
function newPricingEntry(models: string[] = []): DraftPricingEntry {
  return {
    draftKey: nextDraftKey(), models, billing_mode: 'token',
    input_price: null, output_price: null, cache_write_price: null, cache_read_price: null,
    image_input_price: null, image_output_price: null, per_request_price: null,
    intervals: [], time_pricing: createDefaultTimePricingForm(),
  }
}

const syncingPlatform = ref<string | null>(null)

function pricingMatches(entry: Pick<PricingFormEntry, 'models'>, query: string) {
  return entry.models.some(model => model.toLowerCase().includes(query))
}

function visiblePricing(section: PlatformSection) {
  const query = (pricingQuery.value[section.platform] ?? '').trim().toLowerCase()
  return query ? section.model_pricing.filter(entry => pricingMatches(entry, query)) : section.model_pricing
}

function addPricingEntry(section: PlatformSection) {
  const entry = newPricingEntry()
  section.model_pricing.push(entry)
  revealSection(section, undefined, entry.draftKey, true)
}

async function syncLatestModels(section: PlatformSection) {
  if (syncingPlatform.value || !supportsPricingModelSync(section.platform)) return
  const session = editorSession
  syncingPlatform.value = section.platform
  try {
    const result = await adminAPI.channels.syncPricingModels(section.platform)
    if (session !== editorSession) return
    const newModels = uncoveredPricingModels(section.model_pricing.flatMap(entry => entry.models), result.models)
    if (!newModels.length) {
      appStore.showSuccess(t('admin.channels.form.syncModelsAlreadyUpToDate'))
      return
    }
    const entry = newPricingEntry(newModels)
    section.model_pricing.push(entry)
    revealSection(section, undefined, entry.draftKey, true)
    appStore.showSuccess(t('admin.channels.form.syncModelsSuccess', { count: newModels.length }))
  } catch (error) {
    if (session === editorSession) appStore.showError(extractApiErrorMessage(error, t('admin.channels.form.syncModelsError')))
  } finally {
    if (session === editorSession) syncingPlatform.value = null
  }
}

function updatePricingEntry(entries: DraftPricingEntry[], key: number, updated: PricingFormEntry) {
  const index = entries.findIndex(entry => entry.draftKey === key)
  if (index !== -1) entries.splice(index, 1, { ...updated, draftKey: key, platform: entries[index].platform })
}

function removePricingEntry(entries: DraftPricingEntry[], key: number) {
  const index = entries.findIndex(entry => entry.draftKey === key)
  if (index !== -1) entries.splice(index, 1)
}

function applyReferencePrices(section: PlatformSection, updated: PricingFormEntry[]) {
  const used = new Set<number>()
  section.model_pricing = updated.map(entry => {
    const previous = (entry as Partial<DraftPricingEntry>).draftKey
    const draftKey = previous !== undefined && !used.has(previous) ? previous : nextDraftKey()
    used.add(draftKey)
    return { ...entry, draftKey }
  })
}

function addMappingEntry(section: PlatformSection) {
  const draftKey = nextDraftKey()
  section.model_mapping.push({ draftKey, source: '', target: '' })
  revealSection(section, 'mapping', draftKey, true)
}

function addAccountStatsRule(section: PlatformSection) {
  section.account_stats_pricing_rules.push({ draftKey: nextDraftKey(), name: '', group_ids: [], account_ids: [], pricing: [] })
}

function addRulePricingEntry(section: PlatformSection, rule: FormPricingRule) {
  const entry = newPricingEntry()
  rule.pricing.push(entry)
  revealSection(section, 'rules', entry.draftKey, true)
}

function removeAccountStatsRule(section: PlatformSection, rule: FormPricingRule) {
  const key = ruleSearchKey(section, rule)
  ruleAccountSearchRunner.clearKey(key)
  delete accountSearchResults.value[key]
  delete accountSearchErrors.value[key]
  delete accountSearchLoading.value[key]
  section.account_stats_pricing_rules = section.account_stats_pricing_rules.filter(row => row.draftKey !== rule.draftKey)
}

interface SimpleAccount { id: number; name: string }
type RulePanel = 'mapping' | 'rules'

const accountSearchResults = ref<Record<string, SimpleAccount[]>>({})
const accountSearchLoading = ref<Record<string, boolean>>({})
const accountSearchErrors = ref<Record<string, boolean>>({})
const accountNames = ref<Record<number, string>>({})

const ruleAccountSearchRunner = useKeyedDebouncedSearch<SimpleAccount[]>({
  delay: 250,
  search: async (search, { key, signal }) => {
    const [platform] = key.split(':')
    const result = await adminAPI.accounts.list(1, 20, { platform, search: search.trim() }, { signal })
    return (result.items ?? []).map(({ id, name }) => ({ id, name }))
  },
  onSuccess: (key, results) => {
    accountSearchResults.value[key] = results
    accountSearchLoading.value[key] = false
    for (const { id, name } of results) accountNames.value[id] = name
  },
  onError: key => {
    accountSearchErrors.value[key] = true
    accountSearchLoading.value[key] = false
  },
})

function ruleSearchKey(section: PlatformSection, rule: FormPricingRule) {
  return `${section.platform}:${rule.draftKey}`
}

function searchRuleAccounts(section: PlatformSection, rule: FormPricingRule, search: string) {
  const key = ruleSearchKey(section, rule)
  accountSearchResults.value[key] = []
  accountSearchErrors.value[key] = false
  accountSearchLoading.value[key] = true
  ruleAccountSearchRunner.trigger(key, search)
}

function openAccountSearch(section: PlatformSection, rule: FormPricingRule) {
  const key = ruleSearchKey(section, rule)
  if (!accountSearchLoading.value[key]) searchRuleAccounts(section, rule, '')
}

function ruleAccountOptions(section: PlatformSection, rule: FormPricingRule) {
  const results = accountSearchResults.value[ruleSearchKey(section, rule)] ?? []
  return [...new Set([...rule.account_ids, ...results.map(account => account.id)])].map(id => ({
    value: id, label: accountNames.value[id] ? `${accountNames.value[id]} · #${id}` : `#${id}`,
  }))
}

function revealSection(section: PlatformSection, panel?: RulePanel, key?: number, focus = false) {
  activeTab.value = section.platform
  if (key !== undefined && panel === undefined) pricingQuery.value[section.platform] = ''
  if (panel) openPanels.value[section.platform] = [...new Set([...(openPanels.value[section.platform] ?? []), panel])]
  revealedEntry.value = key
  if (key !== undefined) void nextTick(() => {
    const target = document.querySelector<HTMLElement>(`#channel-form [data-draft-key="${key}"]`)
    target?.scrollIntoView?.({ block: 'nearest' })
    if (focus) target?.querySelector<HTMLInputElement>('input')?.focus({ preventScroll: true })
  })
}

function pricingToAPI(entry: DraftPricingEntry, platform: string, channelPricing: boolean): ChannelModelPricing {
  return {
    platform: entry.platform ?? platform,
    models: entry.models,
    billing_mode: entry.billing_mode,
    pricing_options: entry.pricing_options,
    apply_to_downstream: entry.apply_to_downstream !== false,
    input_price: mTokToPerToken(entry.input_price),
    output_price: mTokToPerToken(entry.output_price),
    cache_write_price: mTokToPerToken(entry.cache_write_price),
    cache_write_1h_price: mTokToPerToken(entry.cache_write_1h_price),
    cache_write_12h_price: mTokToPerToken(entry.cache_write_12h_price),
    cache_read_price: mTokToPerToken(entry.cache_read_price),
    image_input_price: mTokToPerToken(entry.image_input_price),
    image_output_price: mTokToPerToken(entry.image_output_price),
    per_request_price: optionalNumber(entry.per_request_price),
    reasoning_effort_multipliers: formReasoningEffortMultipliersToAPI(entry.reasoning_effort_multipliers),
    intervals: formIntervalsToAPI(entry.intervals),
    time_pricing: channelPricing ? formTimePricingToAPI(entry.time_pricing) : null,
    ...(channelPricing ? {
      fast_multiplier: optionalNumber(entry.fast_multiplier), flex_multiplier: optionalNumber(entry.flex_multiplier),
      ultrafast_multiplier: optionalNumber(entry.ultrafast_multiplier),
    } : {}),
  }
}

function optionalNumber(value: string | number | null | undefined) {
  return value == null || value === '' ? null : Number(value)
}

function accountStatsRulesToAPI(): AccountStatsPricingRule[] {
  return enabledSections.value.flatMap(section => section.account_stats_pricing_rules.map(rule => ({ section, rule })))
    .sort((a, b) => a.rule.draftKey - b.rule.draftKey)
    .map(({ section, rule }) => ({
      name: rule.name, group_ids: rule.group_ids, account_ids: rule.account_ids,
      pricing: rule.pricing.map(entry => pricingToAPI(entry, section.platform, false)),
    }))
}

function formToAPI() {
  const groupIds = new Set([...form.unresolved_group_ids, ...form.composite_group_ids])
  const modelPricing: ChannelModelPricing[] = []
  const modelMapping: Record<string, Record<string, string>> = Object.create(null)
  const featuresConfig: Record<string, unknown> = { ...editingChannel.value?.features_config }

  for (const section of enabledSections.value) {
    section.group_ids.forEach(id => groupIds.add(id))
    const mappings = section.model_mapping.filter(row => row.source.trim() || row.target.trim())
    if (mappings.length) modelMapping[section.platform] = Object.fromEntries(mappings.map(row => [row.source.trim(), row.target.trim()]))
    modelPricing.push(...section.model_pricing.map(entry => pricingToAPI(entry, section.platform, true)))
  }

  const wsEmulation: Record<string, boolean> = {}
  for (const section of form.platforms) {
    if (supportsWebSearchEmulation(section.platform)) {
      wsEmulation[section.platform] = section.enabled ? !!section.web_search_emulation : false
    }
  }
  if (Object.keys(wsEmulation).length > 0) {
    featuresConfig.web_search_emulation = wsEmulation
  } else {
    delete featuresConfig.web_search_emulation
  }

  const openai = enabledSections.value.find(section => section.platform === 'openai')
  if (openai) featuresConfig.codex_image_generation_bridge = { openai: openai.codex_image_generation_bridge }
  else delete featuresConfig.codex_image_generation_bridge
  if (openai && openai.codex_video_read_bridge !== 'inherit') {
    featuresConfig.codex_video_read_bridge = { openai: openai.codex_video_read_bridge === 'enabled' }
  } else delete featuresConfig.codex_video_read_bridge
  featuresConfig.bedrock_cc_compat = enabledSections.value.some(section => section.platform === 'anthropic' && section.bedrock_cc_compat)
  featuresConfig.expose_response_model = form.expose_response_model

  return {
    name: form.name.trim(),
    description: form.description.trim(),
    group_ids: [...groupIds],
    model_pricing: modelPricing,
    model_mapping: modelMapping,
    billing_model_source: form.billing_model_source,
    restrict_models: form.restrict_models,
    features_config: featuresConfig,
    apply_pricing_to_account_stats: form.apply_pricing_to_account_stats,
    account_stats_pricing_rules: accountStatsRulesToAPI(),
  }
}

function pricingToDraft(p: ChannelModelPricing): DraftPricingEntry {
  return {
    draftKey: nextDraftKey(),
    platform: p.platform || 'anthropic',
    models: [...(p.models ?? [])],
    billing_mode: p.billing_mode || 'token',
    pricing_options: p.pricing_options,
    apply_to_downstream: p.apply_to_downstream !== false,
    input_price: perTokenToMTok(p.input_price),
    output_price: perTokenToMTok(p.output_price),
    cache_write_price: perTokenToMTok(p.cache_write_price),
    cache_write_1h_price: perTokenToMTok(p.cache_write_1h_price),
    cache_write_12h_price: perTokenToMTok(p.cache_write_12h_price),
    cache_read_price: perTokenToMTok(p.cache_read_price),
    fast_multiplier: p.fast_multiplier,
    flex_multiplier: p.flex_multiplier,
    ultrafast_multiplier: p.ultrafast_multiplier,
    reasoning_effort_multipliers: p.reasoning_effort_multipliers ? { ...p.reasoning_effort_multipliers } : null,
    image_input_price: perTokenToMTok(p.image_input_price),
    image_output_price: perTokenToMTok(p.image_output_price),
    per_request_price: p.per_request_price,
    intervals: apiIntervalsToForm(p.intervals ?? []),
    time_pricing: apiTimePricingToForm(p.time_pricing),
  }
}

function apiToForm(channel: Channel): PlatformSection[] {
  const platforms = new Set<string>()
  const groupIds = channel.group_ids ?? []
  const pricing = channel.model_pricing ?? []
  const mappings = channel.model_mapping ?? {}
  const rules = channel.account_stats_pricing_rules ?? []
  const cfg = channel.features_config
  const searchConfig = cfg?.web_search_emulation as Record<string, boolean> | undefined
  const imageConfig = cfg?.codex_image_generation_bridge as Record<string, boolean> | undefined
  const videoConfig = cfg?.codex_video_read_bridge
  const videoOverride = typeof videoConfig === 'boolean' ? videoConfig
    : (videoConfig as Record<string, boolean> | undefined)?.openai

  const rulePlatforms = rules.map(rule => rule.pricing.find(entry => entry.platform)?.platform
    || rule.group_ids.map(id => groupById.value.get(id)?.platform).find(platform => platform && platform !== 'composite')
    || 'anthropic')

  for (const id of groupIds) {
    const platform = groupById.value.get(id)?.platform
    if (platform && platform !== 'composite') platforms.add(platform)
  }
  for (const entry of pricing) platforms.add(entry.platform || 'anthropic')
  Object.keys(mappings).forEach(platform => platforms.add(platform))
  rulePlatforms.forEach(platform => platforms.add(platform))
  for (const [platform, enabled] of Object.entries(searchConfig ?? {})) {
    if (enabled && supportsWebSearchEmulation(platform)) platforms.add(platform)
  }
  if (imageConfig?.openai || videoOverride !== undefined) platforms.add('openai')
  if (cfg?.bedrock_cc_compat === true) platforms.add('anthropic')

  const order = [...platformOrder.value.filter(platform => platforms.delete(platform)), ...platforms]
  const sections = order.map((platform): PlatformSection => ({
    platform, enabled: true,
    group_ids: groupIds.filter(id => groupById.value.get(id)?.platform === platform),
    model_mapping: Object.entries(mappings[platform] ?? {}).map(([source, target]) => ({ draftKey: nextDraftKey(), source, target })),
    model_pricing: pricing.filter(entry => (entry.platform || 'anthropic') === platform).map(pricingToDraft),
    web_search_emulation: searchConfig?.[platform] === true,
    codex_image_generation_bridge: imageConfig?.[platform] === true,
    codex_video_read_bridge: platform === 'openai' && typeof videoOverride === 'boolean' ? (videoOverride ? 'enabled' : 'disabled') : 'inherit',
    bedrock_cc_compat: platform === 'anthropic' && cfg?.bedrock_cc_compat === true,
    account_stats_pricing_rules: [],
  }))
  // 账号统计规则的匹配优先级以保存顺序为准，不能因平台换页而重排。
  rules.forEach((rule, index) => {
    sections.find(section => section.platform === rulePlatforms[index])?.account_stats_pricing_rules.push({
      draftKey: nextDraftKey(),
      name: rule.name ?? '',
      group_ids: [...(rule.group_ids ?? [])],
      account_ids: [...(rule.account_ids ?? [])],
      pricing: rule.pricing.map(pricingToDraft),
    })
  })
  return sections
}

async function loadChannels() {
  abortController?.abort()
  const ctrl = new AbortController()
  abortController = ctrl
  loading.value = true
  listError.value = ''
  try {
    const result = await adminAPI.channels.list(pagination.page, pagination.page_size, {
      status: filters.status || undefined,
      search: searchQuery.value.trim() || undefined,
      ...sortState,
    }, { signal: ctrl.signal })
    if (ctrl.signal.aborted || abortController !== ctrl) return
    pagination.total = result.total
    const lastPage = Math.max(1, Math.ceil(result.total / pagination.page_size))
    if (pagination.page > lastPage) {
      pagination.page = lastPage
      await loadChannels()
    } else channels.value = result.items ?? []
  } catch (error: unknown) {
    if (ctrl.signal.aborted || abortController !== ctrl) return
    listError.value = extractApiErrorMessage(error, t('admin.channels.loadError'))
  } finally {
    if (abortController === ctrl) {
      loading.value = false
      abortController = null
    }
  }
}

function loadGroups() {
  if (!groupsRequest) {
    groupsRequest = adminAPI.groups.getAllIncludingInactive().then(result => {
      allGroups.value = result ?? []
    }).finally(() => { groupsRequest = undefined })
  }
  return groupsRequest
}

async function loadAllChannelsForConflict(session: number) {
  const pageSize = 1000
  try {
    const first = await adminAPI.channels.list(1, pageSize)
    if (session !== editorSession) return
    allChannelsForConflict.value = first.items ?? []
    for (let page = 2; (page - 1) * pageSize < first.total; page++) {
      const result = await adminAPI.channels.list(page, pageSize)
      if (session !== editorSession) return
      allChannelsForConflict.value = [...allChannelsForConflict.value, ...(result.items ?? [])]
    }
  } catch {
    // 已保存的数据仍保留；如有冲突，保存时由服务端复核。
  }
}

let searchTimeout: ReturnType<typeof setTimeout>
function searchChannels(value: string) {
  searchQuery.value = value
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(applyFilters, 260)
}

function applyFilters() {
  clearTimeout(searchTimeout)
  pagination.page = 1
  void loadChannels()
}

function clearFilters() {
  searchQuery.value = ''
  filters.status = ''
  applyFilters()
}

function handlePageChange(page: number, size: number) {
  clearTimeout(searchTimeout)
  const resized = size !== pagination.page_size
  if (resized) {
    pagination.page_size = size
    setPersistedPageSize(size)
  }
  pagination.page = resized ? 1 : page
  void loadChannels()
}

function handleSort(key: ChannelSortKey, order: 'asc' | 'desc') {
  if (sortState.sort_by === key && sortState.sort_order === order) return
  sortState.sort_by = key
  sortState.sort_order = order
  applyFilters()
}

let baseline: (ReturnType<typeof formToAPI> & { status: string }) | undefined
let savedUnboundPlatforms = new Set<string>()

function resetForm() {
  Object.assign(form, {
    name: '', description: '', status: 'active', restrict_models: false, expose_response_model: false,
    billing_model_source: 'channel_mapped', platforms: [], composite_group_ids: [], unresolved_group_ids: [], apply_pricing_to_account_stats: false,
  })
  activeTab.value = 'basic'
  openPanels.value = {}
  pricingQuery.value = {}
  revealedEntry.value = undefined
  formError.value = ''
  editorLoadError.value = ''
  syncingPlatform.value = null
  baseline = undefined
  savedUnboundPlatforms = new Set()
  ruleAccountSearchRunner.clearAll()
  accountSearchResults.value = {}
  accountSearchLoading.value = {}
  accountSearchErrors.value = {}
  accountNames.value = {}
}

function openCreateDialog() {
  openEditor(null)
}

function openEditDialog(channel: Channel, platform?: string) {
  if (!busyIds.has(channel.id)) openEditor(channel, platform)
}

function openEditor(channel: Channel | null, platform?: string) {
  if (showDialog.value || submitting.value) return
  ++editorSession
  resetForm()
  editingChannel.value = channel
  requestedPlatform = platform
  allChannelsForConflict.value = channels.value
  showDialog.value = true
  void prepareEditor()
  void loadAllChannelsForConflict(editorSession)
  void loadWebSearchGlobalState()
}

async function prepareEditor() {
  if (editorLoading.value || !showDialog.value) return
  const session = editorSession
  editorLoading.value = true
  editorLoadError.value = ''
  try {
    await loadGroups()
    if (session !== editorSession) return
    const channel = editingChannel.value
    if (!channel) return
    form.name = channel.name
    form.description = channel.description ?? ''
    form.status = channel.status
    form.restrict_models = channel.restrict_models
    form.expose_response_model = channel.features_config?.expose_response_model === true
    form.billing_model_source = channel.billing_model_source || 'channel_mapped'
    form.apply_pricing_to_account_stats = channel.apply_pricing_to_account_stats
    form.composite_group_ids = (channel.group_ids ?? []).filter(id => groupById.value.get(id)?.platform === 'composite')
    form.platforms = apiToForm(channel)
    form.unresolved_group_ids = (channel.group_ids ?? []).filter(id => !groupById.value.has(id))
    savedUnboundPlatforms = new Set(form.platforms.filter(section => !section.group_ids.length && !hasCompositeCoverage(section)).map(section => section.platform))
    baseline = { ...formToAPI(), status: form.status }

    const query = searchQuery.value.trim().toLowerCase()
    const matching = query ? form.platforms.find(section => section.model_pricing.some(entry => pricingMatches(entry, query))
      || section.model_mapping.some(row => row.source.toLowerCase().includes(query) || row.target.toLowerCase().includes(query))) : undefined
    const section = form.platforms.find(row => row.platform === requestedPlatform) ?? matching
      ?? form.platforms.find(row => row.model_pricing.length > 0) ?? form.platforms[0]
    if (section) {
      activeTab.value = section.platform
      const matches = query ? section.model_pricing.filter(entry => pricingMatches(entry, query)) : []
      if (matches.length) {
        pricingQuery.value[section.platform] = searchQuery.value.trim()
        if (matches.length === 1) revealedEntry.value = matches[0].draftKey
      } else if (matching === section) openPanels.value[section.platform] = ['mapping']
    }
    void populateRuleAccountNames(session)
  } catch (error: unknown) {
    if (session === editorSession) editorLoadError.value = extractApiErrorMessage(error, t('admin.channels.workspace.groupsLoadError'))
  } finally {
    if (session === editorSession) editorLoading.value = false
  }
}

async function populateRuleAccountNames(session: number) {
  const ids = new Set(form.platforms.flatMap(section => section.account_stats_pricing_rules.flatMap(rule => rule.account_ids)))
  for (const id of ids) {
    if (session !== editorSession) return
    try {
      const account = await adminAPI.accounts.getById(id)
      if (session === editorSession) accountNames.value[id] = account.name
    } catch {
      // 不可用的账号仍以原 ID 显示。
    }
  }
}

function closeDialog() {
  if (submitting.value) return
  ++editorSession
  ++webSearchGlobalRequest
  showDialog.value = false
  editorLoading.value = false
  editingChannel.value = null
  resetForm()
}

function validateDraft() {
  if (!form.name.trim()) {
    activeTab.value = 'basic'
    void nextTick(() => document.querySelector<HTMLInputElement>('#channel-form input[required]')?.focus())
    return t('admin.channels.nameRequired')
  }
  for (const section of enabledSections.value) {
    const platform = platformLabel(section.platform)
    if (!section.group_ids.length && !hasCompositeCoverage(section) && !savedUnboundPlatforms.has(section.platform)) {
      revealSection(section)
      return t('admin.channels.noGroupsSelected', { platform })
    }
    const mappings = section.model_mapping.filter(row => row.source.trim() || row.target.trim())
    const incomplete = mappings.find(row => !row.source.trim() || !row.target.trim())
    if (incomplete) {
      revealSection(section, 'mapping', incomplete.draftKey, true)
      return t('admin.channels.workspace.mappingRequired')
    }
    const mappingConflict = findModelConflict(mappings.map(row => row.source.trim()))
    if (mappingConflict) {
      revealSection(section, 'mapping', mappings.find(row => row.source.trim() === mappingConflict[1])?.draftKey)
      return t('admin.channels.mappingConflict', { model1: mappingConflict[0], model2: mappingConflict[1] })
    }
    const pricingError = validatePricing(section, section.model_pricing)
    if (pricingError) return pricingError
    for (const rule of section.account_stats_pricing_rules) {
      if ((!rule.group_ids.length && !rule.account_ids.length) || !rule.pricing.length) {
        revealSection(section, 'rules', rule.draftKey)
        return t(rule.pricing.length ? 'admin.channels.workspace.ruleScopeRequired' : 'admin.channels.workspace.rulePricingRequired')
      }
      const ruleError = validatePricing(section, rule.pricing, 'rules')
      if (ruleError) return ruleError
    }
  }
  return ''
}

function validatePricing(section: PlatformSection, entries: DraftPricingEntry[], panel?: RulePanel) {
  const platform = platformLabel(section.platform)
  const byPlatform = new Map<string, string[]>()
  for (const entry of entries) {
    const key = entry.platform ?? section.platform
    byPlatform.set(key, [...(byPlatform.get(key) ?? []), ...entry.models])
  }
  const conflict = [...byPlatform.values()].map(models => findModelConflict(models, true)).find(Boolean)
  if (conflict) {
    revealSection(section, panel, entries.find(entry => entry.models.includes(conflict[1]))?.draftKey)
    return t('admin.channels.modelConflict', { model1: conflict[0], model2: conflict[1] })
  }
  for (const entry of entries) {
    const entryError = pricingEntryError(entry, !panel)
    if (!entry.models.length || entryError) {
      revealSection(section, panel, entry.draftKey)
      return entryError && entry.models.length
        ? `${platform} · ${entry.models[0]}：${entryError}`
        : t('admin.channels.emptyModelsInPricing', { platform })
    }
  }
  return ''
}

function pricingEntryError(entry: PricingFormEntry, channelPricing: boolean): string | null {
  const prices = [entry.input_price, entry.output_price, entry.cache_write_price, entry.cache_write_1h_price, entry.cache_write_12h_price,
    entry.cache_read_price, entry.image_input_price, entry.image_output_price, entry.per_request_price]
  if (prices.some(value => value != null && value !== '' && (!Number.isFinite(Number(value)) || Number(value) < 0))) {
    return t('admin.channels.workspace.invalidPrice')
  }
  if (entry.billing_mode !== 'token' && optionalNumber(entry.per_request_price) == null && !entry.intervals.length) {
    return t('admin.channels.form.perRequestPriceRequired')
  }
  if (channelPricing && [entry.fast_multiplier, entry.flex_multiplier, entry.ultrafast_multiplier].some(value => !isValidPositiveMultiplier(value))) {
    return t('admin.channels.form.multiplierPositive')
  }
  return validateReasoningEffortMultipliers(entry.reasoning_effort_multipliers, t)
    || validateIntervals(entry.intervals, entry.billing_mode, t)
    || (channelPricing ? validateTimePricing(entry.time_pricing, t) : null)
}

async function handleSubmit() {
  if (submitting.value || editorLoading.value || editorLoadError.value || syncingPlatform.value) return
  formError.value = validateDraft()
  if (formError.value) return

  const data = formToAPI()
  let success = false
  submitting.value = true
  try {
    if (editingChannel.value) {
      const candidate = { ...data, status: form.status }
      const keys = Object.keys(candidate) as Array<keyof typeof candidate>
      // 仅发送改动的部分。改名称或状态时不重写线上价格或统计规则。
      const changed = keys.filter(key => JSON.stringify(candidate[key]) !== JSON.stringify(baseline?.[key]))
      if (changed.length) {
        const request = Object.fromEntries(changed.map(key => [key, candidate[key]])) as UpdateChannelRequest
        await adminAPI.channels.update(editingChannel.value.id, request)
        appStore.showSuccess(t('admin.channels.updateSuccess'))
      }
    } else {
      await adminAPI.channels.create(data satisfies CreateChannelRequest)
      appStore.showSuccess(t('admin.channels.createSuccess'))
    }
    success = true
  } catch (error: unknown) {
    formError.value = extractApiErrorMessage(error, t(editingChannel.value ? 'admin.channels.updateError' : 'admin.channels.createError'))
  } finally {
    submitting.value = false
  }
  if (success) {
    closeDialog()
    void loadChannels()
  }
}

async function toggleChannelStatus(channel: Channel) {
  if (busyIds.has(channel.id)) return
  const status = channel.status === 'active' ? 'disabled' : 'active'
  busyIds.add(channel.id)
  try {
    await adminAPI.channels.update(channel.id, { status })
    channel.status = status
    appStore.showSuccess(t('admin.channels.updateSuccess'))
    await loadChannels()
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.channels.updateError')))
  } finally {
    busyIds.delete(channel.id)
  }
}

async function confirmDelete(channel: Channel) {
  if (busyIds.has(channel.id)) return
  busyIds.add(channel.id)
  try {
    await adminAPI.channels.remove(channel.id)
    appStore.showSuccess(t('admin.channels.deleteSuccess'))
    await loadChannels()
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.channels.deleteError')))
  } finally {
    busyIds.delete(channel.id)
  }
}

onMounted(() => {
  void loadChannels()
  void loadGroups().catch(() => undefined)
})

onUnmounted(() => {
  clearTimeout(searchTimeout)
  abortController?.abort()
  ++editorSession
  ++webSearchGlobalRequest
})
</script>
