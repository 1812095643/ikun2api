<template>
  <AppLayout>
    <TablePageLayout class="group-list">
      <template #table>
        <header class="group-toolbar">
          <h2>{{ t("admin.groups.title") }}</h2>
          <div class="group-toolbar-actions">
            <AntButton :loading="loading" @click="loadGroups">
              <template #icon><ReloadOutlined /></template>
              {{ t("common.refresh") }}
            </AntButton>
            <AntButton v-if="!authStore.isSimpleMode" :loading="sortLoading" @click="openSortModal">
              <template #icon><SortAscendingOutlined /></template>
              {{ t("admin.groups.sortOrder") }}
            </AntButton>
            <UsageSettingsMenu kind="column" :label="t('admin.groups.columnSettings')"
              :options="columnSettings" @toggle="toggleColumn" />
            <AntButton type="primary" data-tour="groups-create-btn" @click="openCreateModal">
              <template #icon><PlusOutlined /></template>
              {{ t("admin.groups.createGroup") }}
            </AntButton>
          </div>
        </header>
        <div class="group-filters" :class="{ 'is-simple': authStore.isSimpleMode }" role="search">
          <AntInput v-model:value="searchQuery" allow-clear :placeholder="t('admin.groups.searchGroups')"
            :aria-label="t('admin.groups.searchGroups')" @update:value="handleSearch" @press-enter="applyFilters">
            <template #prefix><SearchOutlined /></template>
          </AntInput>
          <AntSelect :value="filters.platform || undefined" :options="platformOptions"
            :placeholder="t('admin.groups.allPlatforms')" :aria-label="t('admin.groups.columns.platform')"
            allow-clear show-search option-filter-prop="label" :dropdown-match-select-width="false"
            @change="(value) => updateFilter('platform', value)">
            <template #optionLabel>
              <span class="group-platform group-filter-platform">
                <PlatformBrandIcon :platform="filters.platform" :size="17" />
                <span>{{ formatGroupPlatform(filters.platform) }}</span>
              </span>
            </template>
            <template #option="option">
              <span class="group-platform"><PlatformBrandIcon :platform="option.value" :size="17" />{{ option.label }}</span>
            </template>
          </AntSelect>
          <AntSelect :value="filters.status || undefined" :options="statusOptions"
            :placeholder="t('admin.groups.allStatus')" :aria-label="t('admin.groups.columns.status')"
            allow-clear :dropdown-match-select-width="false" @change="(value) => updateFilter('status', value)" />
          <AntSelect v-if="!authStore.isSimpleMode" :value="filters.is_exclusive || undefined" :options="exclusiveOptions"
            :placeholder="t('admin.groups.allAccessTypes')" :aria-label="t('admin.groups.columns.type')"
            allow-clear :dropdown-match-select-width="false"
            @change="(value) => updateFilter('is_exclusive', value)" />
          <AntButton :disabled="!hasFilters" @click="resetFilters">
            <template #icon><UndoOutlined /></template>
            {{ t("common.reset") }}
          </AntButton>
        </div>
        <div ref="groupTable" class="group-table" :aria-busy="listBusy" :inert="listBusy && groups.length > 0">
          <DataTable
            :columns="columns"
            :data="groups"
            :loading="listBusy && groups.length === 0"
            :server-side-sort="true"
            :key="sortVersion"
            :estimate-row-height="67"
            default-sort-key="sort_order"
            default-sort-order="asc"
            @sort="handleSort"
          >
            <template #cell-name="{ row }">
              <div class="group-identity" :class="{ 'has-description': row.description }">
                <span class="group-name" :title="row.name">{{ row.name }}</span>
                <span v-if="row.description" class="group-description" :title="row.description">{{ row.description }}</span>
              </div>
            </template>

            <template #cell-id="{ value }"><span class="group-muted">#{{ value }}</span></template>

            <template #cell-platform="{ value }">
              <span class="group-platform">
                <PlatformBrandIcon :platform="value" :size="18" />
                {{ t("admin.groups.platforms." + value, platformLabel(value)) }}
              </span>
            </template>

            <template #cell-billing_type="{ row }">
              <div class="group-billing">
                <div class="group-billing-head">
                  <AntTag :color="row.subscription_type === 'subscription' ? 'purple' : undefined">
                    {{ t(`admin.groups.subscription.${row.subscription_type === 'subscription' ? 'subscription' : 'standard'}`) }}
                  </AntTag>
                  <span v-if="row.subscription_type === 'subscription' && !row.daily_limit_usd && !row.weekly_limit_usd && !row.monthly_limit_usd"
                    class="group-muted">{{ t("admin.groups.subscription.noLimit") }}</span>
                </div>
                <template v-if="row.subscription_type === 'subscription'">
                  <span v-if="row.daily_limit_usd" class="group-muted">
                    <strong :class="getQuotaUsageClass(usageMap.get(row.id)?.today_cost ?? 0, row.daily_limit_usd)">
                      {{ usageLoading || !usageReady ? '—' : formatUsd(usageMap.get(row.id)?.today_cost) }}
                    </strong>
                    / ${{ row.daily_limit_usd }}/{{ t("admin.groups.limitDay") }}
                  </span>
                  <div v-if="row.weekly_limit_usd || row.monthly_limit_usd" class="group-periods group-muted">
                    <span v-if="row.weekly_limit_usd">${{ row.weekly_limit_usd }}/{{ t("admin.groups.limitWeek") }}</span>
                    <span v-if="row.monthly_limit_usd">${{ row.monthly_limit_usd }}/{{ t("admin.groups.limitMonth") }}</span>
                  </div>
                </template>
              </div>
            </template>

            <template #header-rate_multiplier>
              <span :title="t('admin.groups.columns.rateMultiplier')">{{ t('admin.groups.multiplier') }}</span>
            </template>
            <template #cell-rate_multiplier="{ value }"><strong class="group-number">{{ value }}×</strong></template>

            <template #cell-is_exclusive="{ value }">
              <AntTag :color="value ? 'blue' : undefined">{{ value ? t("admin.groups.exclusive") : t("admin.groups.public") }}</AntTag>
            </template>

            <template #header-account_count>
              <span class="group-count-heading">{{ t("admin.groups.columns.accounts") }}<span>{{ t("admin.groups.availableOfTotal") }}</span></span>
            </template>
            <template #cell-account_count="{ row }">
              <div class="group-counts">
                <span :aria-label="t('admin.groups.accountAvailability', { available: row.active_account_count ?? 0, total: row.account_count ?? 0 })"
                  :title="t('admin.groups.accountAvailability', { available: row.active_account_count ?? 0, total: row.account_count ?? 0 })">
                  <strong :class="row.active_account_count ? 'group-positive' : 'group-muted'">{{ row.active_account_count ?? 0 }}</strong>
                  <span class="group-muted"> / {{ row.account_count ?? 0 }}</span>
                </span>
                <span v-if="row.rate_limited_account_count" class="group-limited">{{ t("admin.groups.rateLimitedCount", { count: row.rate_limited_account_count }) }}</span>
              </div>
            </template>

            <template #cell-capacity="{ row }">
              <GroupCapacityBadge
                v-if="capacityMap.get(row.id)"
                class="group-capacity"
                :concurrency-used="capacityMap.get(row.id)!.concurrencyUsed"
                :concurrency-max="capacityMap.get(row.id)!.concurrencyMax"
                :sessions-used="capacityMap.get(row.id)!.sessionsUsed"
                :sessions-max="capacityMap.get(row.id)!.sessionsMax"
                :rpm-used="capacityMap.get(row.id)!.rpmUsed"
                :rpm-max="capacityMap.get(row.id)!.rpmMax"
              />
              <span v-else class="group-muted">—</span>
            </template>

            <template #cell-usage="{ row }">
              <div v-if="!usageLoading && usageReady" class="group-spend">
                <span class="group-muted">{{ t("admin.groups.usageToday") }}</span><strong>{{ formatUsd(usageMap.get(row.id)?.today_cost) }}</strong>
                <span class="group-muted">{{ t("admin.groups.usageYesterday") }}</span><span>{{ formatUsd(usageMap.get(row.id)?.yesterday_cost) }}</span>
                <span class="group-muted">{{ t("admin.groups.usageTotal") }}</span><span>{{ formatUsd(usageMap.get(row.id)?.total_cost) }}</span>
              </div>
              <span v-else class="group-muted">—</span>
            </template>

            <template #cell-status="{ value }">
              <AntBadge :status="value === 'active' ? 'success' : 'default'" :text="t('admin.accounts.status.' + value)" />
            </template>

            <template #cell-actions="{ row }">
              <div class="group-row-actions">
                <button type="button" @click="handleEdit(row)">
                  <EditOutlined aria-hidden="true" /><span>{{ t("common.edit") }}</span>
                </button>
                <template v-if="!authStore.isSimpleMode">
                  <button v-if="row.platform !== 'openai_bps'" type="button" data-testid="group-duplicate" :disabled="duplicatingGroupIds.has(row.id)"
                    :title="t(duplicatingGroupIds.has(row.id) ? 'admin.groups.duplicating' : 'admin.groups.duplicate')"
                    @click="handleDuplicate(row)">
                    <LoadingOutlined v-if="duplicatingGroupIds.has(row.id)" spin aria-hidden="true" />
                    <CopyOutlined v-else aria-hidden="true" /><span>{{ t("admin.groups.duplicate") }}</span>
                  </button>
                  <button type="button" data-testid="group-rate-multipliers" :title="t('admin.groups.rateMultipliers')"
                    :aria-label="t('admin.groups.rateMultipliers')" @click="handleRateMultipliers(row)">
                    <DollarOutlined aria-hidden="true" />
                    <span class="group-action-full">{{ t("admin.groups.rateMultipliers") }}</span>
                    <span class="group-action-short">{{ t("admin.groups.rateMultipliersShort") }}</span>
                  </button>
                  <button type="button" data-testid="group-rpm-overrides" :title="t('admin.groups.rpmOverrides')"
                    :aria-label="t('admin.groups.rpmOverrides')" @click="handleRPMOverrides(row)">
                    <ThunderboltOutlined aria-hidden="true" />
                    <span class="group-action-full">{{ t("admin.groups.rpmOverrides") }}</span>
                    <span class="group-action-short">{{ t("admin.groups.rpmOverridesShort") }}</span>
                  </button>
                  <button v-if="row.platform === 'composite'" type="button" data-testid="group-composite-routes" @click="handleCompositeRoutes(row)">
                    <SwapOutlined aria-hidden="true" /><span>{{ t("admin.groups.compositeRoutes.action") }}</span>
                  </button>
                </template>
                <button type="button" class="group-delete-action" @click="handleDelete(row)">
                  <DeleteOutlined aria-hidden="true" /><span>{{ t("common.delete") }}</span>
                </button>
              </div>
            </template>

            <template #empty>
              <div class="group-empty">
                <AppstoreOutlined aria-hidden="true" />
                <p>{{ t(listFailed ? "admin.groups.failedToLoad" : hasFilters ? "admin.groups.noMatchingGroups" : "admin.groups.noGroupsYet") }}</p>
                <AntButton v-if="listFailed" @click="loadGroups">{{ t("common.refresh") }}</AntButton>
                <AntButton v-else-if="hasFilters" @click="resetFilters">{{ t("common.reset") }}</AntButton>
                <AntButton v-else type="primary" @click="openCreateModal">{{ t("admin.groups.createGroup") }}</AntButton>
              </div>
            </template>
          </DataTable>
        </div>
      </template>

      <template #pagination>
        <UsagePagination :page="pagination.page" :total="pagination.total" :page-size="pagination.page_size" :loading="listBusy"
          @update:page="handlePageChange" @update:page-size="handlePageSizeChange" />
      </template>
    </TablePageLayout>

    <GroupEditorDrawer :open="showCreateModal" mode="create" :submitting="submitting"
      :confirmation-open="showUnsupportedLiveConfirm" @close="closeCreateModal">
      <form
        id="create-group-form"
        @submit.prevent="handleCreateGroup"
        class="group-editor-form"
      >
        <GroupEditorNavigation v-if="!authStore.isSimpleMode" form-id="create-group" />
        <section class="group-editor-section">
          <h4 id="create-group-general" class="group-editor-heading group-editor-start" tabindex="-1">{{ t("admin.groups.editorSections.general") }}</h4>
          <div class="group-editor-fields">
            <div>
              <GroupI18nField
                v-model="createForm.name"
                v-model:i18n="createForm.i18n"
                :label="t('admin.groups.form.name')"
                field="name"
                :aria-label="t('admin.groups.form.name')"
                required
                :placeholder="t('admin.groups.enterGroupName')"
                data-tour="group-form-name"
              />
            </div>
            <div>
              <label for="create-group-platform" class="input-label">{{
                t("admin.groups.form.platform")
              }}</label>
              <Select id="create-group-platform" v-model="createForm.platform"
                :options="createPlatformOptions"
                data-tour="group-form-platform"
                @change="createForm.copy_accounts_from_group_ids = []"
              >
                <template #selected>
                  <span class="group-platform"><PlatformBrandIcon :platform="createForm.platform" :size="17" />{{ formatGroupPlatform(createForm.platform) }}</span>
                </template>
                <template #option="{ option }">
                  <span class="group-platform"><PlatformBrandIcon :platform="String(option.value)" :size="17" />{{ option.label }}</span>
                </template>
              </Select>
            </div>
          </div>
          <div>
            <GroupI18nField
              v-model="createForm.description"
              v-model:i18n="createForm.i18n"
              :label="t('admin.groups.form.description')"
              field="description"
              :aria-label="t('admin.groups.form.description')"
              multiline
              rows="2"
              :placeholder="t('admin.groups.optionalDescription')"
            />
          </div>
        </section>
        <template v-if="!authStore.isSimpleMode">
          <section class="group-editor-section">
            <h4 id="create-group-billing" class="group-editor-heading" tabindex="-1">{{ t("admin.groups.editorSections.billing") }}</h4>
            <div class="group-editor-fields">
              <div>
                <label for="create-group-rate-multiplier" class="input-label">{{
                  t("admin.groups.form.rateMultiplier")
                }}</label>
                <input id="create-group-rate-multiplier" v-model.number="createForm.rate_multiplier"
                  type="number"
                  step="0.001"
                  min="0.001"
                  required
                  class="input"
                  data-tour="group-form-multiplier"
                />
                <p class="input-hint">{{ t("admin.groups.rateMultiplierHint") }}</p>
              </div>
              <!-- 计费类型与额度 -->
              <div class="group-billing-settings">
                <div>
                  <label for="create-group-subscription-type" class="input-label">{{
                    t("admin.groups.subscription.type")
                  }}</label>
                  <Select id="create-group-subscription-type" v-model="createForm.subscription_type"
                    :options="subscriptionTypeOptions"
                  />
                  <p class="input-hint">
                    {{ t("admin.groups.subscription.typeHint") }}
                  </p>
                </div>

                <!-- 订阅分组额度 -->
                <div
                  v-if="createForm.subscription_type === 'subscription'"
                  class="group-editor-limits"
                >
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.subscription.dailyLimit")
                    }}</label>
                    <input
                      v-model.number="createForm.daily_limit_usd"
                      type="number"
                      step="0.01"
                      min="0"
                      class="input"
                      :placeholder="t('admin.groups.subscription.noLimit')"
                    />
                  </div>
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.subscription.weeklyLimit")
                    }}</label>
                    <input
                      v-model.number="createForm.weekly_limit_usd"
                      type="number"
                      step="0.01"
                      min="0"
                      class="input"
                      :placeholder="t('admin.groups.subscription.noLimit')"
                    />
                  </div>
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.subscription.monthlyLimit")
                    }}</label>
                    <input
                      v-model.number="createForm.monthly_limit_usd"
                      type="number"
                      step="0.01"
                      min="0"
                      class="input"
                      :placeholder="t('admin.groups.subscription.noLimit')"
                    />
                  </div>
                </div>
              </div>
            </div>
            <!-- 图片生成计费配置 -->
            <div
              v-if="supportsImagePricingPlatform(createForm.platform)"
              class="group-editor-block"
            >
              <label
                class="block mb-2 font-medium text-gray-700 dark:text-gray-300"
              >
                {{ t(imagePricingI18nKey(createForm.platform, "title")) }}
              </label>
              <p class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t(imagePricingI18nKey(createForm.platform, "description")) }}
              </p>
              <div class="mb-4 grid grid-cols-1 gap-3 md:grid-cols-2">
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="createForm.allow_image_generation"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t(imagePricingI18nKey(createForm.platform, "allowImageGeneration")) }}
                </label>
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="createForm.image_rate_independent"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t(imagePricingI18nKey(createForm.platform, "independentMultiplier")) }}
                </label>
                <label
                  v-if="
                    createForm.allow_image_generation &&
                    (createForm.platform === 'composite' || createForm.platform === 'openai')
                  "
                  class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300"
                >
                  <input
                    v-model="createForm.image_count_billing"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t("admin.groups.imagePricing.perImageBilling") }}
                </label>
              </div>
              <div
                v-if="createForm.image_rate_independent"
                class="mb-4"
              >
                <label class="input-label">{{
                  t(imagePricingI18nKey(createForm.platform, "imageMultiplier"))
                }}</label>
                <input
                  v-model.number="createForm.image_rate_multiplier"
                  type="number"
                  step="0.0001"
                  min="0"
                  class="input"
                  placeholder="1"
                />
              </div>
              <div class="grid grid-cols-3 gap-3">
                <div>
                  <label class="input-label">1K ($)</label>
                  <input
                    v-model.number="createForm.image_price_1k"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getImagePricePlaceholder(createForm.platform, 'image_price_1k')"
                  />
                </div>
                <div>
                  <label class="input-label">2K ($)</label>
                  <input
                    v-model.number="createForm.image_price_2k"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getImagePricePlaceholder(createForm.platform, 'image_price_2k')"
                  />
                </div>
                <div>
                  <label class="input-label">4K ($)</label>
                  <input
                    v-model.number="createForm.image_price_4k"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getImagePricePlaceholder(createForm.platform, 'image_price_4k')"
                  />
                </div>
              </div>
              <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">
                {{ t(imagePricingI18nKey(createForm.platform, "modeHint")) }}
              </p>
              <div class="mt-2 rounded-lg bg-gray-50 p-3 text-xs text-gray-700 dark:bg-gray-800 dark:text-gray-300">
                <div class="mb-1 font-medium">
                  {{ t(imagePricingI18nKey(createForm.platform, "finalPricePreview")) }}
                </div>
                <div class="grid grid-cols-3 gap-2">
                  <div
                    v-for="item in createImageFinalPricePreview"
                    :key="item.label"
                  >
                    {{ item.label }}: {{ item.value }}
                  </div>
                </div>
              </div>
              <div v-if="createForm.platform === 'gemini' && createForm.allow_image_generation" class="mt-4 border-t border-dashed border-gray-200 pt-4 dark:border-dark-700">
                <label
                  class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300"
                >
                  <input
                    v-model="createForm.allow_batch_image_generation"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t("admin.groups.imagePricing.allowBatchImageGeneration") }}
                </label>
                <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">
                  {{ t("admin.groups.imagePricing.batchSectionHint") }}
                </p>
                <div
                  v-if="createForm.allow_batch_image_generation"
                  class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2"
                >
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.imagePricing.batchDiscountMultiplier")
                    }}</label>
                    <input
                      v-model.number="createForm.batch_image_discount_multiplier"
                      type="number"
                      step="0.0001"
                      min="0"
                      class="input"
                      placeholder="0.5"
                    />
                  </div>
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.imagePricing.batchHoldMultiplier")
                    }}</label>
                    <input
                      v-model.number="createForm.batch_image_hold_multiplier"
                      type="number"
                      step="0.0001"
                      min="0"
                      class="input"
                      placeholder="0.6"
                    />
                  </div>
                </div>
              </div>
              <p
                v-else-if="createForm.platform !== 'gemini'"
                class="mt-4 border-t border-dashed border-gray-200 pt-4 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400"
              >
                {{ t("admin.groups.imagePricing.batchGeminiOnlyHint") }}
              </p>
            </div>
            <!-- 视频生成计费配置（仅 Grok 平台） -->
            <div
              v-if="supportsVideoPricingPlatform(createForm.platform)"
              class="group-editor-block"
            >
              <label
                class="block mb-2 font-medium text-gray-700 dark:text-gray-300"
              >
                {{ t(videoPricingI18nKey("title")) }}
              </label>
              <p class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t(videoPricingI18nKey("description")) }}
              </p>
              <div class="mb-4">
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="createForm.video_rate_independent"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t(videoPricingI18nKey("independentMultiplier")) }}
                </label>
              </div>
              <div
                v-if="createForm.video_rate_independent"
                class="mb-4"
              >
                <label class="input-label">{{
                  t(videoPricingI18nKey("videoMultiplier"))
                }}</label>
                <input
                  v-model.number="createForm.video_rate_multiplier"
                  type="number"
                  step="0.0001"
                  min="0"
                  class="input"
                  placeholder="1"
                />
              </div>
              <div class="grid grid-cols-3 gap-3">
                <div>
                  <label class="input-label">480p ($/s)</label>
                  <input
                    v-model.number="createForm.video_price_480p"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getVideoPricePlaceholder(createForm.platform, 'video_price_480p')"
                  />
                </div>
                <div>
                  <label class="input-label">720p ($/s)</label>
                  <input
                    v-model.number="createForm.video_price_720p"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getVideoPricePlaceholder(createForm.platform, 'video_price_720p')"
                  />
                </div>
                <div>
                  <label class="input-label">1080p ($/s)</label>
                  <input
                    v-model.number="createForm.video_price_1080p"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getVideoPricePlaceholder(createForm.platform, 'video_price_1080p')"
                  />
                </div>
              </div>
              <div
                class="mt-4 border-t border-dashed border-gray-200 pt-4 dark:border-dark-700"
                data-testid="create-grok-video-model-prices"
              >
                <p class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.videoPricing.modelOverridesTitle") }}
                </p>
                <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                  {{ t("admin.groups.videoPricing.modelOverridesDescription") }}
                </p>
                <div class="mt-3 space-y-3">
                  <div
                    v-for="family in videoModelPriceFamilyRows(createForm.video_model_prices)"
                    :key="family.key"
                    class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_repeat(3,minmax(0,7rem))] sm:items-end"
                  >
                    <div class="min-w-0 pb-1 font-mono text-xs text-gray-700 dark:text-gray-300">
                      {{ family.label }}
                    </div>
                    <label
                      v-for="resolution in grokVideoPriceResolutions"
                      :key="resolution.key"
                      class="block"
                    >
                      <span class="mb-1 block text-xs text-gray-500 dark:text-gray-400">
                        {{ resolution.label }} ($/s)
                      </span>
                      <input
                        v-model.number="createForm.video_model_prices[family.key][resolution.key]"
                        type="number"
                        step="0.001"
                        min="0"
                        class="input"
                        :data-testid="`create-grok-video-price-${family.key}-${resolution.key}`"
                      />
                    </label>
                  </div>
                </div>
              </div>
              <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">
                {{ t(videoPricingI18nKey("modeHint")) }}
              </p>
              <div class="mt-2 rounded-lg bg-gray-50 p-3 text-xs text-gray-700 dark:bg-gray-800 dark:text-gray-300">
                <div class="mb-1 font-medium">
                  {{ t(videoPricingI18nKey("finalPricePreview")) }}
                </div>
                <div class="grid grid-cols-3 gap-2">
                  <div
                    v-for="item in createVideoFinalPricePreview"
                    :key="item.label"
                  >
                    {{ item.label }}: {{ item.value }}
                  </div>
                </div>
              </div>
            </div>
            <!-- 高峰时段倍率配置（仅订阅类型分组） -->
            <div v-if="createForm.subscription_type === 'subscription'" class="group-editor-block">
              <div class="mb-4 grid grid-cols-1 gap-3 md:grid-cols-2">
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="createForm.peak_rate_enabled"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  <span>{{ t("admin.groups.peakRate.enable") }}</span>
                </label>
              </div>
              <div
                v-if="createForm.peak_rate_enabled"
                class="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-3"
              >
                <div>
                  <label class="input-label">{{ t("admin.groups.peakRate.peakStart") }}</label>
                  <input
                    v-model="createForm.peak_start"
                    type="time"
                    class="input"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.peakRate.peakEnd") }}</label>
                  <input
                    v-model="createForm.peak_end"
                    type="time"
                    class="input"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.peakRate.peakMultiplier") }}</label>
                  <input
                    v-model.number="createForm.peak_rate_multiplier"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    placeholder="1"
                    :title="t('admin.groups.peakRate.multiplierHint')"
                  />
                </div>
              </div>
            </div>
            <!-- 分组利润控制（五个平台 token 请求） -->
            <div v-if="isProfitControlPlatform(createForm.platform)" class="group-editor-block">
              <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                <input
                  v-model="createForm.profit_control_enabled"
                  type="checkbox"
                  class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                />
                <span>{{ t("admin.groups.profitControl.enable") }}</span>
              </label>
              <p class="mb-3 mt-1.5 text-xs text-gray-500 dark:text-gray-400">
                {{
                  createForm.profit_control_enabled
                    ? t("admin.groups.profitControl.enabledHint")
                    : t("admin.groups.profitControl.disabledHint")
                }}
              </p>
              <div
                v-if="createForm.profit_control_enabled"
                class="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-2"
              >
                <div>
                  <label class="input-label">{{ t("admin.groups.profitControl.minMargin") }}</label>
                  <input
                    v-model.number="createForm.profit_min_margin_percent"
                    type="number"
                    step="0.1"
                    min="0"
                    max="99.99"
                    class="input"
                    placeholder="0"
                    :title="t('admin.groups.profitControl.minMarginHint')"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.profitControl.safetyBuffer") }}</label>
                  <input
                    v-model.number="createForm.profit_safety_buffer_percent"
                    type="number"
                    step="0.1"
                    min="0"
                    max="99.99"
                    class="input"
                    placeholder="0"
                    :title="t('admin.groups.profitControl.safetyBufferHint')"
                  />
                </div>
              </div>
            </div>
            <!-- Codex 网页搜索按次计费（仅 openai 平台） -->
            <div
              v-if="createForm.platform === 'openai'"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.webSearchPricing.title") }}
              </h4>
              <div>
                <label class="input-label">{{
                  t("admin.groups.webSearchPricing.pricePerCall")
                }}</label>
                <input
                  v-model.number="createForm.web_search_price_per_call"
                  type="number"
                  step="0.001"
                  min="0"
                  placeholder="0.01"
                  class="input"
                />
                <p class="input-hint">
                  {{ t("admin.groups.webSearchPricing.pricePerCallHint") }}
                </p>
                <div
                  class="mt-2 rounded-lg bg-gray-50 p-3 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300"
                >
                  {{
                    t("admin.groups.webSearchPricing.finalPricePreview", {
                      price: createWebSearchFinalPricePreview,
                    })
                  }}
                </div>
              </div>
            </div>
            <div class="group-editor-block">
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="min-w-0 flex-1">
                  <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t("admin.groups.modelPricing.title") }}</h4>
                  <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t("admin.groups.modelPricing.description") }}</p>
                </div>
                <button type="button" class="btn btn-secondary shrink-0 whitespace-nowrap" @click="addGroupPricing(createForm.model_pricing)">
                  <Icon name="plus" size="sm" class="mr-1" />{{ t("admin.groups.modelPricing.add") }}
                </button>
              </div>
              <label class="mt-3 flex items-start gap-2">
                <input v-model="createForm.long_context_pricing_enabled" type="checkbox" class="mt-0.5" />
                <span><span class="block text-sm text-gray-700 dark:text-gray-300">{{ t("admin.groups.modelPricing.longContext") }}</span><span class="block text-xs text-gray-500">{{ t("admin.groups.modelPricing.longContextHint") }}</span></span>
              </label>
              <div class="mt-3 space-y-2">
                <PricingEntryCard v-for="(entry, index) in createForm.model_pricing" :key="index" :entry="entry" :platform="createForm.platform" hide-token-intervals @update="createForm.model_pricing[index] = $event" @remove="createForm.model_pricing.splice(index, 1)" />
              </div>
            </div>
            <!-- Grok Voice 显式定价（仅 grok 平台） -->
            <div
              v-if="createForm.platform === 'grok'"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                {{ t("admin.groups.explicitPricing.title") }}
              </h4>
              <p class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t("admin.groups.explicitPricing.description") }}
              </p>
              <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
                <div>
                  <label class="input-label">{{ t("admin.groups.explicitPricing.searchPricePer1k") }}</label>
                  <input
                    v-model.number="createForm.search_price_per_1k"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.explicitPricing.pricePlaceholder')"
                    data-testid="create-search-price"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.voicePricing.audioRealtimePerMin") }}</label>
                  <input
                    v-model.number="createForm.audio_realtime_price_per_min"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.voicePricing.pricePlaceholder')"
                    data-testid="create-audio-realtime-price"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.voicePricing.audioTtsPerMillionChars") }}</label>
                  <input
                    v-model.number="createForm.audio_tts_price_per_million_chars"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.voicePricing.pricePlaceholder')"
                    data-testid="create-audio-tts-price"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.voicePricing.audioSttPerHour") }}</label>
                  <input
                    v-model.number="createForm.audio_stt_price_per_hour"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.voicePricing.pricePlaceholder')"
                    data-testid="create-audio-stt-price"
                  />
                </div>
              </div>
            </div>
          </section>
          <section class="group-editor-section">
            <h4 id="create-group-models" class="group-editor-heading" tabindex="-1">{{ t("admin.groups.editorSections.models") }}</h4>
            <div class="group-editor-block">
              <div class="mb-3 flex items-center justify-between gap-3">
                <div>
                  <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                    {{ t("admin.groups.modelAllowlist.title") }}
                  </label>
                  <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                    {{ t("admin.groups.modelAllowlist.hint") }}
                  </p>
                </div>
                <Toggle v-model="createModelAllowlistState.enabled" :aria-label="t('admin.groups.modelAllowlist.title')" />
              </div>
              <div
                v-if="createModelAllowlistState.enabled"
                class="overflow-hidden rounded-lg border border-gray-200 bg-gray-50/50 dark:border-dark-600 dark:bg-dark-800/40"
              >
                <div
                  v-if="!createModelAllowlistLoading && createModelAllowlistState.items.length > 0"
                  class="flex items-center justify-between gap-2 border-b border-gray-200 bg-gray-50 px-3 py-2 text-xs dark:border-dark-600 dark:bg-dark-800"
                >
                  <span class="text-gray-500 dark:text-gray-400">
                    {{
                      t("admin.groups.modelAllowlist.selectedSummary", {
                        selected: createModelAllowlistSelectedCount,
                        total: createModelAllowlistState.items.length,
                      })
                    }}
                  </span>
                  <div class="flex items-center gap-1.5">
                    <button
                      type="button"
                      class="rounded px-2 py-1 font-medium text-primary-600 transition-colors hover:bg-primary-50 dark:text-primary-400 dark:hover:bg-primary-900/20"
                      @click="selectAllModelAllowlistItems(createModelAllowlistState)"
                    >
                      {{ t("admin.groups.modelAllowlist.selectAll") }}
                    </button>
                    <button
                      type="button"
                      class="rounded px-2 py-1 font-medium text-gray-600 transition-colors hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
                      @click="invertModelAllowlistSelection(createModelAllowlistState)"
                    >
                      {{ t("admin.groups.modelAllowlist.invertSelection") }}
                    </button>
                  </div>
                </div>
                <div
                  class="max-h-64 space-y-2 overflow-y-auto p-2"
                >
                  <p v-if="createModelAllowlistLoading" class="text-xs text-gray-500 dark:text-gray-400">
                    {{ t("admin.groups.modelAllowlist.loading") }}
                  </p>
                  <p
                    v-else-if="createModelAllowlistState.items.length === 0"
                    class="text-xs text-gray-500 dark:text-gray-400"
                  >
                    {{ t("admin.groups.modelAllowlist.empty") }}
                  </p>
                  <div
                    v-for="(item, index) in createModelAllowlistState.items"
                    :key="item.id"
                    class="flex items-center gap-2 rounded border border-gray-200 bg-white px-3 py-2 dark:border-dark-600 dark:bg-dark-800"
                  >
                    <input
                      v-model="item.selected"
                      type="checkbox"
                      class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                    />
                    <span class="min-w-0 flex-1 break-all text-sm text-gray-700 dark:text-gray-300">
                      {{ item.id }}
                      <span
                        v-if="item.id.includes('*')"
                        class="ml-1 rounded bg-primary-50 px-1.5 py-0.5 text-[10px] font-medium text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
                      >
                        {{ t("admin.groups.modelAllowlist.wildcardTag") }}
                      </span>
                    </span>
                    <button
                      type="button"
                      :disabled="index === 0"
                      class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 disabled:opacity-40 dark:hover:bg-dark-600 dark:hover:text-gray-200"
                      @click="moveCreateModelAllowlistItem(index, index - 1)"
                    >
                      <Icon name="arrowUp" size="sm" />
                    </button>
                    <button
                      type="button"
                      :disabled="index === createModelAllowlistState.items.length - 1"
                      class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 disabled:opacity-40 dark:hover:bg-dark-600 dark:hover:text-gray-200"
                      @click="moveCreateModelAllowlistItem(index, index + 1)"
                    >
                      <Icon name="arrowDown" size="sm" />
                    </button>
                  </div>
                </div>
                <div class="border-t border-gray-200 px-3 py-2 dark:border-dark-600">
                  <div class="flex items-center gap-2">
                    <input
                      v-model="createAllowlistCustomEntry"
                      type="text"
                      :placeholder="t('admin.groups.modelAllowlist.customPlaceholder')"
                      class="min-w-0 flex-1 rounded border border-gray-300 bg-white px-2 py-1.5 text-sm text-gray-700 focus:border-primary-500 focus:outline-none dark:border-dark-500 dark:bg-dark-700 dark:text-gray-200"
                      @keydown.enter.prevent="submitCreateAllowlistCustomEntry"
                    />
                    <button
                      type="button"
                      class="rounded bg-primary-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-primary-700"
                      @click="submitCreateAllowlistCustomEntry"
                    >
                      {{ t("admin.groups.modelAllowlist.addCustom") }}
                    </button>
                  </div>
                  <p
                    v-if="createAllowlistCustomErrorKey"
                    class="mt-1 text-xs text-red-500"
                  >
                    {{ t(createAllowlistCustomErrorKey) }}
                  </p>
                </div>
              </div>
            </div>
            <ReasoningEffortPolicyFields
              v-if="supportsReasoningEffortPolicyPlatform(createForm.platform)"
              ref="createReasoningEffortPolicyRef"
              id-prefix="create-group-reasoning"
              :platform="createForm.platform"
              v-model:max-effort="createForm.max_reasoning_effort"
              v-model:over-limit="createForm.max_reasoning_effort_over_limit"
              v-model:mappings="createForm.reasoning_effort_mappings"
            />
            <!-- 支持的模型系列（仅 antigravity 平台） -->
            <div v-if="createForm.platform === 'antigravity'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.supportedScopes.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.supportedScopes.tooltip')" width-class="w-72">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <div class="space-y-2">
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    :checked="createForm.supported_model_scopes.includes('claude')"
                    @change="toggleCreateScope('claude')"
                    class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
                  />
                  <span class="text-sm text-gray-700 dark:text-gray-300">{{
                    t("admin.groups.supportedScopes.claude")
                  }}</span>
                </label>
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    :checked="
                      createForm.supported_model_scopes.includes('gemini_text')
                    "
                    @change="toggleCreateScope('gemini_text')"
                    class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
                  />
                  <span class="text-sm text-gray-700 dark:text-gray-300">{{
                    t("admin.groups.supportedScopes.geminiText")
                  }}</span>
                </label>
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    :checked="
                      createForm.supported_model_scopes.includes('gemini_image')
                    "
                    @change="toggleCreateScope('gemini_image')"
                    class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
                  />
                  <span class="text-sm text-gray-700 dark:text-gray-300">{{
                    t("admin.groups.supportedScopes.geminiImage")
                  }}</span>
                </label>
              </div>
              <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">
                {{ t("admin.groups.supportedScopes.hint") }}
              </p>
            </div>
            <!-- 模型路由配置（仅 anthropic 平台） -->
            <div v-if="createForm.platform === 'anthropic'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.modelRouting.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.modelRouting.tooltip')" width-class="w-80">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <!-- 启用开关 -->
              <div class="flex items-center gap-3 mb-3">
                <Toggle v-model="createForm.model_routing_enabled" />
                <span class="text-sm text-gray-500 dark:text-gray-400">
                  {{
                    createForm.model_routing_enabled
                      ? t("admin.groups.modelRouting.enabled")
                      : t("admin.groups.modelRouting.disabled")
                  }}
                </span>
              </div>
              <p
                v-if="!createForm.model_routing_enabled"
                class="text-xs text-gray-500 dark:text-gray-400 mb-3"
              >
                {{ t("admin.groups.modelRouting.disabledHint") }}
              </p>
              <p v-else class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t("admin.groups.modelRouting.noRulesHint") }}
              </p>
              <!-- 路由规则列表（仅在启用时显示） -->
              <div v-if="createForm.model_routing_enabled" class="space-y-3">
                <div
                  v-for="rule in createModelRoutingRules"
                  :key="getCreateRuleRenderKey(rule)"
                  class="rounded-lg border border-gray-200 p-3 dark:border-dark-600"
                >
                  <div class="flex items-start gap-3">
                    <div class="flex-1 space-y-2">
                      <div>
                        <label class="input-label text-xs">{{
                          t("admin.groups.modelRouting.modelPattern")
                        }}</label>
                        <input
                          v-model="rule.pattern"
                          type="text"
                          class="input text-sm"
                          :placeholder="
                            t('admin.groups.modelRouting.modelPatternPlaceholder')
                          "
                        />
                      </div>
                      <div>
                        <label class="input-label text-xs">{{
                          t("admin.groups.modelRouting.accounts")
                        }}</label>
                        <!-- 已选账号标签 -->
                        <div
                          v-if="rule.accounts.length > 0"
                          class="flex flex-wrap gap-1.5 mb-2"
                        >
                          <span
                            v-for="account in rule.accounts"
                            :key="account.id"
                            class="inline-flex items-center gap-1 rounded-full bg-primary-100 px-2.5 py-1 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
                          >
                            {{ account.name }}
                            <button
                              type="button"
                              @click="removeSelectedAccount(rule, account.id)"
                              class="ml-0.5 text-primary-500 hover:text-primary-700 dark:hover:text-primary-200"
                            >
                              <Icon name="x" size="xs" />
                            </button>
                          </span>
                        </div>
                        <!-- 账号搜索输入框 -->
                        <div class="relative account-search-container">
                          <input
                            v-model="
                              accountSearchKeyword[getCreateRuleSearchKey(rule)]
                            "
                            type="text"
                            class="input text-sm"
                            :placeholder="
                              t(
                                'admin.groups.modelRouting.searchAccountPlaceholder',
                              )
                            "
                            @input="searchAccountsByRule(rule)"
                            @focus="onAccountSearchFocus(rule)"
                          />
                          <!-- 搜索结果下拉框 -->
                          <div
                            v-if="
                              showAccountDropdown[getCreateRuleSearchKey(rule)] &&
                              accountSearchResults[getCreateRuleSearchKey(rule)]
                                ?.length > 0
                            "
                            class="absolute z-50 mt-1 max-h-48 w-full overflow-auto rounded-lg border bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800"
                          >
                            <button
                              v-for="account in accountSearchResults[
                                getCreateRuleSearchKey(rule)
                              ]"
                              :key="account.id"
                              type="button"
                              @click="selectAccount(rule, account)"
                              class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-700"
                              :class="{
                                'opacity-50': rule.accounts.some(
                                  (a) => a.id === account.id,
                                ),
                              }"
                              :disabled="
                                rule.accounts.some((a) => a.id === account.id)
                              "
                            >
                              <span>{{ account.name }}</span>
                              <span class="ml-2 text-xs text-gray-400"
                                >#{{ account.id }}</span
                              >
                            </button>
                          </div>
                        </div>
                        <p class="text-xs text-gray-400 mt-1">
                          {{ t("admin.groups.modelRouting.accountsHint") }}
                        </p>
                      </div>
                    </div>
                    <button
                      type="button"
                      @click="removeCreateRoutingRule(rule)"
                      class="mt-5 p-1.5 text-gray-400 hover:text-red-500 transition-colors"
                      :title="t('admin.groups.modelRouting.removeRule')"
                    >
                      <Icon name="trash" size="sm" />
                    </button>
                  </div>
                </div>
              </div>
              <!-- 添加规则按钮（仅在启用时显示） -->
              <button
                v-if="createForm.model_routing_enabled"
                type="button"
                @click="addCreateRoutingRule"
                class="mt-3 flex items-center gap-1.5 text-sm text-primary-600 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
              >
                <Icon name="plus" size="sm" />
                {{ t("admin.groups.modelRouting.addRule") }}
              </button>
            </div>
          </section>
          <section class="group-editor-section">
            <h4 id="create-group-access" class="group-editor-heading" tabindex="-1">{{ t("admin.groups.editorSections.access") }}</h4>
            <div class="group-editor-fields">
              <div
                v-if="createForm.subscription_type !== 'subscription'"
                data-tour="group-form-exclusive"
              >
                <div class="mb-1.5 flex items-center gap-1">
                  <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                    {{ t("admin.groups.form.exclusive") }}
                  </label>
                  <HelpTooltip width-class="w-72">
                    <template #trigger>
                      <Icon
                        name="questionCircle"
                        size="sm"
                        :stroke-width="2"
                        class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                      />
                    </template>
                    <p class="mb-2 text-xs font-medium">
                      {{ t("admin.groups.exclusiveTooltip.title") }}
                    </p>
                    <p class="mb-2 text-xs leading-relaxed text-gray-300">
                      {{ t("admin.groups.exclusiveTooltip.description") }}
                    </p>
                    <div class="rounded bg-gray-800 p-2 dark:bg-gray-700">
                      <p class="text-xs leading-relaxed text-gray-300">
                        <span
                          class="inline-flex items-center gap-1 text-primary-400"
                          ><Icon name="lightbulb" size="xs" />
                          {{ t("admin.groups.exclusiveTooltip.example") }}</span
                        >
                        {{ t("admin.groups.exclusiveTooltip.exampleContent") }}
                      </p>
                    </div>
                  </HelpTooltip>
                </div>
                <div class="flex items-center gap-3">
                  <Toggle v-model="createForm.is_exclusive" :aria-label="t('admin.groups.form.exclusive')" />
                  <span class="text-sm text-gray-500 dark:text-gray-400">
                    {{
                      createForm.is_exclusive
                        ? t("admin.groups.exclusive")
                        : t("admin.groups.public")
                    }}
                  </span>
                </div>
              </div>
              <div>
                <label for="create-group-rpm-limit" class="input-label">{{ t("admin.groups.form.rpmLimit") }}</label>
                <input id="create-group-rpm-limit" v-model.number="createForm.rpm_limit"
                  type="number"
                  min="0"
                  step="1"
                  class="input"
                  :placeholder="t('admin.groups.form.rpmLimitPlaceholder')"
                />
                <p class="input-hint">{{ t("admin.groups.form.rpmLimitHint") }}</p>
              </div>
            </div>
            <p v-if="groupOptionsLoading" class="group-editor-loading" role="status">{{ t("common.loading") }}</p>
            <!-- 从分组复制账号 -->
            <div v-if="copyAccountsGroupOptions.length" class="group-copy-accounts">
              <label for="create-group-copy-accounts" class="input-label">{{ t("admin.groups.copyAccounts.title") }}</label>
              <AntSelect id="create-group-copy-accounts" v-model:value="createForm.copy_accounts_from_group_ids"
                mode="multiple" show-search allow-clear option-filter-prop="label" :options="copyAccountsGroupOptions"
                :placeholder="t('admin.groups.copyAccounts.selectPlaceholder')" />
              <p class="input-hint">{{ t("admin.groups.copyAccounts.hint") }}</p>
            </div>
            <!-- MCP XML 协议注入（仅 antigravity 平台） -->
            <div v-if="createForm.platform === 'antigravity'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.mcpXml.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.mcpXml.tooltip')" width-class="w-72">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <div class="flex items-center gap-3">
                <Toggle v-model="createForm.mcp_xml_inject" />
                <span class="text-sm text-gray-500 dark:text-gray-400">
                  {{
                    createForm.mcp_xml_inject
                      ? t("admin.groups.mcpXml.enabled")
                      : t("admin.groups.mcpXml.disabled")
                  }}
                </span>
              </div>
            </div>
            <!-- Claude Code 客户端限制（仅 anthropic 平台） -->
            <div v-if="createForm.platform === 'anthropic'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.claudeCode.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.claudeCode.tooltip')" width-class="w-72">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <div class="flex items-center gap-3">
                <Toggle v-model="createForm.claude_code_only" :aria-label="t('admin.groups.claudeCode.enabled')" />
                <span class="text-sm text-gray-500 dark:text-gray-400">
                  {{
                    createForm.claude_code_only
                      ? t("admin.groups.claudeCode.enabled")
                      : t("admin.groups.claudeCode.disabled")
                  }}
                </span>
              </div>
              <ClaudeDesktopAccessOption v-model="createForm.allow_claude_desktop" :restricted="createForm.claude_code_only" />
              <IkunBridgeAccessOption v-model="createForm.bridge_required" class="mt-3" />
              <!-- 降级分组选择（仅当启用 claude_code_only 时显示） -->
              <div v-if="createForm.claude_code_only" class="mt-3">
                <label class="input-label">{{
                  t("admin.groups.claudeCode.fallbackGroup")
                }}</label>
                <Select
                  v-model="createForm.fallback_group_id"
                  :options="fallbackGroupOptions"
                  :placeholder="t('admin.groups.claudeCode.noFallback')"
                />
                <p class="input-hint">
                  {{ t("admin.groups.claudeCode.fallbackHint") }}
                </p>
              </div>
            </div>
            <!-- OpenAI Fast 开关（OpenAI 与 Composite 平台） -->
            <div
              v-if="supportsGroupOpenAIFast(createForm.platform)"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("openaiServiceTiers.title") }}
              </h4>
              <div class="flex items-center justify-between gap-4">
                <label class="text-sm text-gray-600 dark:text-gray-400">
                  {{ t("openaiServiceTiers.forcedTier") }}
                </label>
                <OpenAIServiceTierSelect
                  data-testid="create-force-openai-tier"
                  class="w-44"
                  :model-value="createForm.force_openai_ultrafast ? 'ultrafast' : createForm.force_openai_fast ? 'priority' : ''"
                  @update:model-value="value => { createForm.force_openai_fast = value === 'priority'; createForm.force_openai_ultrafast = value === 'ultrafast' }"
                />
              </div>
              <div class="flex items-center justify-between gap-4 mt-4">
                <label class="text-sm text-gray-600 dark:text-gray-400">
                  {{ t("admin.groups.openaiFast.free") }}
                </label>
                <Toggle
                  data-testid="create-free-openai-fast"
                  :aria-label="t('admin.groups.openaiFast.free')"
                  v-model="createForm.free_openai_fast"
                />
              </div>
              <p class="text-xs text-gray-500 dark:text-gray-400 mt-1">
                {{ t("admin.groups.openaiFast.freeHint") }}
              </p>
            </div>
            <!-- Codex Live 开关（OpenAI 与 Composite 平台） -->
            <div
              v-if="supportsLivePlatform(createForm.platform)"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.openaiLive.title") }}
              </h4>
              <div class="flex items-center justify-between">
                <label class="text-sm text-gray-600 dark:text-gray-400">{{
                  t("admin.groups.openaiLive.allow")
                }}</label>
                <Toggle
                  :aria-label="t('admin.groups.openaiLive.allow')"
                  :model-value="createForm.allow_live"
                  @update:model-value="toggleLive('create')"
                />
              </div>
              <p class="text-xs text-gray-500 dark:text-gray-400 mt-1">
                {{ t("admin.groups.openaiLive.hint") }}
              </p>
            </div>
            <!-- OpenAI Messages 调度配置（OpenAI 与 Composite 平台） -->
            <div
              v-if="supportsMessagesDispatchPlatform(createForm.platform)"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.openaiMessages.title") }}
              </h4>

              <!-- 允许 Messages 调度开关 -->
              <div class="flex items-center justify-between">
                <label class="text-sm text-gray-600 dark:text-gray-400">{{
                  t("admin.groups.openaiMessages.allowDispatch")
                }}</label>
                <Toggle v-model="createForm.allow_messages_dispatch" />
              </div>
              <p class="text-xs text-gray-500 dark:text-gray-400 mt-1">
                {{ t("admin.groups.openaiMessages.allowDispatchHint") }}
              </p>

              <div
                v-if="
                  createForm.platform === 'openai' &&
                  createForm.allow_messages_dispatch
                "
                class="mt-3"
              >
                <div
                  class="relative overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm dark:border-dark-600 dark:bg-dark-800"
                >
                  <div
                    class="border-b border-gray-100 bg-gray-50/80 px-4 py-3 dark:border-dark-700 dark:bg-dark-700/50"
                  >
                    <div class="flex items-center gap-2">
                      <div class="h-2 w-2 rounded-full bg-blue-500"></div>
                      <label
                        class="text-sm font-medium text-gray-900 dark:text-white"
                        >{{
                          t("admin.groups.openaiMessages.familyMappingTitle")
                        }}</label
                      >
                    </div>
                    <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                      {{ t("admin.groups.openaiMessages.familyMappingHint") }}
                    </p>
                  </div>
                  <div class="p-4">
                    <div class="grid gap-4 md:grid-cols-3">
                      <div>
                        <label class="input-label">{{
                          t("admin.groups.openaiMessages.opusModel")
                        }}</label>
                        <input
                          v-model="createForm.opus_mapped_model"
                          type="text"
                          :placeholder="
                            t('admin.groups.openaiMessages.opusModelPlaceholder')
                          "
                          class="input"
                        />
                      </div>
                      <div>
                        <label class="input-label">{{
                          t("admin.groups.openaiMessages.sonnetModel")
                        }}</label>
                        <input
                          v-model="createForm.sonnet_mapped_model"
                          type="text"
                          :placeholder="
                            t('admin.groups.openaiMessages.sonnetModelPlaceholder')
                          "
                          class="input"
                        />
                      </div>
                      <div>
                        <label class="input-label">{{
                          t("admin.groups.openaiMessages.haikuModel")
                        }}</label>
                        <input
                          v-model="createForm.haiku_mapped_model"
                          type="text"
                          :placeholder="
                            t('admin.groups.openaiMessages.haikuModelPlaceholder')
                          "
                          class="input"
                        />
                      </div>
                    </div>
                  </div>
                </div>

                <div
                  class="mt-5 relative overflow-hidden rounded-xl border border-primary-200 bg-white shadow-sm dark:border-primary-900/50 dark:bg-dark-800"
                >
                  <div
                    class="border-b border-primary-100 bg-primary-50/80 px-4 py-3 dark:border-primary-900/40 dark:bg-primary-900/20"
                  >
                    <div class="flex items-start justify-between gap-3">
                      <div>
                        <div class="flex items-center gap-2">
                          <div class="h-2 w-2 rounded-full bg-primary-500"></div>
                          <label
                            class="text-sm font-medium text-primary-900 dark:text-primary-100"
                            >{{
                              t("admin.groups.openaiMessages.exactMappingTitle")
                            }}</label
                          >
                        </div>
                        <p
                          class="mt-1 text-xs text-primary-600/90 dark:text-primary-400/90"
                        >
                          {{ t("admin.groups.openaiMessages.exactMappingHint") }}
                        </p>
                      </div>
                    </div>
                  </div>

                  <div class="p-4 bg-gray-50/30 dark:bg-dark-800/30">
                    <div
                      v-if="createForm.exact_model_mappings.length === 0"
                      class="flex items-center justify-between gap-3 rounded-xl border-2 border-dashed border-primary-200 bg-white px-5 py-4 text-sm text-primary-700 transition-colors hover:border-primary-300 dark:border-primary-900/40 dark:bg-dark-800 dark:text-primary-300 dark:hover:border-primary-800"
                    >
                      <span>{{
                        t("admin.groups.openaiMessages.noExactMappings")
                      }}</span>
                      <button
                        type="button"
                        @click="addCreateMessagesDispatchMapping"
                        class="flex items-center gap-1.5 text-sm font-medium text-primary-600 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
                      >
                        <Icon name="plus" size="sm" />
                        {{ t("admin.groups.openaiMessages.addExactMapping") }}
                      </button>
                    </div>

                    <div v-else class="space-y-3">
                      <div
                        v-for="row in createForm.exact_model_mappings"
                        :key="getCreateMessagesDispatchRowKey(row)"
                        class="group relative rounded-xl border border-gray-200 bg-white p-4 shadow-sm transition-all hover:border-primary-300 hover:shadow-md dark:border-dark-600 dark:bg-dark-700 dark:hover:border-primary-700"
                      >
                        <div class="flex items-center gap-4">
                          <div
                            class="grid flex-1 gap-4 md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] md:items-start"
                          >
                            <div>
                              <label class="input-label">{{
                                t("admin.groups.openaiMessages.claudeModel")
                              }}</label>
                              <input
                                v-model="row.claude_model"
                                type="text"
                                :placeholder="
                                  t(
                                    'admin.groups.openaiMessages.claudeModelPlaceholder',
                                  )
                                "
                                class="input bg-gray-50 focus:bg-white dark:bg-dark-800 dark:focus:bg-dark-900"
                              />
                            </div>
                            <div
                              class="hidden md:flex md:justify-center md:pt-7 text-primary-300 dark:text-primary-700"
                            >
                              <Icon
                                name="arrowRight"
                                size="sm"
                                class="transition-transform group-hover:translate-x-1"
                              />
                            </div>
                            <div>
                              <label class="input-label">{{
                                t("admin.groups.openaiMessages.targetModel")
                              }}</label>
                              <input
                                v-model="row.target_model"
                                type="text"
                                :placeholder="
                                  t(
                                    'admin.groups.openaiMessages.targetModelPlaceholder',
                                  )
                                "
                                class="input bg-gray-50 focus:bg-white dark:bg-dark-800 dark:focus:bg-dark-900"
                              />
                            </div>
                          </div>
                          <button
                            type="button"
                            @click="removeCreateMessagesDispatchMapping(row)"
                            class="mt-6 flex h-9 w-9 items-center justify-center rounded-lg text-gray-400 transition-colors hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-900/20 dark:hover:text-red-400"
                            :title="
                              t('admin.groups.openaiMessages.removeExactMapping')
                            "
                          >
                            <Icon name="trash" size="sm" />
                          </button>
                        </div>
                      </div>

                      <button
                        type="button"
                        @click="addCreateMessagesDispatchMapping"
                        class="flex w-full items-center justify-center gap-2 rounded-xl border-2 border-dashed border-gray-300 bg-white py-3 text-sm font-medium text-gray-500 transition-all hover:border-primary-300 hover:bg-primary-50/50 hover:text-primary-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400 dark:hover:border-primary-800 dark:hover:bg-primary-900/20 dark:hover:text-primary-400"
                      >
                        <Icon name="plus" size="sm" />
                        {{ t("admin.groups.openaiMessages.addExactMapping") }}
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>
            <ClaudeWeeklyResetPriorityOption
              v-model="createForm.prefer_soonest_weekly_reset"
              :platform="createForm.platform"
            />
            <!-- 账号过滤控制 (OpenAI/Antigravity/Anthropic/Gemini) -->
            <div
              v-if="
                ['openai', 'antigravity', 'anthropic', 'gemini'].includes(
                  createForm.platform,
                )
              "
              class="group-editor-block space-y-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.accountFilters.title") }}
              </h4>

              <!-- 仅允许 OAuth 账号 -->
              <div class="flex items-center justify-between">
                <div>
                  <label class="text-sm text-gray-600 dark:text-gray-400"
                    >{{ t("admin.groups.accountFilters.oauthOnly") }}</label
                  >
                  <p class="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                    {{
                      createForm.require_oauth_only
                        ? t("admin.groups.accountFilters.oauthOnlyEnabled")
                        : t("admin.groups.accountFilters.disabled")
                    }}
                  </p>
                </div>
                <Toggle v-model="createForm.require_oauth_only" />
              </div>

              <!-- 仅允许已设置隐私的账号 -->
              <div class="flex items-center justify-between">
                <div>
                  <label class="text-sm text-gray-600 dark:text-gray-400"
                    >{{ t("admin.groups.accountFilters.privacySetOnly") }}</label
                  >
                  <p class="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                    {{
                      createForm.require_privacy_set
                        ? t("admin.groups.accountFilters.privacySetOnlyEnabled")
                        : t("admin.groups.accountFilters.disabled")
                    }}
                  </p>
                </div>
                <Toggle v-model="createForm.require_privacy_set" />
              </div>
            </div>
            <!-- 无效请求兜底（仅 anthropic/antigravity 平台，且非订阅分组） -->
            <div
              v-if="
                ['anthropic', 'antigravity'].includes(createForm.platform) &&
                createForm.subscription_type !== 'subscription'
              "
              class="group-editor-block"
            >
              <label class="input-label">{{
                t("admin.groups.invalidRequestFallback.title")
              }}</label>
              <Select
                v-model="createForm.fallback_group_id_on_invalid_request"
                :options="invalidRequestFallbackOptions"
                :placeholder="t('admin.groups.invalidRequestFallback.noFallback')"
              />
              <p class="input-hint">
                {{ t("admin.groups.invalidRequestFallback.hint") }}
              </p>
            </div>
          </section>
        </template>
      </form>
    </GroupEditorDrawer>

    <GroupEditorDrawer :open="showEditModal" mode="edit" :submitting="submitting"
      :confirmation-open="showUnsupportedLiveConfirm" @close="closeEditModal">
      <form
        v-if="editingGroup"
        id="edit-group-form"
        @submit.prevent="handleUpdateGroup"
        class="group-editor-form"
      >
        <GroupEditorNavigation v-if="!authStore.isSimpleMode" form-id="edit-group" />
        <section class="group-editor-section">
          <h4 id="edit-group-general" class="group-editor-heading group-editor-start" tabindex="-1">{{ t("admin.groups.editorSections.general") }}</h4>
          <div class="group-editor-fields" :class="{ 'group-editor-fields--identity': !authStore.isSimpleMode }">
            <div>
              <GroupI18nField
                v-model="editForm.name"
                v-model:i18n="editForm.i18n"
                :label="t('admin.groups.form.name')"
                field="name"
                :aria-label="t('admin.groups.form.name')"
                required
                data-tour="edit-group-form-name"
              />
            </div>
            <div>
              <label for="edit-group-platform" class="input-label">{{
                t("admin.groups.form.platform")
              }}</label>
              <Select id="edit-group-platform" v-model="editForm.platform"
                :options="platformOptions"
                :disabled="true"
                data-tour="group-form-platform"
              >
                <template #selected>
                  <span class="group-platform"><PlatformBrandIcon :platform="editForm.platform" :size="17" />{{ formatGroupPlatform(editForm.platform) }}</span>
                </template>
              </Select>
            </div>
            <div v-if="!authStore.isSimpleMode">
              <label for="edit-group-status" class="input-label">{{ t("admin.groups.form.status") }}</label>
              <Select id="edit-group-status" v-model="editForm.status" :options="editStatusOptions" />
            </div>
          </div>
          <div>
            <GroupI18nField
              v-model="editForm.description"
              v-model:i18n="editForm.i18n"
              :label="t('admin.groups.form.description')"
              field="description"
              :aria-label="t('admin.groups.form.description')"
              multiline
              rows="2"
            />
          </div>
        </section>
        <template v-if="!authStore.isSimpleMode">
          <section class="group-editor-section">
            <h4 id="edit-group-billing" class="group-editor-heading" tabindex="-1">{{ t("admin.groups.editorSections.billing") }}</h4>
            <div class="group-editor-fields">
              <div>
                <label for="edit-group-rate-multiplier" class="input-label">{{
                  t("admin.groups.form.rateMultiplier")
                }}</label>
                <input id="edit-group-rate-multiplier" v-model.number="editForm.rate_multiplier"
                  type="number"
                  step="0.001"
                  min="0.001"
                  required
                  class="input"
                  data-tour="group-form-multiplier"
                />
              </div>
              <!-- 计费类型与额度 -->
              <div class="group-billing-settings">
                <div>
                  <label for="edit-group-subscription-type" class="input-label">{{
                    t("admin.groups.subscription.type")
                  }}</label>
                  <Select id="edit-group-subscription-type" v-model="editForm.subscription_type"
                    :options="subscriptionTypeOptions"
                    :disabled="true"
                  />
                  <p class="input-hint">
                    {{ t("admin.groups.subscription.typeNotEditable") }}
                  </p>
                </div>

                <!-- 订阅分组额度 -->
                <div
                  v-if="editForm.subscription_type === 'subscription'"
                  class="group-editor-limits"
                >
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.subscription.dailyLimit")
                    }}</label>
                    <input
                      v-model.number="editForm.daily_limit_usd"
                      type="number"
                      step="0.01"
                      min="0"
                      class="input"
                      :placeholder="t('admin.groups.subscription.noLimit')"
                    />
                  </div>
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.subscription.weeklyLimit")
                    }}</label>
                    <input
                      v-model.number="editForm.weekly_limit_usd"
                      type="number"
                      step="0.01"
                      min="0"
                      class="input"
                      :placeholder="t('admin.groups.subscription.noLimit')"
                    />
                  </div>
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.subscription.monthlyLimit")
                    }}</label>
                    <input
                      v-model.number="editForm.monthly_limit_usd"
                      type="number"
                      step="0.01"
                      min="0"
                      class="input"
                      :placeholder="t('admin.groups.subscription.noLimit')"
                    />
                  </div>
                </div>
              </div>
            </div>
            <!-- 图片生成计费配置 -->
            <div
              v-if="supportsImagePricingPlatform(editForm.platform)"
              class="group-editor-block"
            >
              <label
                class="block mb-2 font-medium text-gray-700 dark:text-gray-300"
              >
                {{ t(imagePricingI18nKey(editForm.platform, "title")) }}
              </label>
              <p class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t(imagePricingI18nKey(editForm.platform, "description")) }}
              </p>
              <div class="mb-4 grid grid-cols-1 gap-3 md:grid-cols-2">
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="editForm.allow_image_generation"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t(imagePricingI18nKey(editForm.platform, "allowImageGeneration")) }}
                </label>
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="editForm.image_rate_independent"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t(imagePricingI18nKey(editForm.platform, "independentMultiplier")) }}
                </label>
                <label
                  v-if="
                    editForm.allow_image_generation &&
                    (editForm.platform === 'composite' || editForm.platform === 'openai')
                  "
                  class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300"
                >
                  <input
                    v-model="editForm.image_count_billing"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t("admin.groups.imagePricing.perImageBilling") }}
                </label>
              </div>
              <div
                v-if="editForm.image_rate_independent"
                class="mb-4"
              >
                <label class="input-label">{{
                  t(imagePricingI18nKey(editForm.platform, "imageMultiplier"))
                }}</label>
                <input
                  v-model.number="editForm.image_rate_multiplier"
                  type="number"
                  step="0.0001"
                  min="0"
                  class="input"
                  placeholder="1"
                />
              </div>
              <div class="grid grid-cols-3 gap-3">
                <div>
                  <label class="input-label">1K ($)</label>
                  <input
                    v-model.number="editForm.image_price_1k"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getImagePricePlaceholder(editForm.platform, 'image_price_1k')"
                  />
                </div>
                <div>
                  <label class="input-label">2K ($)</label>
                  <input
                    v-model.number="editForm.image_price_2k"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getImagePricePlaceholder(editForm.platform, 'image_price_2k')"
                  />
                </div>
                <div>
                  <label class="input-label">4K ($)</label>
                  <input
                    v-model.number="editForm.image_price_4k"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getImagePricePlaceholder(editForm.platform, 'image_price_4k')"
                  />
                </div>
              </div>
              <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">
                {{ t(imagePricingI18nKey(editForm.platform, "modeHint")) }}
              </p>
              <div class="mt-2 rounded-lg bg-gray-50 p-3 text-xs text-gray-700 dark:bg-gray-800 dark:text-gray-300">
                <div class="mb-1 font-medium">
                  {{ t(imagePricingI18nKey(editForm.platform, "finalPricePreview")) }}
                </div>
                <div class="grid grid-cols-3 gap-2">
                  <div
                    v-for="item in editImageFinalPricePreview"
                    :key="item.label"
                  >
                    {{ item.label }}: {{ item.value }}
                  </div>
                </div>
              </div>
              <div v-if="editForm.platform === 'gemini' && editForm.allow_image_generation" class="mt-4 border-t border-dashed border-gray-200 pt-4 dark:border-dark-700">
                <label
                  class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300"
                >
                  <input
                    v-model="editForm.allow_batch_image_generation"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t("admin.groups.imagePricing.allowBatchImageGeneration") }}
                </label>
                <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">
                  {{ t("admin.groups.imagePricing.batchSectionHint") }}
                </p>
                <div
                  v-if="editForm.allow_batch_image_generation"
                  class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2"
                >
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.imagePricing.batchDiscountMultiplier")
                    }}</label>
                    <input
                      v-model.number="editForm.batch_image_discount_multiplier"
                      type="number"
                      step="0.0001"
                      min="0"
                      class="input"
                      placeholder="0.5"
                    />
                  </div>
                  <div>
                    <label class="input-label">{{
                      t("admin.groups.imagePricing.batchHoldMultiplier")
                    }}</label>
                    <input
                      v-model.number="editForm.batch_image_hold_multiplier"
                      type="number"
                      step="0.0001"
                      min="0"
                      class="input"
                      placeholder="0.6"
                    />
                  </div>
                </div>
              </div>
              <p
                v-else-if="editForm.platform !== 'gemini'"
                class="mt-4 border-t border-dashed border-gray-200 pt-4 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400"
              >
                {{ t("admin.groups.imagePricing.batchGeminiOnlyHint") }}
              </p>
            </div>
            <!-- 视频生成计费配置（仅 Grok 平台） -->
            <div
              v-if="supportsVideoPricingPlatform(editForm.platform)"
              class="group-editor-block"
            >
              <label
                class="block mb-2 font-medium text-gray-700 dark:text-gray-300"
              >
                {{ t(videoPricingI18nKey("title")) }}
              </label>
              <p class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t(videoPricingI18nKey("description")) }}
              </p>
              <div class="mb-4">
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="editForm.video_rate_independent"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  {{ t(videoPricingI18nKey("independentMultiplier")) }}
                </label>
              </div>
              <div
                v-if="editForm.video_rate_independent"
                class="mb-4"
              >
                <label class="input-label">{{
                  t(videoPricingI18nKey("videoMultiplier"))
                }}</label>
                <input
                  v-model.number="editForm.video_rate_multiplier"
                  type="number"
                  step="0.0001"
                  min="0"
                  class="input"
                  placeholder="1"
                />
              </div>
              <div class="grid grid-cols-3 gap-3">
                <div>
                  <label class="input-label">480p ($/s)</label>
                  <input
                    v-model.number="editForm.video_price_480p"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getVideoPricePlaceholder(editForm.platform, 'video_price_480p')"
                  />
                </div>
                <div>
                  <label class="input-label">720p ($/s)</label>
                  <input
                    v-model.number="editForm.video_price_720p"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getVideoPricePlaceholder(editForm.platform, 'video_price_720p')"
                  />
                </div>
                <div>
                  <label class="input-label">1080p ($/s)</label>
                  <input
                    v-model.number="editForm.video_price_1080p"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    :placeholder="getVideoPricePlaceholder(editForm.platform, 'video_price_1080p')"
                  />
                </div>
              </div>
              <div
                class="mt-4 border-t border-dashed border-gray-200 pt-4 dark:border-dark-700"
                data-testid="edit-grok-video-model-prices"
              >
                <p class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.videoPricing.modelOverridesTitle") }}
                </p>
                <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                  {{ t("admin.groups.videoPricing.modelOverridesDescription") }}
                </p>
                <div class="mt-3 space-y-3">
                  <div
                    v-for="family in videoModelPriceFamilyRows(editForm.video_model_prices)"
                    :key="family.key"
                    class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_repeat(3,minmax(0,7rem))] sm:items-end"
                  >
                    <div class="min-w-0 pb-1 font-mono text-xs text-gray-700 dark:text-gray-300">
                      {{ family.label }}
                    </div>
                    <label
                      v-for="resolution in grokVideoPriceResolutions"
                      :key="resolution.key"
                      class="block"
                    >
                      <span class="mb-1 block text-xs text-gray-500 dark:text-gray-400">
                        {{ resolution.label }} ($/s)
                      </span>
                      <input
                        v-model.number="editForm.video_model_prices[family.key][resolution.key]"
                        type="number"
                        step="0.001"
                        min="0"
                        class="input"
                        :data-testid="`edit-grok-video-price-${family.key}-${resolution.key}`"
                      />
                    </label>
                  </div>
                </div>
              </div>
              <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">
                {{ t(videoPricingI18nKey("modeHint")) }}
              </p>
              <div class="mt-2 rounded-lg bg-gray-50 p-3 text-xs text-gray-700 dark:bg-gray-800 dark:text-gray-300">
                <div class="mb-1 font-medium">
                  {{ t(videoPricingI18nKey("finalPricePreview")) }}
                </div>
                <div class="grid grid-cols-3 gap-2">
                  <div
                    v-for="item in editVideoFinalPricePreview"
                    :key="item.label"
                  >
                    {{ item.label }}: {{ item.value }}
                  </div>
                </div>
              </div>
            </div>
            <!-- 高峰时段倍率配置（仅订阅类型分组） -->
            <div v-if="editForm.subscription_type === 'subscription'" class="group-editor-block">
              <div class="mb-4 grid grid-cols-1 gap-3 md:grid-cols-2">
                <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                  <input
                    v-model="editForm.peak_rate_enabled"
                    type="checkbox"
                    class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                  />
                  <span>{{ t("admin.groups.peakRate.enable") }}</span>
                </label>
              </div>
              <div
                v-if="editForm.peak_rate_enabled"
                class="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-3"
              >
                <div>
                  <label class="input-label">{{ t("admin.groups.peakRate.peakStart") }}</label>
                  <input
                    v-model="editForm.peak_start"
                    type="time"
                    class="input"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.peakRate.peakEnd") }}</label>
                  <input
                    v-model="editForm.peak_end"
                    type="time"
                    class="input"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.peakRate.peakMultiplier") }}</label>
                  <input
                    v-model.number="editForm.peak_rate_multiplier"
                    type="number"
                    step="0.001"
                    min="0"
                    class="input"
                    placeholder="1"
                    :title="t('admin.groups.peakRate.multiplierHint')"
                  />
                </div>
              </div>
            </div>
            <!-- 分组利润控制（五个平台 token 请求） -->
            <div v-if="isProfitControlPlatform(editForm.platform)" class="group-editor-block">
              <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                <input
                  v-model="editForm.profit_control_enabled"
                  type="checkbox"
                  class="rounded border-gray-300 text-blue-600 focus:ring-blue-500"
                />
                <span>{{ t("admin.groups.profitControl.enable") }}</span>
              </label>
              <p class="mb-3 mt-1.5 text-xs text-gray-500 dark:text-gray-400">
                {{
                  editForm.profit_control_enabled
                    ? t("admin.groups.profitControl.enabledHint")
                    : t("admin.groups.profitControl.disabledHint")
                }}
              </p>
              <div
                v-if="editForm.profit_control_enabled"
                class="mb-3 grid grid-cols-1 gap-3 sm:grid-cols-2"
              >
                <div>
                  <label class="input-label">{{ t("admin.groups.profitControl.minMargin") }}</label>
                  <input
                    v-model.number="editForm.profit_min_margin_percent"
                    type="number"
                    step="0.1"
                    min="0"
                    max="99.99"
                    class="input"
                    placeholder="0"
                    :title="t('admin.groups.profitControl.minMarginHint')"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.profitControl.safetyBuffer") }}</label>
                  <input
                    v-model.number="editForm.profit_safety_buffer_percent"
                    type="number"
                    step="0.1"
                    min="0"
                    max="99.99"
                    class="input"
                    placeholder="0"
                    :title="t('admin.groups.profitControl.safetyBufferHint')"
                  />
                </div>
              </div>
            </div>
            <!-- Codex 网页搜索按次计费（仅 openai 平台） -->
            <div
              v-if="editForm.platform === 'openai'"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.webSearchPricing.title") }}
              </h4>
              <div>
                <label class="input-label">{{
                  t("admin.groups.webSearchPricing.pricePerCall")
                }}</label>
                <input
                  v-model.number="editForm.web_search_price_per_call"
                  type="number"
                  step="0.001"
                  min="0"
                  placeholder="0.01"
                  class="input"
                />
                <p class="input-hint">
                  {{ t("admin.groups.webSearchPricing.pricePerCallHint") }}
                </p>
                <div
                  class="mt-2 rounded-lg bg-gray-50 p-3 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300"
                >
                  {{
                    t("admin.groups.webSearchPricing.finalPricePreview", {
                      price: editWebSearchFinalPricePreview,
                    })
                  }}
                </div>
              </div>
            </div>
            <div class="group-editor-block">
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="min-w-0 flex-1">
                  <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t("admin.groups.modelPricing.title") }}</h4>
                  <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t("admin.groups.modelPricing.description") }}</p>
                </div>
                <button type="button" class="btn btn-secondary shrink-0 whitespace-nowrap" @click="addGroupPricing(editForm.model_pricing)">
                  <Icon name="plus" size="sm" class="mr-1" />{{ t("admin.groups.modelPricing.add") }}
                </button>
              </div>
              <label class="mt-3 flex items-start gap-2">
                <input v-model="editForm.long_context_pricing_enabled" type="checkbox" class="mt-0.5" />
                <span><span class="block text-sm text-gray-700 dark:text-gray-300">{{ t("admin.groups.modelPricing.longContext") }}</span><span class="block text-xs text-gray-500">{{ t("admin.groups.modelPricing.longContextHint") }}</span></span>
              </label>
              <div class="mt-3 space-y-2">
                <PricingEntryCard v-for="(entry, index) in editForm.model_pricing" :key="index" :entry="entry" :platform="editForm.platform" hide-token-intervals @update="editForm.model_pricing[index] = $event" @remove="editForm.model_pricing.splice(index, 1)" />
              </div>
            </div>
            <!-- Grok Voice 显式定价（仅 grok 平台） -->
            <div
              v-if="editForm.platform === 'grok'"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                {{ t("admin.groups.explicitPricing.title") }}
              </h4>
              <p class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t("admin.groups.explicitPricing.description") }}
              </p>
              <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
                <div>
                  <label class="input-label">{{ t("admin.groups.explicitPricing.searchPricePer1k") }}</label>
                  <input
                    v-model.number="editForm.search_price_per_1k"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.explicitPricing.pricePlaceholder')"
                    data-testid="edit-search-price"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.voicePricing.audioRealtimePerMin") }}</label>
                  <input
                    v-model.number="editForm.audio_realtime_price_per_min"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.voicePricing.pricePlaceholder')"
                    data-testid="edit-audio-realtime-price"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.voicePricing.audioTtsPerMillionChars") }}</label>
                  <input
                    v-model.number="editForm.audio_tts_price_per_million_chars"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.voicePricing.pricePlaceholder')"
                    data-testid="edit-audio-tts-price"
                  />
                </div>
                <div>
                  <label class="input-label">{{ t("admin.groups.voicePricing.audioSttPerHour") }}</label>
                  <input
                    v-model.number="editForm.audio_stt_price_per_hour"
                    type="number"
                    step="0.000001"
                    min="0"
                    class="input"
                    :placeholder="t('admin.groups.voicePricing.pricePlaceholder')"
                    data-testid="edit-audio-stt-price"
                  />
                </div>
              </div>
            </div>
          </section>
          <section class="group-editor-section">
            <h4 id="edit-group-models" class="group-editor-heading" tabindex="-1">{{ t("admin.groups.editorSections.models") }}</h4>
            <div class="group-editor-block">
              <div class="mb-3 flex items-center justify-between gap-3">
                <div>
                  <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                    {{ t("admin.groups.modelAllowlist.title") }}
                  </label>
                  <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                    {{ t("admin.groups.modelAllowlist.hint") }}
                  </p>
                </div>
                <Toggle v-model="editModelAllowlistState.enabled" :aria-label="t('admin.groups.modelAllowlist.title')" />
              </div>
              <div
                v-if="editModelAllowlistState.enabled"
                class="overflow-hidden rounded-lg border border-gray-200 bg-gray-50/50 dark:border-dark-600 dark:bg-dark-800/40"
              >
                <div
                  v-if="!editModelAllowlistLoading && editModelAllowlistState.items.length > 0"
                  class="flex items-center justify-between gap-2 border-b border-gray-200 bg-gray-50 px-3 py-2 text-xs dark:border-dark-600 dark:bg-dark-800"
                >
                  <span class="text-gray-500 dark:text-gray-400">
                    {{
                      t("admin.groups.modelAllowlist.selectedSummary", {
                        selected: editModelAllowlistSelectedCount,
                        total: editModelAllowlistState.items.length,
                      })
                    }}
                  </span>
                  <div class="flex items-center gap-1.5">
                    <button
                      type="button"
                      class="rounded px-2 py-1 font-medium text-primary-600 transition-colors hover:bg-primary-50 dark:text-primary-400 dark:hover:bg-primary-900/20"
                      @click="selectAllModelAllowlistItems(editModelAllowlistState)"
                    >
                      {{ t("admin.groups.modelAllowlist.selectAll") }}
                    </button>
                    <button
                      type="button"
                      class="rounded px-2 py-1 font-medium text-gray-600 transition-colors hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
                      @click="invertModelAllowlistSelection(editModelAllowlistState)"
                    >
                      {{ t("admin.groups.modelAllowlist.invertSelection") }}
                    </button>
                  </div>
                </div>
                <div
                  class="max-h-64 space-y-2 overflow-y-auto p-2"
                >
                  <p v-if="editModelAllowlistLoading" class="text-xs text-gray-500 dark:text-gray-400">
                    {{ t("admin.groups.modelAllowlist.loading") }}
                  </p>
                  <p
                    v-else-if="editModelAllowlistState.items.length === 0"
                    class="text-xs text-gray-500 dark:text-gray-400"
                  >
                    {{ t("admin.groups.modelAllowlist.empty") }}
                  </p>
                  <div
                    v-for="(item, index) in editModelAllowlistState.items"
                    :key="item.id"
                    class="flex items-center gap-2 rounded border border-gray-200 bg-white px-3 py-2 dark:border-dark-600 dark:bg-dark-800"
                  >
                    <input
                      v-model="item.selected"
                      type="checkbox"
                      class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                    />
                    <span class="min-w-0 flex-1 break-all text-sm text-gray-700 dark:text-gray-300">
                      {{ item.id }}
                      <span
                        v-if="item.id.includes('*')"
                        class="ml-1 rounded bg-primary-50 px-1.5 py-0.5 text-[10px] font-medium text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
                      >
                        {{ t("admin.groups.modelAllowlist.wildcardTag") }}
                      </span>
                    </span>
                    <button
                      type="button"
                      :disabled="index === 0"
                      class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 disabled:opacity-40 dark:hover:bg-dark-600 dark:hover:text-gray-200"
                      @click="moveEditModelAllowlistItem(index, index - 1)"
                    >
                      <Icon name="arrowUp" size="sm" />
                    </button>
                    <button
                      type="button"
                      :disabled="index === editModelAllowlistState.items.length - 1"
                      class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 disabled:opacity-40 dark:hover:bg-dark-600 dark:hover:text-gray-200"
                      @click="moveEditModelAllowlistItem(index, index + 1)"
                    >
                      <Icon name="arrowDown" size="sm" />
                    </button>
                  </div>
                </div>
                <div class="border-t border-gray-200 px-3 py-2 dark:border-dark-600">
                  <div class="flex items-center gap-2">
                    <input
                      v-model="editAllowlistCustomEntry"
                      type="text"
                      :placeholder="t('admin.groups.modelAllowlist.customPlaceholder')"
                      class="min-w-0 flex-1 rounded border border-gray-300 bg-white px-2 py-1.5 text-sm text-gray-700 focus:border-primary-500 focus:outline-none dark:border-dark-500 dark:bg-dark-700 dark:text-gray-200"
                      @keydown.enter.prevent="submitEditAllowlistCustomEntry"
                    />
                    <button
                      type="button"
                      class="rounded bg-primary-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-primary-700"
                      @click="submitEditAllowlistCustomEntry"
                    >
                      {{ t("admin.groups.modelAllowlist.addCustom") }}
                    </button>
                  </div>
                  <p
                    v-if="editAllowlistCustomErrorKey"
                    class="mt-1 text-xs text-red-500"
                  >
                    {{ t(editAllowlistCustomErrorKey) }}
                  </p>
                </div>
              </div>
            </div>
            <ReasoningEffortPolicyFields
              v-if="supportsReasoningEffortPolicyPlatform(editForm.platform)"
              ref="editReasoningEffortPolicyRef"
              id-prefix="edit-group-reasoning"
              :platform="editForm.platform"
              v-model:max-effort="editForm.max_reasoning_effort"
              v-model:over-limit="editForm.max_reasoning_effort_over_limit"
              v-model:mappings="editForm.reasoning_effort_mappings"
            />
            <!-- 支持的模型系列（仅 antigravity 平台） -->
            <div v-if="editForm.platform === 'antigravity'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.supportedScopes.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.supportedScopes.tooltip')" width-class="w-72">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <div class="space-y-2">
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    :checked="editForm.supported_model_scopes.includes('claude')"
                    @change="toggleEditScope('claude')"
                    class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
                  />
                  <span class="text-sm text-gray-700 dark:text-gray-300">{{
                    t("admin.groups.supportedScopes.claude")
                  }}</span>
                </label>
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    :checked="
                      editForm.supported_model_scopes.includes('gemini_text')
                    "
                    @change="toggleEditScope('gemini_text')"
                    class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
                  />
                  <span class="text-sm text-gray-700 dark:text-gray-300">{{
                    t("admin.groups.supportedScopes.geminiText")
                  }}</span>
                </label>
                <label class="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    :checked="
                      editForm.supported_model_scopes.includes('gemini_image')
                    "
                    @change="toggleEditScope('gemini_image')"
                    class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
                  />
                  <span class="text-sm text-gray-700 dark:text-gray-300">{{
                    t("admin.groups.supportedScopes.geminiImage")
                  }}</span>
                </label>
              </div>
              <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">
                {{ t("admin.groups.supportedScopes.hint") }}
              </p>
            </div>
            <!-- 固定账号获取 Codex Model Manifest（仅 openai 平台，仅编辑对话框） -->
            <CodexManifestAccountsField
              v-if="editForm.platform === 'openai' && editingGroup"
              ref="editCodexManifestRef"
              :group-id="editingGroup.id"
              :model-value="editCodexManifestConfig"
              @update:model-value="Object.assign(editCodexManifestConfig, $event)"
              :account-names="editCodexManifestAccountNames"
            />
            <!-- 模型路由配置（仅 anthropic 平台） -->
            <div v-if="editForm.platform === 'anthropic'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.modelRouting.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.modelRouting.tooltip')" width-class="w-80">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <!-- 启用开关 -->
              <div class="flex items-center gap-3 mb-3">
                <Toggle v-model="editForm.model_routing_enabled" />
                <span class="text-sm text-gray-500 dark:text-gray-400">
                  {{
                    editForm.model_routing_enabled
                      ? t("admin.groups.modelRouting.enabled")
                      : t("admin.groups.modelRouting.disabled")
                  }}
                </span>
              </div>
              <p
                v-if="!editForm.model_routing_enabled"
                class="text-xs text-gray-500 dark:text-gray-400 mb-3"
              >
                {{ t("admin.groups.modelRouting.disabledHint") }}
              </p>
              <p v-else class="text-xs text-gray-500 dark:text-gray-400 mb-3">
                {{ t("admin.groups.modelRouting.noRulesHint") }}
              </p>
              <!-- 路由规则列表（仅在启用时显示） -->
              <div v-if="editForm.model_routing_enabled" class="space-y-3">
                <div
                  v-for="rule in editModelRoutingRules"
                  :key="getEditRuleRenderKey(rule)"
                  class="rounded-lg border border-gray-200 p-3 dark:border-dark-600"
                >
                  <div class="flex items-start gap-3">
                    <div class="flex-1 space-y-2">
                      <div>
                        <label class="input-label text-xs">{{
                          t("admin.groups.modelRouting.modelPattern")
                        }}</label>
                        <input
                          v-model="rule.pattern"
                          type="text"
                          class="input text-sm"
                          :placeholder="
                            t('admin.groups.modelRouting.modelPatternPlaceholder')
                          "
                        />
                      </div>
                      <div>
                        <label class="input-label text-xs">{{
                          t("admin.groups.modelRouting.accounts")
                        }}</label>
                        <!-- 已选账号标签 -->
                        <div
                          v-if="rule.accounts.length > 0"
                          class="flex flex-wrap gap-1.5 mb-2"
                        >
                          <span
                            v-for="account in rule.accounts"
                            :key="account.id"
                            class="inline-flex items-center gap-1 rounded-full bg-primary-100 px-2.5 py-1 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
                          >
                            {{ account.name }}
                            <button
                              type="button"
                              @click="removeSelectedAccount(rule, account.id, true)"
                              class="ml-0.5 text-primary-500 hover:text-primary-700 dark:hover:text-primary-200"
                            >
                              <Icon name="x" size="xs" />
                            </button>
                          </span>
                        </div>
                        <!-- 账号搜索输入框 -->
                        <div class="relative account-search-container">
                          <input
                            v-model="
                              accountSearchKeyword[getEditRuleSearchKey(rule)]
                            "
                            type="text"
                            class="input text-sm"
                            :placeholder="
                              t(
                                'admin.groups.modelRouting.searchAccountPlaceholder',
                              )
                            "
                            @input="searchAccountsByRule(rule, true)"
                            @focus="onAccountSearchFocus(rule, true)"
                          />
                          <!-- 搜索结果下拉框 -->
                          <div
                            v-if="
                              showAccountDropdown[getEditRuleSearchKey(rule)] &&
                              accountSearchResults[getEditRuleSearchKey(rule)]
                                ?.length > 0
                            "
                            class="absolute z-50 mt-1 max-h-48 w-full overflow-auto rounded-lg border bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800"
                          >
                            <button
                              v-for="account in accountSearchResults[
                                getEditRuleSearchKey(rule)
                              ]"
                              :key="account.id"
                              type="button"
                              @click="selectAccount(rule, account, true)"
                              class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-700"
                              :class="{
                                'opacity-50': rule.accounts.some(
                                  (a) => a.id === account.id,
                                ),
                              }"
                              :disabled="
                                rule.accounts.some((a) => a.id === account.id)
                              "
                            >
                              <span>{{ account.name }}</span>
                              <span class="ml-2 text-xs text-gray-400"
                                >#{{ account.id }}</span
                              >
                            </button>
                          </div>
                        </div>
                        <p class="text-xs text-gray-400 mt-1">
                          {{ t("admin.groups.modelRouting.accountsHint") }}
                        </p>
                      </div>
                    </div>
                    <button
                      type="button"
                      @click="removeEditRoutingRule(rule)"
                      class="mt-5 p-1.5 text-gray-400 hover:text-red-500 transition-colors"
                      :title="t('admin.groups.modelRouting.removeRule')"
                    >
                      <Icon name="trash" size="sm" />
                    </button>
                  </div>
                </div>
              </div>
              <!-- 添加规则按钮（仅在启用时显示） -->
              <button
                v-if="editForm.model_routing_enabled"
                type="button"
                @click="addEditRoutingRule"
                class="mt-3 flex items-center gap-1.5 text-sm text-primary-600 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
              >
                <Icon name="plus" size="sm" />
                {{ t("admin.groups.modelRouting.addRule") }}
              </button>
            </div>
          </section>
          <section class="group-editor-section">
            <h4 id="edit-group-access" class="group-editor-heading" tabindex="-1">{{ t("admin.groups.editorSections.access") }}</h4>
            <div class="group-editor-fields">
              <div v-if="editForm.subscription_type !== 'subscription'">
                <div class="mb-1.5 flex items-center gap-1">
                  <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                    {{ t("admin.groups.form.exclusive") }}
                  </label>
                  <HelpTooltip width-class="w-72">
                    <template #trigger>
                      <Icon
                        name="questionCircle"
                        size="sm"
                        :stroke-width="2"
                        class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                      />
                    </template>
                    <p class="mb-2 text-xs font-medium">
                      {{ t("admin.groups.exclusiveTooltip.title") }}
                    </p>
                    <p class="mb-2 text-xs leading-relaxed text-gray-300">
                      {{ t("admin.groups.exclusiveTooltip.description") }}
                    </p>
                    <div class="rounded bg-gray-800 p-2 dark:bg-gray-700">
                      <p class="text-xs leading-relaxed text-gray-300">
                        <span
                          class="inline-flex items-center gap-1 text-primary-400"
                          ><Icon name="lightbulb" size="xs" />
                          {{ t("admin.groups.exclusiveTooltip.example") }}</span
                        >
                        {{ t("admin.groups.exclusiveTooltip.exampleContent") }}
                      </p>
                    </div>
                  </HelpTooltip>
                </div>
                <div class="flex items-center gap-3">
                  <Toggle v-model="editForm.is_exclusive" :aria-label="t('admin.groups.form.exclusive')" />
                  <span class="text-sm text-gray-500 dark:text-gray-400">
                    {{
                      editForm.is_exclusive
                        ? t("admin.groups.exclusive")
                        : t("admin.groups.public")
                    }}
                  </span>
                </div>
              </div>
              <div>
                <label for="edit-group-rpm-limit" class="input-label">{{ t("admin.groups.form.rpmLimit") }}</label>
                <input id="edit-group-rpm-limit" v-model.number="editForm.rpm_limit"
                  type="number"
                  min="0"
                  step="1"
                  class="input"
                  :placeholder="t('admin.groups.form.rpmLimitPlaceholder')"
                />
                <p class="input-hint">{{ t("admin.groups.form.rpmLimitHint") }}</p>
              </div>
            </div>
            <p v-if="groupOptionsLoading" class="group-editor-loading" role="status">{{ t("common.loading") }}</p>
            <!-- 从分组复制账号（编辑时） -->
            <div v-if="copyAccountsGroupOptionsForEdit.length" class="group-copy-accounts">
              <label for="edit-group-copy-accounts" class="input-label">{{ t("admin.groups.copyAccounts.title") }}</label>
              <AntSelect id="edit-group-copy-accounts" v-model:value="editForm.copy_accounts_from_group_ids"
                mode="multiple" show-search allow-clear option-filter-prop="label" :options="copyAccountsGroupOptionsForEdit"
                :placeholder="t('admin.groups.copyAccounts.selectPlaceholder')" />
              <p class="input-hint" :class="{ 'group-copy-warning': editForm.copy_accounts_from_group_ids.length }">
                {{ t("admin.groups.copyAccounts.hintEdit") }}
              </p>
            </div>
            <!-- MCP XML 协议注入（仅 antigravity 平台） -->
            <div v-if="editForm.platform === 'antigravity'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.mcpXml.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.mcpXml.tooltip')" width-class="w-72">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <div class="flex items-center gap-3">
                <Toggle v-model="editForm.mcp_xml_inject" />
                <span class="text-sm text-gray-500 dark:text-gray-400">
                  {{
                    editForm.mcp_xml_inject
                      ? t("admin.groups.mcpXml.enabled")
                      : t("admin.groups.mcpXml.disabled")
                  }}
                </span>
              </div>
            </div>
            <!-- Claude Code 客户端限制（仅 anthropic 平台） -->
            <div v-if="editForm.platform === 'anthropic'" class="group-editor-block">
              <div class="mb-1.5 flex items-center gap-1">
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t("admin.groups.claudeCode.title") }}
                </label>
                <HelpTooltip :content="t('admin.groups.claudeCode.tooltip')" width-class="w-72">
                  <template #trigger>
                    <Icon
                      name="questionCircle"
                      size="sm"
                      :stroke-width="2"
                      class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
                    />
                  </template>
                </HelpTooltip>
              </div>
              <div class="flex items-center gap-3">
                <Toggle v-model="editForm.claude_code_only" :aria-label="t('admin.groups.claudeCode.enabled')" />
                <span class="text-sm text-gray-500 dark:text-gray-400">
                  {{
                    editForm.claude_code_only
                      ? t("admin.groups.claudeCode.enabled")
                      : t("admin.groups.claudeCode.disabled")
                  }}
                </span>
              </div>
              <ClaudeDesktopAccessOption v-model="editForm.allow_claude_desktop" :restricted="editForm.claude_code_only" />
              <IkunBridgeAccessOption v-model="editForm.bridge_required" class="mt-3" />
              <!-- 降级分组选择（仅当启用 claude_code_only 时显示） -->
              <div v-if="editForm.claude_code_only" class="mt-3">
                <label class="input-label">{{
                  t("admin.groups.claudeCode.fallbackGroup")
                }}</label>
                <Select
                  v-model="editForm.fallback_group_id"
                  :options="fallbackGroupOptionsForEdit"
                  :placeholder="t('admin.groups.claudeCode.noFallback')"
                />
                <p class="input-hint">
                  {{ t("admin.groups.claudeCode.fallbackHint") }}
                </p>
              </div>
            </div>
            <!-- OpenAI Fast 开关（OpenAI 与 Composite 平台） -->
            <div
              v-if="supportsGroupOpenAIFast(editForm.platform)"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("openaiServiceTiers.title") }}
              </h4>
              <div class="flex items-center justify-between gap-4">
                <label class="text-sm text-gray-600 dark:text-gray-400">
                  {{ t("openaiServiceTiers.forcedTier") }}
                </label>
                <OpenAIServiceTierSelect
                  data-testid="edit-force-openai-tier"
                  class="w-44"
                  :model-value="editForm.force_openai_ultrafast ? 'ultrafast' : editForm.force_openai_fast ? 'priority' : ''"
                  @update:model-value="value => { editForm.force_openai_fast = value === 'priority'; editForm.force_openai_ultrafast = value === 'ultrafast' }"
                />
              </div>
              <div class="flex items-center justify-between gap-4 mt-4">
                <label class="text-sm text-gray-600 dark:text-gray-400">
                  {{ t("admin.groups.openaiFast.free") }}
                </label>
                <Toggle
                  data-testid="edit-free-openai-fast"
                  :aria-label="t('admin.groups.openaiFast.free')"
                  v-model="editForm.free_openai_fast"
                />
              </div>
              <p class="text-xs text-gray-500 dark:text-gray-400 mt-1">
                {{ t("admin.groups.openaiFast.freeHint") }}
              </p>
            </div>
            <!-- Codex Live 开关（OpenAI 与 Composite 平台） -->
            <div
              v-if="supportsLivePlatform(editForm.platform)"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.openaiLive.title") }}
              </h4>
              <div class="flex items-center justify-between">
                <label class="text-sm text-gray-600 dark:text-gray-400">{{
                  t("admin.groups.openaiLive.allow")
                }}</label>
                <Toggle
                  :aria-label="t('admin.groups.openaiLive.allow')"
                  :model-value="editForm.allow_live"
                  @update:model-value="toggleLive('edit')"
                />
              </div>
              <p class="text-xs text-gray-500 dark:text-gray-400 mt-1">
                {{ t("admin.groups.openaiLive.hint") }}
              </p>
            </div>
            <!-- OpenAI Messages 调度配置（OpenAI 与 Composite 平台） -->
            <div
              v-if="supportsMessagesDispatchPlatform(editForm.platform)"
              class="border-t border-gray-200 dark:border-dark-400 pt-4 mt-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.openaiMessages.title") }}
              </h4>

              <!-- 允许 Messages 调度开关 -->
              <div class="flex items-center justify-between">
                <label class="text-sm text-gray-600 dark:text-gray-400">{{
                  t("admin.groups.openaiMessages.allowDispatch")
                }}</label>
                <Toggle v-model="editForm.allow_messages_dispatch" />
              </div>
              <p class="text-xs text-gray-500 dark:text-gray-400 mt-1">
                {{ t("admin.groups.openaiMessages.allowDispatchHint") }}
              </p>

              <div
                v-if="
                  editForm.platform === 'openai' && editForm.allow_messages_dispatch
                "
                class="mt-3"
              >
                <div
                  class="relative overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm dark:border-dark-600 dark:bg-dark-800"
                >
                  <div
                    class="border-b border-gray-100 bg-gray-50/80 px-4 py-3 dark:border-dark-700 dark:bg-dark-700/50"
                  >
                    <div class="flex items-center gap-2">
                      <div class="h-2 w-2 rounded-full bg-blue-500"></div>
                      <label
                        class="text-sm font-medium text-gray-900 dark:text-white"
                        >{{
                          t("admin.groups.openaiMessages.familyMappingTitle")
                        }}</label
                      >
                    </div>
                    <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                      {{ t("admin.groups.openaiMessages.familyMappingHint") }}
                    </p>
                  </div>
                  <div class="p-4">
                    <div class="grid gap-4 md:grid-cols-3">
                      <div>
                        <label class="input-label">{{
                          t("admin.groups.openaiMessages.opusModel")
                        }}</label>
                        <input
                          v-model="editForm.opus_mapped_model"
                          type="text"
                          :placeholder="
                            t('admin.groups.openaiMessages.opusModelPlaceholder')
                          "
                          class="input"
                        />
                      </div>
                      <div>
                        <label class="input-label">{{
                          t("admin.groups.openaiMessages.sonnetModel")
                        }}</label>
                        <input
                          v-model="editForm.sonnet_mapped_model"
                          type="text"
                          :placeholder="
                            t('admin.groups.openaiMessages.sonnetModelPlaceholder')
                          "
                          class="input"
                        />
                      </div>
                      <div>
                        <label class="input-label">{{
                          t("admin.groups.openaiMessages.haikuModel")
                        }}</label>
                        <input
                          v-model="editForm.haiku_mapped_model"
                          type="text"
                          :placeholder="
                            t('admin.groups.openaiMessages.haikuModelPlaceholder')
                          "
                          class="input"
                        />
                      </div>
                    </div>
                  </div>
                </div>

                <div
                  class="mt-5 relative overflow-hidden rounded-xl border border-primary-200 bg-white shadow-sm dark:border-primary-900/50 dark:bg-dark-800"
                >
                  <div
                    class="border-b border-primary-100 bg-primary-50/80 px-4 py-3 dark:border-primary-900/40 dark:bg-primary-900/20"
                  >
                    <div class="flex items-start justify-between gap-3">
                      <div>
                        <div class="flex items-center gap-2">
                          <div class="h-2 w-2 rounded-full bg-primary-500"></div>
                          <label
                            class="text-sm font-medium text-primary-900 dark:text-primary-100"
                            >{{
                              t("admin.groups.openaiMessages.exactMappingTitle")
                            }}</label
                          >
                        </div>
                        <p
                          class="mt-1 text-xs text-primary-600/90 dark:text-primary-400/90"
                        >
                          {{ t("admin.groups.openaiMessages.exactMappingHint") }}
                        </p>
                      </div>
                    </div>
                  </div>

                  <div class="p-4 bg-gray-50/30 dark:bg-dark-800/30">
                    <div
                      v-if="editForm.exact_model_mappings.length === 0"
                      class="flex items-center justify-between gap-3 rounded-xl border-2 border-dashed border-primary-200 bg-white px-5 py-4 text-sm text-primary-700 transition-colors hover:border-primary-300 dark:border-primary-900/40 dark:bg-dark-800 dark:text-primary-300 dark:hover:border-primary-800"
                    >
                      <span>{{
                        t("admin.groups.openaiMessages.noExactMappings")
                      }}</span>
                      <button
                        type="button"
                        @click="addEditMessagesDispatchMapping"
                        class="flex items-center gap-1.5 text-sm font-medium text-primary-600 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
                      >
                        <Icon name="plus" size="sm" />
                        {{ t("admin.groups.openaiMessages.addExactMapping") }}
                      </button>
                    </div>

                    <div v-else class="space-y-3">
                      <div
                        v-for="row in editForm.exact_model_mappings"
                        :key="getEditMessagesDispatchRowKey(row)"
                        class="group relative rounded-xl border border-gray-200 bg-white p-4 shadow-sm transition-all hover:border-primary-300 hover:shadow-md dark:border-dark-600 dark:bg-dark-700 dark:hover:border-primary-700"
                      >
                        <div class="flex items-center gap-4">
                          <div
                            class="grid flex-1 gap-4 md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] md:items-start"
                          >
                            <div>
                              <label class="input-label">{{
                                t("admin.groups.openaiMessages.claudeModel")
                              }}</label>
                              <input
                                v-model="row.claude_model"
                                type="text"
                                :placeholder="
                                  t(
                                    'admin.groups.openaiMessages.claudeModelPlaceholder',
                                  )
                                "
                                class="input bg-gray-50 focus:bg-white dark:bg-dark-800 dark:focus:bg-dark-900"
                              />
                            </div>
                            <div
                              class="hidden md:flex md:justify-center md:pt-7 text-primary-300 dark:text-primary-700"
                            >
                              <Icon
                                name="arrowRight"
                                size="sm"
                                class="transition-transform group-hover:translate-x-1"
                              />
                            </div>
                            <div>
                              <label class="input-label">{{
                                t("admin.groups.openaiMessages.targetModel")
                              }}</label>
                              <input
                                v-model="row.target_model"
                                type="text"
                                :placeholder="
                                  t(
                                    'admin.groups.openaiMessages.targetModelPlaceholder',
                                  )
                                "
                                class="input bg-gray-50 focus:bg-white dark:bg-dark-800 dark:focus:bg-dark-900"
                              />
                            </div>
                          </div>
                          <button
                            type="button"
                            @click="removeEditMessagesDispatchMapping(row)"
                            class="mt-6 flex h-9 w-9 items-center justify-center rounded-lg text-gray-400 transition-colors hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-900/20 dark:hover:text-red-400"
                            :title="
                              t('admin.groups.openaiMessages.removeExactMapping')
                            "
                          >
                            <Icon name="trash" size="sm" />
                          </button>
                        </div>
                      </div>

                      <button
                        type="button"
                        @click="addEditMessagesDispatchMapping"
                        class="flex w-full items-center justify-center gap-2 rounded-xl border-2 border-dashed border-gray-300 bg-white py-3 text-sm font-medium text-gray-500 transition-all hover:border-primary-300 hover:bg-primary-50/50 hover:text-primary-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-400 dark:hover:border-primary-800 dark:hover:bg-primary-900/20 dark:hover:text-primary-400"
                      >
                        <Icon name="plus" size="sm" />
                        {{ t("admin.groups.openaiMessages.addExactMapping") }}
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>
            <ClaudeWeeklyResetPriorityOption
              v-model="editForm.prefer_soonest_weekly_reset"
              :platform="editForm.platform"
            />
            <!-- 账号过滤控制 (OpenAI/Antigravity/Anthropic/Gemini) -->
            <div
              v-if="
                ['openai', 'antigravity', 'anthropic', 'gemini'].includes(
                  editForm.platform,
                )
              "
              class="group-editor-block space-y-4"
            >
              <h4 class="text-sm font-medium text-gray-700 dark:text-gray-300 mb-3">
                {{ t("admin.groups.accountFilters.title") }}
              </h4>

              <!-- 仅允许 OAuth 账号 -->
              <div class="flex items-center justify-between">
                <div>
                  <label class="text-sm text-gray-600 dark:text-gray-400"
                    >{{ t("admin.groups.accountFilters.oauthOnly") }}</label
                  >
                  <p class="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                    {{
                      editForm.require_oauth_only
                        ? t("admin.groups.accountFilters.oauthOnlyEnabled")
                        : t("admin.groups.accountFilters.disabled")
                    }}
                  </p>
                </div>
                <Toggle v-model="editForm.require_oauth_only" />
              </div>

              <!-- 仅允许已设置隐私的账号 -->
              <div class="flex items-center justify-between">
                <div>
                  <label class="text-sm text-gray-600 dark:text-gray-400"
                    >{{ t("admin.groups.accountFilters.privacySetOnly") }}</label
                  >
                  <p class="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                    {{
                      editForm.require_privacy_set
                        ? t("admin.groups.accountFilters.privacySetOnlyEnabled")
                        : t("admin.groups.accountFilters.disabled")
                    }}
                  </p>
                </div>
                <Toggle v-model="editForm.require_privacy_set" />
              </div>
            </div>
            <!-- 无效请求兜底（仅 anthropic/antigravity 平台，且非订阅分组） -->
            <div
              v-if="
                ['anthropic', 'antigravity'].includes(editForm.platform) &&
                editForm.subscription_type !== 'subscription'
              "
              class="group-editor-block"
            >
              <label class="input-label">{{
                t("admin.groups.invalidRequestFallback.title")
              }}</label>
              <Select
                v-model="editForm.fallback_group_id_on_invalid_request"
                :options="invalidRequestFallbackOptionsForEdit"
                :placeholder="t('admin.groups.invalidRequestFallback.noFallback')"
              />
              <p class="input-hint">
                {{ t("admin.groups.invalidRequestFallback.hint") }}
              </p>
            </div>
          </section>
        </template>
      </form>

      <template #notice>
        <span v-if="editForm.copy_accounts_from_group_ids.length" class="group-copy-warning" role="status">{{ t("admin.groups.replaceBindings") }}</span>
      </template>
    </GroupEditorDrawer>

    <BaseDialog :show="showDeleteDialog" :title="t('admin.groups.deleteGroup')" width="narrow" content-class="group-editor-dialog"
      @close="!deleting && (showDeleteDialog = false)">
      <p class="group-delete-message">{{ deleteConfirmMessage }}</p>
      <template #footer>
        <AntButton :disabled="deleting" @click="showDeleteDialog = false">{{ t("common.cancel") }}</AntButton>
        <AntButton danger type="primary" :loading="deleting" @click="confirmDelete">{{ t("common.delete") }}</AntButton>
      </template>
    </BaseDialog>

    <AntModal
      :open="showUnsupportedLiveConfirm"
      :title="t('admin.groups.openaiLive.unsupportedTitle')"
      :ok-text="t('admin.groups.openaiLive.enableAnyway')"
      :cancel-text="t('common.cancel')"
      :z-index="1100"
      :mask-closable="false"
      :ok-button-props="{ danger: true }"
      @ok="confirmUnsupportedLive"
      @cancel="cancelUnsupportedLive"
    >
      <p>{{ t('admin.groups.openaiLive.unsupportedMessage') }}</p>
    </AntModal>

    <BaseDialog :show="showSortModal" :title="t('admin.groups.sortOrder')" width="normal"
      content-class="group-editor-dialog" @close="closeSortModal">
      <p v-if="sortableGroups.length" class="group-sort-hint">{{ t("admin.groups.sortOrderHint") }}</p>
      <VueDraggable v-model="sortableGroups" :animation="160" handle=".group-sort-handle" :disabled="sortSubmitting"
        class="group-sort-list" role="list">
        <div v-for="(group, index) in sortableGroups" :key="group.id" class="group-sort-row" role="listitem">
          <HolderOutlined class="group-sort-handle" aria-hidden="true" />
          <span class="group-sort-position">{{ index + 1 }}</span>
          <div class="group-sort-name">
            <strong>{{ group.name }}</strong>
            <span>
              <PlatformBrandIcon :platform="group.platform" :size="15" />
              {{ t("admin.groups.platforms." + group.platform, platformLabel(group.platform)) }}
              · #{{ group.id }}
            </span>
          </div>
          <AntBadge v-if="group.status === 'inactive'" status="default" :text="t('admin.accounts.status.inactive')" />
          <div class="group-sort-actions">
            <AntButton type="text" size="small" :disabled="sortSubmitting || index === 0"
              :aria-label="t('admin.groups.moveGroupUp', { name: group.name })"
              :title="t('admin.groups.moveGroupUp', { name: group.name })" @click="moveGroup(index, -1)">
              <template #icon><ArrowUpOutlined /></template>
            </AntButton>
            <AntButton type="text" size="small" :disabled="sortSubmitting || index === sortableGroups.length - 1"
              :aria-label="t('admin.groups.moveGroupDown', { name: group.name })"
              :title="t('admin.groups.moveGroupDown', { name: group.name })" @click="moveGroup(index, 1)">
              <template #icon><ArrowDownOutlined /></template>
            </AntButton>
          </div>
        </div>
      </VueDraggable>
      <p v-if="!sortableGroups.length" class="group-sort-hint">{{ t("admin.groups.noGroupsYet") }}</p>
      <template #footer>
        <AntButton :disabled="sortSubmitting" @click="closeSortModal">{{ t("common.cancel") }}</AntButton>
        <AntButton type="primary" :loading="sortSubmitting" :disabled="!sortChanged" @click="saveSortOrder">{{ t("common.save") }}</AntButton>
      </template>
    </BaseDialog>

    <BaseDialog
      :show="showCompositeRoutesModal"
      :title="
        compositeRoutesGroup
          ? t('admin.groups.compositeRoutes.titleWithGroup', {
              name: compositeRoutesGroup.name,
            })
          : t('admin.groups.compositeRoutes.title')
      "
      width="wide"
      @close="closeCompositeRoutesModal"
    >
      <div class="grid gap-5 lg:grid-cols-[minmax(0,1.15fr)_minmax(320px,0.85fr)]">
        <section class="min-w-0">
          <div class="mb-3 flex items-center justify-between gap-3">
            <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
              {{ t("admin.groups.compositeRoutes.routes") }}
            </h3>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="compositeRoutesLoading"
              @click="loadCompositeRoutes"
            >
              <Icon
                name="refresh"
                size="sm"
                :class="compositeRoutesLoading ? 'animate-spin' : ''"
              />
            </button>
          </div>

          <div
            class="overflow-hidden rounded-lg border border-gray-200 dark:border-dark-600"
          >
            <div
              v-if="compositeRoutesLoading"
              class="flex h-36 items-center justify-center text-sm text-gray-500 dark:text-gray-400"
            >
              {{ t("common.loading") }}
            </div>
            <div
              v-else-if="compositeRoutes.length === 0"
              class="flex h-36 items-center justify-center text-sm text-gray-500 dark:text-gray-400"
            >
              {{ t("admin.groups.compositeRoutes.empty") }}
            </div>
            <div v-else class="overflow-x-auto">
              <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-600">
                <thead class="bg-gray-50 text-left text-xs font-medium uppercase tracking-wide text-gray-500 dark:bg-dark-800 dark:text-gray-400">
                  <tr>
                    <th class="px-3 py-2">
                      {{ t("admin.groups.compositeRoutes.publicModel") }}
                    </th>
                    <th class="px-3 py-2">
                      {{ t("admin.groups.compositeRoutes.target") }}
                    </th>
                    <th class="px-3 py-2">
                      {{ t("admin.groups.compositeRoutes.scope") }}
                    </th>
                    <th class="px-3 py-2 text-right">
                      {{ t("admin.groups.columns.actions") }}
                    </th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 bg-white dark:divide-dark-700 dark:bg-dark-900">
                  <tr
                    v-for="route in compositeRoutes"
                    :key="route.id"
                    :class="!route.enabled && 'opacity-60'"
                  >
                    <td class="max-w-[15rem] px-3 py-2">
                      <div class="break-all font-medium text-gray-900 dark:text-white">
                        {{ route.public_model }}
                      </div>
                      <div class="mt-1 flex flex-wrap items-center gap-1.5">
                        <span class="badge badge-gray">{{
                          compositeRouteMatchLabel(route.match_type)
                        }}</span>
                        <span
                          v-if="!route.enabled"
                          class="badge badge-danger"
                        >
                          {{ t("admin.accounts.status.inactive") }}
                        </span>
                      </div>
                    </td>
                    <td class="px-3 py-2">
                      <div class="flex items-center gap-1.5 text-gray-900 dark:text-white">
                        <PlatformBrandIcon :platform="route.target_platform" :size="16" />
                        <span>{{ formatGroupPlatform(route.target_platform) }}</span>
                      </div>
                      <div class="mt-1 break-all text-xs text-gray-500 dark:text-gray-400">
                        {{ route.upstream_model || route.public_model }}
                      </div>
                    </td>
                    <td class="px-3 py-2">
                      <div class="text-gray-700 dark:text-gray-300">
                        {{ formatCompositeEndpoint(route.endpoint) }}
                      </div>
                      <div class="text-xs text-gray-500 dark:text-gray-400">
                        {{ t("admin.groups.compositeRoutes.priority") }}:
                        {{ route.priority }}
                      </div>
                    </td>
                    <td class="px-3 py-2">
                      <div class="flex justify-end gap-1">
                        <button
                          type="button"
                          class="rounded p-1.5 text-gray-500 hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                          :title="t('common.edit')"
                          @click="editCompositeRoute(route)"
                        >
                          <Icon name="edit" size="sm" />
                        </button>
                        <button
                          type="button"
                          class="rounded p-1.5 text-gray-500 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20 dark:hover:text-red-400"
                          :title="t('common.delete')"
                          @click="deleteCompositeRoute(route)"
                        >
                          <Icon name="trash" size="sm" />
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </section>

        <section class="space-y-5">
          <form class="space-y-3" @submit.prevent="saveCompositeRoute">
            <div class="flex items-center justify-between gap-3">
              <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                {{
                  compositeRouteEditingId
                    ? t("admin.groups.compositeRoutes.editRoute")
                    : t("admin.groups.compositeRoutes.addRoute")
                }}
              </h3>
              <button
                v-if="compositeRouteEditingId"
                type="button"
                class="text-xs font-medium text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200"
                @click="resetCompositeRouteForm"
              >
                {{ t("common.cancel") }}
              </button>
            </div>

            <div>
              <label class="input-label">{{
                t("admin.groups.compositeRoutes.publicModel")
              }}</label>
              <input
                v-model.trim="compositeRouteForm.public_model"
                type="text"
                class="input"
                required
                placeholder="openrouter/gpt-5"
              />
            </div>

            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label class="input-label">{{
                  t("admin.groups.compositeRoutes.matchType")
                }}</label>
                <Select
                  v-model="compositeRouteForm.match_type"
                  :options="compositeRouteMatchOptions"
                />
              </div>
              <div>
                <label class="input-label">{{
                  t("admin.groups.compositeRoutes.endpoint")
                }}</label>
                <Select
                  v-model="compositeRouteForm.endpoint"
                  :options="compositeRouteEndpointOptions"
                />
              </div>
            </div>

            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label class="input-label">{{
                  t("admin.groups.compositeRoutes.targetPlatform")
                }}</label>
                <Select
                  v-model="compositeRouteForm.target_platform"
                  :options="compositeRoutePlatformOptions"
                >
                  <template #selected>
                    <span class="group-platform"><PlatformBrandIcon :platform="compositeRouteForm.target_platform" :size="17" />{{ formatGroupPlatform(compositeRouteForm.target_platform) }}</span>
                  </template>
                  <template #option="{ option }">
                    <span class="group-platform"><PlatformBrandIcon :platform="String(option.value)" :size="17" />{{ option.label }}</span>
                  </template>
                </Select>
              </div>
              <div>
                <label class="input-label">{{
                  t("admin.groups.compositeRoutes.priority")
                }}</label>
                <input
                  v-model.number="compositeRouteForm.priority"
                  type="number"
                  min="1"
                  step="1"
                  class="input"
                />
              </div>
            </div>

            <div>
              <label class="input-label">{{
                t("admin.groups.compositeRoutes.upstreamModel")
              }}</label>
              <input
                v-model.trim="compositeRouteForm.upstream_model"
                type="text"
                class="input"
                placeholder="gpt-5"
              />
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t("admin.groups.compositeRoutes.upstreamModelHint") }}
              </p>
            </div>

            <div>
              <label class="input-label">{{
                t("admin.groups.compositeRoutes.notes")
              }}</label>
              <textarea
                v-model.trim="compositeRouteForm.notes"
                rows="2"
                class="input"
              ></textarea>
            </div>

            <div class="flex items-center justify-between gap-3">
              <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                <input
                  v-model="compositeRouteForm.enabled"
                  type="checkbox"
                  class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
                />
                {{ t("admin.groups.compositeRoutes.enabled") }}
              </label>
              <button
                type="submit"
                class="btn btn-primary"
                :disabled="compositeRouteSaving"
              >
                <Icon
                  v-if="!compositeRouteSaving"
                  name="check"
                  size="sm"
                  class="mr-2"
                />
                {{ compositeRouteEditingId ? t("common.update") : t("common.create") }}
              </button>
            </div>
          </form>

          <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
            <h3 class="mb-3 text-sm font-semibold text-gray-900 dark:text-white">
              {{ t("admin.groups.compositeRoutes.preview") }}
            </h3>
            <div class="space-y-3">
              <input
                v-model.trim="compositePreviewModel"
                type="text"
                class="input"
                placeholder="openrouter/gpt-5"
                @keyup.enter="previewCompositeRoute"
              />
              <div class="flex gap-2">
                <Select
                  v-model="compositePreviewEndpoint"
                  :options="compositeRouteEndpointOptions"
                  class="min-w-0 flex-1"
                />
                <button
                  type="button"
                  class="btn btn-secondary"
                  :disabled="compositePreviewLoading || !compositePreviewModel"
                  @click="previewCompositeRoute"
                >
                  <Icon name="play" size="sm" />
                </button>
              </div>

              <div
                v-if="compositePreviewDecision"
                class="rounded-lg border border-gray-200 bg-gray-50 p-3 text-sm dark:border-dark-600 dark:bg-dark-800"
              >
                <div class="mb-2 flex items-center gap-2">
                  <span
                    :class="[
                      'badge',
                      compositePreviewDecision.matched
                        ? 'badge-success'
                        : 'badge-danger',
                    ]"
                  >
                    {{
                      compositePreviewDecision.matched
                        ? t("admin.groups.compositeRoutes.matched")
                        : t("admin.groups.compositeRoutes.notMatched")
                    }}
                  </span>
                  <span class="badge badge-gray">
                    {{
                      compositeRouteSourceLabel(
                        compositePreviewDecision.source,
                      )
                    }}
                  </span>
                </div>
                <div
                  v-if="compositePreviewDecision.matched"
                  class="space-y-1 text-gray-700 dark:text-gray-300"
                >
                  <div v-if="compositePreviewDecision.candidate_platforms?.length">
                    {{ t("admin.groups.compositeRoutes.candidatePlatforms") }}:
                    {{
                      compositePreviewDecision.candidate_platforms
                        .map((p) => formatGroupPlatform(p))
                        .join(", ")
                    }}
                  </div>
                  <div v-else>
                    {{ t("admin.groups.compositeRoutes.targetPlatform") }}:
                    {{
                      formatGroupPlatform(
                        compositePreviewDecision.target_platform,
                      )
                    }}
                  </div>
                  <div class="break-all">
                    {{ t("admin.groups.compositeRoutes.upstreamModel") }}:
                    {{
                      compositePreviewDecision.upstream_model ||
                      compositePreviewDecision.public_model
                    }}
                  </div>
                </div>
                <div
                  v-else
                  class="text-gray-500 dark:text-gray-400"
                >
                  {{ compositePreviewDecision.reason }}
                </div>
              </div>
            </div>
          </div>
        </section>
      </div>

      <template #footer>
        <div class="flex justify-end pt-4">
          <button
            type="button"
            class="btn btn-secondary"
            @click="closeCompositeRoutesModal"
          >
            {{ t("common.close") }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <!-- Group Rate Multipliers Modal -->
    <GroupRateMultipliersModal
      :show="showRateMultipliersModal"
      :group="rateMultipliersGroup"
      @close="showRateMultipliersModal = false"
      @success="loadGroups"
    />

    <!-- Group RPM Overrides Modal -->
    <GroupRPMOverridesModal
      :show="showRPMOverridesModal"
      :group="rpmOverridesGroup"
      @close="showRPMOverridesModal = false"
      @success="loadGroups"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import OpenAIServiceTierSelect from "@/components/common/OpenAIServiceTierSelect.vue";
import { ref, reactive, computed, onMounted, onUnmounted, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";
import {
  AppstoreOutlined, ArrowDownOutlined, ArrowUpOutlined, CopyOutlined, DeleteOutlined, DollarOutlined,
  EditOutlined, HolderOutlined, LoadingOutlined, PlusOutlined, ReloadOutlined, SearchOutlined,
  SortAscendingOutlined, SwapOutlined, ThunderboltOutlined, UndoOutlined,
} from "@ant-design/icons-vue";
import AntBadge from "ant-design-vue/es/badge";
import AntButton from "ant-design-vue/es/button";
import AntInput from "ant-design-vue/es/input";
import AntModal from "ant-design-vue/es/modal";
import AntSelect from "ant-design-vue/es/select";
import AntTag from "ant-design-vue/es/tag";
import { useAppStore } from "@/stores/app";
import { useAuthStore } from "@/stores/auth";
import { useOnboardingStore } from "@/stores/onboarding";
import { adminAPI } from "@/api/admin";
import type {
  AdminGroup,
  CodexModelsManifestConfig,
  CompositeModelRoute,
  CompositeModelRouteInput,
  CompositeRouteDecision,
  CompositeRouteEndpoint,
  CompositeRouteMatchType,
  GroupI18n,
  GroupPlatform,
  SubscriptionType,
} from "@/types";
import {
  CONCRETE_PLATFORM_OPTIONS,
  GROUP_PLATFORM_OPTIONS,
} from "@/constants/platforms";
import type { Column } from "@/components/common/types";
import AppLayout from "@/components/layout/AppLayout.vue";
import TablePageLayout from "@/components/layout/TablePageLayout.vue";
import DataTable from "@/components/common/DataTable.vue";
import UsagePagination from "@/components/usage/UsagePagination.vue";
import UsageSettingsMenu from "@/components/usage/UsageSettingsMenu.vue";
import GroupEditorNavigation from "@/components/admin/group/GroupEditorNavigation.vue";
import Toggle from "@/components/common/Toggle.vue";
import ClaudeDesktopAccessOption from "@/components/group/ClaudeDesktopAccessOption.vue";
import IkunBridgeAccessOption from "@/components/group/IkunBridgeAccessOption.vue";
import ClaudeWeeklyResetPriorityOption from "@/components/group/ClaudeWeeklyResetPriorityOption.vue";
import HelpTooltip from "@/components/common/HelpTooltip.vue";
import BaseDialog from "@/components/common/BaseDialog.vue";
import GroupEditorDrawer from "@/components/admin/group/GroupEditorDrawer.vue";
import Select from "@/components/common/Select.vue";
import PlatformBrandIcon from "@/components/common/PlatformBrandIcon.vue";
import { platformLabel } from "@/utils/platformColors";
import Icon from "@/components/icons/Icon.vue";
import GroupI18nField from "@/components/admin/group/GroupI18nField.vue";
import GroupRateMultipliersModal from "@/components/admin/group/GroupRateMultipliersModal.vue";
import GroupRPMOverridesModal from "@/components/admin/group/GroupRPMOverridesModal.vue";
import GroupCapacityBadge from "@/components/common/GroupCapacityBadge.vue";
import ReasoningEffortPolicyFields from "@/components/admin/group/ReasoningEffortPolicyFields.vue";
import CodexManifestAccountsField from "@/components/admin/group/CodexManifestAccountsField.vue";
import PricingEntryCard from "@/components/admin/channel/PricingEntryCard.vue";
import type { PricingFormEntry } from "@/components/admin/channel/types";
import {
  apiIntervalsToForm,
  createDefaultTimePricingForm,
  formIntervalsToAPI,
  formReasoningEffortMultipliersToAPI,
  mTokToPerToken,
  perTokenToMTok,
  toNullableNumber,
  validateReasoningEffortMultipliers,
} from "@/components/admin/channel/types";
import type { ChannelModelPricing } from "@/api/admin/channels";
import { VueDraggable } from "vue-draggable-plus";
import { createStableObjectKeyResolver } from "@/utils/stableObjectKey";
import { extractApiErrorMessage } from "@/utils/apiError";
import { useKeyedDebouncedSearch } from "@/composables/useKeyedDebouncedSearch";
import { getPersistedPageSize } from "@/composables/usePersistedPageSize";
import {
  createDefaultMessagesDispatchFormState,
  messagesDispatchConfigToFormState,
  messagesDispatchFormStateToConfig,
  resetMessagesDispatchFormState,
  supportsMessagesDispatchPlatform,
  type MessagesDispatchMappingRow,
} from "./groupsMessagesDispatch";
import {
  normalizeGroupOpenAIFast,
  supportsGroupOpenAIFast,
} from "./groupsOpenAIFast";
import {
  addCustomModelAllowlistItem,
  buildModelAllowlistConfig,
  createModelAllowlistState as createInitialModelAllowlistState,
  invertModelAllowlistSelection,
  moveModelAllowlistItem,
  selectAllModelAllowlistItems,
  setModelAllowlistCandidates,
} from "./groupModelAllowlist";
import { createModelAllowlistCandidatesTracker } from "./modelAllowlistCandidates";
import { normalizeSupportedModelScopesForPlatform } from "./groupsSupportedModelScopes";
import {
  isProfitControlPlatform,
  profitPercentToDecimal,
  profitDecimalToPercent,
  validateProfitControlFormState,
  type ProfitControlFormState,
} from "./groupsProfitControl";
import {
  normalizeReasoningEffortForPlatform,
  normalizeReasoningEffortOverLimit,
  reasoningEffortMappingsToAPI,
  reasoningEffortMappingsToRows,
  reasoningEffortOverLimitDowngrade,
  supportsReasoningEffortPolicyPlatform,
  type ReasoningEffortMappingRow,
} from "./groupsReasoningEffort";
import {
  defaultAllowImageGenerationForPlatform,
  getDefaultImagePreviewPrice,
  getDefaultVideoPreviewPrice,
  getImagePricePlaceholder,
  getVideoPricePlaceholder,
  imagePricingI18nKey,
  supportsImagePricingPlatform,
  supportsVideoPricingPlatform,
  videoPricingI18nKey,
} from "./groupsImagePricing";
import {
  createVideoModelPricesForm,
  grokVideoPriceResolutions,
  serializeVideoModelPrices,
  videoModelPriceFamilyRows,
} from "./groupsVideoModelPricing";

const supportsLivePlatform = (platform: string): boolean =>
  platform === "openai" || platform === "composite";

const emptyGroupPricing = (): PricingFormEntry => ({
  models: [],
  billing_mode: "token",
  input_price: null,
  output_price: null,
  cache_write_price: null,
  cache_write_1h_price: null,
  cache_write_12h_price: null,
  cache_read_price: null,
  reasoning_effort_multipliers: null,
  image_input_price: null,
  image_output_price: null,
  per_request_price: null,
  intervals: [],
  time_pricing: createDefaultTimePricingForm(),
});

const addGroupPricing = (entries: PricingFormEntry[]) =>
  entries.push(emptyGroupPricing());

const groupPricingFromAPI = (
  pricing: ChannelModelPricing[] | undefined,
): PricingFormEntry[] =>
  (pricing || []).map((entry) => ({
    models: entry.models || [],
    billing_mode: entry.billing_mode || "token",
    input_price: perTokenToMTok(entry.input_price),
    output_price: perTokenToMTok(entry.output_price),
    cache_write_price: perTokenToMTok(entry.cache_write_price),
    cache_write_1h_price: perTokenToMTok(entry.cache_write_1h_price),
    cache_write_12h_price: perTokenToMTok(entry.cache_write_12h_price),
    cache_read_price: perTokenToMTok(entry.cache_read_price),
    reasoning_effort_multipliers: entry.reasoning_effort_multipliers
      ? { ...entry.reasoning_effort_multipliers }
      : null,
    image_input_price: perTokenToMTok(entry.image_input_price),
    image_output_price: perTokenToMTok(entry.image_output_price),
    per_request_price: entry.per_request_price,
    intervals: apiIntervalsToForm(entry.intervals || []),
    time_pricing: createDefaultTimePricingForm(),
  }));

const groupPricingToAPI = (
  pricing: PricingFormEntry[],
  platform: string,
): ChannelModelPricing[] =>
  pricing
    .filter((entry) => entry.models.length > 0)
    .map((entry) => ({
      platform,
      models: entry.models,
      billing_mode: entry.billing_mode,
      input_price: mTokToPerToken(entry.input_price),
      output_price: mTokToPerToken(entry.output_price),
      cache_write_price: mTokToPerToken(entry.cache_write_price),
      cache_write_1h_price: mTokToPerToken(entry.cache_write_1h_price),
      cache_write_12h_price: mTokToPerToken(entry.cache_write_12h_price),
      cache_read_price: mTokToPerToken(entry.cache_read_price),
      reasoning_effort_multipliers: formReasoningEffortMultipliersToAPI(
        entry.reasoning_effort_multipliers,
      ),
      image_input_price: mTokToPerToken(entry.image_input_price),
      image_output_price: mTokToPerToken(entry.image_output_price),
      per_request_price: toNullableNumber(entry.per_request_price),
      intervals:
        entry.billing_mode === "token"
          ? []
          : formIntervalsToAPI(entry.intervals || []),
      time_pricing: null,
    }));

const { t } = useI18n();
const appStore = useAppStore();
const authStore = useAuthStore();
const onboardingStore = useOnboardingStore();

const ALWAYS_VISIBLE_COLUMNS = new Set(["name", "actions"]);
// Default hidden columns (hidden on first load / after schema bumps).
const DEFAULT_HIDDEN_COLUMNS = ["id"];
const HIDDEN_COLUMNS_KEY = "group-hidden-columns";
// Bump when adding new default-hidden columns so existing admins pick them up once.
const COLUMN_SETTINGS_VERSION_KEY = "group-column-settings-version";
const COLUMN_SETTINGS_VERSION = 2;
const VERSION_NEW_HIDDEN_COLUMNS: Record<number, string[]> = {
  2: ["id"],
};

const allColumns = computed<Column[]>(() => {
  const basic: Column[] = [
    { key: "name", label: t("admin.groups.columns.name"), sortable: true },
    { key: "id", label: t("admin.groups.columns.id"), sortable: true },
    { key: "platform", label: t("admin.groups.columns.platform"), sortable: true },
    { key: "account_count", label: t("admin.groups.columns.accounts"), sortable: true },
    { key: "status", label: t("admin.groups.columns.status"), sortable: true },
    { key: "actions", label: t("admin.groups.columns.actions"), sortable: false },
  ];
  if (authStore.isSimpleMode) return basic;
  return [
    ...basic.slice(0, 3),
    { key: "billing_type", label: t("admin.groups.columns.billingType"), sortable: true },
    { key: "rate_multiplier", label: t("admin.groups.columns.rateMultiplier"), sortable: true },
    { key: "is_exclusive", label: t("admin.groups.columns.type"), sortable: true },
    basic[3],
    { key: "capacity", label: t("admin.groups.columns.capacity"), sortable: false },
    { key: "usage", label: t("admin.groups.columns.usage"), sortable: false },
    ...basic.slice(4),
  ];
});

const toggleableColumns = computed(() =>
  allColumns.value.filter((col) => !ALWAYS_VISIBLE_COLUMNS.has(col.key)),
);
const hiddenColumns = reactive<Set<string>>(new Set());

const getValidHiddenColumnKeys = () =>
  new Set(toggleableColumns.value.map((col) => col.key));

const loadSavedColumns = () => {
  hiddenColumns.clear();
  try {
    const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY);
    const validKeys = getValidHiddenColumnKeys();

    if (saved) {
      const parsed = JSON.parse(saved);
      if (Array.isArray(parsed)) {
        parsed
          .filter(
            (key): key is string =>
              typeof key === "string" && validKeys.has(key),
          )
          .forEach((key) => hiddenColumns.add(key));
      }

      // Existing admins: auto-hide columns newly added as default-hidden.
      const storedVersion = Number(
        localStorage.getItem(COLUMN_SETTINGS_VERSION_KEY) ?? "1",
      );
      if (storedVersion < COLUMN_SETTINGS_VERSION) {
        let mutated = false;
        for (let v = storedVersion + 1; v <= COLUMN_SETTINGS_VERSION; v++) {
          for (const key of VERSION_NEW_HIDDEN_COLUMNS[v] ?? []) {
            if (validKeys.has(key) && !hiddenColumns.has(key)) {
              hiddenColumns.add(key);
              mutated = true;
            }
          }
        }
        if (mutated) {
          saveColumnsToStorage();
        } else {
          localStorage.setItem(
            COLUMN_SETTINGS_VERSION_KEY,
            String(COLUMN_SETTINGS_VERSION),
          );
        }
      }
    } else {
      DEFAULT_HIDDEN_COLUMNS.forEach((key) => {
        if (validKeys.has(key)) hiddenColumns.add(key);
      });
      saveColumnsToStorage();
    }
  } catch (error) {
    console.error("Failed to load group column settings:", error);
    DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key));
  }
};

