<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import BusinessDrawer from './BusinessDrawer.vue'
import BusinessError from './BusinessError.vue'
import DownstreamRateList from './DownstreamRateList.vue'
import { businessAPI, type DownstreamApply, type DownstreamPricingConfig, type DownstreamUser } from '@/api/admin/business'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import type { AdminUser } from '@/types'
import { newBusinessOperationKey } from '@/utils/business'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ users: AdminUser[]; mode: 'enable' | 'manage' }>()
const emit = defineEmits<{ close: []; saved: [price: boolean]; pricing: [] }>()
const { t } = useI18n()
const app = useAppStore()
const manage = props.mode === 'manage'
const ids = props.users.map(user => user.id)
const { data, loading, error, load } = useBusinessRequest<{ config: DownstreamPricingConfig; targets: DownstreamUser[] }>()
const pending = ref<'remove' | 'save' | 'price' | null>(null)
const baseSource = ref<'default' | 'group'>('default')
const tier = ref<number | 'keep'>(-1)
const policy = ref<'keep' | 'on' | 'off'>('off')
const initialTier = ref(tier.value)
const initialPolicy = ref(policy.value)
const dirty = computed(() => !manage || tier.value !== initialTier.value || policy.value !== initialPolicy.value)
const title = computed(() => `${t(manage ? 'business.downstreamSettings' : 'business.enableDownstream')} · ${ids.length === 1 ? props.users[0].email : t('business.selected', { count: ids.length })}`)
const policyOptions = computed(() => [
  ...(initialPolicy.value === 'keep' ? [{ value: 'keep', label: t('business.keepCurrentPolicy') }] : []),
  { value: 'off', label: t('business.allowOnAccount') },
  { value: 'on', label: t('business.enableRechargeOnly') }
])
const tierOptions = computed(() => [
  ...(initialTier.value === 'keep' ? [{ value: 'keep', label: t('business.keepCurrentTier') }] : []),
  { value: -1, label: t('business.autoTier') },
  { value: 0, label: `${t('business.fixedTier')} · ${t('business.ordinaryDownstream')}` },
  ...(data.value?.config.tiers ?? []).map(item => ({ value: item.id!, label: `${t('business.fixedTier')} · ${item.name} · ${item.discount_percent}%` }))
])
const baseOptions = computed(() => [
  { value: 'default', label: t('business.useDownstreamDefault') },
  { value: 'group', label: t('business.usePublicRate') }
])
async function reload() {
  const state = await load(async signal => {
    const [config, page] = await Promise.all([
      businessAPI.downstreamPricing(signal),
      manage ? businessAPI.downstreams({ user_ids: ids.join(',') }, signal) : null
    ])
    const targets = page?.items ?? []
    if (manage && (targets.length !== ids.length || !ids.every(id => targets.some(user => user.id === id)))) {
      throw new Error(t('business.selectionChanged'))
    }
    return { config, targets }
  })
  if (!state) return
  const modes = new Set(state.targets.map(user => user.tier_fixed ? user.tier_id ?? 0 : -1))
  const policies = new Set((manage ? state.targets : props.users).map(user => user.downstream_recharge_only ? 'on' : 'off'))
  initialTier.value = tier.value = modes.size > 1 ? 'keep' : [...modes][0] ?? -1
  initialPolicy.value = policy.value = policies.size > 1 ? 'keep' : [...policies][0] ?? 'off'
}
onMounted(reload)
const key = ref(newBusinessOperationKey())
const removalKey = newBusinessOperationKey()
watch([tier, policy, baseSource], () => { key.value = newBusinessOperationKey() })
async function submit(action: 'save' | 'price' | 'remove') {
  if (pending.value || !data.value || !ids.length) return
  const remove = action === 'remove'
  if (!remove && !dirty.value) {
    if (action === 'price') emit('pricing')
    return
  }
  const request: DownstreamApply = { user_ids: ids, operation_key: remove ? removalKey : key.value }
  if (remove) {
    request.is_downstream = false
  } else {
    if (!manage) {
      request.is_downstream = true
      request.base_source = baseSource.value
    }
    // 混选时保持原值，避免只改购买限制却把所有人锁到同一等级。
    if (tier.value !== 'keep' && (!manage || tier.value !== initialTier.value)) request.tier_id = tier.value
    if (policy.value !== 'keep' && (!manage || policy.value !== initialPolicy.value)) request.downstream_recharge_only = policy.value === 'on'
  }
  pending.value = action
  try {
    const result = await businessAPI.apply(request)
    app.showSuccess(t(remove ? 'business.downstreamRemoved' : manage ? 'business.downstreamUpdated' : 'business.downstreamEnabled', { count: result.affected }))
    emit('saved', action === 'price')
  } catch (cause) {
    app.showError(extractApiErrorMessage(cause, t('business.loadingFailed')))
  } finally { pending.value = null }
}
</script>

