<script setup lang="ts">
import { nativeMenuIDs, imageStudioUrl } from '@/router/workspace'
import { filterVisibleMenus } from '@/config/menuPages'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useMenuLabels } from '@/composables/useMenuLabels'
import { applyMenuLabels, resolveMenuLabel } from '@/config/menuPages'
import { computed, h, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch, type Component } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { LayoutSider } from 'ant-design-vue/es/layout'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntMenu, { type ItemType } from 'ant-design-vue/es/menu'
import type { MenuInfo } from 'ant-design-vue/es/menu/src/interface'
import {
  AccountBookOutlined,
  ApartmentOutlined,
  ApiOutlined,
  AppstoreOutlined,
  AreaChartOutlined,
  AuditOutlined,
  BankOutlined,
  BarcodeOutlined,
  BellOutlined,
  BookOutlined,
  BranchesOutlined,
  CalendarOutlined,
  CheckSquareOutlined,
  ClockCircleOutlined,
  CloudServerOutlined,
  CodeSandboxOutlined,
  ContactsOutlined,
  CreditCardOutlined,
  CustomerServiceOutlined,
  DashboardOutlined,
  DatabaseOutlined,
  DeploymentUnitOutlined,
  DesktopOutlined,
  DownOutlined,
  FileImageOutlined,
  FileOutlined,
  FileSearchOutlined,
  FileTextOutlined,
  FilterOutlined,
  FolderOpenOutlined,
  GiftOutlined,
  MessageOutlined,
  HistoryOutlined,
  IdcardOutlined,
  KeyOutlined,
  LineChartOutlined,
  LinkOutlined,
  LockOutlined,
  OrderedListOutlined,
  PercentageOutlined,
  PictureOutlined,
  ProfileOutlined,
  ReadOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  ShareAltOutlined,
  ShopOutlined,
  SwapOutlined,
  TagOutlined,
  TagsOutlined,
  TeamOutlined,
  ToolOutlined,
  UserAddOutlined,
  UserOutlined,
  WalletOutlined,
} from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import { useAdminSettingsStore, useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import Icon from '@/components/icons/Icon.vue'
import TutorialLink from '@/components/common/TutorialLink.vue'
import VersionBadge from '@/components/common/VersionBadge.vue'
import { sanitizeSvg } from '@/utils/sanitize'
import { FeatureFlags, makeSidebarFlag } from '@/utils/featureFlags'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import { useSidebarNotices } from '@/composables/useSidebarNotices'
import SidebarBadge from './SidebarBadge.vue'
import { buildSidebarGroups, FIXED_USER_MENU, isFixedUserMenuPath, legacyUserMenuGroups, userMenuDefaults, userMenuGroupLabelKey } from './userSidebarGroups'
import { DEFAULT_SITE_NAME } from '@/utils/branding'
import { sanitizeUrl } from '@/utils/url'
import { prefetchRoutePaths, cancelMenuPrefetch } from '@/composables/useRoutePrefetch'
import type { NavigationBadge } from '@/api/navigation'

type SidebarSection = 'admin' | 'personal'

interface NavItem {
  path: string
  label: string
  icon: unknown
  iconSvg?: string
  badge?: NavigationBadge
  external?: boolean
  hideInSimpleMode?: boolean
  children?: NavItem[]
  /**
   * When true, the parent item only toggles the expand/collapse state and
   * does NOT navigate to its `path`. The `path` is purely a stable key.
   */
  expandOnly?: boolean
  /**
   * 可选的功能开关 getter。返回 false 时菜单项被隐藏；返回 undefined/true 时显示。
   * 宽容策略（undefined → 显示）避免 public settings 未加载完成时菜单闪烁消失。
   * Getter 里访问的 reactive 来源（store / composable）会被 computed 自动追踪，
   * 开关切换时菜单自动更新。
   */
  featureFlag?: () => boolean | undefined
}

// 分组后仍按原有功能开关和简易模式规则过滤每个入口。
function filterAvailableNavItems(items: NavItem[], simpleMode: boolean): NavItem[] {
  const out: NavItem[] = []
  for (const item of items) {
    if ((simpleMode && item.hideInSimpleMode) || item.featureFlag?.() === false) continue
    if (item.children) {
      out.push({ ...item, children: filterAvailableNavItems(item.children, simpleMode) })
    } else {
      out.push(item)
    }
  }
  return out
}

const props = defineProps<{ desktop: boolean; mobileNavId: string }>()
const emit = defineEmits<{ groupChange: [label: string] }>()

const { t } = useI18n()

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const { visibility: menuVisibility, menuVisible } = useMenuVisibility()
const { labels: menuLabels } = useMenuLabels()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const adminSettingsStore = useAdminSettingsStore()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
const notices = useSidebarNotices()

function groupBadge(item: NavItem): NavigationBadge {
  const items = new Map<string, NavItem>([[item.path, item]])
  for (const child of item.children ?? []) items.set(child.path, child)
  const badges = Array.from(items.values(), navItemBadge)
  return { count: badges.reduce((sum, badge) => sum + badge.count, 0), dot: badges.some(badge => badge.dot), label: badges.map(badge => badge.label).filter(Boolean).join('，') }
}

function navItemBadge(item: NavItem): NavigationBadge {
  const current = notices.badge(item.path)
  if (!item.badge) return current
  return {
    count: current.count + item.badge.count,
    dot: current.dot || item.badge.dot,
    label: [current.label, item.badge.label].filter(Boolean).join('，'),
  }
}

function navigationLabel(item: Pick<NavItem, 'path' | 'label'>, badge = notices.badge(item.path)): string {
  return badge.count > 0 || badge.dot ? `${item.label}，${badge.label}` : item.label
}

const desktop = computed(() => props.desktop)
const sidebarCollapsed = computed(() => desktop.value && appStore.sidebarCollapsed)
const mobileOpen = computed(() => !desktop.value && appStore.mobileOpen)
const isAdmin = computed(() => authStore.isAdmin)
const showPinnedSettings = computed(() => isAdmin.value && menuVisible('/admin/settings'))
const showPinnedTutorial = computed(() => authStore.isAuthenticated && !isAdmin.value && menuVisible('/tutorial'))
const settingsLabel = computed(() => resolveMenuLabel('/admin/settings', t('nav.settings'), menuLabels.value))
const sidebarNavRef = ref<HTMLElement | null>(null)
const inlineOpenOverrides = shallowRef<Partial<Record<SidebarSection, string[]>>>({})
const flyoutOpen = shallowRef<{ section: SidebarSection; keys: string[] } | null>(null)
const sidebarContainer = computed(() => desktop.value ? LayoutSider : AntDrawer)
const sidebarProps = computed(() => desktop.value ? {
  class: 'ikun-sider',
  theme: 'light',
  width: 'var(--ikun-sider-expanded-width)',
  collapsedWidth: 'var(--ikun-sider-collapsed-width)',
  collapsed: sidebarCollapsed.value,
  trigger: null,
} : {
  open: mobileOpen.value,
  placement: 'left',
  width: 'min(320px, calc(100vw - 24px))',
  closable: false,
  forceRender: true,
  bodyStyle: { padding: 0 },
  rootClassName: 'ikun-mobile-nav',
})

const siteName = computed(() => appStore.siteName || DEFAULT_SITE_NAME)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))

