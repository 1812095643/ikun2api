<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { CalendarOutlined } from '@ant-design/icons-vue'
import { safeExternalURL, type ResetEvent } from '@/api/workspace'

const props = defineProps<{ events: ResetEvent[]; updatedAt: string | number | null; now: number }>()
const selected = shallowRef('')
const dateFormatter = new Intl.DateTimeFormat('sv-SE', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
})
const timeFormatter = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
})
const weekdays = ['日', '一', '二', '三', '四', '五', '六']
const legend = [{ kind: 'scheduled', label: '常规重置' }, { kind: 'credit', label: '赠送额度' }, { kind: 'multiple', label: '同日多种' }]

function dateKey(value: number | string | null) {
  if (value == null) return ''
  const time = typeof value === 'number' ? value : Date.parse(value)
  return Number.isFinite(time) ? dateFormatter.format(time) : ''
}

const today = computed(() => dateKey(props.now))
const updated = computed(() => dateKey(props.updatedAt))
const eventsByDate = computed(() => {
  const result = new Map<string, ResetEvent[]>()
  for (const event of props.events) {
    const key = dateKey(event.resetAt)
    if (!key) continue
    const items = result.get(key) ?? []
    items.push(event)
    result.set(key, items)
  }
  return result
})
const days = computed(() => {
  const end = Date.parse(`${today.value}T12:00:00Z`)
  const dates = Array.from({ length: 120 }, (_, index) => {
    const date = new Date(end - (119 - index) * 86400000)
    const key = date.toISOString().slice(0, 10)
    const events = eventsByDate.value.get(key) ?? []
    const kinds = new Set(events.map(event => event.resetType))
    const known = events.length > 0 || key <= updated.value
    const kind = kinds.size > 1 ? 'multiple' : kinds.has(10) ? 'scheduled' : kinds.has(20) ? 'credit' : 'empty'
    const label = events.map(event => event.label).join(' / ') || (known ? '无已收录记录' : '尚未同步')
    return { key, events, kind: known ? kind : 'unsynced', label }
  })
  const padding = new Date(end - 119 * 86400000).getUTCDay()
  const result = [...Array<null>(padding).fill(null), ...dates]
  while (result.length % 7) result.push(null)
  return result
})
const selectedDay = computed(() => days.value.find(day => day?.key === selected.value))
const firstDay = computed(() => days.value.find(Boolean)?.key)
const focusDay = shallowRef('')
const tabStop = computed(() => days.value.some(day => day?.key === focusDay.value) ? focusDay.value : today.value)

function moveFocus(event: KeyboardEvent, index: number) {
  const steps: Record<string, number> = { ArrowLeft: -7, ArrowRight: 7, ArrowUp: -1, ArrowDown: 1 }
  const step = steps[event.key]
  if (step === undefined) return
  event.preventDefault()
  const next = days.value[index + step]
  if (!next) return
  const grid = (event.currentTarget as HTMLElement).parentElement
  grid?.querySelector<HTMLButtonElement>(`[data-day-index="${index + step}"]`)?.focus()
}

function time(value: string) {
  const parsed = Date.parse(value)
  return Number.isFinite(parsed) ? timeFormatter.format(parsed) : '—'
}
</script>

<template>
  <section class="reset-surface reset-calendar" aria-labelledby="reset-calendar-title">
    <header class="reset-panel-heading">
      <h2 id="reset-calendar-title"><CalendarOutlined />重置日历</h2>
      <span class="reset-muted">近 120 天</span>
    </header>
    <div class="reset-calendar-body">
      <div class="reset-calendar-main">
        <div class="reset-calendar-axis" aria-hidden="true">
          <span v-for="day in weekdays" :key="day">{{ day }}</span>
        </div>
        <div class="reset-heatmap" role="group" aria-label="重置日历，按方向键切换日期"
          :style="{ '--reset-calendar-columns': days.length / 7 }">
          <template v-for="(day, index) in days" :key="day?.key ?? index">
            <span v-if="!day" aria-hidden="true" />
            <button v-else type="button" class="reset-calendar-cell" :data-kind="day.kind" :data-day-index="index"
              :aria-label="`${day.key}，${day.label}`" :title="`${day.key} · ${day.label}`"
              :aria-current="day.key === today ? 'date' : undefined" :aria-pressed="selected === day.key"
              :tabindex="day.key === tabStop ? 0 : -1"
              @focus="focusDay = day.key" @keydown="moveFocus($event, index)"
              @click="selected = selected === day.key ? '' : day.key" />
          </template>
        </div>
      </div>
      <div class="reset-calendar-dates" aria-hidden="true"><time>{{ firstDay }}</time><time>{{ today }}</time></div>
      <div class="reset-calendar-legend">
        <span v-for="item in legend" :key="item.kind"><i :data-kind="item.kind" aria-hidden="true" />{{ item.label }}</span>
        <span v-if="updated < today"><i data-kind="unsynced" aria-hidden="true" />未同步</span>
      </div>
      <div v-if="selectedDay" class="reset-calendar-selection" aria-live="polite">
        <strong>{{ selectedDay.key }}</strong>
        <ul v-if="selectedDay.events.length">
          <li v-for="event in selectedDay.events" :key="event.id">
            <time :datetime="event.resetAt">{{ time(event.resetAt) }}</time>
            <a v-if="safeExternalURL(event.sourceUrl)" :href="safeExternalURL(event.sourceUrl)"
              target="_blank" rel="noopener noreferrer">{{ event.label }}</a>
            <span v-else>{{ event.label }}</span>
          </li>
        </ul>
        <p v-else>{{ selectedDay.label }}</p>
      </div>
    </div>
  </section>
</template>