const saveColumnsToStorage = () => {
  try {
    const validKeys = getValidHiddenColumnKeys();
    const keys = [...hiddenColumns].filter((key) => validKeys.has(key));
    localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify(keys));
    localStorage.setItem(
      COLUMN_SETTINGS_VERSION_KEY,
      String(COLUMN_SETTINGS_VERSION),
    );
  } catch (error) {
    console.error("Failed to save group column settings:", error);
  }
};

const isColumnVisible = (key: string) => !hiddenColumns.has(key);
const columnSettings = computed(() => toggleableColumns.value.map(({ key, label }) => ({
  key, label, checked: isColumnVisible(key),
})));
const hasVisibleUsageSummaryConsumer = computed(
  () => !authStore.isSimpleMode && (isColumnVisible("usage") || isColumnVisible("billing_type")),
);
const hasVisibleCapacityColumn = computed(() => !authStore.isSimpleMode && isColumnVisible("capacity"));

const toggleColumn = (key: string) => {
  const validKeys = getValidHiddenColumnKeys();
  if (!validKeys.has(key)) return;

  const wasHidden = hiddenColumns.has(key);
  if (wasHidden) {
    hiddenColumns.delete(key);
  } else {
    hiddenColumns.add(key);
  }
  saveColumnsToStorage();

  if (wasHidden && (key === "usage" || key === "billing_type")) {
    loadUsageSummary();
  }
  if (wasHidden && key === "capacity") {
    loadCapacitySummary();
  }
};

