<script setup lang="ts">
import { computed } from 'vue'
import { LineChartOutlined, PercentageOutlined, SwapOutlined, TeamOutlined, WalletOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import type { UserAffiliateDetail } from '@/types'
import { formatCurrency, formatCurrencyParts } from '@/utils/format'

const props = defineProps<{
  detail: UserAffiliateDetail
  rebateRate: string
  transferring: boolean
  refreshing: boolean
}>()
const emit = defineEmits<{ transfer: [] }>()
const { t, locale } = useI18n()

const metrics = computed(() => [
  { key: 'rate', icon: PercentageOutlined, label: t(props.detail.recharge_rates || props.detail.first_recharge_offer ? 'affiliate.firstRecharge.firstRate' : 'affiliate.stats.rebateRate'), value: props.rebateRate, unit: '%' },
  { key: 'invited', icon: TeamOutlined, label: t('affiliate.stats.invitedUsers'), value: props.detail.aff_count.toLocaleString(locale.value) },
  { key: 'available', icon: WalletOutlined, label: t('affiliate.stats.availableQuota'), parts: formatCurrencyParts(props.detail.aff_quota) },
  { key: 'total', icon: LineChartOutlined, label: t('affiliate.stats.totalQuota'), parts: formatCurrencyParts(props.detail.aff_history_quota) },
])
</script>

<template>
  <section class="affiliate-overview" :aria-label="t('affiliate.title')">
    <div class="affiliate-metrics">
      <AntCard
        v-for="metric in metrics"
        :key="metric.key"
        size="small"
        class="affiliate-metric ikun-metric-card"
        :class="{ 'ikun-metric-card--accent': metric.key === 'rate', 'ikun-metric-card--balance': metric.key === 'available' }"
      >
        <dl class="affiliate-metric-data">
          <dt class="ikun-metric-heading">
            <span>{{ metric.label }}</span>
            <span class="ikun-metric-icon">
              <component :is="metric.icon" aria-hidden="true" />
            </span>
          </dt>
          <dd class="affiliate-metric-reading">
            <span class="ikun-metric-number">
              <template v-if="metric.parts">
                <template v-for="(part, index) in metric.parts" :key="index">
                  <span v-if="part.type === 'currency'" class="ikun-metric-unit">{{ part.value }}</span>
                  <template v-else>{{ part.value }}</template>
                </template>
              </template>
              <template v-else>{{ metric.value }}<span v-if="metric.unit" class="ikun-metric-unit">{{ metric.unit }}</span></template>
            </span>
            <AntButton
              v-if="metric.key === 'available'"
              class="affiliate-transfer"
              data-test="affiliate-transfer"
              shape="round"
              size="small"
              :aria-label="t('affiliate.transfer.button')"
              :title="detail.aff_quota <= 0 ? t('affiliate.transfer.empty') : undefined"
              :loading="transferring"
              :disabled="refreshing || detail.aff_quota <= 0"
              @click="emit('transfer')"
            >
              <template #icon><SwapOutlined aria-hidden="true" /></template>
              {{ t('affiliate.transfer.shortButton') }}
            </AntButton>
          </dd>
          <dd v-if="metric.key === 'available' && detail.aff_frozen_quota > 0" class="affiliate-frozen">
            {{ t('affiliate.stats.frozenQuota') }} · {{ formatCurrency(detail.aff_frozen_quota) }}
          </dd>
        </dl>
      </AntCard>
    </div>
  </section>
</template>

<style scoped>
.affiliate-overview { min-width: 0; container-type: inline-size; }
.affiliate-metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.affiliate-metric :deep(.ant-card-body) { padding: 14px 16px; }

.affiliate-metric-data { min-width: 0; margin: 0; }

.affiliate-metric-reading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 6px;
  margin: 4px 0 0;
}

.affiliate-frozen { margin: 3px 0 0; color: var(--ikun-muted); font-size: 12px; font-variant-numeric: tabular-nums; }

.affiliate-transfer.ant-btn {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 4px;
  padding-inline: 8px;
  border-color: color-mix(in srgb, var(--ikun-balance-border) 65%, var(--ikun-card-border));
  color: var(--ikun-balance-text);
  font-size: 12px;
}
.affiliate-transfer :deep(.anticon) { display: inline-flex; align-items: center; }
.affiliate-transfer :deep(.anticon + span) { margin-inline-start: 0; }
.affiliate-transfer.ant-btn:disabled {
  border-color: var(--ikun-card-border);
  background: transparent;
  color: var(--ikun-muted);
  opacity: .7;
}

@container (width < 856px) {
  .affiliate-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@container (max-width: 400px) {
  .affiliate-metrics { --ikun-metric-number-size: 22px; gap: 8px; }
  .affiliate-metric :deep(.ant-card-body) { padding-inline: 12px; }
  .affiliate-transfer:not(.ant-btn-loading) :deep(.anticon) { display: none; }
}
</style>
