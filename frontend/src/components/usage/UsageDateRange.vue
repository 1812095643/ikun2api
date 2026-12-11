<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CalendarOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCalendar from 'ant-design-vue/es/calendar'
import AntPopover from 'ant-design-vue/es/popover'
import AntTimePicker from 'ant-design-vue/es/time-picker'
import dayjs, { type Dayjs } from 'dayjs'
import 'dayjs/locale/zh-cn'
import { getDateRangePresets } from '@/utils/dateInput'
import { formatUsageRangeBound, usageRangeInstant, type UsageDateRangeValue } from '@/utils/usageDateRange'

const props = defineProps<{ startDate: string; endDate: string; dateOnly?: boolean }>()
const emit = defineEmits<{ change: [range: UsageDateRangeValue] }>()
const { t, locale } = useI18n()
const panelId = useId()
const open = ref(false)
const trigger = ref<HTMLElement>()
const calendar = ref<HTMLElement>()
const calendarDay = shallowRef(dayjs())
const firstDay = shallowRef<Dayjs | null>(null)
const draft = shallowRef<[Dayjs, Dayjs] | null>(null)
const invalidTime = ref<[boolean, boolean]>([false, false])
const presets = getDateRangePresets()
const visiblePresets = computed(() => presets.filter(preset => !props.dateOnly || preset.value !== 'last24Hours'))
const calendarLocale = computed(() => locale.value.startsWith('zh') ? 'zh-cn' : 'en')
const displayValue = computed(() => {
  if (!props.startDate || !props.endDate) return t('dates.selectDateRange')
  const format = props.dateOnly ? 'YYYY-MM-DD' : 'YYYY-MM-DD HH:mm'
  const start = formatUsageRangeBound(props.startDate, false, format)
  const end = formatUsageRangeBound(props.endDate, true, format)
  if (!start || !end) return t('dates.selectDateRange')
  if (props.dateOnly) return start === end ? start : `${start} → ${end}`
  return `${start} → ${start.slice(0, 10) === end.slice(0, 10) ? end.slice(11) : end}`
})
const draftStart = computed(() => firstDay.value ?? draft.value?.[0] ?? null)
const draftEnd = computed(() => firstDay.value ? null : draft.value?.[1] ?? null)

watch(calendar, (container) => {
  if (open.value) container?.querySelector<HTMLButtonElement>('[tabindex="0"].usage-range-day')?.focus({ preventScroll: true })
}, { flush: 'post' })

function changeOpen(value: boolean) {
  if (open.value === value) return
  if (value) {
    const start = usageRangeInstant(props.startDate)
    const end = usageRangeInstant(props.endDate, true)?.subtract(1, 'millisecond')
    draft.value = start && end ? [start.startOf('minute'), end.startOf('minute')] : null
    firstDay.value = null
    invalidTime.value = [false, false]
    calendarDay.value = (start ?? dayjs()).locale(calendarLocale.value)
  }
  open.value = value
}

function close() {
  changeOpen(false)
  nextTick(() => trigger.value?.querySelector('button')?.focus({ preventScroll: true }))
}

function order(start: Dayjs, end: Dayjs): [Dayjs, Dayjs] {
  return start.isAfter(end) ? [end, start] : [start, end]
}

function selectDay(value: Dayjs) {
  const day = value.startOf('day')
  calendarDay.value = day.locale(calendarLocale.value)
  if (!firstDay.value) {
    firstDay.value = day
    return
  }
  const [start, end] = order(firstDay.value, day)
  draft.value = [start, end.endOf('day').startOf('minute')]
  firstDay.value = null
  invalidTime.value = [false, false]
}

function dayClass(day: Dayjs) {
  const start = draftStart.value
  const end = draftEnd.value
  return {
    'is-endpoint': !!(start?.isSame(day, 'day') || end?.isSame(day, 'day')),
    'is-in-range': !!(start && end && day.isAfter(start, 'day') && day.isBefore(end, 'day')),
    'is-today': day.isSame(dayjs(), 'day'),
  }
}

function navigateDay(event: KeyboardEvent, day: Dayjs) {
  const offsets: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }
  const offset = offsets[event.key]
  if (offset == null) return
  event.preventDefault()
  calendarDay.value = day.add(offset, 'day')
  const date = calendarDay.value.format('YYYY-MM-DD')
  nextTick(() => calendar.value?.querySelector<HTMLButtonElement>(`[data-day="${date}"]`)?.focus({ preventScroll: true }))
}