const columns = computed<Column[]>(() =>
  allColumns.value
    .filter((col) => ALWAYS_VISIBLE_COLUMNS.has(col.key) || !hiddenColumns.has(col.key))
    .map((col) => ({ ...col, class: `group-col-${col.key}` })),
);

if (typeof window !== "undefined") {
  loadSavedColumns();
}

// Filter options
const statusOptions = computed(() => [
  { value: "active", label: t("admin.accounts.status.active") },
  { value: "inactive", label: t("admin.accounts.status.inactive") },
]);

const exclusiveOptions = computed(() => [
  { value: "true", label: t("admin.groups.exclusive") },
  { value: "false", label: t("admin.groups.nonExclusive") },
]);

const platformOptions = computed(() => [...GROUP_PLATFORM_OPTIONS]
  .filter(({ value }) => !authStore.isSimpleMode || value !== "composite")
  .map(({ value, label }) => ({ value, label: t("admin.groups.platforms." + value, label) })),
);

const createPlatformOptions = computed(() => platformOptions.value.filter(option => option.value !== "openai_bps"));

const compositeRoutePlatformOptions = computed(() => CONCRETE_PLATFORM_OPTIONS.filter(
  ({ value }) => value !== "openai_bps" || (compositeRouteEditingId.value !== null && compositeRouteForm.target_platform === value),
));

