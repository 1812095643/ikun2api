<script setup lang="ts">
import { computed, onScopeDispose, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import { Textarea as AntTextArea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { affiliatesAPI as api, type AffiliatePolicy } from '@/api/admin/affiliates'
import { extractApiErrorMessage } from '@/utils/apiError'
import { useAppStore } from '@/stores/app'

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const controller = new AbortController()
const tr = (key: string) => t('admin.settings.features.affiliate.' + key)
const fields = [
  { key: 'rebate_rate', label: 'rebateRate', suffix: '%', max: 100, digits: 4 },
  { key: 'freeze_hours', label: 'freezeHours', max: 720, digits: 0 },
  { key: 'duration_days', label: 'durationDays', max: 3650, digits: 0 },
  { key: 'per_invitee_cap', label: 'perInviteeCap', suffix: 'USD', digits: 4 },
] as const
type NumField = typeof fields[number]['key']
type Draft = Omit<AffiliatePolicy, NumField> & Record<NumField, number | null>
const draft = ref<Draft>()
const error = ref('')
const loading = ref(false)
const saving = ref(false)
const valid = computed(() => !!draft.value && fields.every(({ key }) => draft.value?.[key] != null))

async function load() {
  loading.value = true
  error.value = ''
  try {
    draft.value = await api.getPolicy(controller.signal)
  } catch (cause) {
    if (!controller.signal.aborted) error.value = extractApiErrorMessage(cause, t('admin.affiliates.campaign.loadRetry'))
  } finally {
    loading.value = false
  }
}

async function save() {
  const value = draft.value
  if (!value || !valid.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    await api.savePolicy({
      ...value, rebate_rate: value.rebate_rate!, freeze_hours: value.freeze_hours!,
      duration_days: value.duration_days!, per_invitee_cap: value.per_invitee_cap!,
    })
    app.showSuccess(t('common.saved'))
    emit('close')
  } catch (cause) {
    error.value = extractApiErrorMessage(cause, t('admin.affiliates.campaign.saveRetry'))
  } finally {
    saving.value = false
  }
}

onScopeDispose(() => controller.abort())
void load()
</script>

<template>
  <BusinessDrawer open :title="t('admin.affiliates.policy.title')" :width="550" :busy="saving" @close="emit('close')">
    <AntSpin v-if="loading" />
    <AntAlert v-else-if="!draft && error" type="warning" show-icon :message="error">
      <template #action><AntButton type="link" size="small" @click="load">{{ t('common.refresh') }}</AntButton></template>
    </AntAlert>
    <form v-else-if="draft" id="affiliate-policy-form" class="affiliate-policy-form" @submit.prevent="save">
      <div class="affiliate-policy-fields">
        <label v-for="field in fields" :key="field.key" :for="'policy-' + field.key">
          {{ tr(field.label) }}
          <AntInputNumber :id="'policy-' + field.key" :value="draft[field.key] ?? undefined" :min="0"
            :max="'max' in field ? field.max : undefined" :precision="field.digits" :addon-after="'suffix' in field ? field.suffix : undefined"
            :disabled="saving" @update:value="draft && (draft[field.key] = typeof $event === 'number' ? $event : null)" />
        </label>
      </div>
      <small>{{ tr('rebateRateHint') }}</small>
      <small>{{ t('admin.affiliates.policy.zero') }}</small>
      <div class="affiliate-policy-toggle">
        <label for="policy-admin-recharge">{{ tr('adminRechargeRebate') }}</label>
        <AntSwitch id="policy-admin-recharge" v-model:checked="draft.admin_recharge" :disabled="saving" />
      </div>
      <label for="policy-promotion-template">{{ tr('promoTemplate') }}
        <AntTextArea id="policy-promotion-template" v-model:value="draft.promotion_template" :maxlength="2000" :rows="4" :disabled="saving" />
      </label>
      <small>{{ t('admin.settings.features.affiliate.promoTemplateHint', { site: '{site}', link: '{link}', code: '{code}' }) }}</small>
      <AntAlert v-if="error" type="warning" show-icon :message="error" />
    </form>
    <template #footer>
      <AntButton :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="affiliate-policy-form" :disabled="!valid" :loading="saving">{{ t('common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.affiliate-policy-form, .affiliate-policy-form label { display: grid; min-width: 0; gap: 6px; }
.affiliate-policy-form { gap: 14px; }
.affiliate-policy-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.affiliate-policy-fields :deep(.ant-input-number), .affiliate-policy-fields :deep(.ant-input-number-group-wrapper) { width: 100%; }
.affiliate-policy-toggle { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.affiliate-policy-form small { color: var(--ikun-muted); font-size: 13px; }
</style>
