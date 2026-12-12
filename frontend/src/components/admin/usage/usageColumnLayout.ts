import type { Column } from '@/components/common/types'
import type { AdminUsageLog } from '@/types'
import { isImageUsage } from '@/utils/billingMode'
import { getUsageCacheHitRate } from '@/utils/formatters'
import { formatImageBillingSize } from '@/utils/imageUsage'
import { getAccountBilledCost } from '@/utils/usagePricing'
import { getUsageServiceTierBadge } from '@/utils/usageServiceTier'

type ColumnSize = readonly [minimum: number, preferred: number]

const COLUMN_SIZES: Record<string, ColumnSize> = {
  user: [128, 168],
  username: [86, 108],
  api_key: [92, 116],
  account: [94, 120],
  model: [108, 144],
  reasoning_effort: [68, 82],
  endpoint: [78, 104],
  group: [68, 88],
  stream: [60, 72],
  billing_mode: [66, 82],
  tokens: [132, 144],
  cost: [114, 122],
  latency: [102, 108],
  created_at: [94, 112],
  ip_address: [84, 100],
  request_id: [108, 144],
  upstream_request_id: [108, 144],
  user_agent: [110, 164],
}
const UPSTREAM_ENDPOINT_SIZE: ColumnSize = [110, 144]
const DEFAULT_SIZE: ColumnSize = [84, 112]

type ProtectedColumn = 'tokens' | 'cost' | 'ip_address'
type MinimumWidths = Partial<Record<ProtectedColumn, number>>
type TextStyle = 'tokens' | 'cost' | 'meta' | 'small' | 'badge' | 'ip'
type MeasureText = (text: string, style: TextStyle) => number
const FONT_SIZES: Record<TextStyle, number> = { tokens: 13, cost: 14, meta: 12, small: 11, badge: 10, ip: 12 }
const FONT_WEIGHTS: Record<TextStyle, number> = { tokens: 500, cost: 500, meta: 400, small: 400, badge: 600, ip: 400 }
const CELL_INSET = 22

function fallbackMeasure(text: string, style: TextStyle): number {
  const size = FONT_SIZES[style]
  return Array.from(text).reduce((width, character) => width + (character.charCodeAt(0) < 128 ? size * 0.72 : size), 0)
}

export function createUsageTextMeasurer(viewport: HTMLElement): MeasureText | undefined {
  if (typeof CanvasRenderingContext2D === 'undefined') return
  const context = document.createElement('canvas').getContext('2d')
  if (!context) return
  const family = getComputedStyle(viewport).fontFamily || 'sans-serif'
  const fonts = Object.fromEntries(Object.entries(FONT_SIZES).map(([name, size]) => {
    const style = name as TextStyle
    return [style, `${FONT_WEIGHTS[style]} ${size}px ${style === 'ip' ? 'ui-monospace, Consolas, monospace' : family}`]
  })) as Record<TextStyle, string>
  return (text, style) => {
    context.font = fonts[style]
    return context.measureText(text).width
  }
}

export function usageCostText(value?: number | null): string {
  return `$${(value ?? 0).toFixed(6)}`
}

export function usageIpParts(ip: string): string[] {
  if (ip.length <= 20) return [ip]
  const middle = Math.ceil(ip.length / 2)
  // 尽量在 IPv6 分组边界拆分，两个片段拼起来仍是完整地址。
  let cut = 0
  for (const separator of ip.matchAll(/:+/g)) {
    const end = (separator.index ?? 0) + separator[0].length
    if (end >= ip.length) continue
    if (!cut || Math.abs(end - middle) < Math.abs(cut - middle)) cut = end
  }
  cut = cut || middle
  return [ip.slice(0, cut), ip.slice(cut)]
}