const compositeRouteEndpointOptions = computed(() => [
  { value: "any", label: t("admin.groups.compositeRoutes.endpoints.any") },
  {
    value: "messages",
    label: t("admin.groups.compositeRoutes.endpoints.messages"),
  },
  {
    value: "count_tokens",
    label: t("admin.groups.compositeRoutes.endpoints.countTokens"),
  },
  {
    value: "responses",
    label: t("admin.groups.compositeRoutes.endpoints.responses"),
  },
  {
    value: "chat_completions",
    label: t("admin.groups.compositeRoutes.endpoints.chatCompletions"),
  },
  {
    value: "embeddings",
    label: t("admin.groups.compositeRoutes.endpoints.embeddings"),
  },
  { value: "images", label: t("admin.groups.compositeRoutes.endpoints.images") },
  { value: "gemini", label: t("admin.groups.compositeRoutes.endpoints.gemini") },
]);

const compositeRouteMatchOptions = computed(() => [
  { value: "exact", label: t("admin.groups.compositeRoutes.match.exact") },
  { value: "prefix", label: t("admin.groups.compositeRoutes.match.prefix") },
]);

const editStatusOptions = computed(() => [
  { value: "active", label: t("admin.accounts.status.active") },
  { value: "inactive", label: t("admin.accounts.status.inactive") },
]);

