<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { SaveOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCollapse, { CollapsePanel as AntCollapsePanel } from 'ant-design-vue/es/collapse'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntModal from 'ant-design-vue/es/modal'
import type { ApiKey, Group } from '@/types'
import { keysAPI } from '@/api'
import { useAppStore } from '@/stores/app'
import { useKeyEditor } from '@/composables/useKeyEditor'
import { formatDateTime } from '@/utils/format'
import { KEY_GROUP_PROVIDER_ICONS } from '@/utils/keyGroupProviders'
import { KEY_RATE_WINDOWS } from '@/utils/keyRateWindows'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import KeyGroupSelect from './KeyGroupSelect.vue'
import KeyLimitMeter from './KeyLimitMeter.vue'
import SmartRoutingEditor from './SmartRoutingEditor.vue'

const props = defineProps<{ initialName?: string; initialGroupId?: number; guided?: boolean; open: boolean; apiKey: ApiKey | null; groups: Group[]; userRates: Record<number, number>; groupsLoading: boolean }>()
const emit = defineEmits<{ close: []; saved: [createdKey?: ApiKey, connect?: boolean]; updated: [key: ApiKey] }>()
const { t } = useI18n()
const appStore = useAppStore()
const connectAfterSave = shallowRef(true)
const { draft, editing, provider, providers, availableGroups, supportsOpenAITier, customKeyError, submitting,
  changeProvider, setGroup, setSmartRouting, setExpirationPreset, submit } = useKeyEditor({
  open: () => props.open, apiKey: () => props.apiKey, groups: () => props.groups, initialName: props.initialName, initialGroupId: props.initialGroupId,
  onSaved: key => emit('saved', key, connectAfterSave.value),
})
function submitKey(connect: boolean) {
  if (submitting.value) return
  connectAfterSave.value = connect
  void submit()
}
const advancedOpen = shallowRef<string[]>([])
const resetKind = shallowRef<'quota' | 'rate' | null>(null)
const resetting = shallowRef(false)
const quotaSnapshot = shallowRef<Pick<ApiKey, 'quota' | 'quota_used' | 'status'> | null>(null)
const fundingOptions = computed(() => [
  { value: 'balance', label: t('keys.funding.balance') },
  { value: 'universal_subscription', label: t('keys.funding.subscription') },
])
const statusOptions = computed(() => [
  { value: 'active', label: t('common.active') }, { value: 'inactive', label: t('common.inactive') },
])
const tierOptions = computed(() => [
  { value: '', label: t('openaiServiceTiers.followRequest') },
  { value: 'priority', label: t('openaiServiceTiers.forceFast') },
  { value: 'ultrafast', label: t('openaiServiceTiers.forceUltrafast') },
])
const expirationOptions = computed(() => [
  ...['7', '30', '90'].map(value => ({ value, label: t(editing.value ? 'keys.extendDays' : 'keys.expiresInDays', { days: value }) })),
  { value: 'custom', label: t('keys.customDate') },
])
watch(() => props.open, open => {
  if (!open) return
  quotaSnapshot.value = props.apiKey
  resetKind.value = null
  advancedOpen.value = draft.value.enable_ip_restriction || draft.value.enable_rate_limit || draft.value.enable_expiration ? ['advanced'] : []
}, { immediate: true })

async function resetUsage() {
  if (!props.apiKey || !resetKind.value || resetting.value) return
  const quota = resetKind.value === 'quota'
  resetting.value = true
  try {
    const updated = await keysAPI.update(props.apiKey.id, quota ? { reset_quota: true } : { reset_rate_limit_usage: true })
    quotaSnapshot.value = updated
    emit('updated', updated)
    if (quota && draft.value.status !== 'active' && updated.status === 'active' && props.apiKey.status === 'quota_exhausted') {
      draft.value.status = 'active'
    }
    appStore.showSuccess(t(quota ? 'keys.quotaResetSuccess' : 'keys.rateLimitResetSuccess'))
    resetKind.value = null
  } catch (error) {
    appStore.showError(error instanceof Error ? error.message : t(quota ? 'keys.failedToResetQuota' : 'keys.failedToResetRateLimit'))
  } finally {
    resetting.value = false
  }
}
</script>

<template>
  <AntDrawer :open="open" :title="t(editing ? 'keys.editKey' : 'keys.createKey')" width="min(100%, 620px)"
    root-class-name="keys-drawer keys-editor-drawer" :destroy-on-close="true"
    :keyboard="!submitting" :mask-closable="!submitting" :closable="!submitting"
    :body-style="{ padding: '20px' }" @close="!submitting && emit('close')">
    <div v-if="!editing" data-tour-dock="create"></div>
    <AntForm id="key-form" class="keys-form" layout="vertical" :disabled="submitting" @submit.prevent="submitKey(true)">
      <AntFormItem :label="t('keys.nameLabel')" required>
        <AntInput v-model:value="draft.name" :placeholder="t('keys.namePlaceholder')" :aria-label="t('keys.nameLabel')"
          required autocomplete="off" data-tour="key-form-name" />
      </AntFormItem>

      <div class="keys-form-split">
        <AntFormItem :label="t('keys.funding.label')">
          <AntSelect v-model:value="draft.funding_source" :options="fundingOptions" :aria-label="t('keys.funding.label')" />
        </AntFormItem>
        <AntFormItem v-if="editing" :label="t('keys.statusLabel')">
          <AntSelect v-model:value="draft.status" :options="statusOptions" :aria-label="t('keys.statusLabel')" />
        </AntFormItem>
      </div>
      <p v-if="draft.funding_source === 'universal_subscription'" class="keys-form-hint keys-funding-hint">{{ t('keys.funding.hint') }}</p>

      <fieldset v-if="!editing && !draft.smart_routing" class="keys-providers" data-tour="key-form-provider">
        <legend class="keys-form-label">{{ t('keys.providerLabel') }}</legend>
        <div class="keys-provider-options">
          <label v-for="item in providers" :key="item.value" class="keys-provider" :class="{ 'is-selected': provider === item.value, 'is-disabled': item.count === 0 }">
            <input type="radio" name="key-provider" :value="item.value" :checked="provider === item.value"
              :disabled="item.count === 0 || submitting" @change="changeProvider(item.value)" />
            <span class="keys-provider-icons">
              <PlatformBrandIcon v-for="platform in KEY_GROUP_PROVIDER_ICONS[item.value]" :key="platform" :platform="platform" />
            </span>
            <span>{{ item.label }}</span>
          </label>
        </div>
        <p class="keys-form-hint" aria-live="polite">{{ groups.length ? t(`keys.providerHints.${provider}`) : t('common.noGroupsAvailable') }}</p>
      </fieldset>

      <div class="keys-switch-row">
        <label for="key-smart-routing" class="keys-form-label">{{ t('keys.smartRouting') }}</label>
        <AntSwitch id="key-smart-routing" :checked="draft.smart_routing" :aria-label="t('keys.smartRouting')"
          data-testid="key-smart-routing" @update:checked="setSmartRouting($event as boolean)" />
      </div>
      <SmartRoutingEditor v-if="draft.smart_routing" v-model="draft.group_ids" :groups="groups"
        :user-rates="userRates" :disabled="submitting" :loading="groupsLoading" />
      <AntFormItem v-else :label="t('keys.groupLabel')" required>
        <KeyGroupSelect id="key-form-group" :value="draft.group_id" :groups="availableGroups"
          :current-group="apiKey?.group" :user-rates="userRates" :loading="groupsLoading"
          :disabled="submitting" data-tour="key-form-group" @change="setGroup" />
      </AntFormItem>

      <AntFormItem v-if="supportsOpenAITier" :label="t('openaiServiceTiers.forcedTier')" data-testid="key-forced-service-tier">
        <AntSelect v-model:value="draft.forced_service_tier" :options="tierOptions" :aria-label="t('openaiServiceTiers.forcedTier')" />
      </AntFormItem>

      <AntFormItem :label="t('keys.quotaLimit')" :help="t('keys.quotaAmountHint')">
        <AntInputNumber :value="draft.quota ?? undefined" prefix="$" :min="0" :step="0.01"
          @update:value="draft.quota = $event == null ? null : Number($event)"
          :placeholder="t('keys.quotaAmountPlaceholder')" :aria-label="t('keys.quotaLimit')" />
      </AntFormItem>
      <div v-if="editing && quotaSnapshot && quotaSnapshot.quota > 0" class="keys-current-quota">
        <KeyLimitMeter :label="t('keys.quotaUsed')" :used="quotaSnapshot.quota_used" :limit="quotaSnapshot.quota" :precision="4" />
        <AntButton size="small" :title="t('keys.resetQuotaUsed')" @click="resetKind = 'quota'">{{ t('keys.reset') }}</AntButton>
      </div>

      <AntCollapse v-model:active-key="advancedOpen" class="keys-advanced" ghost>
        <AntCollapsePanel key="advanced" :header="t('keys.advancedSettings')">
          <div v-if="!editing" class="keys-advanced-field">
            <div class="keys-switch-row">
              <label for="key-custom" class="keys-form-label">{{ t('keys.customKeyLabel') }}</label>
              <AntSwitch id="key-custom" v-model:checked="draft.use_custom_key" :aria-label="t('keys.customKeyLabel')" />
            </div>
            <AntFormItem v-if="draft.use_custom_key" :validate-status="customKeyError ? 'error' : undefined"
              :help="customKeyError || t('keys.customKeyHint')">
              <AntInput v-model:value="draft.custom_key" :placeholder="t('keys.customKeyPlaceholder')" :aria-label="t('keys.customKeyLabel')" autocomplete="off" />
            </AntFormItem>
          </div>

          <div class="keys-advanced-field">
            <div class="keys-switch-row">
              <label for="key-ip" class="keys-form-label">{{ t('keys.ipRestriction') }}</label>
              <AntSwitch id="key-ip" v-model:checked="draft.enable_ip_restriction" :aria-label="t('keys.ipRestriction')" />
            </div>
            <div v-if="draft.enable_ip_restriction" class="keys-form-split">
              <AntFormItem :label="t('keys.ipWhitelist')" :help="t('keys.ipWhitelistHint')">
                <AntTextarea v-model:value="draft.ip_whitelist" :rows="3" :placeholder="t('keys.ipWhitelistPlaceholder')" :aria-label="t('keys.ipWhitelist')" />
              </AntFormItem>
              <AntFormItem :label="t('keys.ipBlacklist')" :help="t('keys.ipBlacklistHint')">
                <AntTextarea v-model:value="draft.ip_blacklist" :rows="3" :placeholder="t('keys.ipBlacklistPlaceholder')" :aria-label="t('keys.ipBlacklist')" />
              </AntFormItem>
            </div>
          </div>

          <div class="keys-advanced-field">
            <div class="keys-switch-row">
              <label for="key-limits" class="keys-form-label">{{ t('keys.rateLimitSection') }}</label>
              <AntSwitch id="key-limits" v-model:checked="draft.enable_rate_limit" :aria-label="t('keys.rateLimitSection')" />
            </div>
            <template v-if="draft.enable_rate_limit">
              <p class="keys-form-hint">{{ t('keys.rateLimitHint') }}</p>
              <div class="keys-form-limits">
                <AntFormItem v-for="window in KEY_RATE_WINDOWS" :key="window.limit" :label="t(window.fieldLabel)">
                  <AntInputNumber :value="draft[window.limit] ?? undefined" prefix="$" :min="0" :step="0.01" placeholder="0" :aria-label="t(window.fieldLabel)"
                    @update:value="draft[window.limit] = $event == null ? null : Number($event)" />
                  <KeyLimitMeter v-if="apiKey && apiKey[window.limit] > 0"
                    :label="t('keys.quotaUsed')" :used="apiKey?.[window.used] ?? 0" :limit="apiKey?.[window.limit] ?? 0" />
                </AntFormItem>
              </div>
              <AntButton v-if="apiKey && KEY_RATE_WINDOWS.some(window => (apiKey?.[window.limit] ?? 0) > 0)"
                size="small" @click="resetKind = 'rate'">{{ t('keys.resetRateLimitUsage') }}</AntButton>
            </template>
          </div>

          <div class="keys-advanced-field">
            <div class="keys-switch-row">
              <label for="key-expiration" class="keys-form-label">{{ t('keys.expiration') }}</label>
              <AntSwitch id="key-expiration" v-model:checked="draft.enable_expiration" :aria-label="t('keys.expiration')" />
            </div>
            <template v-if="draft.enable_expiration">
              <AntSegmented class="keys-expiration-options" :value="draft.expiration_preset" :options="expirationOptions" @update:value="setExpirationPreset($event as string)" />
              <AntFormItem :label="t('keys.expirationDate')" :help="t('keys.expirationDateHint')">
                <AntInput v-model:value="draft.expiration_date" type="datetime-local" :aria-label="t('keys.expirationDate')" />
              </AntFormItem>
              <p v-if="apiKey?.expires_at" class="keys-form-hint">{{ t('keys.currentExpiration') }} {{ formatDateTime(apiKey.expires_at) }}</p>
            </template>
          </div>
        </AntCollapsePanel>
      </AntCollapse>
    </AntForm>

    <template #footer>
      <div class="keys-drawer-footer">
        <AntButton :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton v-if="!editing && !guided" :disabled="submitting" @click="submitKey(false)">{{ t('keys.createOnly') }}</AntButton>
        <AntButton type="primary" html-type="submit" form="key-form" :loading="submitting" data-tour="key-form-submit">
          <template #icon><SaveOutlined v-if="editing" aria-hidden="true" /></template>
          {{ t(editing ? 'common.save' : 'keys.createAndConnect') }}
        </AntButton>
      </div>
    </template>
    <AntModal :open="resetKind !== null" :title="t(resetKind === 'quota' ? 'keys.resetQuotaTitle' : 'keys.resetRateLimitTitle')"
      :confirm-loading="resetting" :ok-text="t('keys.reset')" :cancel-text="t('common.cancel')"
      :z-index="1100" :keyboard="!resetting" :closable="!resetting" :mask-closable="!resetting"
      :cancel-button-props="{ disabled: resetting }" :ok-button-props="{ danger: true }"
      @ok="resetUsage" @cancel="resetKind = null">
      <p>{{ resetKind === 'quota' ? t('keys.resetQuotaConfirmMessage', { name: apiKey?.name, used: quotaSnapshot?.quota_used.toFixed(4) })
        : t('keys.resetRateLimitConfirmMessage', { name: apiKey?.name }) }}</p>
    </AntModal>
  </AntDrawer>
</template>
