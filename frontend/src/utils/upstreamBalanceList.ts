import type { BalanceReading, UpstreamBalance, UpstreamBalanceDisplay } from '@/api/upstreamBalances'

export function orderUpstreamBalances(items: UpstreamBalance[], display: UpstreamBalanceDisplay) {
  const positions = new Map(display.order.map((id, index) => [id, index]))
  const base = [...items].sort((a, b) => (positions.get(a.id) ?? Infinity) - (positions.get(b.id) ?? Infinity) || a.url.localeCompare(b.url))
  if (display.sort_by === 'manual') return base
  return base.sort((a, b) => {
    if (display.sort_by === 'name') return a.name.localeCompare(b.name, 'zh-CN')
    if (display.sort_by === 'recent') return (Date.parse(b.last_checked_at || '') || 0) - (Date.parse(a.last_checked_at || '') || 0)
    const av = a.snapshot.balance, bv = b.snapshot.balance
    const aMissing = av == null || !Number.isFinite(av), bMissing = bv == null || !Number.isFinite(bv)
    if (aMissing || bMissing) return Number(aMissing) - Number(bMissing)
    const unit = (a.snapshot.unit || '').localeCompare(b.snapshot.unit || '')
    return unit || (display.sort_by === 'balance_asc' ? av! - bv! : bv! - av!)
  })
}

// Replace only the reordered subset. Hidden rows and other pages retain their slots.
export function mergeUpstreamOrder(all: string[], reordered: string[]) {
  const known = new Set(all)
  const next = [...new Set(reordered)].filter(id => known.has(id))
  const included = new Set(next)
  let cursor = 0
  return all.map(id => included.has(id) ? next[cursor++] : id)
}

export function upstreamHasError(row: UpstreamBalance) {
  return !!row.last_checked_at && (row.snapshot.successful < row.snapshot.total || !!row.snapshot.error)
}

export function balanceIssue(row: UpstreamBalance) {
  if (upstreamHasError(row)) {
    if (row.snapshot.successful) return row.snapshot.error ? '检查来源' : '部分异常'
    const reason = row.snapshot.readings?.find(r => r.error)?.error || row.snapshot.error || ''
    if (/鉴权|凭据|令牌|失效|权限/.test(reason)) return '鉴权异常'
    if (/超时/.test(reason)) return '查询超时'
    return '查询异常'
  }
  if (row.alert.error) return row.alert.error.includes('邮件') ? '邮件异常' : '监控异常'
  if (row.snapshot.comparison === 'different' && !row.config.preferred_account_id) {
    const wallets = groupBalanceReadings(row)
    if (wallets.some(w => w.conflict || !w.owner)) return '读数不同'
  }
  return ''
}

export function balanceThreshold(row: UpstreamBalance) {
  return row.config.thresholds?.[row.snapshot.unit] ?? row.config.threshold
}

export function walletLabel(row: UpstreamBalance, reading: BalanceReading) {
  if (reading.scope !== 'wallet' || reading.error) return ''
  if (reading.wallet_user_id) return `上游用户 #${reading.wallet_user_id}`
  return reading.account_ids.map(id => row.config.wallet_labels?.[id]).find(Boolean) || ''
}

export function groupBalanceReadings(row: UpstreamBalance) {
  const groups = new Map<string, BalanceReading & { index: number; owner: string; conflict: boolean }>()
  for (const [index, reading] of (row.snapshot.readings || []).entries()) {
    const owner = walletLabel(row, reading)
    // 仅归并同站、同口径、同币种、同身份的钱包。金额相同不能作为身份依据。
    const key = owner ? JSON.stringify([reading.kind, reading.unit, !!reading.wallet_user_id, owner]) : String(index)
    const existing = groups.get(key)
    if (existing && existing.unlimited === reading.unlimited && Math.abs((existing.balance ?? 0) - (reading.balance ?? 0)) <= 0.010000001) {
      existing.account_ids.push(...reading.account_ids)
      existing.account_names.push(...reading.account_names)
      if (reading.balance != null && existing.balance != null) existing.balance = Math.min(existing.balance, reading.balance)
      continue
    }
    if (existing) existing.conflict = true
    groups.set(existing ? `${key}:${index}` : key, {
      ...reading, account_ids: [...reading.account_ids], account_names: [...reading.account_names], index, owner, conflict: !!existing,
    })
  }
  return [...groups.values()]
}