const subscriptionTypeOptions = computed(() => [
  { value: "standard", label: t("admin.groups.subscription.standard") },
  { value: "subscription", label: t("admin.groups.subscription.subscription") },
]);

// 降级分组选项（创建时）- 仅包含 anthropic 平台且未启用 claude_code_only 的分组
const fallbackGroupOptions = computed(() => {
  const options: { value: number | null; label: string }[] = [
    { value: null, label: t("admin.groups.claudeCode.noFallback") },
  ];
  const eligibleGroups = editorGroupOptions.value.filter(
    (g) =>
      g.platform === "anthropic" &&
      !g.claude_code_only &&
      g.status === "active",
  );
  eligibleGroups.forEach((g) => {
    options.push({ value: g.id, label: g.name });
  });
  return options;
});

// 降级分组选项（编辑时）- 排除自身
const fallbackGroupOptionsForEdit = computed(() => {
  const options: { value: number | null; label: string }[] = [
    { value: null, label: t("admin.groups.claudeCode.noFallback") },
  ];
  const currentId = editingGroup.value?.id;
  const eligibleGroups = editorGroupOptions.value.filter(
    (g) =>
      g.platform === "anthropic" &&
      !g.claude_code_only &&
      g.status === "active" &&
      g.id !== currentId,
  );
  eligibleGroups.forEach((g) => {
    options.push({ value: g.id, label: g.name });
  });
  return options;
});

// 无效请求兜底分组选项（创建时）- 仅包含 anthropic 平台、非订阅且未配置兜底的分组
const invalidRequestFallbackOptions = computed(() => {
  const options: { value: number | null; label: string }[] = [
    { value: null, label: t("admin.groups.invalidRequestFallback.noFallback") },
  ];
  const eligibleGroups = editorGroupOptions.value.filter(
    (g) =>
      g.platform === "anthropic" &&
      g.status === "active" &&
      g.subscription_type !== "subscription" &&
      g.fallback_group_id_on_invalid_request === null,
  );
  eligibleGroups.forEach((g) => {
    options.push({ value: g.id, label: g.name });
  });
  return options;
});

// 无效请求兜底分组选项（编辑时）- 排除自身
const invalidRequestFallbackOptionsForEdit = computed(() => {
  const options: { value: number | null; label: string }[] = [
    { value: null, label: t("admin.groups.invalidRequestFallback.noFallback") },
  ];
  const currentId = editingGroup.value?.id;
  const eligibleGroups = editorGroupOptions.value.filter(
    (g) =>
      g.platform === "anthropic" &&
      g.status === "active" &&
      g.subscription_type !== "subscription" &&
      g.fallback_group_id_on_invalid_request === null &&
      g.id !== currentId,
  );
  eligibleGroups.forEach((g) => {
    options.push({ value: g.id, label: g.name });
  });
  return options;
});

const canCopyAccountsFromGroup = (targetPlatform: GroupPlatform, sourcePlatform: GroupPlatform) =>
  targetPlatform === "composite" || sourcePlatform === targetPlatform;

