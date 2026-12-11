/**
 * 格式化为 date 控件值（YYYY-MM-DD），默认使用浏览器时区。
 */
export function formatDateLocalInput(date: Date, timeZone?: string): string {
  if (isNaN(date.getTime())) return ''
  if (timeZone) {
    try {
      const parts = new Intl.DateTimeFormat('en-US', {
        timeZone, year: 'numeric', month: '2-digit', day: '2-digit',
      }).formatToParts(date)
      const values = Object.fromEntries(parts.map(part => [part.type, part.value]))
      return values.year + '-' + values.month + '-' + values.day
    } catch {
      // 站点时区无法识别时回退到浏览器时区。
    }
  }
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

export function shiftCalendarDate(value: string, days: number): string {
  const date = new Date(value + 'T00:00:00Z')
  date.setUTCDate(date.getUTCDate() + days)
  return date.toISOString().slice(0, 10)
}

export function getDateRangePresets(timeZone?: string) {
  const inZone = (date: Date) => formatDateLocalInput(date, timeZone)
  const today = () => inZone(new Date())
  const since = (days: number) => {
    const end = today()
    return { start: shiftCalendarDate(end, 1 - days), end }
  }

  return [
    {
      value: 'today', labelKey: 'dates.today', getRange: () => since(1),
    },
    {
      value: 'yesterday', labelKey: 'dates.yesterday',
      getRange: () => {
        const end = shiftCalendarDate(today(), -1)
        return { start: end, end }
      },
    },
    {
      value: 'last24Hours', labelKey: 'dates.last24Hours',
      getRange: () => {
        const end = new Date()
        return { start: inZone(new Date(end.getTime() - 24 * 60 * 60 * 1000)), end: inZone(end) }
      },
    },
    { value: '7days', labelKey: 'dates.last7Days', getRange: () => since(7) },
    { value: '14days', labelKey: 'dates.last14Days', getRange: () => since(14) },
    { value: '30days', labelKey: 'dates.last30Days', getRange: () => since(30) },
    {
      value: 'thisMonth', labelKey: 'dates.thisMonth',
      getRange: () => {
        const end = today()
        return { start: end.slice(0, 7) + '-01', end }
      },
    },
    {
      value: 'lastMonth', labelKey: 'dates.lastMonth',
      getRange: () => {
        const end = shiftCalendarDate(today().slice(0, 7) + '-01', -1)
        return { start: end.slice(0, 7) + '-01', end }
      },
    },
  ]
}
