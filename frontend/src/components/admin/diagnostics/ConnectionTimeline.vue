<script setup lang="ts">
import { computed } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntTypography from 'ant-design-vue/es/typography'
import { formatTraceDuration as ms } from './tracePresentation'
import { useI18n } from 'vue-i18n'
import type { ConnectionTrace } from '@/api/admin/connectionDiagnostics'

const props = defineProps<{ row: ConnectionTrace }>()
const { t, te } = useI18n()
const AntText = AntTypography.Text
const kb = (value: number) => value >= 1048576 ? `${(value / 1048576).toFixed(1)} MB` : `${(value / 1024).toFixed(1)} KB`
const spanLabel = (name: string) => te(`connections.phases.${name}`) ? t(`connections.phases.${name}`) : t('connections.upstream')
const spans = computed(() => props.row.detail?.spans ?? [])
const width = (start: number, end: number) => ({ marginLeft: `${Math.max(0, Math.min(99, start / Math.max(1, props.row.total_ms) * 100))}%`, width: `${Math.max(0.5, Math.min(100, (end - start) / Math.max(1, props.row.total_ms) * 100))}%` })
function stages(events: Record<string, number>, end: number | undefined) {
  return [
    { label: 'connection', start: events.connection_start, end: events.connection_ready },
    { label: 'dns', start: events.dns_start, end: events.dns_end },
    { label: 'tcp', start: events.tcp_start, end: events.tcp_end },
    { label: 'tls', start: events.tls_start, end: events.tls_end },
    { label: 'request', start: events.connection_ready, end: events.request_written },
    { label: 'waiting', start: events.request_written, end: events.first_byte },
    { label: 'response', start: events.first_byte ?? events.response_headers, end }
  ].filter((stage): stage is { label: string; start: number; end: number } => stage.start != null && stage.end != null && stage.end >= stage.start)
}
</script>

<template>
  <div class="trace-summary">
    <dl class="trace-stats">
      <div v-for="item in [{ label: row.transport === 'websocket' ? 'connectionLifetime' : 'duration', value: row.total_ms }, { label: 'firstByte', value: row.first_byte_ms }, { label: 'firstToken', value: row.first_token_ms }, { label: 'routing', value: row.routing_ms }]" :key="item.label">
        <dt>{{ t('connections.' + item.label) }}</dt><dd>{{ ms(item.value) }}</dd>
      </div>
    </dl>
    <dl class="trace-info">
      <dt>{{ t('connections.request') }}</dt><dd><AntText :copyable="!!row.request_id">{{ row.request_id || '—' }}</AntText></dd>
      <dt>{{ t('connections.trace') }}</dt><dd><AntText copyable>{{ row.trace_id }}</AntText></dd>
      <dt>{{ t('connections.bytes') }}</dt><dd>{{ t('connections.requestBytes') }} {{ kb(row.request_bytes) }} · {{ t('connections.responseBytes') }} {{ kb(row.response_bytes) }}</dd>
      <template v-if="row.account_id"><dt>{{ t('connections.account') }}</dt><dd>{{ row.account_id }}</dd></template>
    </dl>
    <AntAlert v-if="!row.detail_available" show-icon type="info" :message="t('connections.summaryOnly')" />
    <AntAlert v-else-if="!spans.length && !row.detail?.attempts?.length" type="info" :message="t('connections.noDetail')" />
    <template v-if="row.detail">
      <div v-if="spans.length" class="space-y-2">
        <div v-for="(span, index) in spans" :key="index" class="grid grid-cols-[7rem_1fr_4rem] items-center gap-2 text-xs"><span class="ops-caption">{{ spanLabel(span.name) }}</span><div class="h-2 overflow-hidden rounded-full trace-track"><div class="h-full rounded-full bg-primary-400" :style="width(span.start_ms, span.end_ms)" /></div><span class="text-right tabular-nums">{{ ms(span.end_ms - span.start_ms) }}</span></div>
      </div>
      <div v-for="attempt in row.detail.attempts" :key="attempt.number" class="space-y-2 border-t trace-attempt pt-3">
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs"><span class="font-semibold">{{ t('connections.attempt', { number: attempt.number }) }} · #{{ attempt.account_id }}</span><span class="ops-caption">{{ attempt.reused === true ? t('connections.reused') : attempt.reused === false ? t('connections.newConnection') : '—' }} <span v-if="attempt.status">· HTTP {{ attempt.status }}</span></span></div>
        <div v-for="stage in stages(attempt.events ?? {}, attempt.end_ms)" :key="stage.label" class="grid grid-cols-[7rem_1fr_4rem] items-center gap-2 text-xs"><span class="ops-caption">{{ t(`connections.phases.${stage.label}`) }}</span><div class="h-2 overflow-hidden rounded-full trace-track"><div class="h-full rounded-full" :class="stage.label === 'waiting' ? 'bg-amber-400' : 'bg-primary-500'" :style="width(stage.start, stage.end)" /></div><span class="text-right tabular-nums">{{ ms(stage.end - stage.start) }}</span></div>
      </div>
      <AntAlert v-if="row.detail.truncated" show-icon type="warning" :message="t('connections.truncated')" />
    </template>
  </div>
</template>

<style scoped>
.trace-summary { display: grid; gap: 16px; grid-template-columns: minmax(0,1fr); }
.trace-stats, .trace-info { display: grid; margin: 0; gap: 8px 16px; }
.trace-stats { grid-template-columns: repeat(4, minmax(0,1fr)); padding: 12px; border-radius: 8px; background: var(--ops-fill); }
.trace-info { grid-template-columns: auto minmax(0,1fr); align-items: baseline; }
.trace-summary dt { color: var(--ikun-muted); font-size: 12px; }
.trace-summary dd { margin: 0; overflow-wrap: anywhere; }
.trace-stats dd { margin-top: 4px; font-size: 16px; }
.trace-track { background: var(--ikun-line); }
.trace-attempt { border-color: var(--ikun-line); }
@media (max-width: 600px) { .trace-stats { grid-template-columns: repeat(2, minmax(0,1fr)); } }
</style>