const MCPIcon = {
  render: () => h(Icon, { name: 'mcp' }),
}

const flagChannelMonitor = makeSidebarFlag(FeatureFlags.channelMonitor)
const flagPayment = makeSidebarFlag(FeatureFlags.payment)
const flagAvailableChannels = makeSidebarFlag(FeatureFlags.availableChannels)
const flagWebChat = makeSidebarFlag(FeatureFlags.webChat)
const flagSubscription = makeSidebarFlag(FeatureFlags.subscription)
// 购买入口文案随站点计费模式切换：仅充值 → 「充值」，仅订阅 → 「订阅」，否则「充值/订阅」。
const purchaseNavLabel = computed(() => {
  if (!flagPayment()) return t(flagSubscription() ? 'nav.mySubscriptions' : 'payment.tabRedeem')
  switch (resolveSiteBillingMode(appStore.cachedPublicSettings)) {
    case 'recharge_only':
      return t('nav.recharge')
    case 'subscription_only':
      return t('nav.subscribe')
    default:
      return t('nav.buySubscription')
  }
})
const flagAffiliate = makeSidebarFlag(FeatureFlags.affiliate)
const flagRiskControl = makeSidebarFlag(FeatureFlags.riskControl)
const flagPluginManagement = makeSidebarFlag(FeatureFlags.pluginManagement)
const flagMCP = makeSidebarFlag(FeatureFlags.mcp)
const flagOpsMonitoring = () => adminSettingsStore.opsMonitoringEnabled
const flagAdminPayment = () => adminSettingsStore.paymentEnabled
const flagBatchImageAccess = () => canUseBatchImage.value
const invoiceSmtpBadge = computed<NavigationBadge | undefined>(() => {
  if (adminSettingsStore.smtpConfigured !== false) return undefined
  return { count: 0, dot: true, label: t('nav.invoiceSmtpMissingHint') }
})