const copyAccountsGroupLabel = (g: AdminGroup) => {
  const count = g.account_count || 0;
  const platform = t("admin.groups.platforms." + g.platform, platformLabel(g.platform));
  return `${g.name} - ${platform} (${t("admin.groups.accountsCount", { count })})`;
};

// 复制账号的源分组选项（创建时）- 相同平台；composite 分组可汇总各平台账号
const copyAccountsGroupOptions = computed(() => {
  const eligibleGroups = editorGroupOptions.value.filter(
    (g) =>
      canCopyAccountsFromGroup(createForm.platform, g.platform) &&
      (g.account_count || 0) > 0,
  );
  return eligibleGroups.map((g) => ({
    value: g.id,
    label: copyAccountsGroupLabel(g),
  }));
});

// 复制账号的源分组选项（编辑时）- 相同平台；composite 分组可汇总各平台账号，排除自身
const copyAccountsGroupOptionsForEdit = computed(() => {
  const currentId = editingGroup.value?.id;
  const eligibleGroups = editorGroupOptions.value.filter(
    (g) =>
      canCopyAccountsFromGroup(editForm.platform, g.platform) &&
      (g.account_count || 0) > 0 &&
      g.id !== currentId,
  );
  return eligibleGroups.map((g) => ({
    value: g.id,
    label: copyAccountsGroupLabel(g),
  }));
});

const groups = ref<AdminGroup[]>([]);
const editorGroupOptions = ref<AdminGroup[]>([]);
const groupOptionsLoading = ref(false);
const groupTable = ref<HTMLElement | null>(null);
const loading = ref(false);
const listFailed = ref(false);
const searchPending = ref(false);
const listBusy = computed(() => loading.value || searchPending.value);
type GroupUsageSummary = {
  today_cost: number;
  yesterday_cost: number;
  total_cost: number;
};

const usageMap = ref<Map<number, GroupUsageSummary>>(new Map());
const usageLoading = ref(false);
const usageReady = ref(false);
const capacityMap = ref<
  Map<
    number,
    {
      concurrencyUsed: number;
      concurrencyMax: number;
      sessionsUsed: number;
      sessionsMax: number;
      rpmUsed: number;
      rpmMax: number;
    }
  >
>(new Map());
const searchQuery = ref("");
const filters = reactive({
  platform: "",
  status: "",
  is_exclusive: "",
});
const hasFilters = computed(() => Boolean(searchQuery.value.trim() || filters.platform || filters.status || filters.is_exclusive));
const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
});
const sortVersion = ref(0);
const sortState = reactive({
  sort_by: "sort_order",
  sort_order: "asc" as "asc" | "desc",
});

let abortController: AbortController | null = null;

const showCreateModal = ref(false);
const showEditModal = ref(false);
const showDeleteDialog = ref(false);
const pendingLiveForm = ref<"create" | "edit" | null>(null);
let liveToggleVersion = 0;
const showUnsupportedLiveConfirm = computed(
  () => pendingLiveForm.value !== null,
);
const liveCapability = ref<{ supported: boolean; reason?: string } | null>(null);
let liveCapabilityRequest: Promise<{
  supported: boolean;
  reason?: string;
}> | null = null;
const showSortModal = ref(false);
const submitting = ref(false);
const sortSubmitting = ref(false);
const sortLoading = ref(false);
const initialSortIds = ref<number[]>([]);
const sortChanged = computed(() => sortableGroups.value.some((group, index) => group.id !== initialSortIds.value[index]));
const deleting = ref(false);
const editingGroup = ref<AdminGroup | null>(null);
const deletingGroup = ref<AdminGroup | null>(null);
const duplicatingGroupIds = reactive(new Set<number>());
const showRateMultipliersModal = ref(false);
const rateMultipliersGroup = ref<AdminGroup | null>(null);
const showRPMOverridesModal = ref(false);
const rpmOverridesGroup = ref<AdminGroup | null>(null);
const sortableGroups = ref<AdminGroup[]>([]);
type ConcreteGroupPlatform = Exclude<GroupPlatform, "composite">;
type CompositeRouteFormState = {
  public_model: string;
  match_type: CompositeRouteMatchType;
  target_platform: ConcreteGroupPlatform;
  upstream_model: string;
  endpoint: CompositeRouteEndpoint;
  priority: number;
  enabled: boolean;
  notes: string;
};

const showCompositeRoutesModal = ref(false);
const compositeRoutesGroup = ref<AdminGroup | null>(null);
const compositeRoutes = ref<CompositeModelRoute[]>([]);
const compositeRoutesLoading = ref(false);
const compositeRouteSaving = ref(false);
const compositeRouteEditingId = ref<number | null>(null);
const compositePreviewModel = ref("");
const compositePreviewEndpoint = ref<CompositeRouteEndpoint>("any");
const compositePreviewLoading = ref(false);
const compositePreviewDecision = ref<CompositeRouteDecision | null>(null);
const compositeRouteForm = reactive<CompositeRouteFormState>({
  public_model: "",
  match_type: "exact",
  target_platform: "openai",
  upstream_model: "",
  endpoint: "any",
  priority: 100,
  enabled: true,
  notes: "",
});
const createMessagesDispatchDefaults = createDefaultMessagesDispatchFormState();
const editMessagesDispatchDefaults = createDefaultMessagesDispatchFormState();
const createModelAllowlistState = reactive(createInitialModelAllowlistState());
const editModelAllowlistState = reactive(createInitialModelAllowlistState());
const createModelAllowlistLoading = ref(false);
const editModelAllowlistLoading = ref(false);
type ReasoningEffortPolicyFieldsExpose = {
  validate: () => boolean;
  resetValidation: () => void;
};
const createReasoningEffortPolicyRef = ref<ReasoningEffortPolicyFieldsExpose | null>(null);
const editReasoningEffortPolicyRef = ref<ReasoningEffortPolicyFieldsExpose | null>(null);

// 固定账号获取 Codex Model Manifest（仅 openai 分组编辑对话框）
type CodexManifestAccountsFieldExpose = {
  validate: () => boolean;
  resetValidation: () => void;
};
const editCodexManifestRef = ref<CodexManifestAccountsFieldExpose | null>(null);
const createCodexManifestDefaults = (): CodexModelsManifestConfig => ({
  enabled: false,
  account_ids: [],
  fallback_to_scheduler: false,
  keep_hidden_auto_modes: false,
});
const editCodexManifestConfig = ref<CodexModelsManifestConfig>(createCodexManifestDefaults());
const editCodexManifestAccountNames = ref<Record<number, string>>({});
const modelAllowlistCandidatesTracker = createModelAllowlistCandidatesTracker();
const createModelAllowlistSelectedCount = computed(
  () => createModelAllowlistState.items.filter((item) => item.selected).length,
);
const editModelAllowlistSelectedCount = computed(
  () => editModelAllowlistState.items.filter((item) => item.selected).length,
);
const createAllowlistCustomEntry = ref("");
const editAllowlistCustomEntry = ref("");
const createAllowlistCustomErrorKey = ref<string | null>(null);
const editAllowlistCustomErrorKey = ref<string | null>(null);
const submitCreateAllowlistCustomEntry = () => {
  const error = addCustomModelAllowlistItem(
    createModelAllowlistState,
    createAllowlistCustomEntry.value,
  );
  if (error === null) {
    createAllowlistCustomEntry.value = "";
    createAllowlistCustomErrorKey.value = null;
  } else {
    createAllowlistCustomErrorKey.value = `admin.groups.modelAllowlist.errors.${error}`;
  }
};
const submitEditAllowlistCustomEntry = () => {
  const error = addCustomModelAllowlistItem(
    editModelAllowlistState,
    editAllowlistCustomEntry.value,
  );
  if (error === null) {
    editAllowlistCustomEntry.value = "";
    editAllowlistCustomErrorKey.value = null;
  } else {
    editAllowlistCustomErrorKey.value = `admin.groups.modelAllowlist.errors.${error}`;
  }
};

const createForm = reactive({
  name: "",
  description: "",
  i18n: {} as GroupI18n,
  platform: "anthropic" as GroupPlatform,
  rate_multiplier: 1.0,
  is_exclusive: false,
  subscription_type: "standard" as SubscriptionType,
  daily_limit_usd: null as number | null,
  weekly_limit_usd: null as number | null,
  monthly_limit_usd: null as number | null,
  long_context_pricing_enabled: true,
  force_openai_fast: false,
  force_openai_ultrafast: false,
  free_openai_fast: false,
  model_pricing: [] as PricingFormEntry[],
  // 图片生成计费配置
  allow_image_generation: false,
  allow_batch_image_generation: false,
  image_count_billing: false,
  image_rate_independent: false,
  image_rate_multiplier: 1,
  batch_image_discount_multiplier: 0.5,
  batch_image_hold_multiplier: 0.6,
  image_price_1k: null as number | null,
  image_price_2k: null as number | null,
  image_price_4k: null as number | null,
  // 视频生成计费配置（仅 Grok 平台）
  video_rate_independent: false,
  video_rate_multiplier: 1,
  video_price_480p: null as number | null,
  video_price_720p: null as number | null,
  video_price_1080p: null as number | null,
  video_model_prices: createVideoModelPricesForm(),
  // Codex 网页搜索按次计费（仅 openai 平台使用）；null = 使用默认价 0.01
  web_search_price_per_call: null as number | null,
  search_price_per_1k: null as number | null,
  audio_realtime_price_per_min: null as number | null,
  audio_tts_price_per_million_chars: null as number | null,
  audio_stt_price_per_hour: null as number | null,
  // 高峰时段倍率配置
  peak_rate_enabled: false,
  peak_start: "",
  peak_end: "",
  peak_rate_multiplier: 1.0,
  // 分组利润控制（五个 token 平台）；界面按百分比输入，提交时转小数
  profit_control_enabled: false,
  profit_min_margin_percent: 0,
  profit_safety_buffer_percent: 0,
  // Claude Code 客户端限制（仅 anthropic 平台使用）
  bridge_required: false,
  claude_code_only: false,
  allow_claude_desktop: false,
  prefer_soonest_weekly_reset: true,
  fallback_group_id: null as number | null,
  fallback_group_id_on_invalid_request: null as number | null,
  // OpenAI Messages 调度配置（仅 openai 平台使用）
  allow_messages_dispatch: false,
  allow_live: false,
  opus_mapped_model: createMessagesDispatchDefaults.opus_mapped_model,
  sonnet_mapped_model: createMessagesDispatchDefaults.sonnet_mapped_model,
  haiku_mapped_model: createMessagesDispatchDefaults.haiku_mapped_model,
  exact_model_mappings: [] as MessagesDispatchMappingRow[],
  // 账号过滤控制（OpenAI/Antigravity 平台）
  require_oauth_only: false,
  require_privacy_set: false,
  // 模型路由开关
  model_routing_enabled: false,
  // 支持的模型系列（仅 antigravity 平台）
  supported_model_scopes: ["claude", "gemini_text", "gemini_image"] as string[],
  // MCP XML 协议注入开关（仅 antigravity 平台）
  mcp_xml_inject: true,
  // 从分组复制账号
  copy_accounts_from_group_ids: [] as number[],
  // 分组级 RPM 限制（每用户每分钟最大请求数；0 = 不限制）
  rpm_limit: 0 as number,
  max_reasoning_effort: "",
  max_reasoning_effort_over_limit: reasoningEffortOverLimitDowngrade,
  reasoning_effort_mappings: [] as ReasoningEffortMappingRow[],
});

// 简单账号类型（用于模型路由选择）
interface SimpleAccount {
  id: number;
  name: string;
}

// 模型路由规则类型
interface ModelRoutingRule {
  pattern: string;
  accounts: SimpleAccount[]; // 选中的账号对象数组
}

// 创建表单的模型路由规则
const createModelRoutingRules = ref<ModelRoutingRule[]>([]);

// 编辑表单的模型路由规则
const editModelRoutingRules = ref<ModelRoutingRule[]>([]);

// 规则对象稳定 key（避免使用 index 导致状态错位）
const resolveCreateRuleKey =
  createStableObjectKeyResolver<ModelRoutingRule>("create-rule");
const resolveEditRuleKey =
  createStableObjectKeyResolver<ModelRoutingRule>("edit-rule");
const resolveCreateMessagesDispatchRowKey =
  createStableObjectKeyResolver<MessagesDispatchMappingRow>(
    "create-messages-dispatch-row",
  );
const resolveEditMessagesDispatchRowKey =
  createStableObjectKeyResolver<MessagesDispatchMappingRow>(
    "edit-messages-dispatch-row",
  );

const getCreateRuleRenderKey = (rule: ModelRoutingRule) =>
  resolveCreateRuleKey(rule);
const getEditRuleRenderKey = (rule: ModelRoutingRule) =>
  resolveEditRuleKey(rule);
const getCreateMessagesDispatchRowKey = (row: MessagesDispatchMappingRow) =>
  resolveCreateMessagesDispatchRowKey(row);
const getEditMessagesDispatchRowKey = (row: MessagesDispatchMappingRow) =>
  resolveEditMessagesDispatchRowKey(row);

const getCreateRuleSearchKey = (rule: ModelRoutingRule) =>
  `create-${resolveCreateRuleKey(rule)}`;
const getEditRuleSearchKey = (rule: ModelRoutingRule) =>
  `edit-${resolveEditRuleKey(rule)}`;

const getRuleSearchKey = (rule: ModelRoutingRule, isEdit: boolean = false) => {
  return isEdit ? getEditRuleSearchKey(rule) : getCreateRuleSearchKey(rule);
};

// 账号搜索相关状态
const accountSearchKeyword = ref<Record<string, string>>({});
const accountSearchResults = ref<Record<string, SimpleAccount[]>>({});
const showAccountDropdown = ref<Record<string, boolean>>({});

const clearAccountSearchStateByKey = (key: string) => {
  delete accountSearchKeyword.value[key];
  delete accountSearchResults.value[key];
  delete showAccountDropdown.value[key];
};

const clearAllAccountSearchState = () => {
  accountSearchKeyword.value = {};
  accountSearchResults.value = {};
  showAccountDropdown.value = {};
};

const accountSearchRunner = useKeyedDebouncedSearch<SimpleAccount[]>({
  delay: 300,
  search: async (keyword, { signal }) => {
    const res = await adminAPI.accounts.list(
      1,
      20,
      {
        search: keyword,
        platform: "anthropic",
      },
      { signal },
    );
    return res.items.map((account) => ({ id: account.id, name: account.name }));
  },
  onSuccess: (key, result) => {
    accountSearchResults.value[key] = result;
  },
  onError: (key) => {
    accountSearchResults.value[key] = [];
  },
});

// 搜索账号（仅限 anthropic 平台）
const searchAccounts = (key: string) => {
  accountSearchRunner.trigger(key, accountSearchKeyword.value[key] || "");
};

const searchAccountsByRule = (
  rule: ModelRoutingRule,
  isEdit: boolean = false,
) => {
  searchAccounts(getRuleSearchKey(rule, isEdit));
};

// 选择账号
const selectAccount = (
  rule: ModelRoutingRule,
  account: SimpleAccount,
  isEdit: boolean = false,
) => {
  if (!rule) return;

  // 检查是否已选择
  if (!rule.accounts.some((a) => a.id === account.id)) {
    rule.accounts.push(account);
  }

  // 清空搜索
  const key = getRuleSearchKey(rule, isEdit);
  accountSearchKeyword.value[key] = "";
  showAccountDropdown.value[key] = false;
};

// 移除已选账号
const removeSelectedAccount = (
  rule: ModelRoutingRule,
  accountId: number,
  _isEdit: boolean = false,
) => {
  if (!rule) return;

  rule.accounts = rule.accounts.filter((a) => a.id !== accountId);
};

// 切换创建表单的模型系列选择
const toggleCreateScope = (scope: string) => {
  const idx = createForm.supported_model_scopes.indexOf(scope);
  if (idx === -1) {
    createForm.supported_model_scopes.push(scope);
  } else {
    createForm.supported_model_scopes.splice(idx, 1);
  }
};

// 切换编辑表单的模型系列选择
const toggleEditScope = (scope: string) => {
  const idx = editForm.supported_model_scopes.indexOf(scope);
  if (idx === -1) {
    editForm.supported_model_scopes.push(scope);
  } else {
    editForm.supported_model_scopes.splice(idx, 1);
  }
};

// 处理账号搜索输入框聚焦
const onAccountSearchFocus = (
  rule: ModelRoutingRule,
  isEdit: boolean = false,
) => {
  const key = getRuleSearchKey(rule, isEdit);
  showAccountDropdown.value[key] = true;
  // 如果没有搜索结果，触发一次搜索
  if (!accountSearchResults.value[key]?.length) {
    searchAccounts(key);
  }
};

// 添加创建表单的路由规则
const addCreateRoutingRule = () => {
  createModelRoutingRules.value.push({ pattern: "", accounts: [] });
};

// 删除创建表单的路由规则
const removeCreateRoutingRule = (rule: ModelRoutingRule) => {
  const index = createModelRoutingRules.value.indexOf(rule);
  if (index === -1) return;

  const key = getCreateRuleSearchKey(rule);
  accountSearchRunner.clearKey(key);
  clearAccountSearchStateByKey(key);
  createModelRoutingRules.value.splice(index, 1);
};

// 添加编辑表单的路由规则
const addEditRoutingRule = () => {
  editModelRoutingRules.value.push({ pattern: "", accounts: [] });
};

// 删除编辑表单的路由规则
const removeEditRoutingRule = (rule: ModelRoutingRule) => {
  const index = editModelRoutingRules.value.indexOf(rule);
  if (index === -1) return;

  const key = getEditRuleSearchKey(rule);
  accountSearchRunner.clearKey(key);
  clearAccountSearchStateByKey(key);
  editModelRoutingRules.value.splice(index, 1);
};

const resetModelAllowlistState = (
  state: typeof createModelAllowlistState,
  config?: Parameters<typeof createInitialModelAllowlistState>[0],
) => {
  const fresh = createInitialModelAllowlistState(config);
  state.enabled = fresh.enabled;
  state.savedModels = fresh.savedModels;
  state.items = fresh.items;
};

const loadModelAllowlistCandidates = async (
  mode: "create" | "edit",
  groupID: number,
  platform: GroupPlatform,
) => {
  if (authStore.isSimpleMode) return;
  const request = { mode, groupID, platform };
  const requestID = modelAllowlistCandidatesTracker.next(request);
  const state = mode === "create" ? createModelAllowlistState : editModelAllowlistState;
  const loadingRef = mode === "create" ? createModelAllowlistLoading : editModelAllowlistLoading;
  loadingRef.value = true;
  try {
    const models = await adminAPI.groups.getModelAllowlistCandidates(groupID, platform);
    if (!modelAllowlistCandidatesTracker.isCurrent(requestID, request)) {
      return;
    }
    setModelAllowlistCandidates(state, models);
  } catch (error) {
    if (!modelAllowlistCandidatesTracker.isCurrent(requestID, request)) {
      return;
    }
    console.error("Error loading group models list candidates:", error);
  } finally {
    if (modelAllowlistCandidatesTracker.isCurrent(requestID, request)) {
      loadingRef.value = false;
    }
  }
};

const moveCreateModelAllowlistItem = (fromIndex: number, toIndex: number) => {
  moveModelAllowlistItem(createModelAllowlistState, fromIndex, toIndex);
};

const moveEditModelAllowlistItem = (fromIndex: number, toIndex: number) => {
  moveModelAllowlistItem(editModelAllowlistState, fromIndex, toIndex);
};

// 将 UI 格式的路由规则转换为 API 格式
const convertRoutingRulesToApiFormat = (
  rules: ModelRoutingRule[],
): Record<string, number[]> | null => {
  const result: Record<string, number[]> = {};
  let hasValidRules = false;

  for (const rule of rules) {
    const pattern = rule.pattern.trim();
    if (!pattern) continue;

    const accountIds = rule.accounts.map((a) => a.id).filter((id) => id > 0);

    if (accountIds.length > 0) {
      result[pattern] = accountIds;
      hasValidRules = true;
    }
  }

  return hasValidRules ? result : null;
};

const toRoutingRules = (apiFormat: Record<string, number[]> | null): ModelRoutingRule[] =>
  Object.entries(apiFormat ?? {}).map(([pattern, ids]) => ({
    pattern,
    accounts: ids.map((id) => ({ id, name: `#${id}` })),
  }));

// 先按 ID 回显路由，账号名称加载完成后只补显示文本，不覆盖正在编辑的规则。
const loadEditAccountNames = async (ids: Set<number>, isCurrentEdit: () => boolean) => {
  for (const id of ids) {
    if (!isCurrentEdit()) return;
    try {
      const { name } = await adminAPI.accounts.getById(id);
      if (!isCurrentEdit()) return;
      for (const rule of editModelRoutingRules.value) {
        for (const account of rule.accounts) {
          if (account.id === id) account.name = name;
        }
      }
      if (editCodexManifestConfig.value.account_ids.includes(id)) {
        editCodexManifestAccountNames.value = { ...editCodexManifestAccountNames.value, [id]: name };
      }
    } catch {
      // 已删除或暂时不可用的账号保留 ID 供管理员识别。
    }
  }
};

const editForm = reactive({
  name: "",
  description: "",
  i18n: {} as GroupI18n,
  platform: "anthropic" as GroupPlatform,
  rate_multiplier: 1.0,
  is_exclusive: false,
  status: "active" as "active" | "inactive",
  subscription_type: "standard" as SubscriptionType,
  daily_limit_usd: null as number | null,
  weekly_limit_usd: null as number | null,
  monthly_limit_usd: null as number | null,
  long_context_pricing_enabled: true,
  force_openai_fast: false,
  force_openai_ultrafast: false,
  free_openai_fast: false,
  model_pricing: [] as PricingFormEntry[],
  // 图片生成计费配置
  allow_image_generation: false,
  allow_batch_image_generation: false,
  image_count_billing: false,
  image_rate_independent: false,
  image_rate_multiplier: 1,
  batch_image_discount_multiplier: 0.5,
  batch_image_hold_multiplier: 0.6,
  image_price_1k: null as number | null,
  image_price_2k: null as number | null,
  image_price_4k: null as number | null,
  // 视频生成计费配置（仅 Grok 平台）
  video_rate_independent: false,
  video_rate_multiplier: 1,
  video_price_480p: null as number | null,
  video_price_720p: null as number | null,
  video_price_1080p: null as number | null,
  video_model_prices: createVideoModelPricesForm(),
  // Codex 网页搜索按次计费（仅 openai 平台使用）；null = 使用默认价 0.01
  web_search_price_per_call: null as number | null,
  search_price_per_1k: null as number | null,
  audio_realtime_price_per_min: null as number | null,
  audio_tts_price_per_million_chars: null as number | null,
  audio_stt_price_per_hour: null as number | null,
  // 高峰时段倍率配置
  peak_rate_enabled: false,
  peak_start: "",
  peak_end: "",
  peak_rate_multiplier: 1.0,
  // 分组利润控制（五个 token 平台）；界面按百分比输入，提交时转小数
  profit_control_enabled: false,
  profit_min_margin_percent: 0,
  profit_safety_buffer_percent: 0,
  // Claude Code 客户端限制（仅 anthropic 平台使用）
  bridge_required: false,
  claude_code_only: false,
  allow_claude_desktop: false,
  prefer_soonest_weekly_reset: true,
  fallback_group_id: null as number | null,
  fallback_group_id_on_invalid_request: null as number | null,
  // OpenAI Messages 调度配置（仅 openai 平台使用）
  allow_messages_dispatch: false,
  allow_live: false,
  default_mapped_model: '',
  opus_mapped_model: editMessagesDispatchDefaults.opus_mapped_model,
  sonnet_mapped_model: editMessagesDispatchDefaults.sonnet_mapped_model,
  haiku_mapped_model: editMessagesDispatchDefaults.haiku_mapped_model,
  exact_model_mappings: [] as MessagesDispatchMappingRow[],
  // 账号过滤控制（OpenAI/Antigravity 平台）
  require_oauth_only: false,
  require_privacy_set: false,
  // 模型路由开关
  model_routing_enabled: false,
  // 支持的模型系列（仅 antigravity 平台）
  supported_model_scopes: ["claude", "gemini_text", "gemini_image"] as string[],
  // MCP XML 协议注入开关（仅 antigravity 平台）
  mcp_xml_inject: true,
  // 从分组复制账号
  copy_accounts_from_group_ids: [] as number[],
  // 分组级 RPM 限制（每用户每分钟最大请求数；0 = 不限制）
  rpm_limit: 0 as number,
  max_reasoning_effort: "",
  max_reasoning_effort_over_limit: reasoningEffortOverLimitDowngrade,
  reasoning_effort_mappings: [] as ReasoningEffortMappingRow[],
});

type ImagePricingFormState = {
  platform: GroupPlatform;
  allow_image_generation: boolean;
  allow_batch_image_generation: boolean;
  image_count_billing: boolean;
  rate_multiplier: number;
  image_rate_independent: boolean;
  image_rate_multiplier: number;
  batch_image_discount_multiplier: number;
  batch_image_hold_multiplier: number;
  image_price_1k: number | string | null;
  image_price_2k: number | string | null;
  image_price_4k: number | string | null;
  peak_rate_enabled: boolean;
  peak_start: string;
  peak_end: string;
  peak_rate_multiplier: number;
};

type VideoPricingFormState = {
  platform: GroupPlatform;
  rate_multiplier: number;
  video_rate_independent: boolean;
  video_rate_multiplier: number;
  video_price_480p: number | string | null;
  video_price_720p: number | string | null;
  video_price_1080p: number | string | null;
};

const imagePricingTiers = [
  { key: "image_price_1k", label: "1K" },
  { key: "image_price_2k", label: "2K" },
  { key: "image_price_4k", label: "4K" },
] as const;

const videoPricingTiers = [
  { key: "video_price_480p", label: "480p" },
  { key: "video_price_720p", label: "720p" },
  { key: "video_price_1080p", label: "1080p" },
] as const;

const normalizePreviewNumber = (value: number | string | null | undefined, fallback = 0) => {
  if (value === null || value === undefined || value === "") {
    return fallback;
  }
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
};

const parsePreviewPrice = (value: number | string | null | undefined) => {
  if (value === null || value === undefined || value === "") {
    return null;
  }
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : null;
};

const formatImagePricePreview = (value: number | string | null | undefined) => {
  if (value === null || value === undefined || value === "") {
    return t("admin.groups.imagePricing.notConfigured");
  }
  const price = Number(value);
  if (!Number.isFinite(price) || price < 0) {
    return t("admin.groups.imagePricing.notConfigured");
  }
  return `$${price.toFixed(6).replace(/0+$/, "").replace(/\.$/, "")}`;
};

const formatVideoPricePreview = (value: number | string | null | undefined) => {
  if (value === null || value === undefined || value === "") {
    return t("admin.groups.videoPricing.notConfigured");
  }
  const price = Number(value);
  if (!Number.isFinite(price) || price < 0) {
    return t("admin.groups.videoPricing.notConfigured");
  }
  return `$${price.toFixed(6).replace(/0+$/, "").replace(/\.$/, "")}`;
};

const buildImageFinalPricePreview = (form: ImagePricingFormState) => {
  const imageMultiplier = form.image_rate_independent
    ? normalizePreviewNumber(form.image_rate_multiplier, 1)
    : normalizePreviewNumber(form.rate_multiplier, 1);
  const multiplier = imageMultiplier;
  return imagePricingTiers.map((tier) => {
    const basePrice =
      parsePreviewPrice(form[tier.key]) ??
      getDefaultImagePreviewPrice(form.platform, tier.key);
    return {
      label: tier.label,
      value: basePrice !== null
        ? formatImagePricePreview(basePrice * multiplier)
        : t("admin.groups.imagePricing.notConfigured"),
    };
  });
};

const buildVideoFinalPricePreview = (form: VideoPricingFormState) => {
  const multiplier = form.video_rate_independent
    ? normalizePreviewNumber(form.video_rate_multiplier, 1)
    : normalizePreviewNumber(form.rate_multiplier, 1);
  return videoPricingTiers.map((tier) => {
    const basePrice =
      parsePreviewPrice(form[tier.key]) ??
      getDefaultVideoPreviewPrice(form.platform, tier.key);
    return {
      label: tier.label,
      value: basePrice !== null
        ? formatVideoPricePreview(basePrice * multiplier)
        : t("admin.groups.videoPricing.notConfigured"),
    };
  });
};