<template>
  <BusinessDrawer open :title="title" :width="690" :busy="!!pending" @close="emit('close')">
    <BusinessError v-if="error" :message="error" @retry="reload" />
    <div v-else-if="loading" class="py-10 text-center"><AntSpin /></div>
    <div v-else-if="data" class="setup" :inert="!!pending || undefined">
      <div v-if="users.length > 1" class="targets">
        <div v-for="user in users" :key="user.id"><span>#{{ user.id }}</span>{{ user.email }}</div>
      </div>
      <label v-if="!manage">{{ t('business.defaultRateSource') }}<AntSelect v-model:value="baseSource" :options="baseOptions" /></label>
      <div class="settings">
        <label>{{ t('business.downstreamTier') }}<AntSelect v-model:value="tier" :options="tierOptions" /></label>
        <label>{{ t('business.purchasePolicy') }}<AntSelect v-model:value="policy" :options="policyOptions" /></label>
      </div>
      <section v-if="!manage || users.length === 1">
        <h3 v-if="manage">{{ t('business.currentRates') }}</h3>
        <DownstreamRateList v-if="manage" :rates="data.targets[0].group_rates" />
        <div v-else class="bases">
          <div class="base"><span>{{ t('business.group') }}</span><span>{{ t('business.publicRate') }}</span><span>{{ t('business.onboardingRate') }}</span></div>
          <div v-for="group in data.config.groups" :key="group.group_id" class="base">
            <span class="group-name"><PlatformBrandIcon :platform="group.platform" :size="20" />{{ group.group_name }}</span><span>{{ group.group_rate_multiplier }}×</span>
            <strong>{{ baseSource === 'default' ? group.default_rate_multiplier ?? group.group_rate_multiplier : group.group_rate_multiplier }}×</strong>
          </div>
        </div>
      </section>
      <p>{{ t('business.rateSourceHint') }}</p>
    </div>
    <template #footer>
      <AntPopconfirm v-if="manage && data" :title="t('business.confirmRemove')" :description="t('business.removeHint')" :ok-text="t('business.removeDownstream')" :cancel-text="t('common.cancel')" ok-type="danger" @confirm="submit('remove')">
        <AntButton type="text" class="remove" danger :disabled="!!pending" :loading="pending === 'remove'">{{ t('business.removeDownstream') }}</AntButton>
      </AntPopconfirm>
      <AntButton :disabled="!!pending" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton :disabled="!!pending || !data" :loading="pending === 'price'" @click="submit('price')">{{ t(dirty ? 'business.saveAndPricing' : 'business.pricing') }}</AntButton>
      <AntButton type="primary" :disabled="!!pending || !data || !dirty" :loading="pending === 'save'" @click="submit('save')">{{ t(manage ? 'common.save' : 'business.enableDownstream') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
<style scoped>
.setup, .settings, label { display: grid; gap: 18px; grid-template-columns: minmax(0, 1fr); }
.settings { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
label { gap: 7px; }
.targets, .bases { border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); overflow: auto; }
.targets { max-height: 180px; }
.targets > div, .base { display: grid; grid-template-columns: 68px minmax(0, 1fr); padding: 9px 12px; gap: 8px; align-items: center; overflow-wrap: anywhere; }
.base { grid-template-columns: minmax(0, 1fr) 20% 22%; font-variant-numeric: tabular-nums; }
.base > :not(:first-child) { text-align: end; }
.base:first-child { background: var(--ikun-nav-hover); }
.targets > div + div, .base + .base { border-top: 1px solid var(--ikun-line); }
h3 { margin: 0 0 10px; }
.group-name { display: flex; align-items: center; gap: 8px; min-width: 0; }
.group-name > :first-child { flex: none; }
p, .targets span, .base:first-child { color: var(--ikun-muted); font-size: 13px; }
.remove { margin-inline-end: auto; }
@media (max-width: 560px) { .settings { grid-template-columns: 1fr; } }
</style>
