<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import ChannelStatusToolbarActions from '@/components/user/monitor/ChannelStatusToolbarActions.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import { useChannelMonitorFormat } from '@/composables/useChannelMonitorFormat'
import { formatMonitorPercent } from '@/features/channel-monitor-v2/monitorFormat'
import type { MonitorRange } from '@/api/channelMonitorV2'
import { hasMonitorSamples } from './channelStatusCards'
import { useChannelStatusCards } from './useChannelStatusCards'
import ChannelStatusCard from './ChannelStatusCard.vue'

const { t, locale } = useI18n()
const { providerLabel } = useChannelMonitorFormat()
const props = defineProps<{ initialRange?: MonitorRange }>()
const { range, snapshot, matrix, loading, error, rates, countdown, sections, timelineLength, reload, setRange } = useChannelStatusCards(props.initialRange)
const ranges: MonitorRange[] = ['90m', '24h', '7d', '30d']
const rangeOptions = computed(() => ranges.map(value => ({ value, label: t(`channelMonitorV2.ranges.${value}`) })))
const timeFormatter = computed(() => new Intl.DateTimeFormat(locale.value, {
  month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
}))

function time(value: string) {
  const date = new Date(value)
  return Number.isFinite(date.getTime()) ? timeFormatter.value.format(date) : '—'
}

function selectRange(value: string | number) {
  const selected = ranges.find(item => item === value)
  if (selected) setRange(selected)
}
</script>

<template>
  <div class="channel-monitor-page space-y-6 pb-8">
    <section class="channel-toolbar channel-panel" :aria-label="t('channelCards.timeRange')">
      <AntSegmented class="ikun-page-switcher channel-range" :value="range" :options="rangeOptions"
        :aria-label="t('channelCards.timeRange')" @change="selectRange" />
      <div v-if="snapshot" class="channel-toolbar-meta">
        <span>{{ t('channelCards.updatedTo', { time: time(snapshot.coverage.data_through) }) }}</span>
        <AntTag v-if="snapshot.coverage.bootstrap?.active" color="processing">{{ t('channelCards.historyLoading') }}</AntTag>
        <span v-if="hasMonitorSamples(snapshot.metrics, snapshot.health)">{{ t('channelCards.summary', { success: formatMonitorPercent(1 - snapshot.metrics.error_rate, locale), cache: formatMonitorPercent(snapshot.metrics.cache_rate, locale) }) }}</span>
      </div>
      <ChannelStatusToolbarActions :loading="loading" @refresh="reload" />
    </section>
    <AntAlert v-if="error" class="channel-status-error" show-icon type="error" :message="error">
      <template #action><AntButton size="small" :loading="loading" @click="reload">{{ t('channelCards.retry') }}</AntButton></template>
    </AntAlert>
    <div v-if="loading && !matrix" class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4" aria-busy="true"><div v-for="i in 6" :key="i" class="channel-card-skeleton h-64 animate-pulse rounded-2xl motion-reduce:animate-none" /></div>
    <EmptyState v-else-if="sections.length === 0 && !error" :title="t('channelCards.emptyTitle')" :description="t('channelCards.emptyDescription')" />
    <section v-for="section in sections" :key="section.platform" class="space-y-3" :aria-label="providerLabel(section.platform)">
      <h2 class="channel-provider-heading flex items-center gap-2 text-xs font-semibold uppercase tracking-wide">{{ providerLabel(section.platform) }}<span class="channel-muted-chip rounded-md px-1.5 py-0.5 text-[10px] tabular-nums">{{ section.rows.length }}</span></h2>
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4"><ChannelStatusCard v-for="row in section.rows" :key="`${row.platform}:${row.group_id}`" :row="row" :coverage="matrix!.coverage" :countdown="countdown" :timeline-length="timelineLength" :rate="rates[row.group_id!]" /></div>
    </section>
  </div>
</template>
