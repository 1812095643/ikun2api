<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import { platformDisplayName } from '@/constants/platformCatalog'
import { platformAccentColor, platformBadgeLightClass } from '@/utils/platformColors'
import { formatMonitorMs, formatMonitorPercent } from '@/features/channel-monitor-v2/monitorFormat'
import { hasMonitorSamples } from './channelStatusCards'
import ChannelStatusTimeline from './ChannelStatusTimeline.vue'

const props = defineProps<{ row: MonitorMatrixRow; coverage: MonitorCoverage; countdown: number; timelineLength: number; rate?: number }>()
const { t, locale } = useI18n()
const accent = computed(() => platformAccentColor(props.row.platform))
const present = computed(() => hasMonitorSamples(props.row.metrics, props.row.health))
const success = computed(() => present.value ? formatMonitorPercent(1 - props.row.metrics.error_rate, locale.value) : '—')
const cache = computed(() => present.value ? formatMonitorPercent(props.row.metrics.cache_rate, locale.value) : '—')
const successTone = computed(() => {
  if (!present.value) return 'unknown'
  if (props.row.metrics.error_rate <= 0.02) return 'healthy'
  if (props.row.metrics.error_rate <= 0.1) return 'warning'
  return 'critical'
})
const rateLabel = computed(() => props.rate != null && Number.isFinite(props.rate) ? `${props.rate.toFixed(2)}x` : '—')
</script>

<template>
  <article class="card channel-color-card flex min-w-0 flex-col gap-5 p-5 transition-colors" data-testid="channel-status-card">
    <header class="flex min-w-0 items-start gap-3">
      <span class="grid h-10 w-10 shrink-0 place-items-center rounded-xl text-gray-700 ring-1 ring-black/5 dark:text-gray-200 dark:ring-white/10"
        :style="{ background: `color-mix(in srgb, ${accent} 12%, var(--ikun-panel))` }"><ProviderIcon :provider="row.platform" :size="22" /></span>
      <div class="min-w-0 flex-1">
        <h3 class="truncate text-base font-semibold" :title="row.group_name">{{ row.group_name || t('channelCards.unknownGroup') }}</h3>
        <div class="mt-1 flex flex-wrap items-center gap-1.5 text-[10px] font-medium">
          <span class="rounded-md px-1.5 py-0.5" :class="platformBadgeLightClass(row.platform)">{{ platformDisplayName(row.platform) }}</span>
          <span class="channel-muted-chip rounded-md px-1.5 py-0.5 tabular-nums">{{ t('channelCards.userRate') }} {{ rateLabel }}</span>
        </div>
      </div>
    </header>
    <dl class="channel-card-rule grid grid-cols-3 gap-3 border-t pt-5">
      <div class="min-w-0"><dt class="channel-card-muted text-[11px]">{{ t('channelCards.cacheRate') }}</dt><dd class="mt-1.5 text-lg font-semibold tabular-nums">{{ cache }}</dd></div>
      <div class="min-w-0"><dt class="channel-card-muted text-[11px]">{{ t('channelCards.successRate') }}</dt><dd class="channel-success-value mt-1.5 text-lg font-semibold tabular-nums" :data-tone="successTone">{{ success }}</dd></div>
      <div class="min-w-0"><dt class="channel-card-muted text-[11px]">{{ t('channelCards.ttft') }}</dt><dd class="mt-1.5 text-lg font-semibold tabular-nums">{{ formatMonitorMs(row.metrics.ttft.p50_ms) }}</dd></div>
    </dl>
    <ChannelStatusTimeline :buckets="row.buckets" :coverage="coverage" :length="timelineLength" :countdown="countdown" />
  </article>
</template>