// buildSelfNavItems 构造用户自己的导航项（用户端主菜单和管理员的"我的账户"子菜单共享这组声明）。
// withDashboard=true 时包含仪表盘（用户端），false 时不含（管理员的个人区已经有独立仪表盘入口）。
//
const selfTourTargets: Record<string, string> = {
  [imageStudioUrl]: 'sidebar-image-studio',
  [FIXED_USER_MENU.modelSquare]: 'sidebar-model-square',
  '/purchase': 'sidebar-purchase',
  '/keys': 'sidebar-my-keys',
  '/usage': 'sidebar-usage',
  '/tickets': 'sidebar-tickets',
}

function buildSelfNavItems(withDashboard: boolean): NavItem[] {
  const items: NavItem[] = []
  if (withDashboard) {
    items.push({ path: FIXED_USER_MENU.dashboard, label: t('nav.dashboard'), icon: DashboardOutlined })
  }
  items.push(
    { path: '/keys', label: t('nav.apiKeys'), icon: KeyOutlined },
    { path: '/batch-image', label: t('nav.batchImage'), icon: FileImageOutlined, hideInSimpleMode: true, featureFlag: flagBatchImageAccess },
    { path: '/usage', label: t('nav.usage'), icon: HistoryOutlined, hideInSimpleMode: true },
    { path: '/teams', label: t('teams.title'), icon: TeamOutlined, hideInSimpleMode: true },
    { path: '/pool', label: t('admin.pool.title'), icon: DatabaseOutlined, hideInSimpleMode: true },
    { path: FIXED_USER_MENU.modelSquare, label: '模型广场', icon: AppstoreOutlined },
    { path: '/chat', label: t('nav.aiChat'), icon: MessageOutlined, hideInSimpleMode: true, featureFlag: flagWebChat },
    { path: imageStudioUrl, label: t('nav.infiniteCanvas'), icon: PictureOutlined, external: true },
    { path: '/news', label: '时事新闻', icon: ReadOutlined },
    { path: '/reset-monitor', label: 'FUCK TIBO', icon: ClockCircleOutlined },
    { path: '/tickets', label: '我的工单', icon: CustomerServiceOutlined },
    { path: '/profile', label: t('nav.profile'), icon: UserOutlined },
    { path: '/lottery', label: '幸运抽奖', icon: GiftOutlined },
    { path: '/available-channels', label: t('nav.availableChannels'), icon: ApiOutlined, hideInSimpleMode: true, featureFlag: flagAvailableChannels },
    { path: '/monitor', label: t('nav.channelStatus'), icon: LineChartOutlined, featureFlag: flagChannelMonitor },
    { path: '/purchase', label: purchaseNavLabel.value, icon: WalletOutlined, hideInSimpleMode: true },
    { path: '/orders', label: t('nav.billingManagement'), icon: OrderedListOutlined, hideInSimpleMode: true },
    { path: '/affiliate', label: t('nav.affiliate'), icon: ShareAltOutlined, hideInSimpleMode: true, featureFlag: flagAffiliate },
    { path: '/settings/mcp', label: t('mcp.title'), icon: MCPIcon, featureFlag: flagMCP },
    ...customMenuItemsForUser.value.map((item): NavItem => ({
      path: `/custom/${item.id}`,
      label: item.label,
      icon: null,
      iconSvg: item.icon_svg,
    })),
  )
  return items
}

function finalizeNav(items: NavItem[]): NavItem[] {
  const visible = filterAvailableNavItems(items, authStore.isSimpleMode)
  return applyMenuLabels(filterVisibleMenus(visible, menuVisibility.value), menuLabels.value)
}

// User navigation items (for regular users)
const userNavItems = computed((): NavItem[] => finalizeNav(buildSelfNavItems(true)))
const pinnedModelSquare = computed(() => {
  if (isAdmin.value || !authStore.isAuthenticated || appStore.backendModeEnabled) return undefined
  return userNavItems.value.find(item => item.path === FIXED_USER_MENU.modelSquare)
})
const modelSquareBadge = computed(() => notices.badge(FIXED_USER_MENU.modelSquare))

