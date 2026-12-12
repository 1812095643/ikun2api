export function normalizeUsageServiceTier(serviceTier?: string | null): string | null {
  const value = serviceTier?.trim().toLowerCase()
  if (!value) return null
  if (value === 'fast') return 'priority'
  if (value === 'default' || value === 'standard') return 'standard'
  if (value === 'priority' || value === 'flex' || value === 'ultrafast') return value
  return value
}

export function getUsageServiceTierBadge(row: { service_tier?: string | null; service_tier_multiplier?: number | null }) {
  const tier = normalizeUsageServiceTier(row.service_tier)
  if (tier !== 'priority' && tier !== 'ultrafast') return null
  const name = tier === 'ultrafast' ? 'Ultrafast' : 'Fast'
  // 历史记录没有倍率快照时只显示档位。
  const multiplier = row.service_tier_multiplier
  const label = multiplier != null && Number.isFinite(multiplier) && multiplier > 0
    ? `${name} ×${multiplier}`
    : name
  return { tier, label }
}

export function formatUsageServiceTier(serviceTier?: string | null): string {
  const normalized = normalizeUsageServiceTier(serviceTier)
  if (!normalized) return 'standard'
  return normalized
}

export function getUsageServiceTierLabel(
  serviceTier: string | null | undefined,
  translate: (key: string) => string,
): string {
  const tier = formatUsageServiceTier(serviceTier)
  if (tier === 'priority') return translate('usage.serviceTierPriority')
  if (tier === 'ultrafast') return translate('usage.serviceTierUltrafast')
  if (tier === 'flex') return translate('usage.serviceTierFlex')
  if (tier === 'standard') return translate('usage.serviceTierStandard')
  return tier
}