function setTime(index: 0 | 1, hour: number, minute: number) {
  if (!draft.value) return
  const next: [Dayjs, Dayjs] = [...draft.value]
  next[index] = next[index].hour(hour).minute(minute).startOf('minute')
  draft.value = next
  invalidTime.value[index] = false
}

function selectTime(index: 0 | 1, value: unknown) {
  if (dayjs.isDayjs(value)) setTime(index, value.hour(), value.minute())
}

function inputTime(index: 0 | 1, event: Event) {
  if (!(event.target instanceof HTMLInputElement)) return
  const time = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(event.target.value.trim())
  if (time) setTime(index, Number(time[1]), Number(time[2]))
  else invalidTime.value[index] = true
}

function apply(range: [Dayjs, Dayjs], preset: string | null = null) {
  const [start, end] = order(...range)
  const wholeDays = start.format('HH:mm') === '00:00' && end.format('HH:mm') === '23:59'
  emit('change', {
    startDate: wholeDays ? start.format('YYYY-MM-DD') : start.toISOString(),
    // 时分选择包含整分钟，查询的结束边界排除下一分钟。
    endDate: wholeDays ? end.format('YYYY-MM-DD') : end.add(1, 'minute').toISOString(),
    preset,
  })
  close()
}

function selectPreset(preset: typeof presets[number]) {
  if (preset.value === 'last24Hours') {
    const nextMinute = dayjs().startOf('minute').add(1, 'minute')
    apply([nextMinute.subtract(24, 'hour'), nextMinute.subtract(1, 'minute')], preset.value)
    return
  }
  const range = preset.getRange()
  apply([dayjs(range.start).startOf('day'), dayjs(range.end).endOf('day').startOf('minute')], preset.value)
}

const getTimePopupContainer = (element: HTMLElement) => element.parentElement ?? element
</script>

<template>
  <AntPopover :open="open" trigger="click" placement="bottomRight" overlay-class-name="usage-date-popup"
    destroy-tooltip-on-hide @open-change="changeOpen">
    <template #content>
      <div :id="panelId" class="usage-range-panel" role="dialog" :aria-label="t('usage.timeRange')" @keydown.esc.stop="close">
        <div class="usage-range-choices">
          <div class="usage-range-presets">
            <AntButton v-for="preset in visiblePresets" :key="preset.value" type="text" size="small" @click="selectPreset(preset)">
              {{ t(preset.labelKey) }}
            </AntButton>
          </div>
          <div ref="calendar" class="usage-range-calendar">
            <AntCalendar v-model:value="calendarDay" mode="month" :fullscreen="false"
              @select="(date, info) => info.source === 'date' && selectDay(date)">
              <template #dateFullCellRender="{ current }">
                <button type="button" class="usage-range-day" :class="dayClass(current)"
                  :data-day="current.format('YYYY-MM-DD')" :aria-label="current.format('YYYY-MM-DD')"
                  :aria-pressed="dayClass(current)['is-endpoint']" :tabindex="current.isSame(calendarDay, 'day') ? 0 : -1"
                  @click.stop="selectDay(current)" @keydown="navigateDay($event, current)">
                  {{ current.date() }}
                </button>
              </template>
            </AntCalendar>
          </div>
        </div>
        <div v-if="!dateOnly" class="usage-range-times">
          <div v-for="index in ([0, 1] as const)" :key="index" class="usage-range-time" @input="inputTime(index, $event)">
            <label :for="`${panelId}-time-${index}`">
              {{ t(index === 0 ? 'dates.startTime' : 'dates.endTime') }}<time>{{ (index === 0 ? draftStart : draftEnd)?.format('MM-DD') }}</time>
            </label>
            <AntTimePicker :id="`${panelId}-time-${index}`" :value="(index === 0 ? draftStart : draftEnd) ?? undefined"
              :disabled="!draftEnd" :status="invalidTime[index] ? 'error' : undefined" :allow-clear="false"
              :show-now="false" :get-popup-container="getTimePopupContainer" format="HH:mm" popup-class-name="usage-time-popup"
              @select="selectTime(index, $event)" @change="selectTime(index, $event)" @open-change="!$event && (invalidTime[index] = false)" />
          </div>
        </div>
        <footer class="usage-range-actions">
          <span v-if="firstDay" role="status">{{ t('dates.selectSecondDate') }}</span>
          <AntButton size="small" @click="close">{{ t('common.cancel') }}</AntButton>
          <AntButton size="small" type="primary" :disabled="!draft || !!firstDay || invalidTime.some(Boolean)"
            @click="draft && apply(draft)">{{ t('dates.apply') }}</AntButton>
        </footer>
      </div>
    </template>
    <span ref="trigger" class="usage-range-trigger">
      <AntButton :aria-expanded="open" :aria-controls="open ? panelId : undefined" aria-haspopup="dialog" @keydown.esc.stop="close">
        <template #icon><CalendarOutlined aria-hidden="true" /></template>
        <span class="usage-range-label" :title="displayValue">{{ displayValue }}</span>
      </AntButton>
    </span>
  </AntPopover>