// Personal navigation items (for admin's "My Account" section, without Dashboard).
// Admins access 可用渠道 from this section just like regular users — there is no
// separate admin entry, since the page is purely a user-facing view.
const personalNavItems = computed((): NavItem[] => finalizeNav(buildSelfNavItems(onboardingStore.userPreview)))

// Custom menu items filtered by visibility
const customMenuItemsForUser = computed(() => {
  const items = appStore.cachedPublicSettings?.custom_menu_items ?? []
  return items
    .filter((item) => item.visibility === 'user' && !nativeMenuIDs.has(item.id) && menuVisible(`/custom/${item.id}`))
    .sort((a, b) => a.sort_order - b.sort_order)
})

const customMenuItemsForAdmin = computed(() => {
  return adminSettingsStore.customMenuItems
    .filter((item) => item.visibility === 'admin' && !nativeMenuIDs.has(item.id) && menuVisible(`/custom/${item.id}`))
    .sort((a, b) => a.sort_order - b.sort_order)
})

const adminTourTargets: Record<string, string> = {
  '/admin/accounts': 'sidebar-channel-manage',
  '/admin/groups': 'sidebar-group-manage',
  '/admin/redeem': 'sidebar-wallet',
}

// 新增父项只用于折叠；实际页面路径仍独立管理显隐，不挂到已有父项的显隐开关上。
const adminNavItems = computed((): NavItem[] => {
  const baseItems: NavItem[] = [
    { path: '/admin/dashboard', label: t('nav.dashboard'), icon: DashboardOutlined },
    {
      path: '/admin/observability',
      label: t('nav.adminGroups.observability'),
      icon: ToolOutlined,
      expandOnly: true,
      children: [
        { path: '/admin/ops', label: t('nav.ops'), icon: LineChartOutlined, featureFlag: flagOpsMonitoring },
        { path: '/admin/connections', label: t('connections.title'), icon: LinkOutlined, featureFlag: flagOpsMonitoring },
        { path: '/admin/audit-logs', label: t('nav.auditLogs'), icon: ProfileOutlined, hideInSimpleMode: true },
      ],
    },
    {
      path: '/admin/gateway-resources',
      label: t('nav.adminGroups.gatewayResources'),
      icon: ApartmentOutlined,
      expandOnly: true,
      children: [
        { path: '/admin/accounts', label: t('nav.accounts'), icon: IdcardOutlined },
        { path: '/admin/groups', label: t('nav.groups'), icon: FolderOpenOutlined },
        { path: '/admin/proxies', label: t('nav.proxies'), icon: CloudServerOutlined },
        { path: '/admin/account-vault', label: '资料与重登', icon: LockOutlined },
        { path: '/admin/upstream-balances', label: '上游余额', icon: WalletOutlined },
        { path: '/admin/pool', label: t('admin.pool.title'), icon: DatabaseOutlined },
      ],
    },
    {
      path: '/admin/channels',
      label: t('nav.channelManagement'),
      icon: DeploymentUnitOutlined,
      hideInSimpleMode: true,
      expandOnly: true,
      children: [
        { path: '/admin/channels/pricing', label: t('nav.channelPricing'), icon: TagOutlined },
        { path: '/admin/channels/monitor', label: t('nav.channelMonitor'), icon: LineChartOutlined, featureFlag: flagChannelMonitor },
      ],
    },
    {
      path: '/admin/customer-service',
      label: t('nav.adminGroups.customerService'),
      icon: ContactsOutlined,
      expandOnly: true,
      children: [
        { path: '/admin/users', label: t('nav.users'), icon: UserOutlined, hideInSimpleMode: true },
        { path: '/admin/downstreams', label: t('business.downstreams'), icon: BranchesOutlined, hideInSimpleMode: true },
        { path: '/admin/teams', label: t('admin.teams.title'), icon: TeamOutlined, hideInSimpleMode: true },
      ],
    },
    {
      path: '/admin/orders',
      label: t('nav.adminGroups.finance'),
      icon: BankOutlined,
      hideInSimpleMode: true,
      expandOnly: true,
      children: [
        { path: '/admin/orders/dashboard', label: t('nav.paymentDashboard'), icon: AreaChartOutlined, featureFlag: flagAdminPayment },
        { path: '/admin/orders', label: t('nav.orderManagement'), icon: OrderedListOutlined, featureFlag: flagAdminPayment },
        { path: '/admin/orders/plans', label: t('nav.paymentPlans'), icon: TagsOutlined, featureFlag: flagAdminPayment },
        { path: '/admin/orders/invoices', label: t('invoices.adminTitle'), icon: FileTextOutlined, badge: invoiceSmtpBadge.value },
        { path: '/admin/receivables', label: t('business.ledger'), icon: AccountBookOutlined, hideInSimpleMode: true },
        { path: '/admin/subscriptions', label: t('nav.subscriptions'), icon: CalendarOutlined, featureFlag: flagSubscription },
      ],
    },
    {
      path: '/admin/affiliates',
      label: t('nav.affiliateManagement'),
      icon: ShareAltOutlined,
      hideInSimpleMode: true,
      expandOnly: true,
      featureFlag: flagAffiliate,
      children: [
        { path: '/admin/affiliates/invites', label: t('nav.affiliateInviteRecords'), icon: UserAddOutlined },
        { path: '/admin/affiliates/rebates', label: t('nav.affiliateRebateRecords'), icon: PercentageOutlined },
        { path: '/admin/affiliates/transfers', label: t('nav.affiliateTransferRecords'), icon: SwapOutlined },
      ],
    },
    {
      path: '/admin/security-audit',
      label: t('nav.securityAudit'),
      icon: SafetyCertificateOutlined,
      expandOnly: true,
      featureFlag: flagRiskControl,
      children: [
        { path: '/admin/risk-control', label: t('nav.contentModeration'), icon: FilterOutlined },
        { path: '/admin/prompt-audit', label: t('nav.promptAudit'), icon: FileSearchOutlined },
        { path: '/admin/user-request-audit', label: t('nav.userRequestAudit'), icon: AuditOutlined },
      ],
    },
    { path: '/admin/tickets', label: t('nav.supportTickets'), icon: CustomerServiceOutlined },
    {
      path: '/admin/site-operations',
      label: t('nav.adminGroups.siteOperations'),
      icon: ShopOutlined,
      expandOnly: true,
      children: [
        { path: '/admin/announcements', label: t('nav.announcements'), icon: BellOutlined },
        { path: '/admin/checkin', label: '签到管理', icon: CheckSquareOutlined },
        { path: '/admin/lottery', label: '抽奖管理', icon: GiftOutlined },
        { path: '/admin/redeem', label: t('nav.redeemCodes'), icon: BarcodeOutlined, hideInSimpleMode: true },
        { path: '/admin/promo-codes', label: t('nav.promoCodes'), icon: PercentageOutlined, hideInSimpleMode: true },
        { path: '/admin/plugins', label: t('nav.plugins'), icon: CodeSandboxOutlined, featureFlag: flagPluginManagement },
      ],
    },
  ]

  const filtered = filterAvailableNavItems(baseItems, authStore.isSimpleMode)

  // 简单模式下保留 API 密钥入口
  if (authStore.isSimpleMode) {
    filtered.push({ path: '/keys', label: t('nav.apiKeys'), icon: KeyOutlined })
    if (flagMCP()) filtered.push({ path: '/settings/mcp', label: t('mcp.title'), icon: MCPIcon })
  }

  filtered.push({ path: '/admin/usage', label: t('nav.usage'), icon: HistoryOutlined })
  for (const cm of customMenuItemsForAdmin.value) {
    filtered.push({ path: `/custom/${cm.id}`, label: cm.label, icon: null, iconSvg: cm.icon_svg })
  }
  return applyMenuLabels(filterVisibleMenus(filtered, menuVisibility.value), menuLabels.value)
})


