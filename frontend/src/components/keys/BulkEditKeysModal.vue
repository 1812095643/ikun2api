<template>
  <AntDrawer :open="show" :title="t('keys.bulkEdit.title')" width="min(100%, 620px)"
    root-class-name="keys-drawer keys-bulk-drawer" :keyboard="!submitting" :mask-closable="!submitting"
    :closable="!submitting" :body-style="{ padding: '20px' }" @close="close">
    <AntForm id="bulk-edit-keys-form" class="keys-form keys-bulk-form" layout="vertical"
      :disabled="submitting" @submit.prevent="submit">
      <p class="keys-form-hint">{{ t('keys.bulkEdit.selectedCount', { count: pendingKeys.length }) }} · {{ t('keys.bulkEdit.hint') }}</p>
      <div class="keys-bulk-fields">
        <AntFormItem>
          <AntCheckbox v-model:checked="enabled.funding_source">{{ t('keys.funding.label') }}</AntCheckbox>
          <AntSelect v-if="enabled.funding_source" v-model:value="fundingSource" class="keys-bulk-input"
            :options="fundingOptions" :aria-label="t('keys.funding.label')" />
        </AntFormItem>
        <AntFormItem>
          <AntCheckbox v-model:checked="enabled.group_id" data-test="enable-group">{{ t('keys.groupLabel') }}</AntCheckbox>
          <AntSelect v-if="enabled.group_id" :value="groupId ?? undefined" @update:value="groupId = Number($event)" class="keys-bulk-input"
            :options="groupOptions" :placeholder="t('keys.selectGroup')" show-search option-filter-prop="label"
            :aria-label="t('keys.groupLabel')" data-test="group-input" />
        </AntFormItem>
        <AntFormItem>
          <AntCheckbox v-model:checked="enabled.status" data-test="enable-status">{{ t('keys.statusLabel') }}</AntCheckbox>
          <AntSelect v-if="enabled.status" v-model:value="status" :options="statusOptions"
            class="keys-bulk-input" :aria-label="t('keys.statusLabel')" data-test="status-input" />
        </AntFormItem>
        <AntFormItem v-for="field in limitFields" :key="field.key">
          <AntCheckbox v-model:checked="enabled[field.key]" :data-test="`enable-${field.key}`">{{ t(field.label) }}</AntCheckbox>
          <div v-if="enabled[field.key]" class="keys-bulk-input">
            <AntInputNumber :value="limits[field.key] === '' ? undefined : Number(limits[field.key])"
              :min="0" :step="1" :precision="field.key === 'concurrency_limit' ? 0 : undefined"
              :max="field.key === 'concurrency_limit' ? 2147483647 : undefined" :aria-label="t(field.label)" :data-test="`${field.key}-input`"
              @update:value="limits[field.key] = $event ?? ''" />
            <p class="keys-form-hint">{{ t(field.key === 'concurrency_limit' ? 'keys.concurrencyBulkHint' : 'keys.bulkEdit.limitHint') }}</p>
          </div>
        </AntFormItem>
        <AntFormItem>
          <AntCheckbox v-model:checked="enabled.expires_at" data-test="enable-expiration">{{ t('keys.expiration') }}</AntCheckbox>
          <div v-if="enabled.expires_at" class="keys-bulk-input">
            <AntCheckbox v-model:checked="neverExpires" data-test="never-expires">{{ t('keys.noExpiration') }}</AntCheckbox>
            <AntInput v-if="!neverExpires" v-model:value="expirationDate" type="datetime-local"
              class="keys-bulk-input" :aria-label="t('keys.expirationDate')" data-test="expiration-input" />
          </div>
        </AntFormItem>
        <AntFormItem v-for="field in ipFields" :key="field.key">
          <AntCheckbox v-model:checked="enabled[field.key]" :data-test="`enable-${field.key}`">{{ t(field.label) }}</AntCheckbox>
          <div v-if="enabled[field.key]" class="keys-bulk-input">
            <AntTextarea v-model:value="ipLists[field.key]" :rows="3" :aria-label="t(field.label)"
              :data-test="`${field.key}-input`" />
            <p class="keys-form-hint">{{ t('keys.bulkEdit.ipHint') }}</p>
          </div>
        </AntFormItem>
      </div>
      <AntAlert v-if="validationError" type="warning" :message="validationError" show-icon />
      <AntAlert v-if="failures.length" type="warning" :message="t('keys.bulkEdit.failureHint')" show-icon>
        <template #description>
          <ul class="keys-bulk-failures">
            <li v-for="failure in failures" :key="failure.id">#{{ failure.id }} {{ failure.name }} · {{ failure.message }}</li>
          </ul>
        </template>
      </AntAlert>
    </AntForm>
    <template #footer>
      <div class="keys-drawer-footer">
        <AntButton :disabled="submitting" @click="close">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" html-type="submit" form="bulk-edit-keys-form"
          :loading="submitting" :disabled="!canSubmit" data-test="submit">
          {{ t('keys.bulkEdit.apply', { count: pendingKeys.length }) }}
        </AntButton>
      </div>
    </template>
  </AntDrawer>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI } from '@/api'
