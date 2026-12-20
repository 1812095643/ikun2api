<script setup lang="ts">
import { computed, onScopeDispose, ref } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { affiliatesAPI as api, type FirstRechargeCampaign, type SimpleUser } from '@/api/admin/affiliates'
import { extractApiErrorMessage } from '@/utils/apiError'
import { businessMoney } from '@/utils/business'
import { useAppStore } from '@/stores/app'

const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.affiliates.campaign.' + key)
const appStore = useAppStore()
const controller = new AbortController()
type CampaignDraft = Omit<FirstRechargeCampaign, 'pay_percent' | 'max_discount_usd'> & {
  pay_percent: number | null
  max_discount_usd: number | null
}
const draft = ref<CampaignDraft>()
const keyword = ref('')
const candidates = ref<SimpleUser[]>([])
const known = new Map<number, string>()
const loading = ref(false)
const searching = ref(false)
const saving = ref(false)
const error = ref('')
const searchError = ref(false)
const scopeOptions = computed(() => [
  { value: 'selected', label: tr('selectedInviters') },
  { value: 'all', label: tr('allInviters') },
])
const rebateOptions = computed(() => [
  { value: 'normal', label: tr('continueRebate') },
  { value: 'first', label: tr('firstOnly') },
])
const inviterOptions = computed(() => [...new Set([...(draft.value?.inviter_ids ?? []), ...candidates.value.map(user => user.id)])]
  .map(value => ({ value, label: known.get(value) || '#' + value })))
const canSave = computed(() => {
  const current = draft.value
  return !!current && current.pay_percent !== null && current.pay_percent >= 1 && current.pay_percent <= 99 &&
    current.max_discount_usd !== null && current.max_discount_usd > 0 && current.max_discount_usd <= 100000 &&
    (!current.enabled || current.all_inviters || current.inviter_ids.length > 0) && current.inviter_ids.length <= 100
})
const example = computed(() => {
  if (!draft.value?.pay_percent || !draft.value.max_discount_usd) return ''
  const saved = Math.min(100 - draft.value.pay_percent, draft.value.max_discount_usd)
  return t('admin.affiliates.campaign.example', {
    pay: businessMoney(100 - saved), rebate: businessMoney(saved), budget: businessMoney(saved * 2),
  })
})

async function load() {
  error.value = ''
  loading.value = true
  try {
    const config = await api.getFirstRechargeCampaign(controller.signal)
    draft.value = { ...config, inviter_ids: config.inviter_ids || [] }
  } catch (cause) {
    if (!controller.signal.aborted) error.value = extractApiErrorMessage(cause, tr('loadRetry'))
  } finally {
    loading.value = false
  }
}

watchDebounced(keyword, async value => {
  const query = value.trim()
  searchError.value = false
  if (!query) {
    candidates.value = []
    searching.value = false
    return
  }
  searching.value = true
  try {
    const results = await api.lookupUsers(query)
    if (controller.signal.aborted || keyword.value.trim() !== query) return
    for (const user of results) known.set(user.id, user.email || user.username || '#' + user.id)
    candidates.value = results
  } catch {
    if (keyword.value.trim() === query) searchError.value = true
  } finally {
    if (keyword.value.trim() === query) searching.value = false
  }
}, { debounce: 240 })

async function save() {
  const current = draft.value
  if (!current || current.pay_percent === null || current.max_discount_usd === null || !canSave.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    await api.saveFirstRechargeCampaign({ ...current, pay_percent: current.pay_percent, max_discount_usd: current.max_discount_usd })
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
      <p class="campaign-note">{{ tr('newSignupsOnly') }}</p>
      <div class="campaign-amounts">
        <label for="first-recharge-percent">{{ tr('payPercent') }}
          <AntInputNumber id="first-recharge-percent" :value="draft.pay_percent ?? undefined" :min="1" :max="99" :precision="0" addon-after="%" :disabled="saving"
            @update:value="draft && (draft.pay_percent = typeof $event === 'number' ? $event : null)" />
        </label>
        <label for="first-recharge-max">{{ tr('cap') }}
          <AntInputNumber id="first-recharge-max" :value="draft.max_discount_usd ?? undefined" :min="0.01" :max="100000" :precision="2" addon-before="$" :disabled="saving"
            @update:value="draft && (draft.max_discount_usd = typeof $event === 'number' ? $event : null)" />
        </label>
      </div>
      <div v-if="example" class="campaign-example">{{ example }}</div>
      <div class="campaign-field">
        <label for="first-recharge-scope">{{ tr('scope') }}</label>
        <AntSelect id="first-recharge-scope" :value="draft.all_inviters ? 'all' : 'selected'" :options="scopeOptions" :disabled="saving"
          @change="draft.all_inviters = $event === 'all'" />
        <AntSelect v-if="!draft.all_inviters" v-model:value="draft.inviter_ids" mode="multiple" show-search :filter-option="false"
          :options="inviterOptions" :loading="searching" :disabled="saving" :aria-label="tr('scope')" :placeholder="tr('findInviters')"
          :not-found-content="searchError ? tr('searchRetry') : tr('findInviters')" @search="keyword = $event" />
      </div>
      <div class="campaign-field">
        <label for="first-recharge-followup">{{ tr('laterRecharges') }}</label>
        <AntSelect id="first-recharge-followup" :value="draft.rebate_after_first ? 'normal' : 'first'" :options="rebateOptions" :disabled="saving"
          @change="draft.rebate_after_first = $event === 'normal'" />
      </div>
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
.campaign-field { gap: 6px; }
.campaign-toggle, .campaign-loading { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.campaign-loading { justify-content: flex-start; }
.campaign-amounts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.campaign-amounts > label { display: grid; gap: 6px; min-width: 0; }
.campaign-amounts :deep(.ant-input-number-group-wrapper) { width: 100%; }
.campaign-note { margin: 0; color: var(--ikun-muted); font-size: 13px; }
.campaign-example { padding: 10px 12px; border-radius: 6px; background: var(--ikun-hover, var(--ikun-nav-hover)); }
@media (max-width: 420px) { .campaign-amounts { grid-template-columns: minmax(0, 1fr); } }
</style>