function closeMobile() {
  appStore.setMobileOpen(false)
}

function handleMenuItemClick(path: string, external = false) {
  if (mobileOpen.value && (path === route.path || external)) closeMobile()
  if (sidebarCollapsed.value) flyoutOpen.value = null
}

const workspaceLabels = computed(() => ({
  admin: t('admin.dashboard.title'),
  personal: t('nav.myAccount'),
}))

const hasPersonalNavigation = computed(() => isAdmin.value && !authStore.isSimpleMode && personalNavItems.value.length > 0)

const userGroupIcons: Record<string, Component> = {
  workspace: DesktopOutlined,
  tools: ToolOutlined,
  status: LineChartOutlined,
  billing: CreditCardOutlined,
  account: ContactsOutlined,
}

const accountNav = computed<NavItem[]>(() => {
  if (!isAdmin.value && appStore.backendModeEnabled) return []
  const layout = appStore.cachedPublicSettings?.user_menu_layout
  const defaults = isAdmin.value ? legacyUserMenuGroups : userMenuDefaults(layout)
  const items = isAdmin.value
    ? personalNavItems.value
    : userNavItems.value.filter(item => !isFixedUserMenuPath(item.path))
  const groups = buildSidebarGroups(items, layout, defaults).map<NavItem>(group => {
    const labelKey = userMenuGroupLabelKey(group.id, defaults)
    return {
      path: 'user-nav-' + group.id,
      label: group.label || (labelKey ? t(labelKey) : group.id),
      icon: userGroupIcons[group.id] || FolderOpenOutlined,
      children: group.items,
      expandOnly: true,
    }
  })
  const dashboard = isAdmin.value ? undefined : userNavItems.value.find(item => item.path === FIXED_USER_MENU.dashboard)
  return dashboard ? [dashboard, ...groups] : groups
})

