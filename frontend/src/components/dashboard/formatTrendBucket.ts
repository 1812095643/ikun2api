export function formatTrendBucket(value: string, timeOnly = false): string {
  const match = value.match(/^\d{4}-(\d{2})-(\d{2})(?:[T ](\d{2}:\d{2}))?/)
  if (!match) return value
  const day = `${match[1]}/${match[2]}`
  if (!match[3]) return day
  return timeOnly ? match[3] : `${day} ${match[3]}`
}
