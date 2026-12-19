<script setup lang="ts">
import { computed, onMounted } from 'vue'
import dayjs from 'dayjs'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from './BusinessDrawer.vue'
import BusinessError from './BusinessError.vue'
import DownstreamRateList from './DownstreamRateList.vue'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { businessAPI, type DownstreamUser, type DownstreamUsageReport, type DownstreamRateTier } from '@/api/admin/business'
import { businessMoney } from '@/utils/business'
import { formatDateTime } from '@/utils/format'
import { usageRangeInstant } from '@/utils/usageDateRange'

const props = defineProps<{ userId: number; user?: DownstreamUser; startDate?: string; endDate?: string }>()
const emit = defineEmits<{ close: []; pricing: [user: DownstreamUser] }>()
const { t } = useI18n()
const start = props.startDate || dayjs().subtract(29, 'day').format('YYYY-MM-DD')
const end = props.endDate || dayjs().format('YYYY-MM-DD')
const range = { from: usageRangeInstant(start)?.toISOString(), to: usageRangeInstant(end, true)?.toISOString() }
const { data, loading, error, load } = useBusinessRequest<{ account: DownstreamUser; tiers: DownstreamRateTier[]; usage: DownstreamUsageReport }>()
const account = computed(() => data.value?.account)
const nextTier = computed(() => data.value?.tiers.find(tier => tier.spend_threshold > Number(account.value?.lifetime_spend ?? 0)))
function reload() {
  void load(async signal => {
    const [item, config, usage] = await Promise.all([
      props.user ?? businessAPI.downstreams({ user_ids: String(props.userId), ...range }, signal).then(result => result.items[0]),
      businessAPI.downstreamPricing(signal),
      businessAPI.usage(props.userId, range, signal)
    ])
    if (!item || item.id !== props.userId) throw new Error(t('business.selectionChanged'))
    return { account: item, tiers: config.tiers, usage }
  })
}
onMounted(reload)
</script>
<template>
  <BusinessDrawer open :title="`${t('business.downstreamDetails')} · #${userId}`" :width="760" @close="emit('close')">
    <BusinessError v-if="error" :message="error" @retry="reload" />
    <div v-else-if="loading" class="py-10 text-center"><AntSpin /></div>
    <div v-else-if="account && data" class="downstream-detail">
      <section class="detail-hero">
        <div class="detail-identity">
          <strong>{{ account.username || account.email }}</strong>
          <span v-if="account.username">{{ account.email }}</span>
        </div>
        <AntTag :color="account.status === 'active' ? 'success' : 'default'">{{ account.status === 'active' ? t('common.active') : t('admin.users.disabled') }}</AntTag>
      </section>
      <section class="detail-section">
        <div class="detail-grid">
          <div><span>{{ t('business.downstreamTier') }}</span><strong>{{ account.tier_name || t('business.ordinaryDownstream') }} · {{ account.tier_discount_percent }}%</strong></div>
          <div><span>{{ t('business.lifetimeSpend') }}</span><strong>{{ businessMoney(account.lifetime_spend) }}</strong></div>
          <div><span>{{ t('business.balance') }}</span><strong>{{ businessMoney(account.balance) }}</strong></div>
          <div><span>{{ t('business.outstanding') }}</span><strong :class="{ warning: Number(account.outstanding) > 0 }">{{ businessMoney(account.outstanding) }}</strong></div>
        </div>
        <div class="status-line">
          <span v-if="account.tier_fixed">{{ t('business.fixedTierHint') }}</span>
          <span v-else-if="nextTier">{{ t('business.nextTierGap', { tier: nextTier.name, amount: businessMoney(nextTier.spend_threshold - Number(account.lifetime_spend)) }) }}</span>
          <span v-else>{{ t(data.tiers.length ? 'business.topTier' : 'business.noTiers') }}</span>
          <span>{{ t(account.downstream_recharge_only ? 'business.enableRechargeOnly' : 'business.allowOnAccount') }}</span>
        </div>
      </section>
      <section class="detail-section">
        <div class="section-heading">
          <h3>{{ t('business.usage') }} <small>{{ start }} — {{ end }}</small></h3>
          <RouterLink :to="{ path: '/admin/usage', query: { user_id: userId, start_date: start, end_date: end } }">{{ t('business.usageDetails') }}</RouterLink>
        </div>
        <div class="detail-grid">
          <div><span>{{ t('business.requests') }}</span><strong>{{ account.requests.toLocaleString() }}</strong></div>
          <div><span>{{ t('business.tokens') }}</span><strong>{{ account.tokens.toLocaleString() }}</strong></div>
          <div><span>{{ t('business.cost') }}</span><strong>{{ businessMoney(account.cost) }}</strong></div>
          <div><span>{{ t('business.lastUsed') }}</span><strong>{{ account.last_used_at ? formatDateTime(account.last_used_at) : '—' }}</strong></div>
        </div>
        <div v-for="key in (['models','endpoints'] as const)" :key="key" class="frequent">
          <span>{{ t(key === 'models' ? 'business.topModels' : 'business.topEndpoints') }}</span>
          <AntTag v-for="item in data.usage[key]" :key="item">{{ item }}</AntTag><span v-if="!data.usage[key]?.length">—</span>
        </div>
      </section>
      <section class="detail-section">
        <div class="section-heading">
          <h3>{{ t('business.downstreamRates') }}</h3>
          <AntButton type="primary" @click="emit('pricing', account)">{{ t('business.pricing') }}</AntButton>
        </div>
        <DownstreamRateList :rates="account.group_rates" />
      </section>
    </div>
  </BusinessDrawer>
</template>
<style scoped>
.downstream-detail, .detail-section, .detail-identity, .detail-grid, .detail-grid > div { display: grid; min-width: 0; gap: 6px; }
.downstream-detail { grid-template-columns: minmax(0, 1fr); gap: 18px; }
.detail-hero, .section-heading, .status-line, .frequent { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
.detail-identity strong { overflow-wrap: anywhere; color: var(--ikun-text); font-size: 18px; }
.detail-identity span, .status-line, .detail-grid span, .frequent, small { color: var(--ikun-muted); font-size: 13px; }
.detail-section { gap: 14px; }
.detail-section + .detail-section { padding-top: 16px; border-top: 1px solid var(--ikun-line); }
.detail-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; align-items: start; }
.detail-grid > div, .detail-identity { overflow-wrap: anywhere; }
.detail-grid strong { font-size: 15px; font-variant-numeric: tabular-nums; }
.warning { color: var(--ikun-vendor-warning); }
h3 { margin: 0; font-size: 16px; }
small { margin-inline-start: 6px; }
.frequent { justify-content: flex-start; gap: 6px; }
.frequent .ant-tag { margin: 0; max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
@media (max-width: 620px) { .detail-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } small { display: block; margin: 0; } }
</style>
