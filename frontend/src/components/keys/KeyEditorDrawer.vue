<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  CheckCircleOutlined, ClockCircleOutlined, ApartmentOutlined, DashboardOutlined, KeyOutlined,
  RightOutlined, SafetyCertificateOutlined, SaveOutlined, StopOutlined,
} from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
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
import { KEY_RATE_WINDOWS } from '@/utils/keyRateWindows'
import KeyGroupPicker from './KeyGroupPicker.vue'
import KeyLimitMeter from './KeyLimitMeter.vue'
import SmartRoutingEditor from './SmartRoutingEditor.vue'

const props = defineProps<{
  initialName?: string
  initialGroupId?: number
  guided?: boolean
  open: boolean
  apiKey: ApiKey | null
  groups: Group[]
  userRates: Record<number, number>
  groupsLoading: boolean
  groupsFailed?: boolean
  ratesFailed?: boolean
  utcOffset?: string
}>()
const emit = defineEmits<{ close: []; saved: [createdKey?: ApiKey, connect?: boolean]; updated: [key: ApiKey]; retry: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const connectAfterSave = shallowRef(true)
const { draft, editing, supportsOpenAITier, customKeyError, submitting,
  setGroup, setSmartRouting, setExpirationPreset, submit } = useKeyEditor({
  open: () => props.open, apiKey: () => props.apiKey, groups: () => props.groups, initialName: props.initialName, initialGroupId: props.initialGroupId,
  onSaved: key => emit('saved', key, connectAfterSave.value),
})
const selectedGroups = computed(() => {
  const ids = draft.value.smart_routing ? draft.value.group_ids : [draft.value.group_id]
  return ids.flatMap(id => {
    if (id == null) return []
    const group = props.groups.find(item => item.id === id)
    // 历史绑定只在摘要中回显，不把已不可选的分组加回候选列表。
    if (group) return group.name
    if (props.apiKey?.group?.id === id) return props.apiKey.group.name
    return props.groupsLoading ? [] : t('keys.smartRoutingUnavailable', { id })
  })
})
const loadingGroups = computed(() => !editing.value && (props.groupsLoading || props.groupsFailed))
function submitKey(connect: boolean) {
  if (submitting.value || loadingGroups.value) return
  connectAfterSave.value = connect
  void submit()
}
const advancedOpen = shallowRef(true)
const advancedOptions = [
  { id: 'key-custom', field: 'use_custom_key', label: 'keys.customKeyLabel', icon: KeyOutlined },
  { id: 'key-ip', field: 'enable_ip_restriction', label: 'keys.ipRestriction', icon: SafetyCertificateOutlined },
  { id: 'key-limits', field: 'enable_rate_limit', label: 'keys.rateLimitSection', icon: DashboardOutlined },
  { id: 'key-concurrency', field: 'enable_concurrency', label: 'keys.concurrencyLimit', icon: ApartmentOutlined },
  { id: 'key-expiration', field: 'enable_expiration', label: 'keys.expiration', icon: ClockCircleOutlined },
] as const
const visibleOptions = computed(() => advancedOptions.filter(option => !editing.value || option.field !== 'use_custom_key'))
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
  advancedOpen.value = true
  quotaSnapshot.value = props.apiKey
  resetKind.value = null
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
  <AntDrawer :open="open" :title="t(editing ? 'keys.editKey' : 'keys.createKey')" width="min(100%, 1080px)"
    root-class-name="keys-drawer keys-editor-drawer" :destroy-on-close="true"
    :keyboard="!submitting" :mask-closable="!submitting" :closable="!submitting"
    :body-style="{ padding: '20px' }" @close="!submitting && emit('close')">
    <div v-if="!editing" data-tour-dock="create"></div>
    <AntForm id="key-form" class="keys-form" layout="vertical" :disabled="submitting" @submit.prevent="submitKey(true)">
      <div class="keys-editor-fields" :class="{ 'is-creating': !editing }">
        <AntFormItem :label="t('keys.nameLabel')" required>
          <AntInput v-model:value="draft.name" :placeholder="t('keys.namePlaceholder')" :aria-label="t('keys.nameLabel')"
            required autocomplete="off" data-tour="key-form-name" />
        </AntFormItem>
        <AntFormItem :label="t('keys.funding.label')">
          <AntSelect v-model:value="draft.funding_source" :options="fundingOptions" :aria-label="t('keys.funding.label')" />
        </AntFormItem>
        <AntFormItem v-if="editing" :label="t('keys.statusLabel')">
          <AntSelect v-model:value="draft.status" :options="statusOptions" :aria-label="t('keys.statusLabel')" />
        </AntFormItem>
        <AntFormItem :label="t('keys.quotaLimit')" :tooltip="t('keys.quotaAmountHint')">
          <AntInputNumber :value="draft.quota ?? undefined" prefix="$" :min="0" :step="0.01"
            @update:value="draft.quota = $event == null ? null : Number($event)"
            :placeholder="t('keys.groupCatalog.unlimitedQuota')" :aria-label="t('keys.quotaLimit')" />
        </AntFormItem>
      </div>
      <p v-if="draft.funding_source === 'universal_subscription'" class="keys-form-hint keys-funding-hint">{{ t('keys.funding.hint') }}</p>
      <div v-if="editing && quotaSnapshot && quotaSnapshot.quota > 0" class="keys-current-quota">
        <KeyLimitMeter :label="t('keys.quotaUsed')" :used="quotaSnapshot.quota_used" :limit="quotaSnapshot.quota" :precision="4" />
        <AntButton size="small" :title="t('keys.resetQuotaUsed')" @click="resetKind = 'quota'">{{ t('keys.reset') }}</AntButton>
      </div>

      <div class="keys-switch-row keys-editor-heading">
        <span class="keys-form-label">{{ t('keys.selectGroup') }}</span>
        <label for="key-smart-routing" class="keys-form-label">{{ t('keys.smartRouting') }}</label>
        <AntSwitch id="key-smart-routing" :checked="draft.smart_routing" :aria-label="t('keys.smartRouting')"
          data-testid="key-smart-routing" @update:checked="setSmartRouting($event as boolean)" />
      </div>
      <KeyGroupPicker :groups="groups" :value="draft.group_id"
        :route-ids="draft.smart_routing ? draft.group_ids : undefined" :user-rates="userRates" :utc-offset="utcOffset"
        :loading="groupsLoading" :failed="groupsFailed" :rates-failed="ratesFailed" :disabled="submitting"
        @change="setGroup" @retry="emit('retry')" />
      <SmartRoutingEditor v-if="draft.smart_routing" v-model="draft.group_ids" :groups="groups"
        :user-rates="userRates" :disabled="submitting" :loading="groupsLoading" />

      <AntFormItem v-if="supportsOpenAITier" :label="t('openaiServiceTiers.forcedTier')" data-testid="key-forced-service-tier">
        <AntSelect v-model:value="draft.forced_service_tier" :options="tierOptions" :aria-label="t('openaiServiceTiers.forcedTier')" />
      </AntFormItem>

      <section class="keys-advanced" :aria-label="t('keys.advancedSettings')">
        <button type="button" class="keys-advanced-toggle" :aria-expanded="advancedOpen"
          aria-controls="key-advanced-switches key-advanced-fields" @click="advancedOpen = !advancedOpen">
          <RightOutlined aria-hidden="true" />{{ t('keys.advancedSettings') }}
        </button>
        <div v-show="advancedOpen" id="key-advanced-switches" class="keys-advanced-switches" :class="{ 'is-editing': editing }">
          <label v-for="option in visibleOptions" :key="option.id" :for="option.id"
            class="keys-option" :class="{ 'is-enabled': draft[option.field] }">
            <component :is="option.icon" aria-hidden="true" />
            <span>{{ t(option.label) }}</span>
            <AntSwitch :id="option.id" v-model:checked="draft[option.field]" size="small" :aria-label="t(option.label)" />
          </label>
        </div>

        <div v-show="advancedOpen" id="key-advanced-fields" class="keys-advanced-fields">
          <AntFormItem v-if="!editing && draft.use_custom_key" class="keys-advanced-field"
            :validate-status="customKeyError ? 'error' : undefined" :help="customKeyError || t('keys.customKeyHint')">
            <AntInput v-model:value="draft.custom_key" :placeholder="t('keys.customKeyPlaceholder')" :aria-label="t('keys.customKeyLabel')" autocomplete="off" />
          </AntFormItem>

          <div v-if="draft.enable_ip_restriction" class="keys-advanced-field keys-form-split">
            <AntFormItem :help="t('keys.ipWhitelistHint')" html-for="key-ip-allow">
              <template #label><CheckCircleOutlined class="keys-ip-allow" aria-hidden="true" />{{ t('keys.ipWhitelist') }}</template>
              <AntTextarea id="key-ip-allow" v-model:value="draft.ip_whitelist" :auto-size="{ minRows: 2, maxRows: 6 }"
                :spellcheck="false" :placeholder="t('keys.ipWhitelistPlaceholder')" :aria-label="t('keys.ipWhitelist')" />
            </AntFormItem>
            <AntFormItem :help="t('keys.ipBlacklistHint')" html-for="key-ip-block">
              <template #label><StopOutlined class="keys-ip-block" aria-hidden="true" />{{ t('keys.ipBlacklist') }}</template>
              <AntTextarea id="key-ip-block" v-model:value="draft.ip_blacklist" :auto-size="{ minRows: 2, maxRows: 6 }"
                :spellcheck="false" :placeholder="t('keys.ipBlacklistPlaceholder')" :aria-label="t('keys.ipBlacklist')" />
            </AntFormItem>
          </div>

          <div v-if="draft.enable_rate_limit" class="keys-advanced-field">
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
          </div>

          <div v-if="draft.enable_concurrency" class="keys-advanced-field keys-concurrency">
            <AntFormItem :label="t('keys.concurrencyLimit')">
              <AntInputNumber v-model:value="draft.concurrency_limit" :min="1" :max="2147483647" :precision="0"
                :aria-label="t('keys.concurrencyLimit')" />
            </AntFormItem>
            <p class="keys-form-hint">{{ t('keys.concurrencyHint') }}</p>
          </div>
          <div v-if="draft.enable_expiration" class="keys-advanced-field">
            <AntFormItem :label="t('keys.expirationDate')" :help="t('keys.expirationDateHint')" html-for="key-expiration-date">
              <div class="keys-expiration-row">
                <AntSegmented class="keys-expiration-options" :value="draft.expiration_preset" :options="expirationOptions" @update:value="setExpirationPreset($event as string)" />
                <AntInput id="key-expiration-date" v-model:value="draft.expiration_date" type="datetime-local" :aria-label="t('keys.expirationDate')" />
              </div>
            </AntFormItem>
            <p v-if="apiKey?.expires_at" class="keys-form-hint">{{ t('keys.currentExpiration') }} {{ formatDateTime(apiKey.expires_at) }}</p>
          </div>
        </div>
      </section>
    </AntForm>

    <template #footer>
      <div class="keys-drawer-footer">
        <div v-if="selectedGroups.length" class="keys-editor-selection" role="status">
          <span>{{ t(draft.smart_routing ? 'keys.smartRouting' : 'keys.groupCatalog.selected') }}</span>
          <strong :title="selectedGroups.join(' → ')">{{ selectedGroups.join(' → ') }}</strong>
        </div>
        <AntButton :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton v-if="!editing && !guided" :disabled="submitting || loadingGroups" @click="submitKey(false)">{{ t('keys.createOnly') }}</AntButton>
        <AntButton type="primary" html-type="submit" form="key-form" :loading="submitting" :disabled="loadingGroups" data-tour="key-form-submit">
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