function locatePage(items: readonly NavItem[]) {
  let match: { item: NavItem; group?: NavItem } | undefined
  for (const item of items) {
    for (const child of item.children ?? [item]) {
      if (child.external || !(route.path === child.path || route.path.startsWith(child.path + '/'))) continue
      if (!match || child.path.length > match.item.path.length) {
        match = { item: child, group: item.children ? item : undefined }
      }
    }
  }
  return match
}

const routeSection = computed<SidebarSection>(() => isAdmin.value &&
  (route.meta.requiresAdmin || locatePage(adminNavItems.value)?.item.path.startsWith('/custom/') || !hasPersonalNavigation.value)
  ? 'admin' : 'personal')
const selected = computed(() => locatePage(routeSection.value === 'admin' ? adminNavItems.value : accountNav.value))
const sidebarSections = computed(() => {
  const sections: { key: SidebarSection; items: NavItem[] }[] = []
  if (isAdmin.value && !(hasPersonalNavigation.value && onboardingStore.userPreview)) {
    sections.push({ key: 'admin', items: adminNavItems.value })
  }
  if (!isAdmin.value || hasPersonalNavigation.value) {
    sections.push({ key: 'personal', items: accountNav.value })
  }
  return sections.filter(section => section.items.length > 0)
})
const groupKey = (item: NavItem) => 'group:' + item.path
watch(() => selected.value?.group?.label ?? '', (label) => emit('groupChange', label), { immediate: true })

function getOpenKeys(section: SidebarSection, items: NavItem[]): string[] {
  if (sidebarCollapsed.value) {
    return flyoutOpen.value?.section === section ? flyoutOpen.value.keys : []
  }
  const groups = items.filter(item => item.children?.length).map(groupKey)
  return inlineOpenOverrides.value[section] ?? (isAdmin.value ? [] : groups)
}

function updateOpenKeys(section: SidebarSection, keys: (string | number)[]) {
  const open = keys.map(String)
  if (sidebarCollapsed.value) {
    if (open.length) flyoutOpen.value = { section, keys: open }
    else if (flyoutOpen.value?.section === section) flyoutOpen.value = null
  } else {
    inlineOpenOverrides.value = { ...inlineOpenOverrides.value, [section]: open }
  }
}

function closeFlyout() {
  flyoutOpen.value = null
}

watch(() => route.path, () => {
  closeFlyout()
  if (mobileOpen.value) closeMobile()
})
watch(sidebarCollapsed, closeFlyout)
watch(desktop, (wide) => {
  if (wide) closeMobile()
})

function renderIcon(item: NavItem) {
  const svg = item.iconSvg ? sanitizeSvg(item.iconSvg) : ''
  const attrs = { class: 'ikun-nav-icon', 'aria-hidden': 'true' }
  if (svg) return h('span', { ...attrs, class: 'ikun-nav-icon sidebar-svg-icon', innerHTML: svg })
  return h((item.icon || FileOutlined) as Component, attrs)
}

