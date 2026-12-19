<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { DownstreamGroupRate } from '@/api/admin/business'

defineProps<{ rates: DownstreamGroupRate[] }>()
const { t } = useI18n()
</script>
<template>
  <div class="rates">
    <div v-for="rate in rates" :key="rate.group_id" class="rate-row">
      <div class="rate-name"><PlatformBrandIcon :platform="rate.platform || 'composite'" :size="21" />{{ rate.group_name }}</div>
      <div class="source">
        <span>{{ t('business.publicRate') }} {{ rate.public_rate }}×</span>
        <span>{{ t(rate.base_source === 'snapshot' ? 'business.onboardingRate' : rate.base_source === 'default' ? 'business.downstreamDefault' : 'business.defaultRate') }} {{ rate.base_rate }} × {{ rate.discount_percent }}%</span>
      </div>
      <strong>{{ rate.rate }}×<small v-if="rate.manual_override" class="manual">{{ t('business.customRate') }}</small></strong>
    </div>
    <div v-if="!rates.length" class="py-4 text-center">{{ t('business.noPricingGroups') }}</div>
  </div>
</template>
<style scoped>
.rates { border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); }
.rate-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(160px, .95fr) minmax(84px, auto); align-items: center; gap: 12px; min-height: 56px; padding: 9px 12px; font-variant-numeric: tabular-nums; }
.rate-row + .rate-row { border-top: 1px solid var(--ikun-line); }
.rate-name { display: flex; align-items: center; gap: 8px; min-width: 0; overflow-wrap: anywhere; }
.rate-name > :first-child { flex: none; }
.source { display: grid; gap: 2px; font-size: 13px; color: var(--ikun-muted); }
.manual { display: block; font-size: 13px; color: var(--ikun-vendor-warning); }
strong { color: var(--ikun-accent); text-align: end; }
@media (max-width: 560px) {
  .rate-row { grid-template-columns: minmax(0, 1fr) auto; gap: 4px 8px; }
  .source { grid-column: 1; }
  strong { grid-column: 2; grid-row: 1 / 3; }
}
</style>
