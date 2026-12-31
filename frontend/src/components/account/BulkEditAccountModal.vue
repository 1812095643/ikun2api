<template>
  <AccountDrawer :show="show" :title="t('admin.accounts.bulkEdit.title')" width="wide"
    :busy="submitting" :blocked="showMixedChannelWarning || pendingErrorCode !== null" @close="handleClose">
    <template #extra>
      <span class="account-drawer-brand" :title="targetSelectedPlatforms.map(platformLabel).join(' / ')">
        <PlatformBrandIcon v-for="platform in targetSelectedPlatforms.slice(0, 3)" :key="platform" :platform="platform" :size="18" />
        <span v-if="targetSelectedPlatforms.length > 3">+{{ targetSelectedPlatforms.length - 3 }}</span>
      </span>
    </template>
    <form id="bulk-edit-account-form" class="account-editor" :inert="submitting || showMixedChannelWarning" @submit.prevent="handleSubmit">
      <div class="account-bulk-scope">
        {{ t('admin.accounts.bulkEdit.selectionInfo') }}
      </div>
      <!-- Mixed platform warning -->
      <AntAlert v-if="isMixedPlatform" type="warning" show-icon
        :message="t('admin.accounts.bulkEdit.mixedPlatformWarning', { platforms: targetSelectedPlatforms.map(platformLabel).join(', ') })" />

      <!-- Status -->
      <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-status-label"
            class="input-label mb-0"
            for="bulk-edit-status-enabled"
          >
            {{ t('common.status') }}
          </label>
          <AntCheckbox v-model:checked="enableStatus"
            id="bulk-edit-status-enabled"
            aria-controls="bulk-edit-status" />
        </div>
        <div id="bulk-edit-status" v-show="enableStatus">
          <AntSelect v-model:value="status"
            :options="statusOptions"
            aria-labelledby="bulk-edit-status-label" class="w-full" />
        </div>
      </div>

      <!-- Groups -->
      <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-groups-label"
            class="input-label mb-0"
            for="bulk-edit-groups-enabled"
          >
            {{ t('nav.groups') }}
          </label>
          <AntCheckbox v-model:checked="enableGroups"
            id="bulk-edit-groups-enabled"
            aria-controls="bulk-edit-groups" />
        </div>
        <div id="bulk-edit-groups" v-show="enableGroups">
          <GroupSelector
            v-model="groupIds"
            :groups="groups"
            aria-labelledby="bulk-edit-groups-label"
          />
        </div>
      </div>

      <!-- Proxy -->
      <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-proxy-label"
            class="input-label mb-0"
            for="bulk-edit-proxy-enabled"
          >
            {{ t('admin.accounts.proxy') }}
          </label>
          <AntCheckbox v-model:checked="enableProxy"
            id="bulk-edit-proxy-enabled"
            aria-controls="bulk-edit-proxy-body" />
        </div>
        <div id="bulk-edit-proxy-body" v-show="enableProxy">
          <ProxySelector
            v-model="proxyId"
            :proxies="proxies"
            aria-labelledby="bulk-edit-proxy-label"
          />
        </div>
      </div>

      <!-- Concurrency & Priority -->
      <div class="account-policy-grid grid grid-cols-2 gap-4 border-t border-gray-200 pt-4 dark:border-dark-600 lg:grid-cols-4">
        <div>
          <div class="mb-3 flex items-center justify-between">
            <label
              id="bulk-edit-concurrency-label"
              class="input-label mb-0"
              for="bulk-edit-concurrency-enabled"
            >
              {{ t('admin.accounts.concurrency') }}
            </label>
            <AntCheckbox v-model:checked="enableConcurrency"
              id="bulk-edit-concurrency-enabled"
              aria-controls="bulk-edit-concurrency" />
          </div>
          <AntInput :value="concurrency ?? ''" @update:value="concurrency = $event"
            id="bulk-edit-concurrency"
            type="number"
            min="1"
            :disabled="!enableConcurrency"
            v-show="enableConcurrency"
            aria-labelledby="bulk-edit-concurrency-label"
            placeholder="1" @blur="concurrency = normalizePositiveIntOnBlur(concurrency)" />
        </div>
        <div>
          <div class="mb-3 flex items-center justify-between">
            <label
              id="bulk-edit-load-factor-label"
              class="input-label mb-0"
              for="bulk-edit-load-factor-enabled"
            >
              {{ t('admin.accounts.loadFactor') }}
            </label>
            <AntCheckbox v-model:checked="enableLoadFactor"
              id="bulk-edit-load-factor-enabled"
              aria-controls="bulk-edit-load-factor" />
          </div>
          <AntInput :value="loadFactor ?? ''" @update:value="loadFactor = $event === '' ? null : Number($event)"
            id="bulk-edit-load-factor"
            type="number"
            min="1"
            :disabled="!enableLoadFactor"
            v-show="enableLoadFactor"
            aria-labelledby="bulk-edit-load-factor-label"
            :placeholder="String(resolvedConcurrency)" @blur="loadFactor = resolveOptionalPositiveIntInput(loadFactor)" />
          <p v-show="enableLoadFactor" class="input-hint">{{ t('admin.accounts.loadFactorHint') }}</p>
        </div>
        <div>
          <div class="mb-3 flex items-center justify-between">
            <label
              id="bulk-edit-priority-label"
              class="input-label mb-0"
              for="bulk-edit-priority-enabled"
            >
              {{ t('admin.accounts.priority') }}
            </label>
            <AntCheckbox v-model:checked="enablePriority"
              id="bulk-edit-priority-enabled"
              aria-controls="bulk-edit-priority" />
          </div>
          <AntInput :value="priority ?? ''" @update:value="priority = $event"
            id="bulk-edit-priority"
            type="number"
            min="1"
            :disabled="!enablePriority"
            v-show="enablePriority"
            aria-labelledby="bulk-edit-priority-label"
            placeholder="1" @blur="priority = normalizePositiveIntOnBlur(priority)" />
        </div>
        <div>
          <div class="mb-3 flex items-center justify-between">
            <label
              id="bulk-edit-rate-multiplier-label"
              class="input-label mb-0"
              for="bulk-edit-rate-multiplier-enabled"
            >
              {{ t('admin.accounts.billingRateMultiplier') }}
            </label>
            <AntCheckbox v-model:checked="enableRateMultiplier"
              id="bulk-edit-rate-multiplier-enabled"
              aria-controls="bulk-edit-rate-multiplier" />
          </div>
          <AntInput :value="rateMultiplier ?? ''" @update:value="rateMultiplier = $event"
            id="bulk-edit-rate-multiplier"
            type="number"
            min="0"
            step="0.01"
            :disabled="!enableRateMultiplier"
            v-show="enableRateMultiplier"
            aria-labelledby="bulk-edit-rate-multiplier-label"
            placeholder="1" @blur="rateMultiplier = normalizeNonNegativeNumberOnBlur(rateMultiplier)" />
          <p v-show="enableRateMultiplier" class="input-hint">{{ t('admin.accounts.billingRateMultiplierHint') }}</p>
          <p
            v-if="enableRateMultiplier"
            class="mt-2 flex items-start gap-1 text-xs text-amber-700 dark:text-amber-300"
            data-testid="bulk-rate-sync-warning"
          >
            <Icon name="exclamationTriangle" size="xs" class="mt-0.5 flex-shrink-0" />
            <span>{{ t('admin.accounts.bulkEdit.rateSyncWarning') }}</span>
          </p>
        </div>
      </div>

      <div v-if="targetSelectedPlatforms.length>0 && targetSelectedPlatforms.every(p=>p==='openai'||p==='grok'||p==='minimax')" class="col-span-full"><AntCheckbox v-model:checked="overwriteVideo">覆盖视频成本价</AntCheckbox>
          <VideoRates v-if="overwriteVideo" v-model="videoCosts" :multiplier="Number(rateMultiplier ?? 1)" cost /></div>
      <h3 class="account-editor-heading">{{ t('admin.accounts.editorSections.models') }}</h3>

      <!-- Base URL (API Key only) -->
      <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-base-url-label"
            class="input-label mb-0"
            for="bulk-edit-base-url-enabled"
          >
            {{ t('admin.accounts.baseUrl') }}
          </label>
          <AntCheckbox v-model:checked="enableBaseUrl"
            id="bulk-edit-base-url-enabled"
            aria-controls="bulk-edit-base-url" />
        </div>
        <AntInput v-model:value="baseUrl"
          id="bulk-edit-base-url"
          type="text"
          :disabled="!enableBaseUrl"
          v-show="enableBaseUrl"
          :placeholder="t('admin.accounts.bulkEdit.baseUrlPlaceholder')"
          aria-labelledby="bulk-edit-base-url-label" />
        <GrokBaseUrlPresets
          v-if="allTargetsGrok"
          class="mt-2"
          @select="baseUrl = $event; enableBaseUrl = true"
        />
        <p v-show="enableBaseUrl" class="input-hint">
          {{ t('admin.accounts.bulkEdit.baseUrlNotice') }}
        </p>
      </div>

      <!-- Model restriction -->
      <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-model-restriction-label"
            class="input-label mb-0"
            for="bulk-edit-model-restriction-enabled"
          >
            {{ t('admin.accounts.modelRestriction') }}
          </label>
          <AntCheckbox v-model:checked="enableModelRestriction"
            id="bulk-edit-model-restriction-enabled"
            aria-controls="bulk-edit-model-restriction-body" />
        </div>

        <div
          id="bulk-edit-model-restriction-body"
          v-show="enableModelRestriction"
          role="group"
          aria-labelledby="bulk-edit-model-restriction-label"
        >
          <div
            v-if="isOpenAIModelRestrictionDisabled"
            class="rounded-lg bg-amber-50 p-3 dark:bg-amber-900/20"
          >
            <p class="text-xs text-amber-700 dark:text-amber-400">
              {{ t('admin.accounts.openai.modelRestrictionDisabledByPassthrough') }}
            </p>
          </div>

          <template v-else>
            <!-- Mode Toggle -->
            <div class="mb-4 flex gap-2">
              <AntButton class="account-choice flex-1" :aria-pressed="modelRestrictionMode === 'whitelist'" @click="modelRestrictionMode = 'whitelist'">{{ t('admin.accounts.modelWhitelist') }}</AntButton>
              <AntButton class="account-choice flex-1" :aria-pressed="modelRestrictionMode === 'mapping'" @click="modelRestrictionMode = 'mapping'">{{ t('admin.accounts.modelMapping') }}</AntButton>
            </div>

            <!-- Whitelist Mode -->
            <div v-if="modelRestrictionMode === 'whitelist'">
              <div class="mb-3 account-option-panel">
                <p class="text-xs text-blue-700 dark:text-blue-400">
                  <svg
                    class="mr-1 inline h-4 w-4"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      stroke-width="2"
                      d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                    />
                  </svg>
                  {{ t('admin.accounts.selectAllowedModels') }}
                </p>
              </div>

              <ModelWhitelistSelector
                v-model="allowedModels"
                :model-mappings="modelMappings"
                :platforms="targetSelectedPlatforms"
              />

              <p class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.selectedModels', { count: allowedModels.length }) }}
                <span v-if="allowedModels.length === 0">{{
                  t('admin.accounts.supportsAllModels')
                }}</span>
              </p>
            </div>

            <!-- Mapping Mode -->
            <div v-else>
              <div class="mb-3 account-option-panel">
                <p class="text-xs text-purple-700 dark:text-purple-400">
                  <svg
                    class="mr-1 inline h-4 w-4"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      stroke-width="2"
                      d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                    />
                  </svg>
                  {{ t('admin.accounts.mapRequestModels') }}
                </p>
              </div>

              <!-- Model Mapping List -->
              <div v-if="modelMappings.length > 0" class="mb-3 space-y-2">
                <div
                  v-for="(mapping, index) in modelMappings"
                  :key="index"
                  class="flex items-center gap-2"
                >
                  <AntInput v-model:value="mapping.from"
                    type="text"
                    class="flex-1"
                    :placeholder="t('admin.accounts.requestModel')" />
                  <svg
                    class="h-4 w-4 flex-shrink-0 text-gray-400"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      stroke-width="2"
                      d="M14 5l7 7m0 0l-7 7m7-7H3"
                    />
                  </svg>
                  <AntInput v-model:value="mapping.to"
                    type="text"
                    class="flex-1"
                    :placeholder="t('admin.accounts.actualModel')" />
                  <AntButton type="text" size="small" danger @click="removeModelMapping(index)">
                    <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                      <path
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        stroke-width="2"
                        d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"
                      />
                    </svg>
                  </AntButton>
                </div>
              </div>

              <AntButton @click="addModelMapping" class="w-full">
                <svg
                  class="mr-1 inline h-4 w-4"
                  fill="none"
                  viewBox="0 0 24 24"
                  stroke="currentColor"
                >
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    stroke-width="2"
                    d="M12 4v16m8-8H4"
                  />
                </svg>
                {{ t('admin.accounts.addMapping') }}
              </AntButton>

              <!-- Quick Add Buttons -->
              <div class="flex flex-wrap gap-2">
                <AntButton size="small" v-for="preset in filteredPresets"
                  :key="preset.label"
                  @click="addPresetMapping(preset.from, preset.to)">
                  + {{ preset.label }}
                </AntButton>
              </div>
            </div>
          </template>
        </div>
      </div>

      <section v-if="targetSelectedPlatforms.length === 1 && targetSelectedPlatforms[0] === 'anthropic'" class="space-y-3">
        <label class="flex items-center gap-2 text-sm"><AntCheckbox v-model:checked="applyClaudeAllowlist" />{{ t('admin.accounts.editorSections.allowlist') }}</label>
        <ClaudeModelAllowlistField v-if="applyClaudeAllowlist" v-model="claudeModelAllowlist" />
      </section>

      <h3 class="account-editor-heading">{{ t('admin.accounts.editorSections.advanced') }}</h3>

      <!-- Custom error codes -->
      <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <div>
            <label
              id="bulk-edit-custom-error-codes-label"
              class="input-label mb-0"
              for="bulk-edit-custom-error-codes-enabled"
            >
              {{ t('admin.accounts.customErrorCodes') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.customErrorCodesHint') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableCustomErrorCodes"
            id="bulk-edit-custom-error-codes-enabled"
            aria-controls="bulk-edit-custom-error-codes-body" />
        </div>

        <div v-if="enableCustomErrorCodes" id="bulk-edit-custom-error-codes-body" class="space-y-3">
          <div class="rounded-lg bg-amber-50 p-3 dark:bg-amber-900/20">
            <p class="text-xs text-amber-700 dark:text-amber-400">
              <Icon name="exclamationTriangle" size="sm" class="mr-1 inline" :stroke-width="2" />
              {{ t('admin.accounts.customErrorCodesWarning') }}
            </p>
          </div>

          <!-- Error Code Buttons -->
          <div class="flex flex-wrap gap-2">
            <AntButton v-for="code in commonErrorCodes"
              :key="code.value"
              @click="toggleErrorCode(code.value)"
             :aria-pressed="selectedErrorCodes.includes(code.value)" class="account-choice">
              {{ code.value }} {{ code.label }}
            </AntButton>
          </div>

          <!-- Manual input -->
          <div class="flex items-center gap-2">
            <AntInput :value="customErrorCodeInput ?? ''" @update:value="customErrorCodeInput = $event === '' ? null : Number($event)"
              id="bulk-edit-custom-error-code-input"
              type="number"
              min="100"
              max="599"
              class="flex-1"
              :placeholder="t('admin.accounts.enterErrorCode')"
              aria-labelledby="bulk-edit-custom-error-codes-label"
              @keyup.enter="addCustomErrorCode" />
            <AntButton @click="addCustomErrorCode">
              <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="2"
                  d="M12 4v16m8-8H4"
                />
              </svg>
            </AntButton>
          </div>

          <!-- Selected codes summary -->
          <div class="flex flex-wrap gap-1.5">
            <span
              v-for="code in selectedErrorCodes.sort((a, b) => a - b)"
              :key="code"
              class="inline-flex items-center gap-1 rounded-full bg-red-100 px-2.5 py-0.5 text-sm font-medium text-red-700 dark:bg-red-900/30 dark:text-red-400"
            >
              {{ code }}
              <AntButton type="text" size="small" danger @click="removeErrorCode(code)">
                <Icon name="x" size="xs" class="h-3.5 w-3.5" :stroke-width="2" />
              </AntButton>
            </span>
            <span v-if="selectedErrorCodes.length === 0" class="text-xs text-gray-400">
              {{ t('admin.accounts.noneSelectedUsesDefault') }}
            </span>
          </div>
        </div>
      </div>

      <!-- Intercept warmup requests (Anthropic only) -->
      <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-intercept-warmup-label"
              class="input-label mb-0"
              for="bulk-edit-intercept-warmup-enabled"
            >
              {{ t('admin.accounts.interceptWarmupRequests') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.interceptWarmupRequestsDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableInterceptWarmup"
            id="bulk-edit-intercept-warmup-enabled"
            aria-controls="bulk-edit-intercept-warmup-body" />
        </div>
        <div v-if="enableInterceptWarmup" id="bulk-edit-intercept-warmup-body" class="mt-3">
          <AntSwitch v-model:checked="interceptWarmupRequests" />
        </div>
      </div>

      <!-- Header Override (eligible API-key platforms + grok OAuth) -->
      <div v-if="allHeaderOverrideCapable" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-header-override-label"
              class="input-label mb-0"
              for="bulk-edit-header-override-enabled"
            >
              {{ t('admin.accounts.headerOverride.title') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.headerOverride.hint') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableHeaderOverride"
            id="bulk-edit-header-override-enabled"
            aria-controls="bulk-edit-header-override-body" />
        </div>
        <div v-if="enableHeaderOverride" id="bulk-edit-header-override-body" class="mt-3 space-y-3">
          <AntSwitch v-model:checked="headerOverrideEnabled" />

          <div v-if="headerOverrideEnabled" class="space-y-3">
            <div class="account-option-panel">
              <p class="text-xs text-blue-700 dark:text-blue-400">
                <Icon name="exclamationCircle" size="sm" class="mr-1 inline" :stroke-width="2" />
                {{ t('admin.accounts.headerOverride.info') }}
              </p>
            </div>

            <p class="text-xs text-amber-600 dark:text-amber-400">
              {{ t('admin.accounts.headerOverride.bulkReplaceHint') }}
            </p>

            <HeaderOverrideEditor
              :rows="headerOverrideRows"
              :allow-variables="headerOverrideAllowVariables"
              @update:rows="headerOverrideRows = $event"
            />
          </div>
          <p v-else class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.headerOverride.bulkDisableHint') }}
          </p>
        </div>
      </div>

      <!-- OpenAI passthrough -->
      <div
        v-if="allOpenAIPassthroughCapable"
        class="border-t border-gray-200 pt-4 dark:border-dark-600"
      >
        <div class="mb-3 flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-openai-passthrough-label"
              class="input-label mb-0"
              for="bulk-edit-openai-passthrough-enabled"
            >
              {{ t('admin.accounts.openai.oauthPassthrough') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.oauthPassthroughDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAIPassthrough"
            id="bulk-edit-openai-passthrough-enabled"
            aria-controls="bulk-edit-openai-passthrough-body" />
        </div>
        <div
          id="bulk-edit-openai-passthrough-body"
          v-show="enableOpenAIPassthrough"
          role="group"
          aria-labelledby="bulk-edit-openai-passthrough-label"
        >
          <AntSwitch id="bulk-edit-openai-passthrough-toggle" v-model:checked="openaiPassthroughEnabled" />
        </div>
      </div>

      <!-- OpenAI passthrough model filtering -->
      <div
        v-if="allOpenAIPassthroughCapable"
        class="border-t border-gray-200 pt-4 dark:border-dark-600"
      >
        <div class="mb-3 flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-openai-passthrough-model-filter-label"
              class="input-label mb-0"
              for="bulk-edit-openai-passthrough-model-filter-enabled"
            >
              {{ t('admin.accounts.openai.passthroughModelFilter') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.passthroughModelFilterDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAIPassthroughModelFilter"
            id="bulk-edit-openai-passthrough-model-filter-enabled"
            aria-controls="bulk-edit-openai-passthrough-model-filter-body" />
        </div>
        <div
          id="bulk-edit-openai-passthrough-model-filter-body"
          v-show="enableOpenAIPassthroughModelFilter"
          role="group"
          aria-labelledby="bulk-edit-openai-passthrough-model-filter-label"
        >
          <label class="flex items-center gap-2 text-sm">
            <AntCheckbox v-model:checked="openaiPassthroughModelFilterEnabled"
              data-testid="bulk-openai-passthrough-model-filter"
              :disabled="!enableOpenAIPassthroughModelFilter" />
            {{ t('common.enabled') }}
          </label>
        </div>
      </div>

      <!-- OpenAI Codex namespace 工具摊平（兼容开关，仅 OAuth） -->
      <div
        v-if="allOpenAIOAuthOnly"
        class="border-t border-gray-200 pt-4 dark:border-dark-600"
      >
        <div class="mb-3 flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-openai-flatten-namespaces-label"
              class="input-label mb-0"
              for="bulk-edit-openai-flatten-namespaces-enabled"
            >
              {{ t('admin.accounts.openai.flattenNamespaces') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.flattenNamespacesDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAIFlattenNamespaces"
            id="bulk-edit-openai-flatten-namespaces-enabled"
            aria-controls="bulk-edit-openai-flatten-namespaces-body" />
        </div>
        <div
          id="bulk-edit-openai-flatten-namespaces-body"
          v-show="enableOpenAIFlattenNamespaces"
          role="group"
          aria-labelledby="bulk-edit-openai-flatten-namespaces-label"
        >
          <AntSwitch id="bulk-edit-openai-flatten-namespaces-toggle" v-model:checked="openaiFlattenNamespacesEnabled" />
        </div>
      </div>

      <!-- OpenAI API long-context billing -->
      <div
        v-if="allOpenAIPassthroughCapable"
        class="border-t border-gray-200 pt-4 dark:border-dark-600"
      >
        <div class="mb-3 flex items-center justify-between gap-4">
          <div class="flex-1">
            <label
              id="bulk-edit-openai-long-context-billing-label"
              class="input-label mb-0"
              for="bulk-edit-openai-long-context-billing-enabled"
            >
              {{ t('admin.accounts.openai.longContextBilling') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.longContextBillingDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAILongContextBilling"
            id="bulk-edit-openai-long-context-billing-enabled"
            aria-controls="bulk-edit-openai-long-context-billing-body" />
        </div>
        <div
          id="bulk-edit-openai-long-context-billing-body"
          v-show="enableOpenAILongContextBilling"
          role="group"
          aria-labelledby="bulk-edit-openai-long-context-billing-label"
        >
          <AntSwitch data-testid="bulk-edit-openai-long-context-billing-toggle"
            :disabled="!enableOpenAILongContextBilling" v-model:checked="openAILongContextBillingEnabled" />
        </div>
        <p
          class="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
          data-testid="bulk-edit-openai-long-context-shadow-hint"
        >
          {{ t('admin.accounts.bulkEdit.longContextShadowHint') }}
        </p>
      </div>

      <!-- OpenAI API Key ignore default service_tier downgrade -->
      <div
        v-if="allOpenAIAPIKey"
        class="border-t border-gray-200 pt-4 dark:border-dark-600"
      >
        <div class="mb-3 flex items-center justify-between gap-4">
          <div class="flex-1">
            <label
              id="bulk-edit-openai-ignore-default-service-tier-downgrade-label"
              class="input-label mb-0"
              for="bulk-edit-openai-ignore-default-service-tier-downgrade-enabled"
            >
              {{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngrade') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngradeDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAIIgnoreDefaultServiceTierDowngrade"
            id="bulk-edit-openai-ignore-default-service-tier-downgrade-enabled"
            data-testid="bulk-edit-openai-ignore-default-service-tier-downgrade-enabled"
            aria-controls="bulk-edit-openai-ignore-default-service-tier-downgrade-body" />
        </div>
        <div
          id="bulk-edit-openai-ignore-default-service-tier-downgrade-body"
          v-show="enableOpenAIIgnoreDefaultServiceTierDowngrade"
          role="group"
          aria-labelledby="bulk-edit-openai-ignore-default-service-tier-downgrade-label"
        >
          <AntSwitch data-testid="bulk-edit-openai-ignore-default-service-tier-downgrade-toggle"
            aria-labelledby="bulk-edit-openai-ignore-default-service-tier-downgrade-label"
            :disabled="!enableOpenAIIgnoreDefaultServiceTierDowngrade" v-model:checked="openAIIgnoreDefaultServiceTierDowngradeEnabled" />
        </div>
      </div>

      <!-- OpenAI images: size tier routing -->
      <div
        v-if="allOpenAIPassthroughCapable"
        class="border-t border-gray-200 pt-4 dark:border-dark-600"
      >
        <div class="mb-3 flex items-center justify-between gap-4">
          <label
            id="bulk-edit-openai-image-size-tiers-label"
            class="input-label mb-0"
            for="bulk-edit-openai-image-size-tiers-enabled"
          >
            {{ t('admin.accounts.openai.imageSizeTiers') }}
          </label>
          <AntCheckbox v-model:checked="enableOpenAIImageSizeTiers"
            id="bulk-edit-openai-image-size-tiers-enabled"
            data-testid="bulk-edit-openai-image-size-tiers-enabled"
            aria-controls="bulk-edit-openai-image-size-tiers-body" />
        </div>
        <div
          id="bulk-edit-openai-image-size-tiers-body"
          v-show="enableOpenAIImageSizeTiers"
          role="group"
          aria-labelledby="bulk-edit-openai-image-size-tiers-label"
        >
          <OpenAIImageSizeTiersField
            v-model="openAIImageSizeTiers"
            :disabled="!enableOpenAIImageSizeTiers"
            hide-label
            test-id-prefix="bulk-edit-openai-image-size-tier"
          />
        </div>
      </div>

      <!-- OpenAI OAuth WS mode -->
      <div v-if="allOpenAIOAuth" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-openai-ws-mode-label"
            class="input-label mb-0"
            for="bulk-edit-openai-ws-mode-enabled"
          >
            {{ t('admin.accounts.openai.wsMode') }}
          </label>
          <AntCheckbox v-model:checked="enableOpenAIWSMode"
            id="bulk-edit-openai-ws-mode-enabled"
            aria-controls="bulk-edit-openai-ws-mode" />
        </div>
        <div
          id="bulk-edit-openai-ws-mode"
          v-show="enableOpenAIWSMode"
        >
          <p class="mb-3 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.wsModeDesc') }}
          </p>
          <p v-if="openAIWSModeHintKey" class="mb-3 text-xs text-gray-500 dark:text-gray-400">
            {{ t(openAIWSModeHintKey) }}
          </p>
          <AntSelect v-model:value="openaiOAuthResponsesWebSocketV2Mode"
            data-testid="bulk-edit-openai-ws-mode-select"
            :options="openAIWSModeOptions"
            aria-labelledby="bulk-edit-openai-ws-mode-label" class="w-full" />
        </div>
      </div>

      <!-- OpenAI OAuth Codex CLI only -->
      <div v-if="allOpenAIOAuth" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-openai-codex-cli-only-label"
            class="input-label mb-0"
            for="bulk-edit-openai-codex-cli-only-enabled"
          >
            {{ t('admin.accounts.openai.codexCLIOnly') }}
          </label>
          <AntCheckbox v-model:checked="enableCodexCLIOnly"
            id="bulk-edit-openai-codex-cli-only-enabled"
            aria-controls="bulk-edit-openai-codex-cli-only" />
        </div>
        <div
          id="bulk-edit-openai-codex-cli-only"
          v-show="enableCodexCLIOnly"
        >
          <p class="mb-3 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.codexCLIOnlyDesc') }}
          </p>
          <AntSwitch id="bulk-edit-openai-codex-cli-only-toggle" v-model:checked="codexCLIOnlyEnabled" />
        </div>
      </div>

      <!-- OpenAI OAuth: Codex app-server -->
      <div v-if="allOpenAIOAuth" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-openai-codex-app-server-label"
            class="input-label mb-0"
            for="bulk-edit-openai-codex-app-server-enabled"
          >
            {{ t('admin.accounts.openai.codexCLIOnlyAppServer') }}
          </label>
          <AntCheckbox v-model:checked="enableCodexCLIOnlyAppServer"
            id="bulk-edit-openai-codex-app-server-enabled"
            aria-controls="bulk-edit-openai-codex-app-server" />
        </div>
        <div
          id="bulk-edit-openai-codex-app-server"
          v-show="enableCodexCLIOnlyAppServer"
        >
          <p class="mb-3 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.codexCLIOnlyAppServerDesc') }}
          </p>
          <AntSwitch id="bulk-edit-openai-codex-app-server-toggle" v-model:checked="codexCLIOnlyAppServerEnabled" />
        </div>
      </div>

      <!-- Codex 视频读取桥接（OpenAI OAuth / API Key） -->
      <div v-if="allOpenAIVideoReadCapable" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label id="bulk-edit-codex-video-read-bridge-label" class="input-label mb-0" for="bulk-edit-codex-video-read-bridge-enabled">
            {{ t('admin.accounts.openai.codexVideoReadBridge') }}
          </label>
          <AntCheckbox id="bulk-edit-codex-video-read-bridge-enabled" v-model:checked="enableCodexVideoReadBridge"
            aria-controls="bulk-edit-codex-video-read-bridge-body" />
        </div>
        <div id="bulk-edit-codex-video-read-bridge-body" v-if="enableCodexVideoReadBridge">
          <p class="input-hint">{{ allOpenAIAPIKey ? t('admin.accounts.openai.codexVideoReadBridgeApiKeyDesc') : t('admin.accounts.openai.codexVideoReadBridgeDesc') }}</p>
          <AntSelect v-model:value="codexVideoReadBridgeMode" data-testid="bulk-codex-video-read-bridge-select"
            :options="codexVideoReadBridgeModeOptions" aria-labelledby="bulk-edit-codex-video-read-bridge-label" class="w-full" />
        </div>
      </div>

      <!-- Codex 指纹收敛模式（仅 OpenAI OAuth） -->
      <div v-if="allOpenAIOAuth" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label class="input-label mb-0">{{ t('admin.accounts.openai.codexFingerprintMode') }}</label>
          <AntCheckbox id="bulk-edit-openai-codex-fingerprint-mode-enabled"
            v-model:checked="enableCodexFingerprintMode" />
        </div>
        <div v-show="enableCodexFingerprintMode">
          <p class="mb-2 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.codexFingerprintModeDesc') }}
          </p>
          <AntSelect v-model:value="codexFingerprintMode" data-testid="bulk-codex-fingerprint-mode-select" :options="codexFingerprintModeOptions" class="w-full" />
        </div>
      </div>

      <!-- Upstream billing auto probe (any API-key platform) -->
      <div v-if="allBillingProbeCapable" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-upstream-billing-auto-probe-label"
              class="input-label mb-0"
              for="bulk-edit-upstream-billing-auto-probe-enabled"
            >
              {{ t('admin.accounts.upstreamBilling.autoProbe') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.upstreamBilling.autoProbeHint') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableUpstreamBillingAutoProbe"
            id="bulk-edit-upstream-billing-auto-probe-enabled"
            aria-controls="bulk-edit-upstream-billing-auto-probe" />
        </div>
        <div
          id="bulk-edit-upstream-billing-auto-probe"
          v-show="enableUpstreamBillingAutoProbe"
          role="group"
          aria-labelledby="bulk-edit-upstream-billing-auto-probe-label"
        >
          <AntSelect v-model:value="upstreamBillingAutoProbeMode"
            :disabled="!enableUpstreamBillingAutoProbe"
            data-testid="bulk-edit-upstream-billing-auto-probe-select"
            :options="upstreamBillingAutoProbeOptions"
            aria-labelledby="bulk-edit-upstream-billing-auto-probe-label" class="w-full" />
        </div>
      </div>

      <!-- OpenAI API Key endpoint capabilities -->
      <div v-if="allOpenAIAPIKey" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between gap-4">
          <div class="flex-1">
            <label
              id="bulk-edit-openai-endpoint-capabilities-label"
              class="input-label mb-0"
              for="bulk-edit-openai-endpoint-capabilities-enabled"
            >
              {{ t('admin.accounts.openai.endpointCapabilities') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.endpointCapabilitiesDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAIEndpointCapabilities"
            id="bulk-edit-openai-endpoint-capabilities-enabled"
            aria-controls="bulk-edit-openai-endpoint-capabilities-body" />
        </div>
        <div
          id="bulk-edit-openai-endpoint-capabilities-body"
          v-show="enableOpenAIEndpointCapabilities"
          role="group"
          aria-labelledby="bulk-edit-openai-endpoint-capabilities-label"
        >
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <label
              v-for="option in openAIEndpointCapabilityOptions"
              :key="option.value"
              class="flex cursor-pointer items-center gap-2 rounded-lg border border-gray-200 px-3 py-2 text-sm dark:border-dark-600"
            >
              <AntCheckbox :disabled="!enableOpenAIEndpointCapabilities"
                :data-testid="`bulk-edit-openai-endpoint-capability-${option.value}`"
                :checked="openAIEndpointCapabilities.includes(option.value)"
                @change="toggleOpenAIEndpointCapability(option.value)" />
              <span class="text-gray-700 dark:text-gray-200">{{ option.label }}</span>
            </label>
          </div>
        </div>
      </div>

      <!-- OpenAI API Key Responses route -->
      <div v-if="allOpenAIAPIKey" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between gap-4">
          <div class="flex-1">
            <label
              id="bulk-edit-openai-responses-mode-label"
              class="input-label mb-0"
              for="bulk-edit-openai-responses-mode-enabled"
            >
              {{ t('admin.accounts.openai.responsesMode') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.responsesModeDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAIResponsesMode"
            id="bulk-edit-openai-responses-mode-enabled"
            aria-controls="bulk-edit-openai-responses-mode-body" />
        </div>
        <div
          id="bulk-edit-openai-responses-mode-body"
          v-show="enableOpenAIResponsesMode"
          role="group"
          aria-labelledby="bulk-edit-openai-responses-mode-label"
        >
          <AntSelect v-model:value="openAIResponsesMode"
            :disabled="!enableOpenAIResponsesMode || !openAIResponsesModeApplicable"
            data-testid="bulk-edit-openai-responses-mode-select"
            :options="openAIResponsesModeOptions"
            aria-labelledby="bulk-edit-openai-responses-mode-label" class="w-full" />
          <p
            v-if="enableOpenAIEndpointCapabilities && !openAITextGenerationCapabilityEnabled"
            class="mt-2 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
            data-testid="bulk-edit-openai-responses-mode-not-applicable"
          >
            {{ t('admin.accounts.openai.responsesModeTextDisabledHint') }}
          </p>
        </div>
      </div>

      <!-- OpenAI API Key WS mode -->
      <div v-if="allOpenAIAPIKey" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-openai-apikey-ws-mode-label"
            class="input-label mb-0"
            for="bulk-edit-openai-apikey-ws-mode-enabled"
          >
            {{ t('admin.accounts.openai.wsMode') }}
          </label>
          <AntCheckbox v-model:checked="enableOpenAIAPIKeyWSMode"
            id="bulk-edit-openai-apikey-ws-mode-enabled"
            aria-controls="bulk-edit-openai-apikey-ws-mode" />
        </div>
        <div
          id="bulk-edit-openai-apikey-ws-mode"
          v-show="enableOpenAIAPIKeyWSMode"
        >
          <p class="mb-3 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.wsModeDesc') }}
          </p>
          <p v-if="openAIAPIKeyWSModeHintKey" class="mb-3 text-xs text-gray-500 dark:text-gray-400">
            {{ t(openAIAPIKeyWSModeHintKey) }}
          </p>
          <AntSelect v-model:value="openaiAPIKeyResponsesWebSocketV2Mode"
            data-testid="bulk-edit-openai-apikey-ws-mode-select"
            :options="openAIWSModeOptions"
            aria-labelledby="bulk-edit-openai-apikey-ws-mode-label" class="w-full" />
        </div>
      </div>

      <!-- OpenAI Compact mode -->
      <div v-if="allOpenAIPassthroughCapable" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-openai-compact-mode-label"
              class="input-label mb-0"
              for="bulk-edit-openai-compact-mode-enabled"
            >
              {{ t('admin.accounts.openai.compactMode') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.compactModeDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAICompactMode"
            id="bulk-edit-openai-compact-mode-enabled"
            aria-controls="bulk-edit-openai-compact-mode" />
        </div>
        <div
          id="bulk-edit-openai-compact-mode"
          v-show="enableOpenAICompactMode"
        >
          <AntSelect v-model:value="openAICompactMode"
            data-testid="bulk-edit-openai-compact-mode-select"
            :options="openAICompactModeOptions"
            aria-labelledby="bulk-edit-openai-compact-mode-label" class="w-full" />
        </div>
      </div>

      <!-- OpenAI Compact model mapping -->
      <div v-if="allOpenAIPassthroughCapable" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <div class="flex-1 pr-4">
            <label
              id="bulk-edit-openai-compact-model-mapping-label"
              class="input-label mb-0"
              for="bulk-edit-openai-compact-model-mapping-enabled"
            >
              {{ t('admin.accounts.openai.compactModelMapping') }}
            </label>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.openai.compactModelMappingDesc') }}
            </p>
          </div>
          <AntCheckbox v-model:checked="enableOpenAICompactModelMapping"
            id="bulk-edit-openai-compact-model-mapping-enabled"
            aria-controls="bulk-edit-openai-compact-model-mapping" />
        </div>
        <div
          id="bulk-edit-openai-compact-model-mapping"
          v-show="enableOpenAICompactModelMapping"
        >
          <div v-if="openAICompactModelMappings.length > 0" class="mb-3 space-y-2">
            <div
              v-for="(mapping, index) in openAICompactModelMappings"
              :key="index"
              class="flex items-center gap-2"
            >
              <AntInput v-model:value="mapping.from"
                type="text"
                class="flex-1"
                :placeholder="t('admin.accounts.fromModel')"
                data-testid="bulk-edit-openai-compact-model-mapping-input" />
              <span class="text-gray-400">→</span>
              <AntInput v-model:value="mapping.to"
                type="text"
                class="flex-1"
                :placeholder="t('admin.accounts.toModel')"
                data-testid="bulk-edit-openai-compact-model-mapping-input" />
              <AntButton type="text" size="small" danger @click="removeOpenAICompactModelMapping(index)">
                <Icon name="trash" size="sm" />
              </AntButton>
            </div>
          </div>
          <AntButton data-testid="bulk-edit-openai-compact-model-mapping-add"
            @click="addOpenAICompactModelMapping" class="w-full">
            + {{ t('admin.accounts.addMapping') }}
          </AntButton>
        </div>
      </div>

      <div v-if="allAnthropicSubscriptionAccounts" class="border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="mb-3 flex items-center justify-between">
          <label
            id="bulk-edit-rpm-limit-label"
            class="input-label mb-0"
            for="bulk-edit-rpm-limit-enabled"
          >
            {{ t('admin.accounts.quotaControl.rpmLimit.label') }}
          </label>
          <AntCheckbox v-model:checked="enableRpmLimit"
            id="bulk-edit-rpm-limit-enabled"
            aria-controls="bulk-edit-rpm-limit-body" />
        </div>

        <div
          id="bulk-edit-rpm-limit-body"
          v-show="enableRpmLimit"
          role="group"
          aria-labelledby="bulk-edit-rpm-limit-label"
        >
          <div class="mb-3 flex items-center justify-between">
            <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('admin.accounts.quotaControl.rpmLimit.hint') }}</span>
            <AntSwitch v-model:checked="rpmLimitEnabled" />
          </div>

          <div v-if="rpmLimitEnabled" class="space-y-3">
            <div>
              <label class="input-label text-xs">{{ t('admin.accounts.quotaControl.rpmLimit.baseRpm') }}</label>
              <AntInput :value="bulkBaseRpm ?? ''" @update:value="bulkBaseRpm = $event === '' ? null : Number($event)"
                type="number"
                min="1"
                max="1000"
                step="1"
                :placeholder="t('admin.accounts.quotaControl.rpmLimit.baseRpmPlaceholder')" />
              <p class="input-hint">{{ t('admin.accounts.quotaControl.rpmLimit.baseRpmHint') }}</p>
            </div>

            <div>
              <label class="input-label text-xs">{{ t('admin.accounts.quotaControl.rpmLimit.strategy') }}</label>
              <div class="flex gap-2">
                <AntButton class="account-choice" :aria-pressed="bulkRpmStrategy === 'tiered'" @click="bulkRpmStrategy = 'tiered'">{{ t('admin.accounts.quotaControl.rpmLimit.strategyTiered') }}</AntButton>
                <AntButton class="account-choice" :aria-pressed="bulkRpmStrategy === 'sticky_exempt'" @click="bulkRpmStrategy = 'sticky_exempt'">{{ t('admin.accounts.quotaControl.rpmLimit.strategyStickyExempt') }}</AntButton>
              </div>
            </div>

            <div v-if="bulkRpmStrategy === 'tiered'">
              <label class="input-label text-xs">{{ t('admin.accounts.quotaControl.rpmLimit.stickyBuffer') }}</label>
              <AntInput :value="bulkRpmStickyBuffer ?? ''" @update:value="bulkRpmStickyBuffer = $event === '' ? null : Number($event)"
                type="number"
                min="1"
                step="1"
                :placeholder="t('admin.accounts.quotaControl.rpmLimit.stickyBufferPlaceholder')" />
              <p class="input-hint">{{ t('admin.accounts.quotaControl.rpmLimit.stickyBufferHint') }}</p>
            </div>

            </div>
          </div>

        <!-- 用户消息限速模式（独立于 RPM 开关，始终可见） -->
        <div class="mt-4">
          <label class="input-label">{{ t('admin.accounts.quotaControl.rpmLimit.userMsgQueue') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400 mb-2">
            {{ t('admin.accounts.quotaControl.rpmLimit.userMsgQueueHint') }}
          </p>
          <div class="flex space-x-2">
            <AntButton v-for="opt in umqModeOptions" :key="opt.value"
              @click="userMsgQueueMode = userMsgQueueMode === opt.value ? null : opt.value" :aria-pressed="userMsgQueueMode === opt.value" class="account-choice">
              {{ opt.label }}
            </AntButton>
          </div>
        </div>
      </div>
    </form>
    <template #footer>
      <span class="account-drawer-summary" aria-live="polite">
        {{ t(targetMode === 'filtered' ? 'admin.accounts.editorSections.filtered' : 'admin.accounts.editorSections.selected', { count: targetPreviewCount }) }}
        <template v-if="changeCount"> · {{ t('admin.accounts.editorSections.changeCount', { count: changeCount }) }}</template>
      </span>
      <AntButton :disabled="submitting" @click="handleClose">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="bulk-edit-account-form" :loading="submitting"
        :disabled="!changeCount || !targetPreviewCount">
        {{ t(submitting ? 'admin.accounts.bulkEdit.updating' : 'admin.accounts.bulkEdit.submit') }}
      </AntButton>
    </template>
  </AccountDrawer>
  <ConfirmDialog :show="pendingErrorCode !== null" :title="t('admin.accounts.customErrorCodes')"
    :message="t(pendingErrorCode === 529 ? 'admin.accounts.customErrorCodes529Warning' : 'admin.accounts.customErrorCodes429Warning')"
    @cancel="resolveErrorCode(false)" @confirm="resolveErrorCode(true)" />
  <ConfirmDialog
    :show="showMixedChannelWarning"
    :title="t('admin.accounts.mixedChannelWarningTitle')"
    :message="mixedChannelWarningMessage"
    :confirm-text="t('common.confirm')"
    :cancel-text="t('common.cancel')"
    :danger="true"
    @confirm="handleMixedChannelConfirm"
    @cancel="handleMixedChannelCancel"
  />
</template>

<script setup lang="ts">
import VideoRates from './VideoRates.vue'
import type {VideoRate} from './videoSettings'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { ref, watch, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type {
  Proxy as ProxyConfig,
  AdminGroup,
  AccountPlatform,
  AccountType,
  OpenAICompactMode,
  OpenAIEndpointCapability,
  OpenAIResponsesMode
} from '@/types'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import { useErrorCodeConfirmation } from '@/components/admin/account/useErrorCodeConfirmation'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { platformLabel } from '@/utils/platformColors'
import ConfirmDialog from '@/components/admin/account/AccountConfirmDialog.vue'
import ProxySelector from '@/components/common/ProxySelector.vue'
import GroupSelector from '@/components/common/GroupSelector.vue'
import ModelWhitelistSelector from '@/components/account/ModelWhitelistSelector.vue'
import ClaudeModelAllowlistField, { type AccountModelAllowlist } from '@/components/account/ClaudeModelAllowlistField.vue'
import Icon from '@/components/icons/Icon.vue'
import {
  buildModelMappingObject as buildModelMappingPayload,
  getPresetMappingsByPlatform
} from '@/composables/useModelWhitelist'
import HeaderOverrideEditor from '@/components/account/HeaderOverrideEditor.vue'
import {
  buildHeaderOverridesObject,
  isHeaderOverrideCapable,
  validateHeaderOverrideRows,
  HEADER_OVERRIDE_ENABLED_CREDENTIAL_KEY,
  HEADER_OVERRIDES_CREDENTIAL_KEY,
  type HeaderOverrideRow
} from '@/components/account/credentialsBuilder'
import GrokBaseUrlPresets from '@/components/account/GrokBaseUrlPresets.vue'
import OpenAIImageSizeTiersField from '@/components/account/OpenAIImageSizeTiersField.vue'
import {
  OPENAI_IMAGE_SIZE_TIERS,
  OPENAI_IMAGE_SIZE_TIERS_EXTRA_KEY,
  openAIImageSizeTiersPayload,
  type OpenAIImageSizeTier
} from '@/components/account/openaiImageSizeTiers'
import { OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_EXTRA_KEY } from '@/components/account/openaiServiceTierBilling'
import {
  OPENAI_WS_MODE_CTX_POOL,
  OPENAI_WS_MODE_OFF,
  OPENAI_WS_MODE_PASSTHROUGH,
  OPENAI_WS_MODE_HTTP_BRIDGE,
  isOpenAIWSModeEnabled,
  resolveOpenAIWSModeHintKey
} from '@/utils/openaiWsMode'
import type { OpenAIWSMode } from '@/utils/openaiWsMode'
import {
  normalizeNonNegativeNumberOnBlur,
  normalizePositiveIntOnBlur,
  resolveNonNegativeNumberInput,
  resolveOptionalPositiveIntInput,
  resolvePositiveIntInput,
  type NumericInputValue
} from '@/utils/numberInput'
interface Props {
  show: boolean
  accountIds: number[]
  selectedPlatforms: AccountPlatform[]
  selectedTypes: AccountType[]
  target?: {
    mode: 'selected' | 'filtered'
    filters?: Record<string, unknown>
    previewCount?: number
    selectedPlatforms?: AccountPlatform[]
    selectedTypes?: AccountType[]
  }
  proxies: ProxyConfig[]
  groups: AdminGroup[]
}

const props = defineProps<Props>()
const emit = defineEmits<{
  close: []
  updated: []
}>()

const { t } = useI18n()
const appStore = useAppStore()

// Platform awareness
const targetMode = computed(() => props.target?.mode ?? 'selected')
const targetPreviewCount = computed(() => props.target?.previewCount ?? props.accountIds.length)
const targetSelectedPlatforms = computed(() => props.target?.selectedPlatforms ?? props.selectedPlatforms)
const targetSelectedTypes = computed(() => props.target?.selectedTypes ?? props.selectedTypes)
// Grok 快捷端点仅在所选账号全部为 grok 平台时展示（其他平台不显示）
const allTargetsGrok = computed(
  () =>
    targetSelectedPlatforms.value.length > 0 &&
    targetSelectedPlatforms.value.every((p) => p === 'grok')
)
const isMixedPlatform = computed(() => targetSelectedPlatforms.value.length > 1)

const allOpenAIPassthroughCapable = computed(() => {
  return (
    targetSelectedPlatforms.value.length === 1 &&
    targetSelectedPlatforms.value[0] === 'openai' &&
    targetSelectedTypes.value.length > 0 &&
    targetSelectedTypes.value.every(t => t === 'oauth' || t === 'setup-token' || t === 'apikey')
  )
})

const allOpenAIOAuth = computed(() => {
  return (
    targetSelectedPlatforms.value.length === 1 &&
    targetSelectedPlatforms.value[0] === 'openai' &&
    targetSelectedTypes.value.length > 0 &&
    targetSelectedTypes.value.every(t => t === 'oauth' || t === 'setup-token')
  )
})

// 严格 OAuth（不含 setup-token）：namespace 摊平兼容开关只对 OAuth 账号生效
const allOpenAIOAuthOnly = computed(() => {
  return (
    targetSelectedPlatforms.value.length === 1 &&
    targetSelectedPlatforms.value[0] === 'openai' &&
    targetSelectedTypes.value.length > 0 &&
    targetSelectedTypes.value.every(t => t === 'oauth')
  )
})

const allOpenAIAPIKey = computed(() => {
  return (
    targetSelectedPlatforms.value.length === 1 &&
    targetSelectedPlatforms.value[0] === 'openai' &&
    targetSelectedTypes.value.length > 0 &&
    targetSelectedTypes.value.every(t => t === 'apikey')
  )
})

const allOpenAIVideoReadCapable = computed(() => {
  return (
    targetSelectedPlatforms.value.length === 1 &&
    targetSelectedPlatforms.value[0] === 'openai' &&
    targetSelectedTypes.value.length > 0 &&
    targetSelectedTypes.value.every(t => t === 'oauth' || t === 'apikey')
  )
})

// 上游倍率自动探测已放宽到全部 API-key 平台：只要求所选类型全为 apikey，
// 平台不限（sub2api 上游即可应答 /v1/sub2api/billing）。
const allBillingProbeCapable = computed(() => {
  return (
    targetSelectedTypes.value.length > 0 &&
    targetSelectedTypes.value.every(t => t === 'apikey')
  )
})

// 是否全部为支持请求头覆写的平台/账号类型
// 所选平台 × 所选类型的全组合均需具备覆写资格（实际选中账号是该组合的子集，
// 按交叉积判定偏保守但绝不放行不合资格的账号）
const allHeaderOverrideCapable = computed(() => {
  return (
    targetSelectedPlatforms.value.length > 0 &&
    targetSelectedTypes.value.length > 0 &&
    targetSelectedPlatforms.value.every(p =>
      targetSelectedTypes.value.every(ty => isHeaderOverrideCapable(p, ty))
    )
  )
})

const allAnthropicSubscriptionAccounts = computed(() => {
  return (
    targetSelectedPlatforms.value.length === 1 &&
    targetSelectedPlatforms.value[0] === 'anthropic' &&
    targetSelectedTypes.value.every(t => t === 'oauth' || t === 'setup-token' || t === 'web')
  )
})

const filteredPresets = computed(() => {
  if (targetSelectedPlatforms.value.length === 0) return []

  const dedupedPresets = new Map<string, ReturnType<typeof getPresetMappingsByPlatform>[number]>()
  for (const platform of targetSelectedPlatforms.value) {
    for (const preset of getPresetMappingsByPlatform(platform)) {
      const key = `${preset.from}=>${preset.to}`
      if (!dedupedPresets.has(key)) {
        dedupedPresets.set(key, preset)
      }
    }
  }

  return Array.from(dedupedPresets.values())
})

// Model mapping type
interface ModelMapping {
  from: string
  to: string
}

// State - field enable flags
const enableBaseUrl = ref(false)
const enableModelRestriction = ref(false)
const enableCustomErrorCodes = ref(false)
const enableInterceptWarmup = ref(false)
// 身份上报变量仅 api_key 账号可用：所选账号里只要混有其它类型就不开放
const headerOverrideAllowVariables = computed(
  () =>
    targetSelectedTypes.value.length > 0 &&
    targetSelectedTypes.value.every((type) => type === 'apikey')
)
const enableHeaderOverride = ref(false)
const enableProxy = ref(false)
const enableConcurrency = ref(false)
const enableLoadFactor = ref(false)
const enablePriority = ref(false)
const overwriteVideo=ref(false)
const videoCosts=ref<VideoRate[]>([])
const enableRateMultiplier = ref(false)
const enableStatus = ref(false)
const enableGroups = ref(false)
const enableOpenAIPassthrough = ref(false)
const enableOpenAIPassthroughModelFilter = ref(false)
const enableOpenAIFlattenNamespaces = ref(false)
const enableOpenAILongContextBilling = ref(false)
const enableOpenAIIgnoreDefaultServiceTierDowngrade = ref(false)
const enableOpenAIImageSizeTiers = ref(false)
const enableOpenAIEndpointCapabilities = ref(false)
const enableOpenAIResponsesMode = ref(false)
const enableOpenAIWSMode = ref(false)
const enableOpenAIAPIKeyWSMode = ref(false)
const enableUpstreamBillingAutoProbe = ref(false)
const enableCodexCLIOnly = ref(false)
const enableCodexCLIOnlyAppServer = ref(false)
const enableOpenAICompactMode = ref(false)
const enableOpenAICompactModelMapping = ref(false)
const enableRpmLimit = ref(false)

// State - field values
const submitting = ref(false)
const showMixedChannelWarning = ref(false)
const mixedChannelWarningMessage = ref('')
const pendingUpdatesForConfirm = ref<Record<string, unknown> | null>(null)
const baseUrl = ref('')
const modelRestrictionMode = ref<'whitelist' | 'mapping'>('whitelist')
const allowedModels = ref<string[]>([])
const claudeModelAllowlist = ref<AccountModelAllowlist>({ enabled: false, models: [] })
const applyClaudeAllowlist = ref(false)
const modelMappings = ref<ModelMapping[]>([])
const selectedErrorCodes = ref<number[]>([])
const customErrorCodeInput = ref<number | null>(null)
const interceptWarmupRequests = ref(false)
const headerOverrideEnabled = ref(false)
const headerOverrideRows = ref<HeaderOverrideRow[]>([])
const proxyId = ref<number | null>(null)
const concurrency = ref<NumericInputValue>(null)
const loadFactor = ref<NumericInputValue>(null)
const priority = ref<NumericInputValue>(null)
const rateMultiplier = ref<NumericInputValue>(null)
const resolvedConcurrency = computed(() => resolvePositiveIntInput(concurrency.value, 1))
const status = ref<'active' | 'inactive'>('active')
const groupIds = ref<number[]>([])
const openaiPassthroughEnabled = ref(false)
const openaiPassthroughModelFilterEnabled = ref(false)
// Codex namespace 工具摊平兼容开关（仅 OAuth），缺省关闭即原样保留
const openaiFlattenNamespacesEnabled = ref(false)
const openAILongContextBillingEnabled = ref(false)
const openAIIgnoreDefaultServiceTierDowngradeEnabled = ref(false)
const openAIImageSizeTiers = ref<OpenAIImageSizeTier[]>([...OPENAI_IMAGE_SIZE_TIERS])
const openAIEndpointCapabilities = ref<OpenAIEndpointCapability[]>([
  'chat_completions',
  'embeddings'
])
const openAIResponsesMode = ref<OpenAIResponsesMode>('auto')
const openaiOAuthResponsesWebSocketV2Mode = ref<OpenAIWSMode>(OPENAI_WS_MODE_OFF)
const openaiAPIKeyResponsesWebSocketV2Mode = ref<OpenAIWSMode>(OPENAI_WS_MODE_OFF)
const upstreamBillingAutoProbeMode = ref<'enabled' | 'disabled'>('enabled')
const codexCLIOnlyEnabled = ref(false)
const codexCLIOnlyAppServerEnabled = ref(false)
type CodexVideoReadBridgeMode = 'inherit' | 'enabled' | 'disabled'
const enableCodexVideoReadBridge = ref(false)
const codexVideoReadBridgeMode = ref<CodexVideoReadBridgeMode>('inherit')
const codexVideoReadBridgeModeOptions = computed(() => {
  if (allOpenAIAPIKey.value) {
    return [
      { value: 'disabled' as CodexVideoReadBridgeMode, label: t('admin.accounts.openai.codexVideoReadBridgeDisabled') },
      { value: 'enabled' as CodexVideoReadBridgeMode, label: t('admin.accounts.openai.codexVideoReadBridgeEnabled') },
    ]
  }
  return [
    { value: 'inherit' as CodexVideoReadBridgeMode, label: t('admin.accounts.openai.codexVideoReadBridgeInherit') },
    { value: 'enabled' as CodexVideoReadBridgeMode, label: t('admin.accounts.openai.codexVideoReadBridgeEnabled') },
    { value: 'disabled' as CodexVideoReadBridgeMode, label: t('admin.accounts.openai.codexVideoReadBridgeDisabled') },
  ]
})
watch(
  allOpenAIAPIKey,
  (isAPIKeyOnly) => {
    if (isAPIKeyOnly && codexVideoReadBridgeMode.value === 'inherit') {
      codexVideoReadBridgeMode.value = 'disabled'
    }
  },
  { immediate: true }
)
type CodexFingerprintMode = 'off' | 'device' | 'session' | 'full'
const enableCodexFingerprintMode = ref(false)
const codexFingerprintMode = ref<CodexFingerprintMode>('off')
const codexFingerprintModeOptions = computed(() => [
  { value: 'off' as CodexFingerprintMode, label: t('admin.accounts.openai.codexFingerprintOff') },
  { value: 'device' as CodexFingerprintMode, label: t('admin.accounts.openai.codexFingerprintDevice') },
  { value: 'session' as CodexFingerprintMode, label: t('admin.accounts.openai.codexFingerprintSession') },
  { value: 'full' as CodexFingerprintMode, label: t('admin.accounts.openai.codexFingerprintFull') },
])
const openAICompactMode = ref<OpenAICompactMode>('auto')
const openAICompactModelMappings = ref<ModelMapping[]>([])
const rpmLimitEnabled = ref(false)
const bulkBaseRpm = ref<number | null>(null)
const bulkRpmStrategy = ref<'tiered' | 'sticky_exempt'>('tiered')
const bulkRpmStickyBuffer = ref<number | null>(null)
const userMsgQueueMode = ref<string | null>(null)
const umqModeOptions = computed(() => [
  { value: '', label: t('admin.accounts.quotaControl.rpmLimit.umqModeOff') },
  { value: 'throttle', label: t('admin.accounts.quotaControl.rpmLimit.umqModeThrottle') },
  { value: 'serialize', label: t('admin.accounts.quotaControl.rpmLimit.umqModeSerialize') },
])

// Common HTTP error codes
const commonErrorCodes = [
  { value: 401, label: 'Unauthorized' },
  { value: 403, label: 'Forbidden' },
  { value: 429, label: 'Rate Limit' },
  { value: 500, label: 'Server Error' },
  { value: 502, label: 'Bad Gateway' },
  { value: 503, label: 'Unavailable' },
  { value: 529, label: 'Overloaded' }
]

const statusOptions = computed(() => [
  { value: 'active', label: t('common.active') },
  { value: 'inactive', label: t('common.inactive') }
])
const upstreamBillingAutoProbeOptions = computed(() => [
  { value: 'enabled', label: t('common.enabled') },
  { value: 'disabled', label: t('common.disabled') }
])
const isOpenAIModelRestrictionDisabled = computed(
  () =>
    allOpenAIPassthroughCapable.value &&
    enableOpenAIPassthrough.value &&
    openaiPassthroughEnabled.value &&
    enableOpenAIPassthroughModelFilter.value &&
    !openaiPassthroughModelFilterEnabled.value
)

const openAIWSModeOptions = computed(() => [
  { value: OPENAI_WS_MODE_OFF, label: t('admin.accounts.openai.wsModeOff') },
  { value: OPENAI_WS_MODE_CTX_POOL, label: t('admin.accounts.openai.wsModeCtxPool') },
  { value: OPENAI_WS_MODE_PASSTHROUGH, label: t('admin.accounts.openai.wsModePassthrough') },
  { value: OPENAI_WS_MODE_HTTP_BRIDGE, label: t('admin.accounts.openai.wsModeHttpBridge') }
])
const openAICompactModeOptions = computed(() => [
  { value: 'auto', label: t('admin.accounts.openai.compactModeAuto') },
  { value: 'force_on', label: t('admin.accounts.openai.compactModeForceOn') },
  { value: 'force_off', label: t('admin.accounts.openai.compactModeForceOff') }
])
const openAIResponsesModeOptions = computed(() => [
  { value: 'auto', label: t('admin.accounts.openai.responsesModeAuto') },
  { value: 'force_responses', label: t('admin.accounts.openai.responsesModeForceResponses') },
  {
    value: 'force_chat_completions',
    label: t('admin.accounts.openai.responsesModeForceChatCompletions')
  }
])
const openAITextEndpointCapabilityLabel = computed(() => {
  if (openAIResponsesMode.value === 'force_responses') {
    return t('admin.accounts.openai.capabilityResponses')
  }
  if (openAIResponsesMode.value === 'force_chat_completions') {
    return t('admin.accounts.openai.capabilityChatCompletions')
  }
  return t('admin.accounts.openai.capabilityTextAuto')
})
const openAIEndpointCapabilityOptions = computed<
  Array<{ value: OpenAIEndpointCapability; label: string }>
>(() => [
  { value: 'chat_completions', label: openAITextEndpointCapabilityLabel.value },
  { value: 'embeddings', label: t('admin.accounts.openai.capabilityEmbeddings') },
  { value: 'seedance', label: 'Seedance (Ark)' }
])
const openAITextGenerationCapabilityEnabled = computed(() =>
  openAIEndpointCapabilities.value.includes('chat_completions')
)
const openAIResponsesModeApplicable = computed(
  () => !enableOpenAIEndpointCapabilities.value || openAITextGenerationCapabilityEnabled.value
)

const normalizeOpenAIEndpointCapabilities = (values: OpenAIEndpointCapability[]) => {
  const allowed: OpenAIEndpointCapability[] = ['chat_completions', 'embeddings', 'seedance']
  const selected = allowed.filter((value) => values.includes(value))
  return selected.length > 0 ? selected : ['chat_completions', 'embeddings'] as OpenAIEndpointCapability[]
}

const toggleOpenAIEndpointCapability = (
  capability: OpenAIEndpointCapability
) => {
  if (openAIEndpointCapabilities.value.includes(capability)) {
    if (openAIEndpointCapabilities.value.length <= 1) {
      return
    }
    openAIEndpointCapabilities.value = openAIEndpointCapabilities.value.filter(
      (value) => value !== capability
    )
    if (!openAITextGenerationCapabilityEnabled.value) {
      openAIResponsesMode.value = 'auto'
    }
    return
  }
  openAIEndpointCapabilities.value = normalizeOpenAIEndpointCapabilities([
    ...openAIEndpointCapabilities.value,
    capability
  ])
}
const openAIWSModeHintKey = computed(() =>
  resolveOpenAIWSModeHintKey(openaiOAuthResponsesWebSocketV2Mode.value)
)
const openAIAPIKeyWSModeHintKey = computed(() =>
  resolveOpenAIWSModeHintKey(openaiAPIKeyResponsesWebSocketV2Mode.value)
)

// Model mapping helpers
const addModelMapping = () => {
  modelMappings.value.push({ from: '', to: '' })
}

const removeModelMapping = (index: number) => {
  modelMappings.value.splice(index, 1)
}

const addOpenAICompactModelMapping = () => {
  openAICompactModelMappings.value.push({ from: '', to: '' })
}

const removeOpenAICompactModelMapping = (index: number) => {
  openAICompactModelMappings.value.splice(index, 1)
}

const addPresetMapping = (from: string, to: string) => {
  const exists = modelMappings.value.some((m) => m.from === from)
  if (exists) {
    appStore.showInfo(t('admin.accounts.mappingExists', { model: from }))
    return
  }
  modelMappings.value.push({ from, to })
}

// Error code helpers
const { confirmErrorCode, pendingErrorCode, resolveErrorCode } = useErrorCodeConfirmation()
const toggleErrorCode = async (code: number) => {
  const index = selectedErrorCodes.value.indexOf(code)
  if (index === -1) {
    if ((code === 429 || code === 529) && !(await confirmErrorCode(code))) return
    selectedErrorCodes.value.push(code)
  } else {
    selectedErrorCodes.value.splice(index, 1)
  }
}

const addCustomErrorCode = async () => {
  const code = customErrorCodeInput.value
  if (code === null || code < 100 || code > 599) {
    appStore.showError(t('admin.accounts.invalidErrorCode'))
    return
  }
  if (selectedErrorCodes.value.includes(code)) {
    appStore.showInfo(t('admin.accounts.errorCodeExists'))
    return
  }
  if ((code === 429 || code === 529) && !(await confirmErrorCode(code))) return
  selectedErrorCodes.value.push(code)
  customErrorCodeInput.value = null
}

const removeErrorCode = (code: number) => {
  const index = selectedErrorCodes.value.indexOf(code)
  if (index !== -1) {
    selectedErrorCodes.value.splice(index, 1)
  }
}

const buildModelMappingObject = (): Record<string, string> | null => {
  return buildModelMappingPayload(
    modelRestrictionMode.value,
    allowedModels.value,
    modelMappings.value
  )
}

const buildOpenAICompactModelMapping = (): Record<string, string> | null => {
  return buildModelMappingPayload('mapping', [], openAICompactModelMappings.value)
}

const buildUpdatePayload = (): Record<string, unknown> | null => {
  const updates: Record<string, unknown> = {}
  const credentials: Record<string, unknown> = {}
  let credentialsChanged = false
  const applyOpenAILongContextBilling =
    enableOpenAILongContextBilling.value && allOpenAIPassthroughCapable.value
  const applyOpenAIIgnoreDefaultServiceTierDowngrade =
    enableOpenAIIgnoreDefaultServiceTierDowngrade.value && allOpenAIAPIKey.value
  const applyOpenAIEndpointCapabilities =
    enableOpenAIEndpointCapabilities.value && allOpenAIAPIKey.value
  const applyOpenAIResponsesMode = enableOpenAIResponsesMode.value && allOpenAIAPIKey.value
  const ensureExtra = (): Record<string, unknown> => {
    if (!updates.extra) {
      updates.extra = {}
    }
    return updates.extra as Record<string, unknown>
  }

  if (enableProxy.value) {
    // 后端期望 proxy_id: 0 表示清除代理，而不是 null
    updates.proxy_id = proxyId.value === null ? 0 : proxyId.value
  }

  if (enableConcurrency.value) {
    updates.concurrency = resolvePositiveIntInput(concurrency.value, 1)
  }

  if (enableLoadFactor.value) {
    // 空值/NaN/0 时发送 0（后端约定 <= 0 表示清除）
    updates.load_factor = resolveOptionalPositiveIntInput(loadFactor.value) ?? 0
  }

  if (enablePriority.value) {
    updates.priority = resolvePositiveIntInput(priority.value, 1)
  }

  if(overwriteVideo.value) ensureExtra().video_costs=videoCosts.value
  if (enableRateMultiplier.value) {
    updates.rate_multiplier = resolveNonNegativeNumberInput(rateMultiplier.value, 1)
  }

  if (enableStatus.value) {
    updates.status = status.value
  }

  if (enableGroups.value) {
    updates.group_ids = groupIds.value
  }

  if (enableBaseUrl.value) {
    const baseUrlValue = baseUrl.value.trim()
    if (baseUrlValue) {
      credentials.base_url = baseUrlValue
      if (props.selectedPlatforms.length > 0 && props.selectedPlatforms.every((p) => p === 'ollama_cloud')) {
        const anthropicBase = baseUrlValue.replace(/\/v1\/?$/, '') || baseUrlValue
        credentials.api_base_urls = {
          chat_completions: baseUrlValue,
          responses: baseUrlValue,
          anthropic: anthropicBase
        }
      }
      credentialsChanged = true
    }
  }

  if (enableOpenAIPassthrough.value) {
    const extra = ensureExtra()
    extra.openai_passthrough = openaiPassthroughEnabled.value
    if (!openaiPassthroughEnabled.value) {
      extra.openai_oauth_passthrough = false
    }
  }

  // extra 按键合并；未勾选修改时省略该键，保留各账号原有的筛选设置。
  if (enableOpenAIPassthroughModelFilter.value && allOpenAIPassthroughCapable.value) {
    ensureExtra().openai_passthrough_model_filter = openaiPassthroughModelFilterEnabled.value
  }

  // 同时校验可见性：勾选后又改了目标筛选条件时，不应把该键写到非 OAuth 账号上
  if (enableOpenAIFlattenNamespaces.value && allOpenAIOAuthOnly.value) {
    const extra = ensureExtra()
    extra.openai_responses_flatten_namespaces = openaiFlattenNamespacesEnabled.value
  }

  if (applyOpenAILongContextBilling) {
    const extra = ensureExtra()
    extra.openai_long_context_billing_enabled = openAILongContextBillingEnabled.value
  }

  if (applyOpenAIIgnoreDefaultServiceTierDowngrade) {
    const extra = ensureExtra()
    extra[OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_EXTRA_KEY] =
      openAIIgnoreDefaultServiceTierDowngradeEnabled.value
  }

  if (enableOpenAIImageSizeTiers.value && allOpenAIPassthroughCapable.value) {
    // extra 按 JSONB 合并写入，不限档位用空列表覆盖旧值。
    ensureExtra()[OPENAI_IMAGE_SIZE_TIERS_EXTRA_KEY] = openAIImageSizeTiersPayload(openAIImageSizeTiers.value) ?? []
  }

  if (applyOpenAIEndpointCapabilities) {
    credentials.openai_capabilities =
      openAIEndpointCapabilities.value.length === 2 && !openAIEndpointCapabilities.value.includes('seedance')
        ? null
        : [...openAIEndpointCapabilities.value]
    credentialsChanged = true
  }

  if (
    applyOpenAIResponsesMode ||
    (applyOpenAIEndpointCapabilities && !openAITextGenerationCapabilityEnabled.value)
  ) {
    const extra = ensureExtra()
    extra.openai_responses_mode =
      !openAIResponsesModeApplicable.value || openAIResponsesMode.value === 'auto'
        ? null
        : openAIResponsesMode.value
  }

  if (applyClaudeAllowlist.value) { ensureExtra().model_allowlist = { ...claudeModelAllowlist.value, models: [...claudeModelAllowlist.value.models] } }
  if (enableModelRestriction.value && !isOpenAIModelRestrictionDisabled.value) {
    // 统一使用 model_mapping 字段
    if (modelRestrictionMode.value === 'whitelist') {
      // 白名单模式：将模型转换为 model_mapping 格式（key=value）
      // 空白名单表示“支持所有模型”，需显式发送空对象以覆盖已有限制。
      const mapping: Record<string, string> = {}
      for (const m of allowedModels.value) {
        mapping[m] = m
      }
      credentials.model_mapping = mapping
      credentialsChanged = true
    } else {
      // 映射模式下空配置同样表示“支持所有模型”。
      const modelMapping = buildModelMappingObject()
      credentials.model_mapping = modelMapping ?? {}
      credentialsChanged = true
    }
    if (props.selectedPlatforms.includes('ollama_cloud') || props.selectedPlatforms.includes('typesafe')) {
      ensureExtra().allowed_models = null
    }
  }

  if (enableCustomErrorCodes.value) {
    credentials.custom_error_codes_enabled = true
    credentials.custom_error_codes = [...selectedErrorCodes.value]
    credentialsChanged = true
  }

  if (enableInterceptWarmup.value) {
    credentials.intercept_warmup_requests = interceptWarmupRequests.value
    credentialsChanged = true
  }

  if (enableHeaderOverride.value) {
    // 后端使用 JSONB || merge 语义：关闭时显式写入 false + 空对象以清除旧配置
    credentials[HEADER_OVERRIDE_ENABLED_CREDENTIAL_KEY] = headerOverrideEnabled.value
    credentials[HEADER_OVERRIDES_CREDENTIAL_KEY] = headerOverrideEnabled.value
      ? buildHeaderOverridesObject(headerOverrideRows.value)
      : {}
    credentialsChanged = true
  }

  if (enableOpenAIWSMode.value) {
    const extra = ensureExtra()
    extra.openai_oauth_responses_websockets_v2_mode = openaiOAuthResponsesWebSocketV2Mode.value
    extra.openai_oauth_responses_websockets_v2_enabled = isOpenAIWSModeEnabled(
      openaiOAuthResponsesWebSocketV2Mode.value
    )
  }

  if (enableOpenAIAPIKeyWSMode.value) {
    const extra = ensureExtra()
    extra.openai_apikey_responses_websockets_v2_mode = openaiAPIKeyResponsesWebSocketV2Mode.value
    extra.openai_apikey_responses_websockets_v2_enabled = isOpenAIWSModeEnabled(
      openaiAPIKeyResponsesWebSocketV2Mode.value
    )
  }

  if (enableUpstreamBillingAutoProbe.value) {
    updates.upstream_billing_probe_enabled = upstreamBillingAutoProbeMode.value === 'enabled'
  }

  if (enableCodexCLIOnly.value) {
    const extra = ensureExtra()
    extra.codex_cli_only = codexCLIOnlyEnabled.value
  }

  // 子开关从属于 codex_cli_only：仅当同一次批量编辑也把父开关设为开启时才写入，
  // 与 Create/Edit 语义对齐，避免在父开关关闭的账号上写入无意义的孤立字段。
  if (
    enableCodexCLIOnlyAppServer.value &&
    enableCodexCLIOnly.value &&
    codexCLIOnlyEnabled.value
  ) {
    const extra = ensureExtra()
    extra.codex_cli_only_allow_app_server = codexCLIOnlyAppServerEnabled.value
  }

  if (enableCodexVideoReadBridge.value && allOpenAIVideoReadCapable.value) {
    const extra = ensureExtra()
    extra.codex_video_read_bridge_enabled = null
    if (allOpenAIAPIKey.value) {
      extra.codex_video_read_bridge = codexVideoReadBridgeMode.value === 'enabled' ? true : null
    } else if (codexVideoReadBridgeMode.value === 'enabled') {
      extra.codex_video_read_bridge = true
    } else if (codexVideoReadBridgeMode.value === 'disabled') {
      extra.codex_video_read_bridge = false
    } else {
      extra.codex_video_read_bridge = null
    }
  }

  if (enableCodexFingerprintMode.value) {
    const extra = ensureExtra()
    // off 必须显式落键，不能靠删本地键表达。批量更新走 JSONB 顶层合并
    // （extra = COALESCE(extra,'{}') || payload），删掉 payload 里的键只表示
    // "本次不更新该键"，清不掉账号上已有的 device/session/full；而且只删不写会让
    // 整个 payload 退化成 {extra:{}}，被后端 len(req.Extra) > 0 判为空更新直接 400
    // "No updates provided"（#6327）。
    //
    // Create/Edit 那两个表单可以删键，是因为它们提交完整 extra 对象、后端整体
    // SetExtra 覆盖；批量接口只合并增量键，两种持久化语义不能共用同一套写法。
    //
    // 显式 off 与不设置在读取侧完全等价：codexFingerprintModeFromExtra 对空值/
    // 非法值走 default 回落 off，对 "off" 命中同一分支，所以 #5610 定下的
    // "不显式 opt-in 就保持旧客户端身份" 不受影响；ShouldEnsureCodexFingerprintSeed-
    // ForExtraUpdates 同样只在 device/session/full 时要种子，off 不会触发。
    //
    // 与本函数里其它"关闭/清除"字段的写法一致：codex_cli_only 直接落 false，
    // load_factor 落 0，proxy_id 落 0 —— 批量路径一律用显式哨兵值，不用省略。
    extra.codex_fingerprint_mode = codexFingerprintMode.value
  }

  if (enableOpenAICompactMode.value) {
    const extra = ensureExtra()
    extra.openai_compact_mode = openAICompactMode.value
  }

  if (enableOpenAICompactModelMapping.value) {
    credentials.compact_model_mapping = buildOpenAICompactModelMapping() ?? {}
    credentialsChanged = true
  }

  // RPM limit settings (写入 extra 字段)
  if (enableRpmLimit.value) {
    const extra = ensureExtra()
    if (rpmLimitEnabled.value && bulkBaseRpm.value != null && bulkBaseRpm.value > 0) {
      extra.base_rpm = bulkBaseRpm.value
      extra.rpm_strategy = bulkRpmStrategy.value
      if (bulkRpmStickyBuffer.value != null && bulkRpmStickyBuffer.value > 0) {
        extra.rpm_sticky_buffer = bulkRpmStickyBuffer.value
      }
    } else {
      // 关闭 RPM 限制 - 设置 base_rpm 为 0，并用空值覆盖关联字段
      // 后端使用 JSONB || merge 语义，不会删除已有 key，
      // 所以必须显式发送空值来重置（后端读取时会 fallback 到默认值）
      extra.base_rpm = 0
      extra.rpm_strategy = ''
      extra.rpm_sticky_buffer = 0
    }
    updates.extra = extra
  }

  // UMQ mode（独立于 RPM 保存）
  if (userMsgQueueMode.value !== null) {
    const umqExtra = ensureExtra()
    umqExtra.user_msg_queue_mode = userMsgQueueMode.value  // '' = 清除账号级覆盖
    umqExtra.user_msg_queue_enabled = false  // 清理旧字段（JSONB merge）
  }

  if (credentialsChanged) {
    updates.credentials = credentials
  }

  return Object.keys(updates).length > 0 ? updates : null
}

const mixedChannelConfirmed = ref(false)
watch([enableGroups, groupIds], () => { mixedChannelConfirmed.value = false }, { deep: true })

// 是否需要预检查：改了分组 + 全是单一的 antigravity 或 anthropic 平台
// 多平台混合的情况由 submitBulkUpdate 的 409 catch 兜底
const canPreCheck = () =>
  enableGroups.value &&
  groupIds.value.length > 0 &&
  targetSelectedPlatforms.value.length === 1 &&
  (targetSelectedPlatforms.value[0] === 'antigravity' || targetSelectedPlatforms.value[0] === 'anthropic')

const handleClose = () => {
  showMixedChannelWarning.value = false
  mixedChannelWarningMessage.value = ''
  pendingUpdatesForConfirm.value = null
  mixedChannelConfirmed.value = false
  emit('close')
}

// 预检查：提交前调接口检测，有风险就弹窗阻止，返回 false 表示需要用户确认
const preCheckMixedChannelRisk = async (built: Record<string, unknown>): Promise<boolean> => {
  if (!canPreCheck()) return true
  if (mixedChannelConfirmed.value) return true

  try {
    const result = await adminAPI.accounts.checkMixedChannelRisk({
      platform: targetSelectedPlatforms.value[0],
      group_ids: groupIds.value
    })
    if (!result.has_risk) return true

    pendingUpdatesForConfirm.value = built
    mixedChannelWarningMessage.value = result.message || t('admin.accounts.bulkEdit.failed')
    showMixedChannelWarning.value = true
    return false
  } catch (error: any) {
    appStore.showError(error.message || t('admin.accounts.bulkEdit.failed'))
    return false
  }
}

const changeCount = computed(() => [
  enableBaseUrl.value,
  enableOpenAIPassthrough.value,
  (enableOpenAIPassthroughModelFilter.value && allOpenAIPassthroughCapable.value),
  enableOpenAIFlattenNamespaces.value,
  (enableOpenAILongContextBilling.value && allOpenAIPassthroughCapable.value),
  (enableOpenAIIgnoreDefaultServiceTierDowngrade.value && allOpenAIAPIKey.value),
  (enableOpenAIImageSizeTiers.value && allOpenAIPassthroughCapable.value),
  (enableOpenAIEndpointCapabilities.value && allOpenAIAPIKey.value),
  (enableOpenAIResponsesMode.value && allOpenAIAPIKey.value),
  enableModelRestriction.value,
  enableCustomErrorCodes.value,
  enableInterceptWarmup.value,
  enableHeaderOverride.value,
  enableProxy.value,
  enableConcurrency.value,
  enableLoadFactor.value,
  enablePriority.value,
  overwriteVideo.value,
  enableRateMultiplier.value,
  enableStatus.value,
  enableGroups.value,
  enableOpenAIWSMode.value,
  enableOpenAIAPIKeyWSMode.value,
  enableUpstreamBillingAutoProbe.value,
  enableCodexCLIOnly.value,
  enableCodexCLIOnlyAppServer.value,
  (enableCodexVideoReadBridge.value && allOpenAIVideoReadCapable.value),
  enableCodexFingerprintMode.value,
  enableOpenAICompactMode.value,
  enableOpenAICompactModelMapping.value,
  enableRpmLimit.value,
  userMsgQueueMode.value !== null,
  applyClaudeAllowlist.value
].filter(Boolean).length)

const handleSubmit = async () => {
  if (!props.show || submitting.value || showMixedChannelWarning.value) return
  if (targetMode.value === 'selected' && props.accountIds.length === 0) {
    appStore.showError(t('admin.accounts.bulkEdit.noSelection'))
    return
  }

  if (changeCount.value === 0) {
    appStore.showError(t('admin.accounts.bulkEdit.noFieldsSelected'))
    return
  }

  // base_url 现在也会作用于 Grok OAuth 订阅账号的转发端点；坏值会让请求期
  // 校验失败、账号请求全挂，因此保存前强制格式校验（与单账号编辑一致）。
  if (enableBaseUrl.value) {
    const trimmedBaseUrl = baseUrl.value.trim()
    if (trimmedBaseUrl && !/^https?:\/\//i.test(trimmedBaseUrl)) {
      appStore.showError(t('admin.accounts.grokCustomBaseUrl.invalid'))
      return
    }
  }

  if (enableHeaderOverride.value && headerOverrideEnabled.value) {
    // 批量保存对 header_overrides 是整键替换：开启但没有任何有效行会把所选账号的
    // 既有覆写配置静默清空，必须显式拦截（清空请走关闭开关的路径，有专门提示）
    if (!headerOverrideRows.value.some((row) => row.name.trim())) {
      appStore.showError(t('admin.accounts.headerOverride.bulkEmptyRows'))
      return
    }
    const headerError = validateHeaderOverrideRows(headerOverrideRows.value, {
      allowVariables: headerOverrideAllowVariables.value
    })
    if (headerError) {
      appStore.showError(t(`admin.accounts.headerOverride.${headerError}`))
      return
    }
  }

  const built = buildUpdatePayload()
  if (!built) {
    appStore.showError(t('admin.accounts.bulkEdit.noFieldsSelected'))
    return
  }

  submitting.value = true
  try {
    if (await preCheckMixedChannelRisk(built)) await submitBulkUpdate(built)
  } finally {
    submitting.value = false
  }
}

const submitBulkUpdate = async (baseUpdates: Record<string, unknown>) => {
  // 无论是预检查确认还是 409 兜底确认，只要 mixedChannelConfirmed 为 true 就带上 flag
  const updates = mixedChannelConfirmed.value
    ? { ...baseUpdates, confirm_mixed_channel_risk: true }
    : baseUpdates

  submitting.value = true

  try {
    const res = targetMode.value === 'filtered' && props.target?.filters
      ? await adminAPI.accounts.bulkUpdate({
        filters: props.target.filters,
        ...updates
      })
      : await adminAPI.accounts.bulkUpdate(props.accountIds, updates)
    const success = res.success || 0
    const failed = res.failed || 0
    const inherited = res.long_context_inherited_count || 0

    if (success > 0 && failed === 0) {
      if (inherited > 0) {
        appStore.showSuccess(t('admin.accounts.bulkEdit.successWithInherited', {
          count: success,
          inherited
        }))
      } else {
        appStore.showSuccess(t('admin.accounts.bulkEdit.success', { count: success }))
      }
    } else if (success > 0) {
      const key = inherited > 0
        ? 'admin.accounts.bulkEdit.partialSuccessWithInherited'
        : 'admin.accounts.bulkEdit.partialSuccess'
      appStore.showError(t(key, { success, failed, inherited }))
    } else {
      appStore.showError(t('admin.accounts.bulkEdit.failed'))
    }

    if (success > 0) {
      pendingUpdatesForConfirm.value = null
      emit('updated')
      handleClose()
    }
  } catch (error: any) {
    // 兜底：多平台混合场景下，预检查跳过，由后端 409 触发确认框
    if (error.status === 409 && error.error === 'mixed_channel_warning') {
      pendingUpdatesForConfirm.value = baseUpdates
      mixedChannelWarningMessage.value = error.message
      showMixedChannelWarning.value = true
    } else if (error.reason === 'UPSTREAM_BILLING_RATE_SYNC_BULK_CONFLICT') {
      appStore.showError(t('admin.accounts.bulkEdit.rateSyncConflict', {
        count: error.metadata?.count ?? 1
      }))
    } else if (error.reason === 'OPENAI_LONG_CONTEXT_PARENT_REQUIRED') {
      appStore.showError(t('admin.accounts.bulkEdit.longContextParentRequired'))
    } else {
      appStore.showError(error.message || t('admin.accounts.bulkEdit.failed'))
      console.error('Error bulk updating accounts:', error)
    }
  } finally {
    submitting.value = false
  }
}

const handleMixedChannelConfirm = async () => {
  if (!props.show || !showMixedChannelWarning.value || submitting.value) return
  showMixedChannelWarning.value = false
  mixedChannelConfirmed.value = true
  if (pendingUpdatesForConfirm.value) {
    await submitBulkUpdate(pendingUpdatesForConfirm.value)
  }
}

const handleMixedChannelCancel = () => {
  showMixedChannelWarning.value = false
  pendingUpdatesForConfirm.value = null
}

// Reset form when modal closes
watch(
  () => props.show,
  (newShow) => {
    if (!newShow) {
      // Reset all enable flags
      enableBaseUrl.value = false
      enableModelRestriction.value = false
      enableCustomErrorCodes.value = false
      enableInterceptWarmup.value = false
      enableHeaderOverride.value = false
      enableProxy.value = false
      enableConcurrency.value = false
      enableLoadFactor.value = false
      enablePriority.value = false
      overwriteVideo.value=false
      videoCosts.value=[]
      enableRateMultiplier.value = false
      enableStatus.value = false
      enableGroups.value = false
      enableOpenAIPassthrough.value = false
      enableOpenAIPassthroughModelFilter.value = false
      enableOpenAIFlattenNamespaces.value = false
      enableOpenAILongContextBilling.value = false
      enableOpenAIIgnoreDefaultServiceTierDowngrade.value = false
      enableOpenAIImageSizeTiers.value = false
      enableOpenAIEndpointCapabilities.value = false
      enableOpenAIResponsesMode.value = false
      enableOpenAIWSMode.value = false
      enableOpenAIAPIKeyWSMode.value = false
      enableUpstreamBillingAutoProbe.value = false
      enableCodexCLIOnly.value = false
      enableCodexCLIOnlyAppServer.value = false
      enableCodexVideoReadBridge.value = false
      codexVideoReadBridgeMode.value = allOpenAIAPIKey.value ? 'disabled' : 'inherit'
      enableCodexFingerprintMode.value = false
      codexFingerprintMode.value = 'off'
      enableOpenAICompactMode.value = false
      enableOpenAICompactModelMapping.value = false
      enableRpmLimit.value = false

      // Reset all values
      baseUrl.value = ''
      openaiPassthroughEnabled.value = false
      openaiPassthroughModelFilterEnabled.value = false
      openaiFlattenNamespacesEnabled.value = false
      openAILongContextBillingEnabled.value = false
      openAIIgnoreDefaultServiceTierDowngradeEnabled.value = false
      openAIImageSizeTiers.value = [...OPENAI_IMAGE_SIZE_TIERS]
      openAIEndpointCapabilities.value = ['chat_completions', 'embeddings']
      openAIResponsesMode.value = 'auto'
      applyClaudeAllowlist.value = false
      claudeModelAllowlist.value = { enabled: false, models: [] }
      modelRestrictionMode.value = 'whitelist'
      allowedModels.value = []
      modelMappings.value = []
      selectedErrorCodes.value = []
      customErrorCodeInput.value = null
      interceptWarmupRequests.value = false
      headerOverrideEnabled.value = false
      headerOverrideRows.value = []
      proxyId.value = null
      concurrency.value = null
      loadFactor.value = null
      priority.value = null
      rateMultiplier.value = null
      status.value = 'active'
      groupIds.value = []
      openaiOAuthResponsesWebSocketV2Mode.value = OPENAI_WS_MODE_OFF
      openaiAPIKeyResponsesWebSocketV2Mode.value = OPENAI_WS_MODE_OFF
      upstreamBillingAutoProbeMode.value = 'enabled'
      codexCLIOnlyEnabled.value = false
      codexCLIOnlyAppServerEnabled.value = false
      openAICompactMode.value = 'auto'
      openAICompactModelMappings.value = []
      rpmLimitEnabled.value = false
      bulkBaseRpm.value = null
      bulkRpmStrategy.value = 'tiered'
      bulkRpmStickyBuffer.value = null
      userMsgQueueMode.value = null

      // Reset mixed channel warning state
      showMixedChannelWarning.value = false
      mixedChannelWarningMessage.value = ''
      pendingUpdatesForConfirm.value = null
      mixedChannelConfirmed.value = false
    }
  }
)
</script>
