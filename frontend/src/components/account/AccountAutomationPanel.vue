<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { saveAccountAutomation, syncAccountModelsNow } from '@/api/admin/accountAutomation'
import type { AccountAutomationConfig, AccountAutomationState } from '@/api/admin/accountAutomation'
import type { Account } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ account: Account | null; embedded?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const app = useAppStore()
const state = shallowRef<AccountAutomationState>()
const pending = ref<'save' | 'sync' | null>(null)
const error = ref('')
const saved = ref('')
const form = ref<AccountAutomationConfig>()
const reasonKeys = {
  custom: 'admin.accounts.automation.reason_custom',
  selling_price: 'admin.accounts.automation.reason_selling_price',
  manual_resume: 'admin.accounts.automation.reason_manual_resume',
} as const
const busy = computed(() => pending.value !== null)
const hasMaximum = computed(() => form.value?.rate_guard === 'custom' || form.value?.rate_guard === 'both')
const dirty = computed(() => JSON.stringify(form.value) !== saved.value)
const modes = computed(() => ['off', 'selling_price', 'custom', 'both'].map(value => ({ value, label: t('admin.accounts.automation.' + value) })))
const invalidRate = computed(() => hasMaximum.value && !(Number(form.value?.max_rate) > 0 && Number(form.value?.max_rate) <= 1e6))
const invalidInterval = computed(() => {
  const hours = form.value?.interval_hours
  return form.value?.model_sync && (hours == null || !Number.isInteger(hours) || hours < 0 || hours > 720)
})

watch(() => props.account, account => {
  if (!account) return
  const initial = account.extra?.account_automation as Partial<AccountAutomationConfig> | undefined
  form.value = {
    rate_guard: initial?.rate_guard || 'off',
    max_rate: initial?.max_rate ?? 1,
    auto_resume: initial?.auto_resume ?? false,
    model_sync: initial?.model_sync ?? false,
    interval_hours: initial?.interval_hours ?? 0,
  }
  state.value = account.extra?.account_automation_state as AccountAutomationState | undefined
  saved.value = JSON.stringify(form.value)
  error.value = ''
}, { immediate: true })

async function apply(sync: boolean) {
  if (busy.value || !props.account || !form.value || invalidRate.value || invalidInterval.value) return
  if (sync && (dirty.value || !form.value.model_sync)) return
  pending.value = sync ? 'sync' : 'save'
  error.value = ''
  try {
    const config = { ...form.value }
    if (!hasMaximum.value && !config.max_rate) config.max_rate = 1
    if (!config.model_sync && config.interval_hours == null) config.interval_hours = 0
    const data = sync ? await syncAccountModelsNow(props.account.id) : await saveAccountAutomation(props.account.id, config)
    state.value = data
    if (!sync) {
      form.value = config
      saved.value = JSON.stringify(config)
    }
    if (sync && data.last_status === 'failed') {
      error.value = t('admin.accounts.automation.failed')
    } else {
      app.showSuccess(t(sync ? 'admin.accounts.automation.syncOK' : 'admin.accounts.automation.saved'))
    }
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('admin.accounts.automation.failed'))
  } finally {
    pending.value = null
  }
}
function time(stamp: number) {
  return new Date(stamp * 1000).toLocaleString(locale.value, { dateStyle: 'short', timeStyle: 'short' })
}
defineExpose({ busy })
</script>

