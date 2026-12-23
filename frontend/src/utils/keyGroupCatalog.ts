import type { Group, GroupPlatform } from '@/types'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import { listPlatformIds } from '@/constants/platformCatalog'

export interface KeyGroupEntry {
  group: Group
  vendor: GroupPlatform
  vendorName: string
  personalRate: number | null
  rate: number
  models: string[]
}

function vendorOf(platform: GroupPlatform): GroupPlatform {
  return platform === 'openai_bps' ? 'openai' : platform
}

// 只有当前用户可绑定的分组能进入列表。广场只按 ID 补充模型名称和专属倍率。
export function keyGroupCatalog(
  groups: Group[], offers: Map<number, ModelPlazaGroup>, rates: Record<number, number>,
  vendorName: (platform: GroupPlatform) => string,
) {
  const vendors = [...listPlatformIds(), 'composite']
  const rank = (vendor: GroupPlatform) => {
    const index = vendors.indexOf(vendor)
    return index < 0 ? vendors.length : index
  }
  return groups.map((group): KeyGroupEntry => {
    const vendor = vendorOf(group.platform)
    const offer = offers.get(group.id)
    const personalRate = rates[group.id] ?? offer?.user_rate_multiplier ?? null
    const rate = personalRate ?? group.rate_multiplier
    const models = [...new Set(offer?.models.map(model => model.name))]
    return {
      group, vendor, vendorName: vendorName(vendor), rate, personalRate, models,
    }
  }).sort((a, b) => rank(a.vendor) - rank(b.vendor) ||
    a.rate - b.rate || a.group.name.localeCompare(b.group.name) || a.group.id - b.group.id)
}
