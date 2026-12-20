<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntForm from 'ant-design-vue/es/form'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import { getSettings, updateSettings, type SystemSettings, type UpdateSettingsRequest } from '@/api/admin/settings'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import OpenAIFastPolicyUserSelector from '@/views/admin/settings/OpenAIFastPolicyUserSelector.vue'
import BusinessDrawer from './BusinessDrawer.vue'

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const AntFormItem = AntForm.Item
const tr = (key: string) => t('admin.securityAudit.policy.' + key)

type SavedPolicy = {
  allowlist: number[]
  blockSessions: boolean
  blockSeconds: number
  retentionDays: number
}
type Draft = Omit<SavedPolicy, 'blockSeconds' | 'retentionDays'> & {
  blockSeconds: number | null
  retentionDays: number | null
}
type PolicyUpdate = Pick<UpdateSettingsRequest,
  'audit_log_retention_days' | 'cyber_policy_user_allowlist' | 'cyber_session_block_enabled' | 'cyber_session_block_ttl_seconds'>

const saved = shallowRef<SavedPolicy>()
const draft = ref<Draft>()
const loading = shallowRef(false)
const saving = shallowRef(false)
const error = shallowRef('')
let disposed = false

function isIntegerAtLeast(value: number | null, minimum: number): value is number {
  return value !== null && Number.isSafeInteger(value) && value >= minimum
}

function serializeAllowlist(ids: number[]) {
  return [...new Set(ids)].sort((a, b) => a - b).join(',')
}

function toDraft(settings: SystemSettings): SavedPolicy {
  return {
    allowlist: [...new Set(settings.cyber_policy_user_allowlist.split(/[,\s]+/).map(Number).filter(id => Number.isSafeInteger(id) && id > 0))],
    blockSessions: settings.cyber_session_block_enabled,
    blockSeconds: settings.cyber_session_block_ttl_seconds,
    retentionDays: settings.audit_log_retention_days,
  }
}

const validRetention = computed(() => !!draft.value && isIntegerAtLeast(draft.value.retentionDays, 0))
const validDuration = computed(() => !!draft.value && isIntegerAtLeast(draft.value.blockSeconds, 1))
const changes = computed<PolicyUpdate>(() => {
  const current = draft.value
  const previous = saved.value
  if (!current || !previous) return {}
  const payload: PolicyUpdate = {}
  const allowlist = serializeAllowlist(current.allowlist)
  if (allowlist !== serializeAllowlist(previous.allowlist)) payload.cyber_policy_user_allowlist = allowlist
  if (current.blockSessions !== previous.blockSessions) payload.cyber_session_block_enabled = current.blockSessions
  if (current.blockSessions && isIntegerAtLeast(current.blockSeconds, 1) && current.blockSeconds !== previous.blockSeconds) {
    payload.cyber_session_block_ttl_seconds = current.blockSeconds
  }
  if (isIntegerAtLeast(current.retentionDays, 0) && current.retentionDays !== previous.retentionDays) payload.audit_log_retention_days = current.retentionDays
  return payload
})
const canSave = computed(() => validRetention.value && (!draft.value?.blockSessions || validDuration.value) && Object.keys(changes.value).length > 0)

async function load() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const policy = toDraft(await getSettings())
    if (disposed) return
    saved.value = policy
    draft.value = { ...policy, allowlist: [...policy.allowlist] }
  } catch (cause) {
    if (!disposed) error.value = extractApiErrorMessage(cause, tr('loadError'))
  } finally {
    if (!disposed) loading.value = false
  }
}

async function save() {
  if (!canSave.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    // 沿用原来的设置键，只提交本次改动，不把总开关或其他设置带回。
    await updateSettings(changes.value)
    if (disposed) return
    app.showSuccess(t('common.saved'))
    emit('close')
  } catch (cause) {
    if (!disposed) error.value = extractApiErrorMessage(cause, tr('saveError'))
  } finally {
    if (!disposed) saving.value = false
  }
}

onScopeDispose(() => { disposed = true })
void load()
</script>

<template>
  <BusinessDrawer open :title="tr('title')" :busy="saving" :width="630" class="audit-drawer" @close="emit('close')">
    <div v-if="loading" class="audit-loading"><AntSpin :tip="t('common.loading')" /></div>
    <AntAlert v-else-if="!draft && error" type="warning" show-icon :message="error">
      <template #action><AntButton size="small" @click="load">{{ t('common.refresh') }}</AntButton></template>
    </AntAlert>
    <AntForm v-else-if="draft" id="audit-policy-form" :model="draft" layout="vertical" :disabled="saving" class="audit-drawer-stack audit-policy-form" @finish="save">
      <section class="audit-section">
        <h3>{{ tr('gateway') }}</h3>
        <AntFormItem :label="tr('allowlist')" html-for="audit-policy-users" :extra="tr('allowlistHint')">
          <OpenAIFastPolicyUserSelector v-model="draft.allowlist" input-id="audit-policy-users" :disabled="saving" />
        </AntFormItem>
        <div class="audit-policy-toggle">
          <label for="audit-session-block">{{ tr('sessionBlock') }}</label>
          <AntSwitch id="audit-session-block" :checked="draft.blockSessions" :aria-label="tr('sessionBlock')"
            @update:checked="draft.blockSessions = $event === true" />
        </div>
        <p class="audit-form-note">{{ tr('sessionBlockHint') }}</p>
        <AntFormItem v-if="draft.blockSessions" :label="tr('duration')" html-for="audit-session-block-duration"
          :validate-status="validDuration ? undefined : 'error'" :help="validDuration ? undefined : tr('durationInvalid')">
          <AntInputNumber id="audit-session-block-duration" :value="draft.blockSeconds ?? undefined" :min="1" :step="1"
            @update:value="draft.blockSeconds = typeof $event === 'number' ? $event : null" />
        </AntFormItem>
      </section>
      <section class="audit-section">
        <h3>{{ tr('operationLogs') }}</h3>
        <AntFormItem :label="tr('retention')" html-for="audit-operation-retention" :extra="tr('retentionHint')"
          :validate-status="validRetention ? undefined : 'error'" :help="validRetention ? undefined : tr('retentionInvalid')">
          <AntInputNumber id="audit-operation-retention" :value="draft.retentionDays ?? undefined" :min="0" :step="1"
            @update:value="draft.retentionDays = typeof $event === 'number' ? $event : null" />
        </AntFormItem>
      </section>
      <AntAlert v-if="error" type="warning" show-icon :message="error" />
    </AntForm>
    <template #footer>
      <AntButton :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="audit-policy-form" :disabled="!canSave || saving" :loading="saving">{{ t('common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.audit-policy-form :deep(.ant-form-item) { margin-bottom: 0; min-width: 0; }
.audit-policy-form :deep(.ant-form-item-label > label) { font-size: var(--audit-type-control); }
.audit-policy-form :deep(.ant-form-item-extra) { margin-top: 4px; min-height: 0; color: var(--ikun-muted); font-size: var(--audit-type-detail); }
.audit-policy-form :deep(.ant-input-number) { width: min(100%, 12rem); }
.audit-policy-toggle { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.audit-policy-toggle :deep(.ant-switch) { flex: none; }
</style>