import { useAppStore } from '@/stores/app'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import type { ApiKey, Group, UpdateApiKeyRequest } from '@/types'

type SelectedKey = Pick<ApiKey, 'id' | 'name'>
type LimitField = 'concurrency_limit' | 'quota' | 'rate_limit_5h' | 'rate_limit_1d' | 'rate_limit_7d'
type IPField = 'ip_whitelist' | 'ip_blacklist'
type EditableField = LimitField | IPField | 'group_id' | 'status' | 'expires_at' | 'funding_source'

const props = defineProps<{
  show: boolean
  selectedKeys: SelectedKey[]
  groups: Group[]
}>()
const emit = defineEmits<{
  close: []
  updated: [succeededIds: number[]]
}>()

const { t } = useI18n()
const appStore = useAppStore()
const submitting = ref(false)
const pendingKeys = ref<SelectedKey[]>([])
const failures = ref<Array<{ id: number; name: string; message: string }>>([])
const enabled = reactive<Record<EditableField, boolean>>({
  funding_source: false,
  group_id: false,
  status: false,
  quota: false,
  concurrency_limit: false,
  rate_limit_5h: false,
  rate_limit_1d: false,
  rate_limit_7d: false,
  expires_at: false,
  ip_whitelist: false,
  ip_blacklist: false
})
const groupId = ref<number | null>(null)
const fundingSource = ref<'balance' | 'universal_subscription'>('balance')
const status = ref<'active' | 'inactive'>('active')
const limits = reactive<Record<LimitField, string | number>>({
  quota: '', concurrency_limit: '', rate_limit_5h: '', rate_limit_1d: '', rate_limit_7d: ''
})
const ipLists = reactive<Record<IPField, string>>({ ip_whitelist: '', ip_blacklist: '' })
const neverExpires = ref(false)
const expirationDate = ref('')
const limitFields: Array<{ key: LimitField; label: string }> = [
  { key: 'quota', label: 'keys.quotaAmount' },
  { key: 'concurrency_limit', label: 'keys.concurrencyLimit' },
  { key: 'rate_limit_5h', label: 'keys.rateLimit5h' },
  { key: 'rate_limit_1d', label: 'keys.rateLimit1d' },
  { key: 'rate_limit_7d', label: 'keys.rateLimit7d' }
]
const ipFields: Array<{ key: IPField; label: string }> = [
  { key: 'ip_whitelist', label: 'keys.ipWhitelist' },
  { key: 'ip_blacklist', label: 'keys.ipBlacklist' }
]
const groupOptions = computed(() => props.groups.map((group) => ({ value: group.id, label: group.name })))
const fundingOptions = computed(() => [
  { value: 'balance', label: t('keys.funding.balance') },
  { value: 'universal_subscription', label: t('keys.funding.subscription') },
])
const statusOptions = computed(() => [
  { value: 'active', label: t('keys.enable') },
  { value: 'inactive', label: t('keys.disable') }
])