const createImageFinalPricePreview = computed(() =>
  buildImageFinalPricePreview(createForm),
);
const editImageFinalPricePreview = computed(() =>
  buildImageFinalPricePreview(editForm),
);
const createVideoFinalPricePreview = computed(() =>
  buildVideoFinalPricePreview(createForm),
);
const editVideoFinalPricePreview = computed(() =>
  buildVideoFinalPricePreview(editForm),
);

// Codex 网页搜索单次默认价（与后端 defaultWebSearchPricePerCall 一致，官方 $10/1000 次）
const DEFAULT_WEB_SEARCH_PRICE_PER_CALL = 0.01;

const buildWebSearchFinalPricePreview = (form: {
  web_search_price_per_call: number | string | null;
  rate_multiplier: number | string | null;
}) => {
  const basePrice =
    parsePreviewPrice(form.web_search_price_per_call) ??
    DEFAULT_WEB_SEARCH_PRICE_PER_CALL;
  const multiplier = normalizePreviewNumber(form.rate_multiplier, 1);
  return formatImagePricePreview(basePrice * multiplier);
};

const createWebSearchFinalPricePreview = computed(() =>
  buildWebSearchFinalPricePreview(createForm),
);
const editWebSearchFinalPricePreview = computed(() =>
  buildWebSearchFinalPricePreview(editForm),
);

const resetDisabledBatchImagePricing = (
  form: Pick<
    ImagePricingFormState,
    | "platform"
    | "allow_image_generation"
    | "allow_batch_image_generation"
    | "image_count_billing"
    | "batch_image_discount_multiplier"
    | "batch_image_hold_multiplier"
  >,
) => {
  if (form.platform !== "gemini" || !form.allow_image_generation) {
    form.allow_batch_image_generation = false;
  }
  if (!form.allow_batch_image_generation) {
    form.batch_image_discount_multiplier = 0.5;
    form.batch_image_hold_multiplier = 0.6;
  }
  if (
    !form.allow_image_generation ||
    (form.platform !== "composite" && form.platform !== "openai")
  ) {
    form.image_count_billing = false;
  }
};

// 根据分组类型返回不同的删除确认消息
const deleteConfirmMessage = computed(() => {
  if (!deletingGroup.value) {
    return "";
  }
  if (deletingGroup.value.subscription_type === "subscription") {
    return t("admin.groups.deleteConfirmSubscription", {
      name: deletingGroup.value.name,
    });
  }
  return t("admin.groups.deleteConfirm", { name: deletingGroup.value.name });
});

const loadLiveCapability = async () => {
  if (liveCapability.value) return liveCapability.value;
  if (!liveCapabilityRequest) {
    liveCapabilityRequest = adminAPI.groups
      .getLiveCapability()
      .catch(() => ({ supported: false }))
      .finally(() => {
        liveCapabilityRequest = null;
      });
  }
  liveCapability.value = await liveCapabilityRequest;
  return liveCapability.value ?? { supported: false };
};

const toggleLive = async (target: "create" | "edit") => {
  const version = ++liveToggleVersion;
  const form = target === "create" ? createForm : editForm;
  if (form.allow_live) {
    form.allow_live = false;
    return;
  }
  const capability = await loadLiveCapability();
  if (version !== liveToggleVersion || !supportsLivePlatform(form.platform) || submitting.value) return;
  if (capability.supported) {
    form.allow_live = true;
    return;
  }
  pendingLiveForm.value = target;
};

const confirmUnsupportedLive = () => {
  if (pendingLiveForm.value === "create") createForm.allow_live = true;
  if (pendingLiveForm.value === "edit") editForm.allow_live = true;
  pendingLiveForm.value = null;
};

const cancelUnsupportedLive = () => {
  pendingLiveForm.value = null;
};

const loadGroups = async () => {
  if (searchPending.value) pagination.page = 1;
  stopPendingSearch();
  if (abortController) {
    abortController.abort();
  }
  const currentController = new AbortController();
  abortController = currentController;
  const { signal } = currentController;
  loading.value = true;
  try {
    const response = await adminAPI.groups.list(
      pagination.page,
      pagination.page_size,
      {
        platform: (filters.platform as GroupPlatform) || undefined,
        status: filters.status === "active" || filters.status === "inactive" ? filters.status : undefined,
        is_exclusive: !authStore.isSimpleMode && filters.is_exclusive
          ? filters.is_exclusive === "true"
          : undefined,
        search: searchQuery.value.trim() || undefined,
        sort_by: sortState.sort_by,
        sort_order: sortState.sort_order,
      },
      { signal },
    );
    if (signal.aborted) return;
    const lastPage = Math.max(1, response.pages);
    if (pagination.page > lastPage) {
      pagination.page = lastPage;
      await loadGroups();
      return;
    }
    listFailed.value = false;
    groups.value = response.items;
    pagination.total = response.total;
    if (hasVisibleUsageSummaryConsumer.value) void loadUsageSummary();
    if (hasVisibleCapacityColumn.value) {
      loadCapacitySummary();
    }
  } catch (error: any) {
    if (
      signal.aborted ||
      error?.name === "AbortError" ||
      error?.code === "ERR_CANCELED"
    ) {
      return;
    }
    listFailed.value = true;
    groups.value = [];
    pagination.total = 0;
    appStore.showError(t("admin.groups.failedToLoad"));
    console.error("Error loading groups:", error);
  } finally {
    if (abortController === currentController && !signal.aborted) {
      loading.value = false;
    }
  }
};

const formatCost = (cost: number): string => {
  if (cost >= 1000) return cost.toFixed(0);
  if (cost >= 100) return cost.toFixed(1);
  return cost.toFixed(2);
};

const formatUsd = (cost: number | null | undefined): string =>
  `$${formatCost(cost ?? 0)}`;

const getQuotaUsageClass = (
  used: number,
  limit: number | null | undefined,
): string => {
  if (!limit || limit <= 0) {
    return "font-medium text-gray-700 dark:text-gray-300";
  }
  const ratio = used / limit;
  if (ratio >= 1) {
    return "font-semibold text-red-600 dark:text-red-400";
  }
  if (ratio >= 0.8) {
    return "font-semibold text-amber-600 dark:text-amber-400";
  }
  return "font-medium text-gray-700 dark:text-gray-300";
};

const loadUsageSummary = async () => {
  if (!hasVisibleUsageSummaryConsumer.value || usageLoading.value) return;
  usageLoading.value = true;
  try {
    const data = await adminAPI.groups.getUsageSummary();
    const map = new Map<number, GroupUsageSummary>();
    for (const item of data) {
      map.set(item.group_id, {
        today_cost: item.today_cost,
        yesterday_cost: item.yesterday_cost,
        total_cost: item.total_cost,
      });
    }
    usageMap.value = map;
    usageReady.value = true;
  } catch (error) {
    usageReady.value = false;
    console.error("Error loading group usage summary:", error);
  } finally {
    usageLoading.value = false;
  }
};

const loadCapacitySummary = async () => {
  if (!hasVisibleCapacityColumn.value) {
    return;
  }
  try {
    const data = await adminAPI.groups.getCapacitySummary();
    const map = new Map<
      number,
      {
        concurrencyUsed: number;
        concurrencyMax: number;
        sessionsUsed: number;
        sessionsMax: number;
        rpmUsed: number;
        rpmMax: number;
      }
    >();
    for (const item of data) {
      map.set(item.group_id, {
        concurrencyUsed: item.concurrency_used,
        concurrencyMax: item.concurrency_max,
        sessionsUsed: item.sessions_used,
        sessionsMax: item.sessions_max,
        rpmUsed: item.rpm_used,
        rpmMax: item.rpm_max,
      });
    }
    capacityMap.value = map;
  } catch (error) {
    console.error("Error loading group capacity summary:", error);
  }
};

let searchTimeout: ReturnType<typeof setTimeout> | undefined;
const stopPendingSearch = () => {
  clearTimeout(searchTimeout);
  searchTimeout = undefined;
  searchPending.value = false;
};

const scrollTableToTop = () => {
  const viewport = groupTable.value?.querySelector<HTMLElement>(".ant-table-content");
  if (viewport) viewport.scrollTop = 0;
};

const applyFilters = () => {
  pagination.page = 1;
  scrollTableToTop();
  void loadGroups();
};

const handleSearch = () => {
  stopPendingSearch();
  abortController?.abort();
  searchPending.value = true;
  searchTimeout = setTimeout(applyFilters, 300);
};

const updateFilter = (key: keyof typeof filters, value: unknown) => {
  filters[key] = typeof value === "string" ? value : "";
  applyFilters();
};

const resetFilters = () => {
  searchQuery.value = "";
  Object.assign(filters, { platform: "", status: "", is_exclusive: "" });
  applyFilters();
};

const handlePageChange = (page: number) => {
  pagination.page = page;
  scrollTableToTop();
  void loadGroups();
};

const handlePageSizeChange = (pageSize: number) => {
  pagination.page_size = pageSize;
  applyFilters();
};

const handleSort = (key: string, order: 'asc' | 'desc') => {
  sortState.sort_by = key;
  sortState.sort_order = order;
  applyFilters();
};

const loadEditorGroupOptions = async () => {
  if (authStore.isSimpleMode || groupOptionsLoading.value) return;
  groupOptionsLoading.value = true;
  editorGroupOptions.value = [];
  // 复制账号和兜底设置不能受列表分页或筛选影响。
  try {
    editorGroupOptions.value = await adminAPI.groups.getAllIncludingInactive();
  } catch (error) {
    editorGroupOptions.value = [];
    appStore.showError(t("admin.groups.editorGroupOptionsUnavailable"));
    console.error("Error loading group editor options:", error);
  } finally {
    groupOptionsLoading.value = false;
  }
};

const openCreateModal = () => {
  const platform = createPlatformOptions.value.find(({ value }) => value === filters.platform)?.value;
  showCreateModal.value = true;
  void loadEditorGroupOptions();
  if (platform && platform !== createForm.platform) {
    createForm.platform = platform;
  } else {
    void loadModelAllowlistCandidates("create", 0, createForm.platform);
  }
};

const closeCreateModal = () => {
  liveToggleVersion++;
  pendingLiveForm.value = null;
  showCreateModal.value = false;
  createModelRoutingRules.value.forEach((rule) => {
    accountSearchRunner.clearKey(getCreateRuleSearchKey(rule));
  });
  clearAllAccountSearchState();
  createForm.name = "";
  createForm.description = "";
  createForm.i18n = {};
  createForm.platform = "anthropic";
  createForm.rate_multiplier = 1.0;
  createForm.is_exclusive = false;
  createForm.subscription_type = "standard";
  createForm.daily_limit_usd = null;
  createForm.weekly_limit_usd = null;
  createForm.monthly_limit_usd = null;
  createForm.allow_image_generation = false;
  createForm.allow_batch_image_generation = false;
  createForm.image_count_billing = false;
  createForm.image_rate_independent = false;
  createForm.image_rate_multiplier = 1;
  createForm.batch_image_discount_multiplier = 0.5;
  createForm.batch_image_hold_multiplier = 0.6;
  createForm.image_price_1k = null;
  createForm.image_price_2k = null;
  createForm.image_price_4k = null;
  createForm.video_rate_independent = false;
  createForm.video_rate_multiplier = 1;
  createForm.video_price_480p = null;
  createForm.video_price_720p = null;
  createForm.video_price_1080p = null;
  createForm.video_model_prices = createVideoModelPricesForm();
  createForm.long_context_pricing_enabled = true;
  createForm.force_openai_fast = false;
  createForm.force_openai_ultrafast = false;
  createForm.free_openai_fast = false;
  createForm.model_pricing = [];
  createForm.web_search_price_per_call = null;
  createForm.search_price_per_1k = null;
  createForm.audio_realtime_price_per_min = null;
  createForm.audio_tts_price_per_million_chars = null;
  createForm.audio_stt_price_per_hour = null;
  createForm.peak_rate_enabled = false;
  createForm.peak_start = "";
  createForm.peak_end = "";
  createForm.peak_rate_multiplier = 1.0;
  createForm.profit_control_enabled = false;
  createForm.profit_min_margin_percent = 0;
  createForm.profit_safety_buffer_percent = 0;
  createForm.claude_code_only = false;
  createForm.bridge_required = false;
  createForm.allow_claude_desktop = false;
  createForm.prefer_soonest_weekly_reset = true;
  createForm.fallback_group_id = null;
  createForm.fallback_group_id_on_invalid_request = null;
  resetMessagesDispatchFormState(createForm);
  createForm.allow_live = false;
  createForm.require_oauth_only = false;
  createForm.require_privacy_set = false;
  createForm.supported_model_scopes = ["claude", "gemini_text", "gemini_image"];
  createForm.mcp_xml_inject = true;
  createForm.copy_accounts_from_group_ids = [];
  createForm.rpm_limit = 0;
  createForm.max_reasoning_effort = "";
  createForm.max_reasoning_effort_over_limit = reasoningEffortOverLimitDowngrade;
  createForm.reasoning_effort_mappings = [];
  createReasoningEffortPolicyRef.value?.resetValidation();
  resetModelAllowlistState(createModelAllowlistState);
  createModelRoutingRules.value = [];
};

const normalizeOptionalLimit = (
  value: number | string | null | undefined,
): number | null => {
  if (value === null || value === undefined) {
    return null;
  }

  if (typeof value === "string") {
    const trimmed = value.trim();
    if (!trimmed) {
      return null;
    }
    const parsed = Number(trimmed);
    return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
  }

  return Number.isFinite(value) && value > 0 ? value : null;
};

const normalizeRateMultiplier = (
  value: number | string | null | undefined,
): number => {
  if (value === null || value === undefined || value === "") {
    return 1;
  }
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : 1;
};

// 利润控制表单辅助（换算与校验逻辑见 groupsProfitControl.ts，便于单测）。
const percentToDecimal = profitPercentToDecimal;
const decimalToPercent = profitDecimalToPercent;

const validateProfitControlForm = (form: ProfitControlFormState): boolean => {
  const errorKey = validateProfitControlFormState(form);
  if (errorKey) {
    appStore.showError(t(`admin.groups.profitControl.${errorKey}`));
    return false;
  }
  return true;
};

const validateGroupReasoningMultipliers = (pricing: PricingFormEntry[]): boolean => {
  for (const entry of pricing) {
    const error = validateReasoningEffortMultipliers(entry.reasoning_effort_multipliers, t);
    if (error) {
      appStore.showError(`${entry.models.join(", ") || t("admin.channels.form.unnamed")}: ${error}`);
      return false;
    }
  }
  return true;
};

const handleCreateGroup = async () => {
  if (submitting.value) return;
  if (!createForm.name.trim()) {
    appStore.showError(t("admin.groups.nameRequired"));
    return;
  }
  if (
    supportsReasoningEffortPolicyPlatform(createForm.platform) &&
    createReasoningEffortPolicyRef.value &&
    !createReasoningEffortPolicyRef.value.validate()
  ) {
    return;
  }
  if (!validateProfitControlForm(createForm)) {
    return;
  }
  if (!validateGroupReasoningMultipliers(createForm.model_pricing)) return;
  // 模型白名单：开启且没有任何条目时阻止提交，与后端 400 对齐。
  if (
    createModelAllowlistState.enabled &&
    createModelAllowlistSelectedCount.value === 0
  ) {
    appStore.showError(t("admin.groups.modelAllowlist.emptySelectionError"));
    return;
  }
  submitting.value = true;
  try {
    const {
      video_model_prices: _createFormVideoModelPrices,
      ...createGroupForm
    } = createForm;
    const videoModelPrices = serializeVideoModelPrices(
      createForm.video_model_prices,
    );
    // 构建请求数据，包含模型路由配置
    const requestData = {
      ...createGroupForm,
      bridge_required: createForm.platform === 'anthropic' && createForm.bridge_required,
      allow_claude_desktop: createForm.platform === 'anthropic' && createForm.claude_code_only && createForm.allow_claude_desktop,
      prefer_soonest_weekly_reset: createForm.platform === 'anthropic' && createForm.prefer_soonest_weekly_reset,
      force_openai_fast: normalizeGroupOpenAIFast(
        createForm.platform,
        createForm.force_openai_fast,
      ),
      force_openai_ultrafast: normalizeGroupOpenAIFast(createForm.platform, createForm.force_openai_ultrafast),
      free_openai_fast: normalizeGroupOpenAIFast(
        createForm.platform,
        createForm.free_openai_fast,
      ),
      model_pricing: groupPricingToAPI(
        createForm.model_pricing,
        createForm.platform,
      ),
      daily_limit_usd: normalizeOptionalLimit(
        createForm.daily_limit_usd as number | string | null,
      ),
      weekly_limit_usd: normalizeOptionalLimit(
        createForm.weekly_limit_usd as number | string | null,
      ),
      monthly_limit_usd: normalizeOptionalLimit(
        createForm.monthly_limit_usd as number | string | null,
      ),
      ...(Object.keys(videoModelPrices).length > 0
        ? { video_model_prices: videoModelPrices }
        : {}),
      model_routing: convertRoutingRulesToApiFormat(
        createModelRoutingRules.value,
      ),
      model_allowlist: buildModelAllowlistConfig(createModelAllowlistState),
      // 创建时固定账号 manifest 固定发送关闭状态（后端创建路径禁止开启）
      codex_models_manifest_config: createCodexManifestDefaults(),
      supported_model_scopes: normalizeSupportedModelScopesForPlatform(
        createForm.platform,
        createForm.supported_model_scopes,
      ),
      messages_dispatch_model_config:
        createForm.platform === "openai"
          ? messagesDispatchFormStateToConfig({
              allow_messages_dispatch: createForm.allow_messages_dispatch,
              opus_mapped_model: createForm.opus_mapped_model,
              sonnet_mapped_model: createForm.sonnet_mapped_model,
              haiku_mapped_model: createForm.haiku_mapped_model,
              exact_model_mappings: createForm.exact_model_mappings,
            })
          : undefined,
      reasoning_effort_mappings: reasoningEffortMappingsToAPI(
        createForm.reasoning_effort_mappings,
      ),
      // 利润控制：界面百分比转小数提交；仅五个 token 平台可启用
      profit_control_enabled:
        isProfitControlPlatform(createForm.platform) &&
        createForm.profit_control_enabled,
      profit_min_margin: percentToDecimal(createForm.profit_min_margin_percent),
      profit_safety_buffer: percentToDecimal(
        createForm.profit_safety_buffer_percent,
      ),
    };
    delete (requestData as Record<string, unknown>).profit_min_margin_percent;
    delete (requestData as Record<string, unknown>).profit_safety_buffer_percent;
    // v-model.number 清空输入框时产生 ""，转为 null 让后端设为无限制
    const emptyToNull = (v: any) => (v === "" ? null : v);
    requestData.daily_limit_usd = emptyToNull(requestData.daily_limit_usd);
    requestData.weekly_limit_usd = emptyToNull(requestData.weekly_limit_usd);
    requestData.monthly_limit_usd = emptyToNull(requestData.monthly_limit_usd);
    requestData.image_rate_multiplier = normalizeRateMultiplier(
      requestData.image_rate_multiplier,
    );
    resetDisabledBatchImagePricing(requestData);
    requestData.batch_image_discount_multiplier = normalizeRateMultiplier(
      requestData.batch_image_discount_multiplier,
    );
    requestData.batch_image_hold_multiplier = normalizeRateMultiplier(
      requestData.batch_image_hold_multiplier,
    );
    requestData.video_rate_multiplier = normalizeRateMultiplier(
      requestData.video_rate_multiplier,
    );
    // 媒体价格输入清空时 v-model.number 产生 ""，直接提交会被后端 *float64 反序列化拒绝（400），
    // 创建时按"未配置"（null）处理。
    requestData.image_price_1k = emptyToNull(requestData.image_price_1k);
    requestData.image_price_2k = emptyToNull(requestData.image_price_2k);
    requestData.image_price_4k = emptyToNull(requestData.image_price_4k);
    requestData.video_price_480p = emptyToNull(requestData.video_price_480p);
    requestData.video_price_720p = emptyToNull(requestData.video_price_720p);
    requestData.video_price_1080p = emptyToNull(requestData.video_price_1080p);
    requestData.search_price_per_1k = emptyToNull(
      requestData.search_price_per_1k,
    );
    requestData.audio_realtime_price_per_min = emptyToNull(
      requestData.audio_realtime_price_per_min,
    );
    requestData.audio_tts_price_per_million_chars = emptyToNull(
      requestData.audio_tts_price_per_million_chars,
    );
    requestData.audio_stt_price_per_hour = emptyToNull(
      requestData.audio_stt_price_per_hour,
    );
    requestData.web_search_price_per_call = emptyToNull(
      requestData.web_search_price_per_call,
    );
    requestData.peak_rate_enabled = createForm.peak_rate_enabled;
    requestData.peak_start = createForm.peak_start;
    requestData.peak_end = createForm.peak_end;
    requestData.peak_rate_multiplier = normalizeRateMultiplier(
      createForm.peak_rate_multiplier,
    );
    const payload = authStore.isSimpleMode
      ? {
          name: createForm.name,
          description: createForm.description,
          i18n: createForm.i18n,
          platform: createForm.platform,
        }
      : requestData;
    await adminAPI.groups.create(payload);
    appStore.showSuccess(t("admin.groups.groupCreated"));
    closeCreateModal();
    loadGroups();
    // Only advance tour if active, on submit step, and creation succeeded
    if (onboardingStore.isCurrentStep('[data-tour="group-form-submit"]')) {
      onboardingStore.nextStep(500);
    }
  } catch (error: any) {
    appStore.showError(
      extractApiErrorMessage(error, t("admin.groups.failedToCreate")),
    );
    console.error("Error creating group:", error);
    // Don't advance tour on error
  } finally {
    submitting.value = false;
  }
};

let editVersion = 0;
const handleEdit = (group: AdminGroup) => {
  const version = ++editVersion;
  void loadEditorGroupOptions();
  editingGroup.value = group;
  editForm.name = group.name;
  editForm.description = group.description || "";
  editForm.i18n = Object.fromEntries(
    Object.entries(group.i18n ?? {}).map(([locale, text]) => [
      locale,
      { ...text },
    ]),
  );
  editForm.platform = group.platform;
  editForm.rate_multiplier = group.rate_multiplier;
  editForm.is_exclusive = group.is_exclusive;
  editForm.status = group.status;
  editForm.subscription_type = group.subscription_type || "standard";
  editForm.daily_limit_usd = group.daily_limit_usd;
  editForm.weekly_limit_usd = group.weekly_limit_usd;
  editForm.monthly_limit_usd = group.monthly_limit_usd;
  editForm.long_context_pricing_enabled =
    group.long_context_pricing_enabled ?? true;
  editForm.force_openai_fast = group.force_openai_fast ?? false;
  editForm.force_openai_ultrafast = group.force_openai_ultrafast ?? false;
  editForm.free_openai_fast = group.free_openai_fast ?? false;
  editForm.model_pricing = groupPricingFromAPI(group.model_pricing);
  editForm.allow_image_generation = group.allow_image_generation ?? false;
  editForm.allow_batch_image_generation =
    group.allow_batch_image_generation ?? false;
  editForm.image_count_billing = group.image_count_billing ?? false;
  editForm.image_rate_independent = group.image_rate_independent ?? false;
  editForm.image_rate_multiplier = group.image_rate_multiplier ?? 1;
  editForm.batch_image_discount_multiplier =
    group.batch_image_discount_multiplier ?? 0.5;
  editForm.batch_image_hold_multiplier = group.batch_image_hold_multiplier ?? 0.6;
  editForm.image_price_1k = group.image_price_1k;
  editForm.image_price_2k = group.image_price_2k;
  editForm.image_price_4k = group.image_price_4k;
  editForm.video_rate_independent = group.video_rate_independent ?? false;
  editForm.video_rate_multiplier = group.video_rate_multiplier ?? 1;
  editForm.video_price_480p = group.video_price_480p;
  editForm.video_price_720p = group.video_price_720p;
  editForm.video_price_1080p = group.video_price_1080p;
  editForm.video_model_prices = createVideoModelPricesForm(
    group.video_model_prices,
  );
  editForm.web_search_price_per_call = group.web_search_price_per_call ?? null;
  editForm.search_price_per_1k = group.search_price_per_1k ?? null;
  editForm.audio_realtime_price_per_min = group.audio_realtime_price_per_min ?? null;
  editForm.audio_tts_price_per_million_chars = group.audio_tts_price_per_million_chars ?? null;
  editForm.audio_stt_price_per_hour = group.audio_stt_price_per_hour ?? null;
  editForm.peak_rate_enabled = group.peak_rate_enabled ?? false;
  editForm.peak_start = group.peak_start ?? "";
  editForm.peak_end = group.peak_end ?? "";
  editForm.peak_rate_multiplier = group.peak_rate_multiplier ?? 1.0;
  editForm.profit_control_enabled = group.profit_control_enabled ?? false;
  editForm.profit_min_margin_percent = decimalToPercent(
    group.profit_min_margin ?? 0,
  );
  editForm.profit_safety_buffer_percent = decimalToPercent(
    group.profit_safety_buffer ?? 0,
  );
  editForm.claude_code_only = group.claude_code_only || false;
  editForm.bridge_required = group.bridge_required ?? false;
  editForm.allow_claude_desktop = group.allow_claude_desktop || false;
  editForm.prefer_soonest_weekly_reset = group.prefer_soonest_weekly_reset ?? true;
  editForm.fallback_group_id = group.fallback_group_id;
  editForm.fallback_group_id_on_invalid_request =
    group.fallback_group_id_on_invalid_request;
  const messagesDispatchFormState = messagesDispatchConfigToFormState(
    group.messages_dispatch_model_config,
  );
  editForm.allow_messages_dispatch =
    group.allow_messages_dispatch ||
    messagesDispatchFormState.allow_messages_dispatch;
  editForm.allow_live = group.allow_live ?? false;
  editForm.opus_mapped_model = messagesDispatchFormState.opus_mapped_model;
  editForm.sonnet_mapped_model = messagesDispatchFormState.sonnet_mapped_model;
  editForm.haiku_mapped_model = messagesDispatchFormState.haiku_mapped_model;
  editForm.exact_model_mappings =
    messagesDispatchFormState.exact_model_mappings;
  editForm.require_oauth_only = group.require_oauth_only ?? false;
  editForm.require_privacy_set = group.require_privacy_set ?? false;
  editForm.model_routing_enabled = group.model_routing_enabled || false;
  editForm.supported_model_scopes = group.supported_model_scopes || [
    "claude",
    "gemini_text",
    "gemini_image",
  ];
  editForm.mcp_xml_inject = group.mcp_xml_inject ?? true;
  editForm.copy_accounts_from_group_ids = []; // 复制账号字段每次编辑时重置为空
  editForm.rpm_limit = group.rpm_limit ?? 0;
  editForm.max_reasoning_effort = normalizeReasoningEffortForPlatform(
    group.platform,
    group.max_reasoning_effort,
  );
  editForm.max_reasoning_effort_over_limit = normalizeReasoningEffortOverLimit(
    group.max_reasoning_effort_over_limit,
  );
  editForm.reasoning_effort_mappings = reasoningEffortMappingsToRows(
    group.reasoning_effort_mappings,
    group.platform,
  );
  resetModelAllowlistState(editModelAllowlistState, group.model_allowlist);
  // 固定账号 manifest 配置：回显配置并异步解析已存账号名称（失败显示 #<id>）
  const savedCodexManifestConfig =
    group.codex_models_manifest_config ?? createCodexManifestDefaults();
  editCodexManifestConfig.value = {
    enabled: savedCodexManifestConfig.enabled ?? false,
    account_ids: [...(savedCodexManifestConfig.account_ids ?? [])],
    fallback_to_scheduler: savedCodexManifestConfig.fallback_to_scheduler ?? false,
    keep_hidden_auto_modes: savedCodexManifestConfig.keep_hidden_auto_modes ?? false,
  };
  editCodexManifestAccountNames.value = {};
  editModelRoutingRules.value = toRoutingRules(group.model_routing);
  loadModelAllowlistCandidates("edit", group.id, group.platform);
  showEditModal.value = true;
  const accountIds = new Set([
    ...editCodexManifestConfig.value.account_ids,
    ...editModelRoutingRules.value.flatMap((rule) => rule.accounts.map(({ id }) => id)),
  ]);
  void loadEditAccountNames(accountIds, () => version === editVersion);
};

