import dayjs, { type Dayjs } from 'dayjs'
import utc from 'dayjs/plugin/utc'
import timezone from 'dayjs/plugin/timezone'
import { shiftCalendarDate } from './dateInput'

dayjs.extend(utc)
dayjs.extend(timezone)

export interface UsageDateRangeValue {
  startDate: string
  endDate: string
  preset: string | null
}

// 列表、重置和快捷选项共用同一个精确到分钟的左闭右开区间。
export function last24Hours() {
  const end = dayjs().startOf('minute').add(1, 'minute')
  return { start: end.subtract(24, 'hour'), end }
}

// 账号今日统计按站点时区结算；两个午夜分别换算，不能假设夏令时切换日总是 24 小时。
export function getUsageCalendarDayBounds(timeZone?: string) {
  const now = dayjs()
  if (timeZone) {
    try {
      const day = now.tz(timeZone).format('YYYY-MM-DD')
      return {
        start: dayjs.tz(day, timeZone).toISOString(),
        end: dayjs.tz(shiftCalendarDate(day, 1), timeZone).toISOString(),
      }
    } catch {
      // 无法识别站点时区时沿用浏览器时区。
    }
  }
  return { start: now.startOf('day').toISOString(), end: now.add(1, 'day').startOf('day').toISOString() }
}

export const isUsageCalendarDate = (value: string) => /^\d{4}-\d{2}-\d{2}$/.test(value)

export function usageRangeInstant(value: string | undefined, end = false): Dayjs | null {
  if (!value) return null
  const date = dayjs(value)
  if (!date.isValid()) return null
  if (isUsageCalendarDate(value)) return end ? date.add(1, 'day').startOf('day') : date.startOf('day')
  return date
}

export function formatUsageRangeBound(value: string | undefined, end = false, format = 'YYYY-MM-DD HH:mm'): string {
  const instant = usageRangeInstant(value, end)
  return (end ? instant?.subtract(1, 'millisecond') : instant)?.format(format) ?? ''
}

export function usageRangeFilename(start: string | undefined, end: string | undefined) {
  const format = (value: string | undefined, isEnd: boolean) =>
    value && isUsageCalendarDate(value) ? value : formatUsageRangeBound(value, isEnd, 'YYYY-MM-DD_HH-mm')
  return `${format(start, false)}_to_${format(end, true)}`
}

export function getUsageRangeGranularity(start: string, end: string): 'day' | 'hour' {
  const calendarDates = isUsageCalendarDate(start) && isUsageCalendarDate(end)
  const from = usageRangeInstant(start)
  const to = usageRangeInstant(end, !calendarDates)
  return from && to && to.valueOf() - from.valueOf() <= 24 * 60 * 60 * 1000 ? 'hour' : 'day'
}