<template>
  <AccountDrawer :embedded="embedded" :show="!!account" :title="t('admin.accounts.automation.title')" :account="account"
    :busy="busy" @close="emit('close')">
    <div v-if="form" class="automation-settings">
      <AntAlert v-if="state?.rate_paused" type="warning" show-icon :message="t('admin.accounts.automation.paused')"
        :description="t(reasonKeys[state.reason ?? 'manual_resume'], { rate: state.rate, threshold: state.threshold })" />
      <section>
        <label for="rate-guard" class="automation-heading">{{ t('admin.accounts.automation.rateGuard') }}</label>
        <p>{{ t('admin.accounts.automation.guardHint') }}</p>
        <AntSelect id="rate-guard" v-model:value="form.rate_guard" :options="modes" :disabled="busy" class="w-full" />
        <div v-if="hasMaximum" class="automation-row">
          <label for="rate-maximum">{{ t('admin.accounts.automation.maximum') }}</label>
          <AntInputNumber id="rate-maximum" v-model:value="form.max_rate" :min="0" :max="1000000" :step="0.1"
            addon-after="×" :status="invalidRate ? 'error' : undefined" :disabled="busy" />
        </div>
        <p v-if="invalidRate" role="alert">{{ t('admin.accounts.automation.invalidRate') }}</p>
        <div v-if="form.rate_guard !== 'off'" class="automation-row">
          <label for="rate-resume">{{ t('admin.accounts.automation.autoResume') }}</label>
          <AntSwitch id="rate-resume" v-model:checked="form.auto_resume" :disabled="busy" />
        </div>
      </section>
      <section>
        <div class="automation-row">
          <label for="model-sync" class="automation-heading">{{ t('admin.accounts.automation.modelSync') }}</label>
          <AntSwitch id="model-sync" v-model:checked="form.model_sync" :disabled="busy" />
        </div>
        <p>{{ t('admin.accounts.automation.syncHint') }}</p>
        <div v-if="form.model_sync" class="automation-row">
          <div>
            <label for="sync-interval">{{ t('admin.accounts.automation.interval') }}</label>
            <p>{{ t('admin.accounts.automation.useGlobal') }}</p>
          </div>
          <AntInputNumber id="sync-interval" v-model:value="form.interval_hours" :min="0" :max="720" :step="1"
            :status="invalidInterval ? 'error' : undefined" :addon-after="t('accountTimer.hours')" :disabled="busy" />
        </div>
        <p v-if="invalidInterval" role="alert">{{ t('admin.accounts.automation.invalidInterval') }}</p>
        <div v-if="state?.last_sync" class="automation-history">
          <AntBadge :status="state.last_status === 'failed' ? 'error' : 'success'"
            :text="t(state.last_status === 'failed' ? 'admin.accounts.automation.status_failed' : 'admin.accounts.automation.status_ok')" />
          <p>{{ t('admin.accounts.automation.last', { time: time(state.last_sync) }) }}</p>
          <p v-if="state.next_sync && form.model_sync && !dirty">{{ t('admin.accounts.automation.next', { time: time(state.next_sync) }) }}</p>
        </div>
      </section>
      <AntAlert v-if="error" type="error" show-icon :message="error" />
    </div>
    <template #footer>
      <span v-if="form?.model_sync && dirty" class="account-drawer-summary">{{ t('admin.accounts.automation.saveBeforeSync') }}</span>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.close') }}</AntButton>
      <AntButton v-if="form?.model_sync" :disabled="busy || dirty" :loading="pending === 'sync'" @click="apply(true)">
        {{ t('admin.accounts.automation.syncNow') }}
      </AntButton>
      <AntButton type="primary" :disabled="busy || invalidRate || invalidInterval" :loading="pending === 'save'" @click="apply(false)">
        {{ t('admin.accounts.automation.save') }}
      </AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.automation-settings { display: grid; gap: 24px; padding-block: 4px; }
.automation-settings section + section { border-block-start: 1px solid var(--ikun-line); padding-block-start: 22px; }
.automation-heading { font-size: 15px; font-weight: 550; }
.automation-settings p { font-size: 13px; line-height: 1.6; color: var(--ikun-muted); margin: 5px 0 0; }
.automation-settings p[role=alert] { color: #ef4444; }
.automation-settings .ant-select { margin-block-start: 14px; }
.automation-row { display: flex; align-items: center; justify-content: space-between; gap: 16px; min-height: 26px; }
.automation-row:not(:first-child), .automation-history { margin-block-start: 18px; }
.automation-row :deep(.ant-input-number-group-wrapper) { width: 154px; flex: none; }
.automation-row :deep(.ant-input-number) { width: 100%; }
.automation-row :deep(.ant-input-number-group-addon) { min-width: 50px; }
.automation-history { background: var(--ikun-nav-hover); border-radius: 6px; padding: 12px 14px; font-variant-numeric: tabular-nums; }
@media (max-width: 480px) {
  .automation-row :deep(.ant-input-number-group-wrapper) { width: 128px; }
  .account-drawer-summary { flex-basis: 100%; }
}
</style>