export function measureUsageValueColumns(rows: readonly AdminUsageLog[], options: {
  columns: readonly Column[]
  showAccountBilling: boolean
  t: (key: string) => string
  measure?: MeasureText
  ipRegionLabel: (ip: string) => string | undefined
}): MinimumWidths {
  const visible = new Set(options.columns.map(column => column.key))
  const { t } = options
  const ruler = options.measure ?? fallbackMeasure
  const memo = new Map<string, number>()
  const measure: MeasureText = (text, style) => {
    const key = `${style}:${text}`
    let value = memo.get(key)
    if (value === undefined) {
      value = ruler(text, style)
      memo.set(key, value)
    }
    return value
  }
  const widths: MinimumWidths = {}
  function reserve(column: ProtectedColumn, width: number) {
    widths[column] = Math.max(widths[column] ?? 0, Math.ceil(width) + CELL_INSET)
  }
  for (const row of rows) {
    if (visible.has('tokens')) {
      const token = (value?: number) => measure((value ?? 0).toLocaleString(), 'tokens')
      if (isImageUsage(row)) {
        reserve('tokens', 28 + measure(`${row.image_count}${t('usage.imageUnit')}`, 'cost')
          + measure(`(${formatImageBillingSize(row, t)})`, 'cost'))
      } else {
        // 输入和输出各带一个图标，末尾还要给详情按钮留位。
        const inputOutput = token(row.input_tokens) + token(row.output_tokens) + 60
        const read = row.cache_read_tokens > 0 ? token(row.cache_read_tokens) + 17 : 0
        const write = row.cache_creation_tokens > 0 ? token(row.cache_creation_tokens) + 17 : 0
        const ttl = write ? [
          row.cache_creation_30m_tokens ? measure('30m', 'badge') : 0,
          row.cache_creation_12h_tokens ? measure('12h', 'badge') : 0,
          row.cache_creation_1h_tokens > 0 ? measure('1h', 'badge') + 8 : 0,
          row.cache_ttl_overridden ? measure('R', 'badge') + 8 : 0,
        ].filter(Boolean) : []
        const rate = getUsageCacheHitRate(row)
        const rateText = rate == null ? '—' : `${rate.toFixed(1)}%`
        const cache = read + write + (read && write ? 5 : 0) + ttl.reduce((total, size) => total + size + 4, 0)
        const cacheRate = measure(t('usage.cacheHitRate'), 'meta') + measure(rateText, 'meta') + 6
        reserve('tokens', Math.max(inputOutput, cache, cacheRate))
      }
    }
    if (visible.has('cost')) {
      const longContext = row.long_context_billing_applied ? measure('x2', 'badge') + 12 : 0
      const actual = measure(usageCostText(row.actual_cost), 'cost') + 20 + longContext
      const account = options.showAccountBilling && row.account_rate_multiplier != null
        ? measure(`A ${usageCostText(getAccountBilledCost(row))}`, 'small')
        : 0
      const badge = getUsageServiceTierBadge(row)
      const tier = badge ? measure(badge.label, 'badge') + (badge.tier === 'ultrafast' ? 20 : 8) : 0
      reserve('cost', Math.max(actual, account, tier))
    }
    if (visible.has('ip_address') && row.ip_address) {
      const parts = usageIpParts(row.ip_address)
      const label = options.ipRegionLabel(row.ip_address)
      const region = label ? measure(label, 'meta') + 16 : 0
      reserve('ip_address', Math.max(region, ...parts.map(part => measure(part, 'ip'))))
    }
  }
  return widths
}

export function fitUsageColumns(
  columns: readonly Column[], availableWidth: number, showUpstreamEndpoint: boolean, minimumWidths: MinimumWidths = {},
) {
  const viewportWidth = Number.isFinite(availableWidth) && availableWidth > 0 ? Math.floor(availableWidth) : 0
  if (!columns.length) return { columns: [], width: viewportWidth, overflowing: false }

  const sizes = columns.map(({ key }): ColumnSize => {
    const [baseline, preferred] = key === 'endpoint' && showUpstreamEndpoint
      ? UPSTREAM_ENDPOINT_SIZE
      : COLUMN_SIZES[key] ?? DEFAULT_SIZE
    const required = minimumWidths[key as ProtectedColumn] ?? 0
    return [Math.max(baseline, required), Math.max(preferred, required)]
  })
  const minimum = sizes.reduce((total, [size]) => total + size, 0)
  const preferred = sizes.reduce((total, [, size]) => total + size, 0)
  const width = Math.max(minimum, viewportWidth || preferred)
  const overflowing = viewportWidth > 0 && width > viewportWidth

  // 有余量时均分；逼近下限时，按各列能让出的空间压缩，优先让长文本换行。
  const extraPerColumn = Math.max(0, width - preferred) / columns.length
  const flexibility = preferred - minimum
  const shrinkRatio = flexibility > 0 ? Math.max(0, preferred - width) / flexibility : 0
  let offset = 0
  return {
    width,
    overflowing,
    columns: columns.map((column, index) => {
      const [min, base] = sizes[index]
      const start = Math.round(offset)
      offset += base + extraPerColumn - (base - min) * shrinkRatio
      return { ...column, width: Math.round(offset) - start }
    }),
  }
}