const groupRoute = useRoute();
watch(() => groupRoute?.query.group_id, async (raw, _previous, onCleanup) => {
  const id = typeof raw === "string" && /^\d+$/.test(raw) ? Number(raw) : 0;
  if (!Number.isSafeInteger(id) || id <= 0) return;
  let canceled = false;
  onCleanup(() => { canceled = true; });
  try {
    const group = await adminAPI.groups.getById(id);
    if (!canceled) handleEdit(group);
  } catch {
    if (!canceled) appStore.showError(t("admin.groups.failedToLoad"));
  }
}, { immediate: true });

const closeEditModal = () => {
  liveToggleVersion++;
  pendingLiveForm.value = null;
  editVersion++;
  editModelRoutingRules.value.forEach((rule) => {
    accountSearchRunner.clearKey(getEditRuleSearchKey(rule));
  });
  clearAllAccountSearchState();
  showEditModal.value = false;
  editingGroup.value = null;
  editForm.max_reasoning_effort = "";
  editForm.max_reasoning_effort_over_limit = reasoningEffortOverLimitDowngrade;
  editForm.reasoning_effort_mappings = [];
  editReasoningEffortPolicyRef.value?.resetValidation();
  editModelRoutingRules.value = [];
  editForm.copy_accounts_from_group_ids = [];
  editForm.peak_rate_enabled = false;
  editForm.peak_start = "";
  editForm.peak_end = "";
  editForm.peak_rate_multiplier = 1.0;
  editForm.profit_control_enabled = false;
  editForm.profit_min_margin_percent = 0;
  editForm.profit_safety_buffer_percent = 0;
  editForm.video_rate_independent = false;
  editForm.video_rate_multiplier = 1;
  editForm.video_price_480p = null;
  editForm.video_price_720p = null;
  editForm.video_price_1080p = null;
  editForm.video_model_prices = createVideoModelPricesForm();
  editForm.long_context_pricing_enabled = true;
  editForm.force_openai_fast = false;
  editForm.force_openai_ultrafast = false;
  editForm.free_openai_fast = false;
  editForm.model_pricing = [];
  editForm.web_search_price_per_call = null;
  editForm.search_price_per_1k = null;
  editForm.audio_realtime_price_per_min = null;
  editForm.audio_tts_price_per_million_chars = null;
  editForm.audio_stt_price_per_hour = null;
  resetMessagesDispatchFormState(editForm);
  editForm.allow_live = false;
  resetModelAllowlistState(editModelAllowlistState);
  editCodexManifestConfig.value = createCodexManifestDefaults();
  editCodexManifestAccountNames.value = {};
  editCodexManifestRef.value?.resetValidation?.();
};

const handleUpdateGroup = async () => {
  if (submitting.value) return;
  if (!editingGroup.value) return;
  if (!editForm.name.trim()) {
    appStore.showError(t("admin.groups.nameRequired"));
    return;
  }
  if (
    supportsReasoningEffortPolicyPlatform(editForm.platform) &&
    editReasoningEffortPolicyRef.value &&
    !editReasoningEffortPolicyRef.value.validate()
  ) {
    return;
  }
  if (!validateProfitControlForm(editForm)) {
    return;
  }
  if (!validateGroupReasoningMultipliers(editForm.model_pricing)) return;
  // 模型白名单：开启且没有任何条目时阻止提交，与后端 400 对齐。
  if (
    editModelAllowlistState.enabled &&
    editModelAllowlistSelectedCount.value === 0
  ) {
    appStore.showError(t("admin.groups.modelAllowlist.emptySelectionError"));
    return;
  }
  // 固定账号 manifest：开启后至少一个账号，前端阻止提交并提示。
  if (
    editForm.platform === "openai" &&
    editCodexManifestConfig.value.enabled &&
    editCodexManifestConfig.value.account_ids.length === 0
  ) {
    appStore.showError(t("admin.groups.codexModelsManifest.selectAtLeastOne"));
    editCodexManifestRef.value?.validate();
    return;
  }

  submitting.value = true;
  try {
    // 转换 fallback_group_id: null -> 0 (后端使用 0 表示清除)
    const payload = {
      ...editForm,
      bridge_required: editForm.platform === 'anthropic' && editForm.bridge_required,
      allow_claude_desktop: editForm.platform === 'anthropic' && editForm.claude_code_only && editForm.allow_claude_desktop,
      prefer_soonest_weekly_reset: editForm.platform === 'anthropic' && editForm.prefer_soonest_weekly_reset,
      force_openai_fast: normalizeGroupOpenAIFast(
        editForm.platform,
        editForm.force_openai_fast,
      ),
      force_openai_ultrafast: normalizeGroupOpenAIFast(editForm.platform, editForm.force_openai_ultrafast),
      free_openai_fast: normalizeGroupOpenAIFast(
        editForm.platform,
        editForm.free_openai_fast,
      ),
      model_pricing: groupPricingToAPI(
        editForm.model_pricing,
        editForm.platform,
      ),
      daily_limit_usd: normalizeOptionalLimit(
        editForm.daily_limit_usd as number | string | null,
      ),
      weekly_limit_usd: normalizeOptionalLimit(
        editForm.weekly_limit_usd as number | string | null,
      ),
      monthly_limit_usd: normalizeOptionalLimit(
        editForm.monthly_limit_usd as number | string | null,
      ),
      video_model_prices: serializeVideoModelPrices(
        editForm.video_model_prices,
      ),
      fallback_group_id:
        editForm.fallback_group_id === null ? 0 : editForm.fallback_group_id,
      fallback_group_id_on_invalid_request:
        editForm.fallback_group_id_on_invalid_request === null
          ? 0
          : editForm.fallback_group_id_on_invalid_request,
      model_routing: convertRoutingRulesToApiFormat(
        editModelRoutingRules.value,
      ),
      model_allowlist: buildModelAllowlistConfig(editModelAllowlistState),
      // 非 openai 平台提交关闭状态，与后端归一化一致
      codex_models_manifest_config:
        editForm.platform === "openai"
          ? {
              enabled: editCodexManifestConfig.value.enabled,
              account_ids: [...editCodexManifestConfig.value.account_ids],
              fallback_to_scheduler: editCodexManifestConfig.value.fallback_to_scheduler,
              keep_hidden_auto_modes: editCodexManifestConfig.value.keep_hidden_auto_modes ?? false,
            }
          : createCodexManifestDefaults(),
      supported_model_scopes: normalizeSupportedModelScopesForPlatform(
        editForm.platform,
        editForm.supported_model_scopes,
      ),
      messages_dispatch_model_config:
        editForm.platform === "openai"
          ? messagesDispatchFormStateToConfig({
              allow_messages_dispatch: editForm.allow_messages_dispatch,
              opus_mapped_model: editForm.opus_mapped_model,
              sonnet_mapped_model: editForm.sonnet_mapped_model,
              haiku_mapped_model: editForm.haiku_mapped_model,
              exact_model_mappings: editForm.exact_model_mappings,
            })
          : undefined,
      reasoning_effort_mappings: reasoningEffortMappingsToAPI(
        editForm.reasoning_effort_mappings,
      ),
      // 利润控制：界面百分比转小数提交；仅五个 token 平台可启用
      profit_control_enabled:
        isProfitControlPlatform(editForm.platform) &&
        editForm.profit_control_enabled,
      profit_min_margin: percentToDecimal(editForm.profit_min_margin_percent),
      profit_safety_buffer: percentToDecimal(
        editForm.profit_safety_buffer_percent,
      ),
    };
    delete (payload as Record<string, unknown>).profit_min_margin_percent;
    delete (payload as Record<string, unknown>).profit_safety_buffer_percent;
    // v-model.number 清空输入框时产生 ""，转为 null 让后端设为无限制
    const emptyToNull = (v: any) => (v === "" ? null : v);
    payload.daily_limit_usd = emptyToNull(payload.daily_limit_usd);
    payload.weekly_limit_usd = emptyToNull(payload.weekly_limit_usd);
    payload.monthly_limit_usd = emptyToNull(payload.monthly_limit_usd);
    payload.image_rate_multiplier = normalizeRateMultiplier(
      payload.image_rate_multiplier,
    );
    resetDisabledBatchImagePricing(payload);
    payload.batch_image_discount_multiplier = normalizeRateMultiplier(
      payload.batch_image_discount_multiplier,
    );
    payload.batch_image_hold_multiplier = normalizeRateMultiplier(
      payload.batch_image_hold_multiplier,
    );
    payload.video_rate_multiplier = normalizeRateMultiplier(
      payload.video_rate_multiplier,
    );
    // 媒体价格输入清空时 v-model.number 产生 ""，直接提交会被后端 *float64 反序列化拒绝（400）。
    // 更新语义中 null 表示"不修改"，因此清空后的字段发送 -1：后端 normalizePrice 将负价归一为
    // NULL，从而真正清除已配置的价格。
    const emptyPriceToClear = (v: any) => (v === "" || v === null ? -1 : v);
    payload.image_price_1k = emptyPriceToClear(payload.image_price_1k);
    payload.image_price_2k = emptyPriceToClear(payload.image_price_2k);
    payload.image_price_4k = emptyPriceToClear(payload.image_price_4k);
    payload.video_price_480p = emptyPriceToClear(payload.video_price_480p);
    payload.video_price_720p = emptyPriceToClear(payload.video_price_720p);
    payload.video_price_1080p = emptyPriceToClear(payload.video_price_1080p);
    payload.search_price_per_1k = emptyPriceToClear(
      payload.search_price_per_1k,
    );
    payload.audio_realtime_price_per_min = emptyPriceToClear(
      payload.audio_realtime_price_per_min,
    );
    payload.audio_tts_price_per_million_chars = emptyPriceToClear(
      payload.audio_tts_price_per_million_chars,
    );
    payload.audio_stt_price_per_hour = emptyPriceToClear(
      payload.audio_stt_price_per_hour,
    );
    payload.web_search_price_per_call = emptyPriceToClear(
      payload.web_search_price_per_call,
    );
    payload.peak_rate_enabled = editForm.peak_rate_enabled;
    payload.peak_start = editForm.peak_start;
    payload.peak_end = editForm.peak_end;
    payload.peak_rate_multiplier = normalizeRateMultiplier(
      editForm.peak_rate_multiplier,
    );
    const requestData = authStore.isSimpleMode
      ? {
          name: editForm.name,
          description: editForm.description,
          i18n: editForm.i18n,
        }
      : payload;
    await adminAPI.groups.update(editingGroup.value.id, requestData);
    appStore.showSuccess(t("admin.groups.groupUpdated"));
    closeEditModal();
    loadGroups();
  } catch (error: any) {
    appStore.showError(
      extractApiErrorMessage(error, t("admin.groups.failedToUpdate")),
    );
    console.error("Error updating group:", error);
  } finally {
    submitting.value = false;
  }
};

const addCreateMessagesDispatchMapping = () => {
  createForm.exact_model_mappings.push({ claude_model: "", target_model: "" });
};

const removeCreateMessagesDispatchMapping = (
  row: MessagesDispatchMappingRow,
) => {
  const index = createForm.exact_model_mappings.indexOf(row);
  if (index !== -1) {
    createForm.exact_model_mappings.splice(index, 1);
  }
};

const addEditMessagesDispatchMapping = () => {
  editForm.exact_model_mappings.push({ claude_model: "", target_model: "" });
};

const removeEditMessagesDispatchMapping = (row: MessagesDispatchMappingRow) => {
  const index = editForm.exact_model_mappings.indexOf(row);
  if (index !== -1) {
    editForm.exact_model_mappings.splice(index, 1);
  }
};

const handleRateMultipliers = (group: AdminGroup) => {
  rateMultipliersGroup.value = group;
  showRateMultipliersModal.value = true;
};

const handleRPMOverrides = (group: AdminGroup) => {
  rpmOverridesGroup.value = group;
  showRPMOverridesModal.value = true;
};

const handleDuplicate = async (group: AdminGroup) => {
  if (duplicatingGroupIds.has(group.id)) return;

  duplicatingGroupIds.add(group.id);
  try {
    const duplicate = await adminAPI.groups.duplicate(group.id);
    appStore.showSuccess(
      t("admin.groups.duplicateSuccess", { name: duplicate.name }),
    );
    // 新副本默认停用，直接进入编辑，避免管理员在当前筛选结果里重新查找。
    if (!showEditModal.value && !showCreateModal.value && !showDeleteDialog.value && !showSortModal.value && !sortLoading.value &&
        !showRateMultipliersModal.value && !showRPMOverridesModal.value && !showCompositeRoutesModal.value) {
      handleEdit(duplicate);
    }
    await loadGroups();
  } catch (error: unknown) {
    appStore.showError(
      extractApiErrorMessage(error, t("admin.groups.duplicateFailed")),
    );
  } finally {
    duplicatingGroupIds.delete(group.id);
  }
};

const compositeRouteMatchLabel = (matchType: CompositeRouteMatchType) =>
  compositeRouteMatchOptions.value.find((option) => option.value === matchType)
    ?.label || matchType;

const formatCompositeEndpoint = (endpoint: CompositeRouteEndpoint) =>
  compositeRouteEndpointOptions.value.find((option) => option.value === endpoint)
    ?.label || endpoint;

const formatGroupPlatform = (platform: string) => {
  if (!platform) return "—";
  return t(`admin.groups.platforms.${platform}`, platformLabel(platform));
};

const compositeRouteSourceLabel = (source: string) => {
  if (source === "route") return t("admin.groups.compositeRoutes.sources.route");
  if (source === "account_model") {
    return t("admin.groups.compositeRoutes.sources.accountModel");
  }
  if (source === "account_pool") {
    return t("admin.groups.compositeRoutes.sources.accountPool");
  }
  if (source === "detector") {
    return t("admin.groups.compositeRoutes.sources.detector");
  }
  return source || "—";
};

const resetCompositeRouteForm = () => {
  compositeRouteEditingId.value = null;
  compositeRouteForm.public_model = "";
  compositeRouteForm.match_type = "exact";
  compositeRouteForm.target_platform = "openai";
  compositeRouteForm.upstream_model = "";
  compositeRouteForm.endpoint = "any";
  compositeRouteForm.priority = 100;
  compositeRouteForm.enabled = true;
  compositeRouteForm.notes = "";
};

const toCompositeRouteInput = (): CompositeModelRouteInput => ({
  public_model: compositeRouteForm.public_model.trim(),
  match_type: compositeRouteForm.match_type,
  target_platform: compositeRouteForm.target_platform,
  upstream_model: compositeRouteForm.upstream_model.trim(),
  endpoint: compositeRouteForm.endpoint,
  priority: Number(compositeRouteForm.priority) || 100,
  enabled: compositeRouteForm.enabled,
  notes: compositeRouteForm.notes.trim(),
});

const loadCompositeRoutes = async () => {
  if (!compositeRoutesGroup.value) return;
  compositeRoutesLoading.value = true;
  try {
    const routes = await adminAPI.groups.listCompositeRoutes(
      compositeRoutesGroup.value.id,
    );
    compositeRoutes.value = routes.sort((a, b) => {
      if (a.priority !== b.priority) return a.priority - b.priority;
      return a.id - b.id;
    });
  } catch (error: any) {
    appStore.showError(
      error.response?.data?.detail ||
        error.response?.data?.message ||
        t("admin.groups.compositeRoutes.failedToLoad"),
    );
    console.error("Error loading composite routes:", error);
  } finally {
    compositeRoutesLoading.value = false;
  }
};

const handleCompositeRoutes = async (group: AdminGroup) => {
  compositeRoutesGroup.value = group;
  compositePreviewModel.value = "";
  compositePreviewEndpoint.value = "any";
  compositePreviewDecision.value = null;
  resetCompositeRouteForm();
  showCompositeRoutesModal.value = true;
  await loadCompositeRoutes();
};

const closeCompositeRoutesModal = () => {
  showCompositeRoutesModal.value = false;
  compositeRoutesGroup.value = null;
  compositeRoutes.value = [];
  compositePreviewDecision.value = null;
  resetCompositeRouteForm();
};

const editCompositeRoute = (route: CompositeModelRoute) => {
  compositeRouteEditingId.value = route.id;
  compositeRouteForm.public_model = route.public_model;
  compositeRouteForm.match_type = route.match_type;
  compositeRouteForm.target_platform = route.target_platform;
  compositeRouteForm.upstream_model = route.upstream_model;
  compositeRouteForm.endpoint = route.endpoint;
  compositeRouteForm.priority = route.priority || 100;
  compositeRouteForm.enabled = route.enabled;
  compositeRouteForm.notes = route.notes || "";
};

const saveCompositeRoute = async () => {
  if (!compositeRoutesGroup.value) return;
  if (!compositeRouteForm.public_model.trim()) {
    appStore.showError(t("admin.groups.compositeRoutes.publicModelRequired"));
    return;
  }
  compositeRouteSaving.value = true;
  try {
    const payload = toCompositeRouteInput();
    if (compositeRouteEditingId.value) {
      await adminAPI.groups.updateCompositeRoute(
        compositeRoutesGroup.value.id,
        compositeRouteEditingId.value,
        payload,
      );
      appStore.showSuccess(t("admin.groups.compositeRoutes.routeUpdated"));
    } else {
      await adminAPI.groups.createCompositeRoute(
        compositeRoutesGroup.value.id,
        payload,
      );
      appStore.showSuccess(t("admin.groups.compositeRoutes.routeCreated"));
    }
    resetCompositeRouteForm();
    await loadCompositeRoutes();
  } catch (error: any) {
    appStore.showError(
      error.response?.data?.detail ||
        error.response?.data?.message ||
        t("admin.groups.compositeRoutes.failedToSave"),
    );
    console.error("Error saving composite route:", error);
  } finally {
    compositeRouteSaving.value = false;
  }
};

const deleteCompositeRoute = async (route: CompositeModelRoute) => {
  if (!compositeRoutesGroup.value) return;
  if (!window.confirm(t("admin.groups.compositeRoutes.deleteConfirm"))) return;
  try {
    await adminAPI.groups.deleteCompositeRoute(
      compositeRoutesGroup.value.id,
      route.id,
    );
    if (compositeRouteEditingId.value === route.id) {
      resetCompositeRouteForm();
    }
    appStore.showSuccess(t("admin.groups.compositeRoutes.routeDeleted"));
    await loadCompositeRoutes();
  } catch (error: any) {
    appStore.showError(
      error.response?.data?.detail ||
        error.response?.data?.message ||
        t("admin.groups.compositeRoutes.failedToDelete"),
    );
    console.error("Error deleting composite route:", error);
  }
};

const previewCompositeRoute = async () => {
  if (!compositeRoutesGroup.value || !compositePreviewModel.value.trim()) {
    return;
  }
  compositePreviewLoading.value = true;
  try {
    compositePreviewDecision.value = await adminAPI.groups.previewCompositeRoute(
      compositeRoutesGroup.value.id,
      {
        model: compositePreviewModel.value.trim(),
        endpoint: compositePreviewEndpoint.value,
      },
    );
  } catch (error: any) {
    appStore.showError(
      error.response?.data?.detail ||
        error.response?.data?.message ||
        t("admin.groups.compositeRoutes.failedToPreview"),
    );
    console.error("Error previewing composite route:", error);
  } finally {
    compositePreviewLoading.value = false;
  }
};

const handleDelete = (group: AdminGroup) => {
  deletingGroup.value = group;
  showDeleteDialog.value = true;
};

const confirmDelete = async () => {
  if (!deletingGroup.value || deleting.value) return;

  deleting.value = true;
  try {
    await adminAPI.groups.delete(deletingGroup.value.id);
    appStore.showSuccess(t("admin.groups.groupDeleted"));
    showDeleteDialog.value = false;
    deletingGroup.value = null;
    loadGroups();
  } catch (error: any) {
    appStore.showError(
      error.response?.data?.detail || t("admin.groups.failedToDelete"),
    );
    console.error("Error deleting group:", error);
  } finally {
    deleting.value = false;
  }
};

// 监听 subscription_type 变化，订阅模式时 is_exclusive 默认为 true；标准模式清空高峰配置
watch(
  () => createForm.subscription_type,
  (newVal) => {
    if (newVal === "subscription") {
      createForm.is_exclusive = true;
      createForm.fallback_group_id_on_invalid_request = null;
    } else {
      createForm.peak_rate_enabled = false;
      createForm.peak_start = "";
      createForm.peak_end = "";
      createForm.peak_rate_multiplier = 1.0;
    }
  },
);

// 编辑表单：切回标准模式时清空高峰配置，避免残留随更新请求提交被后端拒绝
watch(
  () => editForm.subscription_type,
  (newVal) => {
    if (newVal !== "subscription") {
      editForm.peak_rate_enabled = false;
      editForm.peak_start = "";
      editForm.peak_end = "";
      editForm.peak_rate_multiplier = 1.0;
    }
  },
);

watch(
  () => createForm.platform,
  (newVal) => {
    if (!["anthropic", "antigravity"].includes(newVal)) {
      createForm.fallback_group_id_on_invalid_request = null;
    }
    if (!supportsMessagesDispatchPlatform(newVal)) {
      resetMessagesDispatchFormState(createForm);
    }
    if (!supportsLivePlatform(newVal)) {
      createForm.allow_live = false;
    }
    if (!isProfitControlPlatform(newVal)) {
      createForm.profit_control_enabled = false;
      createForm.profit_min_margin_percent = 0;
      createForm.profit_safety_buffer_percent = 0;
    }
    createForm.max_reasoning_effort = normalizeReasoningEffortForPlatform(
      newVal,
      createForm.max_reasoning_effort,
    );
    createForm.max_reasoning_effort_over_limit = supportsReasoningEffortPolicyPlatform(
      newVal,
    )
      ? normalizeReasoningEffortOverLimit(
          createForm.max_reasoning_effort_over_limit,
        )
      : reasoningEffortOverLimitDowngrade;
    createForm.reasoning_effort_mappings = reasoningEffortMappingsToRows(
      reasoningEffortMappingsToAPI(createForm.reasoning_effort_mappings),
      newVal,
    );
    createReasoningEffortPolicyRef.value?.resetValidation();
    if (!["openai", "antigravity", "anthropic", "gemini"].includes(newVal)) {
      createForm.require_oauth_only = false;
      createForm.require_privacy_set = false;
    }
    createForm.allow_image_generation = defaultAllowImageGenerationForPlatform(newVal);
    resetDisabledBatchImagePricing(createForm);
    resetModelAllowlistState(createModelAllowlistState);
    if (showCreateModal.value) void loadModelAllowlistCandidates("create", 0, newVal);
  },
);

watch(
  () => createForm.allow_image_generation,
  () => {
    resetDisabledBatchImagePricing(createForm);
  },
);

watch(
  () => createForm.allow_batch_image_generation,
  () => {
    resetDisabledBatchImagePricing(createForm);
  },
);

watch(
  () => editForm.platform,
  (newVal) => {
    if (!["anthropic", "antigravity"].includes(newVal)) {
      editForm.fallback_group_id_on_invalid_request = null;
    }
    if (!supportsMessagesDispatchPlatform(newVal)) {
      resetMessagesDispatchFormState(editForm);
    }
    if (!supportsLivePlatform(newVal)) {
      editForm.allow_live = false;
    }
    if (!isProfitControlPlatform(newVal)) {
      editForm.profit_control_enabled = false;
      editForm.profit_min_margin_percent = 0;
      editForm.profit_safety_buffer_percent = 0;
    }
    editForm.max_reasoning_effort = normalizeReasoningEffortForPlatform(
      newVal,
      editForm.max_reasoning_effort,
    );
    editForm.max_reasoning_effort_over_limit = supportsReasoningEffortPolicyPlatform(
      newVal,
    )
      ? normalizeReasoningEffortOverLimit(
          editForm.max_reasoning_effort_over_limit,
        )
      : reasoningEffortOverLimitDowngrade;
    editForm.reasoning_effort_mappings = reasoningEffortMappingsToRows(
      reasoningEffortMappingsToAPI(editForm.reasoning_effort_mappings),
      newVal,
    );
    editReasoningEffortPolicyRef.value?.resetValidation();
    if (!["openai", "antigravity", "anthropic", "gemini"].includes(newVal)) {
      editForm.require_oauth_only = false;
      editForm.require_privacy_set = false;
    }
    resetDisabledBatchImagePricing(editForm);
  },
);

watch(
  () => editForm.allow_image_generation,
  () => {
    resetDisabledBatchImagePricing(editForm);
  },
);

watch(
  () => editForm.allow_batch_image_generation,
  () => {
    resetDisabledBatchImagePricing(editForm);
  },
);

watch(
  () => editForm.platform,
  (newVal) => {
    if (!['anthropic', 'antigravity'].includes(newVal)) {
      editForm.fallback_group_id_on_invalid_request = null
    }
    if (!supportsMessagesDispatchPlatform(newVal)) {
      editForm.allow_messages_dispatch = false
      editForm.default_mapped_model = ''
    }
    if (!supportsLivePlatform(newVal)) {
      editForm.allow_live = false
    }
  }
)

// 点击外部关闭账号搜索下拉框
const handleClickOutside = (event: MouseEvent) => {
  const target = event.target as HTMLElement;
  // 检查是否点击在下拉框或输入框内
  if (!target.closest(".account-search-container")) {
    Object.keys(showAccountDropdown.value).forEach((key) => {
      showAccountDropdown.value[key] = false;
    });
  }
};

const openSortModal = async () => {
  if (sortLoading.value) return;
  sortLoading.value = true;
  try {
    const allGroups = await adminAPI.groups.getAllIncludingInactive();
    sortableGroups.value = [...allGroups].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id);
    initialSortIds.value = sortableGroups.value.map(({ id }) => id);
    showSortModal.value = true;
  } catch (error) {
    appStore.showError(t("admin.groups.failedToLoad"));
    console.error("Error loading groups for sorting:", error);
  } finally {
    sortLoading.value = false;
  }
};

const closeSortModal = () => {
  if (sortSubmitting.value) return;
  showSortModal.value = false;
  sortableGroups.value = [];
  initialSortIds.value = [];
};

const moveGroup = (index: number, offset: -1 | 1) => {
  if (sortSubmitting.value) return;
  const other = index + offset;
  const group = sortableGroups.value[index];
  const neighbor = sortableGroups.value[other];
  if (!group || !neighbor) return;
  sortableGroups.value[other] = group;
  sortableGroups.value[index] = neighbor;
};

const saveSortOrder = async () => {
  if (sortSubmitting.value || !sortChanged.value) return;
  sortSubmitting.value = true;
  try {
    await adminAPI.groups.updateSortOrder(sortableGroups.value.map(({ id }, index) => ({ id, sort_order: index * 10 })));
    appStore.showSuccess(t("admin.groups.sortOrderUpdated"));
    showSortModal.value = false;
    sortableGroups.value = [];
    initialSortIds.value = [];
    if (sortState.sort_by !== "sort_order") {
      sortState.sort_by = "sort_order";
      sortState.sort_order = "asc";
      sortVersion.value++;
    }
    applyFilters();
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t("admin.groups.failedToUpdateSortOrder")));
    console.error("Error updating sort order:", error);
  } finally {
    sortSubmitting.value = false;
  }
};

onMounted(() => {
  loadGroups();
  document.addEventListener("click", handleClickOutside);
});

onUnmounted(() => {
  liveToggleVersion++;
  editVersion++;
  stopPendingSearch();
  abortController?.abort();
  document.removeEventListener("click", handleClickOutside);
  accountSearchRunner.clearAll();
  clearAllAccountSearchState();
});
</script>

<style scoped src="@/styles/groups-page.css"></style>
