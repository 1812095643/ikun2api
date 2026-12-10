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
