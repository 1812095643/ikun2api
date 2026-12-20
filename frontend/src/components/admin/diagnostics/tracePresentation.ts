export function formatTraceDuration(value?: number | null) {
  if (value == null) return '—'
  return value >= 1000 ? (value / 1000).toFixed(2) + ' s' : Math.round(value) + ' ms'
}