const validationError = computed(() => {
  if (enabled.group_id && !props.groups.some((group) => group.id === groupId.value)) {
    return t('keys.groupRequired')
  }
  for (const { key } of limitFields) {
    if (!enabled[key]) continue
    const value = String(limits[key]).trim()
    if (key === 'concurrency_limit' && (!Number.isInteger(Number(value)) || Number(value) > 2147483647)) return t('keys.concurrencyInvalid')
    if (!value || !Number.isFinite(Number(value)) || Number(value) < 0) {
      return t('keys.bulkEdit.invalidLimit')
    }
  }
  if (enabled.expires_at && !neverExpires.value && !Number.isFinite(Date.parse(expirationDate.value))) {
    return t('keys.bulkEdit.invalidExpiration')
  }
  return ''
})
const canSubmit = computed(() =>
  pendingKeys.value.length > 0 && Object.values(enabled).some(Boolean)
  && !validationError.value && !submitting.value
)

watch(() => props.show, (show) => {
  if (!show) return
  pendingKeys.value = props.selectedKeys.map(({ id, name }) => ({ id, name }))
  failures.value = []
  for (const field of Object.keys(enabled) as EditableField[]) enabled[field] = false
  for (const { key } of limitFields) limits[key] = ''
  for (const { key } of ipFields) ipLists[key] = ''
  groupId.value = null
  fundingSource.value = 'balance'
  status.value = 'active'
  neverExpires.value = false
  expirationDate.value = ''
}, { immediate: true })

const close = () => {
  if (!submitting.value) emit('close')
}

const errorMessage = (error: unknown): string => {
  const message = (error as { message?: unknown } | null)?.message
  return typeof message === 'string' && message ? message : t('keys.failedToSave')
}

const submit = async () => {
  if (!canSubmit.value) return
  const updates: UpdateApiKeyRequest = {}
  if (enabled.funding_source) updates.funding_source = fundingSource.value
  if (enabled.group_id) {
    updates.group_id = groupId.value
    updates.group_ids = groupId.value != null ? [groupId.value] : []
  }
  if (enabled.status) updates.status = status.value
  for (const { key } of limitFields) {
    if (enabled[key]) updates[key] = Number(limits[key])
  }
  for (const { key } of ipFields) {
    if (enabled[key]) updates[key] = ipLists[key].split('\n').map((ip) => ip.trim()).filter(Boolean)
  }
  if (enabled.expires_at) {
    updates.expires_at = neverExpires.value ? '' : new Date(expirationDate.value).toISOString()
  }

  submitting.value = true
  try {
    const result = await keysAPI.bulkUpdate(pendingKeys.value.map((key) => key.id), updates)
    failures.value = result.failures.map(({ id, error }) => ({
      id,
      name: pendingKeys.value.find((key) => key.id === id)?.name ?? '',
      message: errorMessage(error)
    }))
    const failedIds = new Set(result.failures.map(({ id }) => id))
    pendingKeys.value = pendingKeys.value.filter((key) => failedIds.has(key.id))
    if (result.succeededIds.length) emit('updated', result.succeededIds)
    if (result.failures.length) {
      appStore.showError(t('keys.bulkEdit.partialFailure', {
        success: result.succeededIds.length, failed: result.failures.length
      }))
    } else {
      appStore.showSuccess(t('keys.bulkEdit.success', { count: result.succeededIds.length }))
      emit('close')
    }
  } catch (error) {
    appStore.showError(errorMessage(error))
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.keys-bulk-input { display: block; width: 100%; margin-block-start: 8px; }
.keys-bulk-fields > .ant-form-item { padding-block-end: 14px; margin-block-end: 14px; border-block-end: 1px solid var(--ikun-line); }
.keys-bulk-fields .keys-form-hint { margin-block-end: 0; }
.keys-bulk-failures { max-height: 160px; overflow: auto; margin: 0; padding-inline-start: 18px; overflow-wrap: anywhere; }
.keys-bulk-form > .ant-alert + .ant-alert { margin-block-start: 12px; }
</style>
