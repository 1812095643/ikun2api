export interface UserMenuGroup {
  id: string
  label?: string
  items: string[]
}

interface DefaultUserMenuGroup extends UserMenuGroup {
  labelKey?: string
}

export const FIXED_USER_MENU = {
  dashboard: '/dashboard',
  modelSquare: '/model-square',
} as const

export function isFixedUserMenuPath(path: string) {
  return path === FIXED_USER_MENU.dashboard || path === FIXED_USER_MENU.modelSquare
}

export const defaultUserMenuGroups: readonly DefaultUserMenuGroup[] = [
  { id: 'workspace', items: ['/keys', '/usage', '/teams', '/settings/mcp'] },
  { id: 'tools', labelKey: 'onlineTools', items: ['/chat', '/image-studio', '/batch-image', '/news'] },
  { id: 'status', items: ['/available-channels', '/monitor', '/pool', '/reset-monitor'] },
  { id: 'account', labelKey: 'accountServices', items: ['/purchase', '/orders', '/tickets', '/affiliate', '/lottery', '/profile'] },
]

export const legacyUserMenuGroups: readonly DefaultUserMenuGroup[] = [
  { id: 'workspace', items: ['/dashboard', '/keys', '/usage', '/teams', '/pool'] },
  { id: 'tools', items: ['/chat', '/model-square', '/image-studio', '/batch-image', '/available-channels', '/monitor', '/reset-monitor', '/settings/mcp'] },
  { id: 'billing', items: ['/purchase', '/orders', '/affiliate'] },
  { id: 'account', items: ['/tickets', '/news', '/lottery', '/profile'] },
]

// 带旧版计费目录的已保存布局沿用原分组，恢复默认时才应用新的四组布局。
export function userMenuDefaults(layout: readonly UserMenuGroup[] = []) {
  return layout.some(group => group.id === 'billing') && !layout.some(group => group.id === 'status')
    ? legacyUserMenuGroups
    : defaultUserMenuGroups
}

export function userMenuGroupLabelKey(id: string, defaults: readonly DefaultUserMenuGroup[]) {
  const group = defaults.find(item => item.id === id) ?? defaultUserMenuGroups.find(item => item.id === id)
  return group ? `nav.userGroups.${group.labelKey ?? id}` : undefined
}

export function userMenuPath(path: string) {
  return path.split(/[?#]/, 1)[0].replace(/\/+$/, '')
}

// 保存的是已选菜单的次序；升级后新出现的菜单回到各自默认分组，不会丢入口。
export function resolveUserMenuLayout(
  paths: readonly string[],
  layout: readonly UserMenuGroup[] = [],
  defaults = userMenuDefaults(layout),
): UserMenuGroup[] {
  const available = new Set(paths.map(userMenuPath))
  const assigned = new Set<string>()
  const groups = new Map<string, UserMenuGroup>()
  for (const group of [...layout, ...defaults]) {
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
    const id = defaults.find(group => group.items.includes(path))?.id ?? 'account'
    const target = groups.get(id)?.items
    if (path === '/chat') target?.unshift(path)
    else target?.push(path)
  }
  return [...groups.values()]
}

export function buildSidebarGroups<T extends { path: string }>(
  items: readonly T[],
  layout: readonly UserMenuGroup[] = [],
  defaults = userMenuDefaults(layout),
) {
  const index = new Map(items.map(item => [userMenuPath(item.path), item]))
  return resolveUserMenuLayout(items.map(item => item.path), layout, defaults)
    .filter(group => group.items.length > 0)
    .map(group => ({ ...group, items: group.items.flatMap(path => index.has(path) ? [index.get(path)!] : []) }))
}
