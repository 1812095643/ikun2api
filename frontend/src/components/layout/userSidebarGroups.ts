export interface UserMenuGroup {
  id: string
  label?: string
  items: string[]
}

export const defaultUserMenuGroups: readonly UserMenuGroup[] = [
  { id: 'workspace', items: ['/dashboard', '/keys', '/usage', '/teams', '/pool'] },
  { id: 'tools', items: ['/model-square', '/image-studio', '/batch-image', '/available-channels', '/monitor', '/reset-monitor', '/settings/mcp'] },
  { id: 'billing', items: ['/subscriptions', '/purchase', '/orders', '/redeem', '/affiliate'] },
  { id: 'account', items: ['/profile', '/announcements', '/tickets', '/news', '/checkin', '/lottery'] },
]

export function userMenuPath(path: string) {
  return path.split(/[?#]/, 1)[0].replace(/\/+$/, '')
}

// 保存的是已选菜单的次序；升级后新出现的菜单回到各自默认分组，不会丢入口。
export function resolveUserMenuLayout(paths: readonly string[], layout: readonly UserMenuGroup[] = []): UserMenuGroup[] {
  const available = new Set(paths.map(userMenuPath))
  const assigned = new Set<string>()
  const groups = new Map<string, UserMenuGroup>()
  for (const group of [...layout, ...defaultUserMenuGroups]) {
    if (groups.has(group.id)) continue
    groups.set(group.id, {
      id: group.id,
      ...(group.label?.trim() ? { label: group.label.trim() } : {}),
      items: group.items.filter(path => {
        if (!available.has(path) || assigned.has(path)) return false
        assigned.add(path)
        return true
      }),
    })
  }
  for (const path of available) {
    if (assigned.has(path)) continue
    const id = defaultUserMenuGroups.find(group => group.items.includes(path))?.id ?? 'account'
    groups.get(id)?.items.push(path)
  }
  return [...groups.values()]
}

export function buildSidebarGroups<T extends { path: string }>(items: readonly T[], layout: readonly UserMenuGroup[] = []) {
  const index = new Map(items.map(item => [userMenuPath(item.path), item]))
  return resolveUserMenuLayout(items.map(item => item.path), layout)
    .filter(group => group.items.length > 0)
    .map(group => ({ ...group, items: group.items.flatMap(path => index.has(path) ? [index.get(path)!] : []) }))
}