function toMenuItem(item: NavItem, currentPath?: string): ItemType {
  const icon = renderIcon(item)
  const badge = item.children?.length ? groupBadge(item) : navItemBadge(item)
  const noticeClass = badge.count > 0 || badge.dot ? 'ikun-nav-has-notice' : undefined
  const label = navigationLabel(item, badge)
  if (item.children?.length) {
    return {
      key: groupKey(item),
      icon,
      class: noticeClass ? `ikun-nav-submenu ${noticeClass}` : 'ikun-nav-submenu',
      popupClassName: 'ikun-nav-flyout',
      expandIcon: () => h(DownOutlined, { class: 'ikun-nav-caret', 'aria-hidden': 'true' }),
      label: h('span', { class: 'ikun-nav-group-label', 'aria-label': label, title: label }, [
        h('span', { class: 'ikun-nav-label' }, item.label),
        h(SidebarBadge, { badge }),
      ]),
      children: item.children.map(child => toMenuItem(child, currentPath)),
    }
  }
  const current = currentPath === item.path
  const attrs = {
    class: 'ikun-menu-link',
    id: adminTourTargets[item.path],
    tabindex: -1,
    title: item.badge?.label,
    'aria-label': label,
    'aria-current': current ? 'page' : undefined,
    'data-tour': selfTourTargets[item.path],
    'data-tour-path': item.path,
    onClick: () => handleMenuItemClick(item.path, item.external),
  }
  const content = () => [
    h('span', { class: 'ikun-nav-label' }, item.label),
    h(SidebarBadge, { badge }),
    item.external ? h(Icon, { name: 'externalLink', size: 'xs', class: 'ikun-nav-external', 'aria-hidden': 'true' }) : null,
  ]
  return {
    key: item.path,
    icon,
    class: [noticeClass, item.external ? 'ikun-nav-external-item' : undefined].filter(Boolean).join(' '),
    title: label,
    label: item.external
      ? h('a', { ...attrs, href: item.path, target: '_blank', rel: 'noopener noreferrer' }, content())
      : h(RouterLink as Component, { ...attrs, to: item.path }, { default: content }),
  }
}

const menus = computed(() => sidebarSections.value.map(({ key, items }) => {
  const currentPath = routeSection.value === key ? selected.value?.item.path : undefined
  return {
    key,
    label: workspaceLabels.value[key],
    items: items.filter(item => !item.expandOnly || item.children?.length).map(item => toMenuItem(item, currentPath)),
    selectedKeys: currentPath ? [currentPath] : [],
    openKeys: getOpenKeys(key, items),
    entries: new Map(items.flatMap(item => item.children ?? [item]).map(item => [item.path, item] as const)),
  }
}))

function onMenuClick(entries: ReadonlyMap<string, NavItem>, { key, domEvent }: MenuInfo) {
  // 文本区域是真实链接；键盘或点击图标则由菜单行完成导航。
  if (domEvent.target instanceof Element && domEvent.target.closest('a')) return
  const item = entries.get(String(key))
  if (!item) return
  if (item.external) window.open(item.path, '_blank', 'noopener,noreferrer')
  else if (route.path !== item.path) void router.push(item.path)
  handleMenuItemClick(item.path, item.external)
}

// 空闲时预加载当前可见菜单的页面代码：首次点开任一菜单不用再等下载（已加载过的自动跳过）。
const prefetchMenuPaths = computed(() => {
  const paths: string[] = []
  const walk = (items: NavItem[]) => {
    for (const item of items) {
      if (!item.external && !item.expandOnly) paths.push(item.path)
      if (item.children) walk(item.children)
    }
  }
  if (isAdmin.value) {
    walk(adminNavItems.value)
    walk(personalNavItems.value)
    if (showPinnedSettings.value) paths.push('/admin/settings')
  } else {
    walk(userNavItems.value)
  }
  return paths
})
watch(() => [authStore.user?.id, authStore.user?.role], () => {
  cancelMenuPrefetch()
  prefetchRoutePaths(router, prefetchMenuPaths.value)
})
watch(prefetchMenuPaths, (paths) => prefetchRoutePaths(router, paths), { immediate: true })

// Fetch admin settings (for feature-gated nav items like Ops).
watch(
  isAdmin,
  (v) => {
    if (v) {
      adminSettingsStore.fetch()
    }
  },
  { immediate: true }
)

onMounted(() => {
  void refreshBatchImageAccess()
  if (isAdmin.value) {
    adminSettingsStore.fetch()
  }
  // Restore sidebar scroll position after route change re-mounts the component
  if (appStore.sidebarScrollTop > 0 && sidebarNavRef.value) {
    void nextTick(() => {
      if (sidebarNavRef.value) {
        sidebarNavRef.value.scrollTop = appStore.sidebarScrollTop
      }
    })
  }
})

