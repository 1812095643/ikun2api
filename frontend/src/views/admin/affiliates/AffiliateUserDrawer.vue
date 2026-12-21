<script setup lang="ts">
import { computed, onScopeDispose, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { affiliatesAPI as api, type AffiliateUserOverview, type SimpleUser } from '@/api/admin/affiliates'
import { extractApiErrorCode } from '@/utils/apiError'
import { businessMoney } from '@/utils/business'

const props = defineProps<{ user: SimpleUser }>()
const emit = defineEmits<{ close: []; focus: [user: SimpleUser]; withdraw: [user: SimpleUser] }>()
const { t, locale } = useI18n()
const tr = (key: string) => t('admin.affiliates.overview.' + key)
const controller = new AbortController()
const loading = shallowRef(true)
const error = shallowRef<'noProfile' | 'loadRetry'>()
const data = shallowRef<AffiliateUserOverview>()
const metrics = computed(() => data.value ? [
  { key: 'affCode', value: data.value.aff_code || '—' },
  ...(data.value.recharge_offer ? [
    { key: 'firstRate', value: data.value.recharge_offer.first_rebate_percent + '%' },
    { key: 'repeatRate', value: data.value.recharge_offer.repeat_rebate_percent + '%' },
  ] : [{ key: 'rebateRate', value: data.value.rebate_rate_percent.toLocaleString(locale.value, { maximumFractionDigits: 2 }) + '%' }]),
  { key: 'invitedCount', value: data.value.invited_count.toLocaleString(locale.value) },
  { key: 'rebatedInviteeCount', value: data.value.rebated_invitee_count.toLocaleString(locale.value) },
  { key: 'availableQuota', value: businessMoney(data.value.available_quota) },
  { key: 'historyQuota', value: businessMoney(data.value.history_quota) },
] : [])

async function load() {
  loading.value = true
  error.value = undefined
  const { signal } = controller
  try {
    const result = await api.getUserOverview(props.user.id, signal)
    if (!signal.aborted) data.value = result
  } catch (e) {
    if (!signal.aborted) error.value = extractApiErrorCode(e) === 'USER_NOT_FOUND' ? 'noProfile' : 'loadRetry'
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

onScopeDispose(() => controller.abort())
void load()
</script>

<template>
  <BusinessDrawer open :title="tr('title')" :width="520" @close="emit('close')">
    <div class="affiliate-user">
      <header>
        <strong>{{ user.username || user.email || '#' + user.id }}</strong>
        <small>{{ user.email && user.username && user.email !== user.username ? user.email + ' · ' : '' }}#{{ user.id }}</small>
      </header>
      <div v-if="loading" class="affiliate-user-loading" role="status"><AntSpin size="small" />{{ t('common.loading') }}</div>
      <AntAlert v-else-if="error" :type="error === 'noProfile' ? 'info' : 'warning'" show-icon :message="tr(error)">
        <template v-if="error === 'loadRetry'" #action><AntButton type="link" size="small" @click="load">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <dl v-else-if="data" class="affiliate-user-grid">
        <div v-for="item in metrics" :key="item.key">
          <dt>{{ tr(item.key) }}</dt><dd>{{ item.value }}</dd>
        </div>
      </dl>
    </div>
    <template #footer>
      <AntButton @click="emit('focus', user)">{{ tr('filterUser') }}</AntButton>
      <AntButton v-if="data && data.available_quota > 0" type="primary" @click="emit('withdraw', user)">{{ t('admin.affiliates.withdraw.button') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.affiliate-user, .affiliate-user header { display: grid; min-width: 0; gap: 14px; }
.affiliate-user header { gap: 3px; overflow-wrap: anywhere; }
.affiliate-user header strong { font-size: 17px; font-weight: 500; }
.affiliate-user header small, .affiliate-user-grid dt, .affiliate-user-loading { color: var(--ikun-muted); font-size: 13px; }
.affiliate-user-loading { display: flex; align-items: center; gap: 8px; padding-block: 10px; }
.affiliate-user-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 18px; margin: 0; }
.affiliate-user-grid > div { display: grid; align-content: start; min-width: 0; gap: 4px; padding-block: 10px; border-block-start: 1px solid var(--ikun-line); }
.affiliate-user-grid dd { margin: 0; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
</style>
