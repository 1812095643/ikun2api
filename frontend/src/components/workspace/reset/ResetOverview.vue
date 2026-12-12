<script setup lang="ts">
import { computed } from 'vue'
import { BellOutlined, ClockCircleOutlined, ExportOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import { formatTime, safeExternalURL, type ResetSummary } from '@/api/workspace'

const props = defineProps<{ summary: ResetSummary | null; now: number; loading: boolean }>()
const source = computed(() => safeExternalURL(props.summary?.announcedWindowSourcePost?.sourceUrl))
const metrics = computed(() => [
  { label: '累计重置', value: props.summary?.stats?.totalResets, unit: '次' },
  { label: '平均间隔', value: props.summary?.stats?.averageResetGapDays, unit: '天' },
  { label: '最长间隔', value: props.summary?.stats?.longestWaitDays, unit: '天' },
])
const forecast = computed(() => {
  const window = props.summary?.announcedWindow
  if (!window) return null
  const start = Date.parse(window.startAt), end = Date.parse(window.endAt), now = props.now
  if (!Number.isFinite(start) || !Number.isFinite(end) || start >= end || now >= end + 86400000) return null
  let headline: string
  if (now >= end) {
    const minutes = Math.floor((now - end) / 60000)
    headline = minutes < 1 ? '已超时不足 1 分钟' : minutes < 60 ? '已超时 ' + minutes + ' 分钟' : '已超时 ' + Math.floor(minutes / 60) + ' 小时 ' + minutes % 60 + ' 分钟'
  } else if (now >= start) headline = '预计 ' + Math.ceil((end - now) / 3600000) + ' 小时内重置'
  else {
    const unit = end - now < 3600000 ? { ms: 60000, label: '分钟' } : end - now <= 259200000 ? { ms: 3600000, label: '小时' } : { ms: 86400000, label: '天' }
    const low = Math.max(0, Math.floor((start - now) / unit.ms)), high = Math.max(1, Math.ceil((end - now) / unit.ms))
    headline = low ? '预计 ' + low + '–' + high + ' ' + unit.label + '后重置' : '预计 ' + high + ' ' + unit.label + '内重置'
  }
  return { headline, overdue: now >= end, range: formatTime(window.startAt) + '–' + formatTime(window.endAt) }
})
const elapsed = computed(() => {
  const at = props.summary?.lastResetAt ? Date.parse(props.summary.lastResetAt) : NaN
  if (!Number.isFinite(at)) return '暂无记录'
  const seconds = Math.max(0, (props.now - at) / 1000)
  for (const unit of [{ seconds: 31536000, label: '年' }, { seconds: 2592000, label: '个月' }, { seconds: 86400, label: '天' }, { seconds: 3600, label: '小时' }, { seconds: 60, label: '分钟' }])
    if (seconds >= unit.seconds) return Math.max(1, Math.round(seconds / unit.seconds)) + ' ' + unit.label + '前'
  return '刚刚'
})
</script>

<template>
  <section class="reset-overview" aria-label="Codex 重置概览" :aria-busy="loading && !summary">
    <article class="ikun-metric-card ikun-metric-card--accent reset-overview-card" :class="{ 'is-overdue': forecast?.overdue }">
      <div class="ikun-metric-heading">
        <h2>重置预告</h2><span class="ikun-metric-icon"><BellOutlined /></span>
      </div>
      <strong class="ikun-metric-number">{{ forecast?.headline ?? (summary ? '暂无新预告' : '—') }}</strong>
      <div v-if="forecast" class="reset-overview-meta">
        <span>{{ forecast.overdue ? '原预计范围' : '预计范围' }} {{ forecast.range }}</span>
        <AntButton v-if="source" type="link" size="small" :href="source" target="_blank" rel="noopener noreferrer">
          <template #icon><ExportOutlined /></template>原帖
        </AntButton>
      </div>
    </article>
    <article class="ikun-metric-card reset-overview-card">
      <div class="ikun-metric-heading">
        <h2>上次重置</h2><span class="ikun-metric-icon"><ClockCircleOutlined /></span>
      </div>
      <strong class="ikun-metric-number">{{ summary ? elapsed : '—' }}</strong>
      <div v-if="summary?.lastResetAt" class="reset-overview-meta">
        <time :datetime="summary.lastResetAt">{{ formatTime(summary.lastResetAt) }}</time>
      </div>
    </article>
    <dl class="reset-surface reset-overview-stats" aria-label="历史重置统计">
      <div v-for="metric in metrics" :key="metric.label">
        <dt>{{ metric.label }}</dt>
        <dd class="ikun-metric-number">{{ metric.value ?? '—' }}<span v-if="metric.value != null" class="ikun-metric-unit">{{ metric.unit }}</span></dd>
      </div>
    </dl>
  </section>
</template>