onBeforeUnmount(() => {
  cancelMenuPrefetch()
  if (sidebarNavRef.value) {
    appStore.sidebarScrollTop = sidebarNavRef.value.scrollTop
  }
})
</script>

<template>
  <component :is="sidebarContainer" v-bind="sidebarProps" @close="closeMobile">
    <div
      :id="!desktop ? mobileNavId : undefined"
      class="ikun-sidebar"
      :role="!desktop ? 'dialog' : undefined"
      :aria-modal="mobileOpen ? 'true' : undefined"
      :aria-label="!desktop ? t('nav.navigationMenu') : undefined"
      :inert="!desktop && !mobileOpen"
    >
      <div v-if="!desktop" class="ikun-drawer-heading">
        <RouterLink to="/home" class="ikun-drawer-brand" :title="siteName" @click="closeMobile">
          <img :src="siteLogo || '/logo.svg'" alt="" />
          <strong>{{ siteName }}</strong>
        </RouterLink>
        <AntButton type="text" class="ikun-sidebar-close" :aria-label="t('common.close')" @click="closeMobile">
          <template #icon><Icon name="x" size="md" aria-hidden="true" /></template>
        </AntButton>
      </div>
      <div ref="sidebarNavRef" class="sidebar-nav ikun-sidebar-nav">
        <slot v-if="!desktop" name="mobile-utilities" />
        <nav v-for="menu in menus" :key="menu.key" class="ikun-sidebar-section" :aria-label="menu.label">
          <div v-if="menu.key === 'personal' && isAdmin && !sidebarCollapsed" class="ikun-sidebar-section-label">
            {{ menu.label }}
          </div>
          <AntMenu
            class="ikun-navigation-menu" theme="light" mode="inline" :inline-indent="14"
            :inline-collapsed="sidebarCollapsed" :items="menu.items"
            :selected-keys="menu.selectedKeys" :open-keys="menu.openKeys"
            @update:open-keys="updateOpenKeys(menu.key, $event)" @click="onMenuClick(menu.entries, $event)"
          />
        </nav>
      </div>
      <footer
        v-if="isAdmin || pinnedModelSquare || showPinnedTutorial"
        class="ikun-sidebar-pinned" :class="{ 'is-rail': sidebarCollapsed }"
      >
        <VersionBadge v-if="isAdmin" :collapsed="sidebarCollapsed" />
        <RouterLink
          v-if="showPinnedSettings" to="/admin/settings" class="ikun-sidebar-pinned-link"
          data-tour-path="/admin/settings" :title="settingsLabel" :aria-label="settingsLabel"
          @click="handleMenuItemClick('/admin/settings')"
        >
          <SettingOutlined class="ikun-nav-icon" aria-hidden="true" />
          <span v-if="!sidebarCollapsed" class="ikun-nav-label">{{ settingsLabel }}</span>
        </RouterLink>
        <RouterLink
          v-if="pinnedModelSquare" :to="pinnedModelSquare.path" class="ikun-sidebar-pinned-link"
          :class="{ 'ikun-nav-has-notice': modelSquareBadge.count > 0 || modelSquareBadge.dot }"
          :title="pinnedModelSquare.label" :aria-label="navigationLabel(pinnedModelSquare, modelSquareBadge)"
          :data-tour="selfTourTargets[pinnedModelSquare.path]" :data-tour-path="pinnedModelSquare.path"
          @click="handleMenuItemClick(pinnedModelSquare.path)"
        >
          <component :is="pinnedModelSquare.icon" class="ikun-nav-icon" aria-hidden="true" />
          <span v-if="!sidebarCollapsed" class="ikun-nav-label">{{ pinnedModelSquare.label }}</span>
          <SidebarBadge v-if="!sidebarCollapsed" :badge="modelSquareBadge" />
        </RouterLink>
        <TutorialLink
          v-if="showPinnedTutorial" class="ikun-sidebar-pinned-link" data-tour="sidebar-tutorial"
          :collapsed="sidebarCollapsed" :badge="notices.badge('/tutorial')"
          @click="handleMenuItemClick('/tutorial', true)"
        >
          <template #icon><BookOutlined class="ikun-nav-icon" aria-hidden="true" /></template>
        </TutorialLink>
      </footer>
    </div>
  </component>
</template>

<style scoped>
.sidebar-svg-icon {
  color: currentColor;
}
</style>