</template>

<style scoped>
:global(.usage-date-popup .ant-popover-inner) { padding: 0; }
:global(.usage-time-popup.ant-picker-dropdown .ant-picker-time-panel-column) { overflow-y: auto; overscroll-behavior: contain; }
:global(.usage-time-popup.ant-picker-dropdown .ant-picker-time-panel-column::after),
:global(.usage-time-popup.ant-picker-dropdown .ant-picker-footer) { display: none; }
:global(.usage-time-popup.ant-picker-dropdown .ant-picker-time-panel .ant-picker-content) { height: 168px; }
.usage-range-trigger { display: inline-flex; min-width: 0; max-width: 100%; }
.usage-range-trigger .ant-btn { max-width: 100%; font-variant-numeric: tabular-nums; }
.usage-range-label { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.usage-range-panel { width: min(416px, calc(100vw - 24px)); }
.usage-range-choices { display: grid; grid-template-columns: 92px minmax(0, 1fr); }
.usage-range-presets { display: flex; flex-direction: column; align-items: stretch; gap: 3px; padding: 8px; border-inline-end: 1px solid var(--ikun-line); }
.usage-range-presets .ant-btn { text-align: start; }
.usage-range-calendar { min-width: 0; padding: 0 6px; }
.usage-range-calendar :deep(.ant-picker-calendar-mode-switch) { display: none; }
.usage-range-calendar :deep(.ant-picker-calendar-header) { justify-content: flex-start; }
.usage-range-calendar :deep(.ant-picker-content td) { padding: 2px 0; }
.usage-range-day {
  display: grid;
  width: 100%;
  min-height: 27px;
  place-items: center;
  border: 0;
  background: transparent;
  color: inherit;
  font-variant-numeric: tabular-nums;
}
.usage-range-day:is(:hover, :focus-visible) { background: var(--ikun-nav-hover); }
.usage-range-day.is-in-range { background: color-mix(in srgb, var(--ikun-accent) 10%, var(--ikun-panel)); color: var(--ikun-text); }
.usage-range-day.is-today { box-shadow: inset 0 0 0 1px var(--ikun-accent); border-radius: 4px; }
.usage-range-day.is-endpoint { background: var(--ikun-accent); color: var(--ikun-panel); border-radius: 4px; }
.usage-range-day:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 1px; }
.usage-range-times { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px 12px; padding: 10px 12px; border-block-start: 1px solid var(--ikun-line); }
.usage-range-time { position: relative; display: grid; min-width: 0; gap: 4px; }
.usage-range-time > label { display: flex; justify-content: space-between; color: var(--ikun-muted); font-size: 12px; }
.usage-range-time :deep(.ant-picker) { width: 100%; }
.usage-range-actions { display: flex; align-items: center; justify-content: flex-end; gap: 6px; padding: 8px 12px; border-block-start: 1px solid var(--ikun-line); }
.usage-range-actions > span { margin-inline-end: auto; color: var(--ikun-muted); font-size: 12px; }
@media (max-width: 480px) {
  .usage-range-choices { grid-template-columns: minmax(0, 1fr); }
  .usage-range-presets { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 3px; border-inline-end: 0; border-block-end: 1px solid var(--ikun-line); }
  .usage-range-presets .ant-btn { min-width: 0; padding-inline: 2px; font-size: 11px; text-align: center; }
}
</style>
