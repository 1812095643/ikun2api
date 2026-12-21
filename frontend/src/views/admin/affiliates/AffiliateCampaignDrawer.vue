<script setup lang="ts">
import { computed, onScopeDispose, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSwitch from 'ant-design-vue/es/switch'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { affiliatesAPI as api, type FirstRechargeCampaign, type SimpleUser } from '@/api/admin/affiliates'
import { extractApiErrorMessage } from '@/utils/apiError'
import { businessMoney } from '@/utils/business'
import { useAppStore } from '@/stores/app'
import AffiliateInviterScope from './AffiliateInviterScope.vue'

const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.affiliates.campaign.' + key)
const appStore = useAppStore()
const controller = new AbortController()
const draft = ref<FirstRechargeCampaign>()
const savedUsers = ref<SimpleUser[]>([])
const loading = ref(false)
const saving = ref(false)
const error = ref('')
function validRate(value: number) {
  return Number.isFinite(value) && value >= 0 && value <= 100
}
const canSave = computed(() => {
  const d = draft.value
  return !!d && (!d.enabled || d.all_inviters || d.inviter_ids.length > 0) && d.inviter_ids.length <= 100 &&
    Number.isInteger(d.pay_percent) && d.pay_percent >= 1 && d.pay_percent <= 99 &&
    Number.isFinite(d.max_discount_usd) && d.max_discount_usd >= 0 && d.max_discount_usd <= 100000 &&
    validRate(d.first_rebate_percent) && validRate(d.repeat_rebate_percent)
})
const example = computed(() => {
  const d = draft.value
  if (!d || !canSave.value || !d.enabled) return ''
  const saved = Math.min(100 - d.pay_percent, d.max_discount_usd || Infinity)
  return t('admin.affiliates.campaign.example', {
    pay: businessMoney(100 - saved), rebate: businessMoney(d.first_rebate_percent),
    repeat: businessMoney(d.repeat_rebate_percent),
  })
})

async function load() {
  error.value = ''
  loading.value = true
  try {
    const { inviter_users, ...config } = await api.getFirstRechargeCampaign(controller.signal)
    savedUsers.value = inviter_users ?? []
    draft.value = { ...config, inviter_ids: config.inviter_ids ?? [] }
  } catch (cause) {
    if (!controller.signal.aborted) error.value = extractApiErrorMessage(cause, tr('loadRetry'))
  } finally {
    loading.value = false
  }
}

async function save() {
  const current = draft.value
  if (!current || !canSave.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    await api.saveFirstRechargeCampaign({ ...current })
    appStore.showSuccess(tr('saved'))
    emit('saved')
  } catch (cause) {
    error.value = extractApiErrorMessage(cause, tr('saveRetry'))
  } finally {
    saving.value = false
  }
}

onScopeDispose(() => controller.abort())
void load()
</script>

<template>
  <BusinessDrawer open :title="tr('title')" :width="540" :busy="saving" @close="emit('close')">
    <div v-if="loading" class="campaign-loading" role="status"><AntSpin size="small" />{{ t('common.loading') }}</div>
    <AntAlert v-else-if="!draft && error" type="warning" show-icon :message="error">
      <template #action><AntButton size="small" type="link" @click="load">{{ t('common.refresh') }}</AntButton></template>
    </AntAlert>
    <form v-else-if="draft" id="affiliate-first-recharge-form" class="campaign-form" @submit.prevent="save">
      <div class="campaign-toggle">
        <label for="first-recharge-enabled">{{ tr('enabled') }}</label>
        <AntSwitch id="first-recharge-enabled" v-model:checked="draft.enabled" :disabled="saving" />
      </div>
      <p class="campaign-note">{{ tr('scope') }}</p>
      <AntAlert v-if="!draft.enabled" type="warning" show-icon :message="tr('disabled')" />
      <section class="campaign-field">
        <h3>{{ tr('firstSettings') }}</h3>
        <AffiliateInviterScope v-model:all="draft.all_inviters" v-model:ids="draft.inviter_ids"
          :users="savedUsers" :enabled="draft.enabled" :disabled="saving" />
        <div class="campaign-amounts">
          <label for="first-recharge-percent">{{ tr('payPercent') }}
            <AntInputNumber id="first-recharge-percent" v-model:value="draft.pay_percent" :min="1" :max="99" :precision="0" addon-after="%" :disabled="saving" />
          </label>
          <label for="first-rebate-percent">{{ tr('firstRebate') }}
            <AntInputNumber id="first-rebate-percent" v-model:value="draft.first_rebate_percent" :min="0" :max="100" :precision="2" addon-after="%" :disabled="saving" />
          </label>
        </div>
        <label for="first-recharge-max">{{ tr('cap') }}</label>
        <AntInputNumber id="first-recharge-max" v-model:value="draft.max_discount_usd" :min="0" :max="100000" :precision="2" addon-before="$" :disabled="saving" />
      </section>
      <section class="campaign-field">
        <h3>{{ tr('repeatSettings') }}</h3>
        <label for="repeat-rebate-percent">{{ tr('repeatRebate') }}</label>
        <AntInputNumber id="repeat-rebate-percent" v-model:value="draft.repeat_rebate_percent" :min="0" :max="100" :precision="2" addon-after="%" :disabled="saving" />
        <p class="campaign-note">{{ tr('repeatHint') }}</p>
      </section>
      <div v-if="example" class="campaign-example" aria-live="polite">{{ example }}</div>
      <p class="campaign-note">{{ tr('settlement') }}</p>
      <AntAlert v-if="error" type="warning" show-icon :message="error" />
    </form>
    <template #footer>
      <AntButton :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" form="affiliate-first-recharge-form" html-type="submit" :disabled="!canSave" :loading="saving">{{ t('common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.campaign-form, .campaign-field { display: grid; gap: 12px; min-width: 0; }
.campaign-form { gap: 18px; }
.campaign-field { gap: 10px; border-top: 1px solid var(--ikun-border, #e5e7eb); padding-top: 14px; }
.campaign-field h3 { margin: 0; font-size: 16px; font-weight: 600; }
.campaign-field :deep(.ant-input-number) { width: 100%; }
.campaign-toggle, .campaign-loading { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.campaign-loading { justify-content: flex-start; }
.campaign-amounts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.campaign-amounts > label { display: grid; gap: 6px; min-width: 0; }
.campaign-amounts :deep(.ant-input-number-group-wrapper) { width: 100%; }
.campaign-note { margin: 0; color: var(--ikun-muted); font-size: 13px; }
.campaign-example { padding: 10px 12px; border-radius: 6px; background: var(--ikun-hover, var(--ikun-nav-hover)); }
@media (max-width: 420px) { .campaign-amounts { grid-template-columns: minmax(0, 1fr); } }
</style>
