/**
 * Vue Router configuration for IKUN2api frontend
 * Defines all application routes with lazy loading and navigation guards
 */

import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useAdminComplianceStore } from '@/stores/adminCompliance'
import { useNavigationLoadingState } from '@/composables/useNavigationLoading'
import { useRoutePrefetch } from '@/composables/useRoutePrefetch'
import { getSetupStatus } from '@/api/setup'
import { resolveCompletedSetupRedirectPath } from './setupRedirect'
import { PURCHASE_ROUTE_NAME, resolveRouteDocumentTitle } from './title'
import { MY_SUBSCRIPTIONS_TAB, REDEEM_CODE_TAB, mySubscriptionsLocation, redeemCodeLocation } from '@/utils/siteBillingMode'
import { invoiceID } from '@/types/invoices'
import { workspaceRoutes } from './workspace'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'

/**
 * Route definitions with lazy loading
 */
const routes: RouteRecordRaw[] = [
  ...workspaceRoutes,
  { path: '/share/pool', name: 'PoolShare', component: () => import('@/views/public/PoolShareView.vue'), meta: { requiresAuth: false, title: 'Live Account Pool', titleKey: 'admin.pool.title' } },
  // ==================== Setup Routes ====================
  {
    path: '/setup',
    name: 'Setup',
    component: () => import('@/views/setup/SetupWizardView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Setup'
    }
  },

  // ==================== Public Routes ====================
  {
    path: '/home',
    name: 'Home',
    component: () => import('@/views/HomeView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Home'
    }
  },
  {
    path: '/join',
    name: 'Join',
    component: () => import('@/views/public/JoinView.vue'),
    meta: { requiresAuth: false, title: '开通分站', titleKey: 'home.gateway.joinTitle' }
  },
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/auth/AuthEntryView.vue'),
    props: { initialMode: 'login' },
    meta: {
      requiresAuth: false,
      title: 'Login',
      titleKey: 'home.login'
    }
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/auth/AuthEntryView.vue'),
    props: { initialMode: 'register' },
    meta: {
      requiresAuth: false,
      title: 'Register',
      titleKey: 'auth.createAccount'
    }
  },
  {
    path: '/email-verify',
    name: 'EmailVerify',
    component: () => import('@/views/auth/AuthEntryView.vue'),
    props: { initialMode: 'verify' },
    meta: {
      requiresAuth: false,
      title: 'Verify Email'
    }
  },
  {
    path: '/auth/callback',
    name: 'OAuthCallback',
    alias: '/auth/oauth/callback',
    component: () => import('@/views/auth/OAuthCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'OAuth Callback',
      titleKey: 'auth.oauthCallbackPageTitle'
    }
  },
  {
    path: '/auth/linuxdo/callback',
    name: 'LinuxDoOAuthCallback',
    component: () => import('@/views/auth/LinuxDoCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'LinuxDo OAuth Callback',
      titleKey: 'auth.linuxdoCallbackPageTitle'
    }
  },
  {
    path: '/auth/wechat/callback',
    name: 'WeChatOAuthCallback',
    component: () => import('@/views/auth/WechatCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'WeChat OAuth Callback',
      titleKey: 'auth.wechatCallbackPageTitle'
    }
  },
  {
    path: '/auth/wechat/payment/callback',
    name: 'WeChatPaymentOAuthCallback',
    component: () => import('@/views/auth/WechatPaymentCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'WeChat Payment Callback',
      titleKey: 'auth.wechatPaymentCallbackPageTitle'
    }
  },
  {
    path: '/auth/dingtalk/callback',
    name: 'DingTalkOAuthCallback',
    component: () => import('@/views/auth/DingTalkCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'DingTalk OAuth Callback',
      titleKey: 'auth.dingtalkCallbackPageTitle'
    }
  },
  {
    path: '/auth/dingtalk/email-completion',
    name: 'dingtalk-email-completion',
    component: () => import('@/views/auth/DingTalkEmailCompletionView.vue'),
    meta: {
      requiresAuth: false,
      title: 'DingTalk Email Completion'
    }
  },
  {
    path: '/auth/oidc/callback',
    name: 'OIDCOAuthCallback',
    component: () => import('@/views/auth/OidcCallbackView.vue'),
    meta: {
      requiresAuth: false,
      title: 'OIDC OAuth Callback',
      titleKey: 'auth.oidcCallbackPageTitle'
    }
  },
  {
    path: '/forgot-password',
    name: 'ForgotPassword',
    component: () => import('@/views/auth/AuthEntryView.vue'),
    props: { initialMode: 'recovery' },
    meta: {
      requiresAuth: false,
      title: 'Forgot Password',
      titleKey: 'auth.forgotPasswordTitle'
    }
  },
  {
    path: '/reset-password',
    name: 'ResetPassword',
    component: () => import('@/views/auth/AuthEntryView.vue'),
    props: { initialMode: 'reset' },
    meta: {
      requiresAuth: false,
      title: 'Reset Password'
    }
  },
  {
    path: '/key-usage',
    name: 'KeyUsage',
    component: () => import('@/views/KeyUsageView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Key Usage',
    }
  },
  {
    path: '/legal/:documentId',
    name: 'LegalDocument',
    component: () => import('@/views/public/LegalDocumentView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Legal Document'
    }
  },
  {
    path: '/model-plaza',
    redirect: '/model-square'
  },

  // ==================== User Routes ====================
  {
    path: '/',
    redirect: '/home'
  },
  {
    path: '/dashboard',
    name: 'Dashboard',
    component: () => import('@/views/user/DashboardView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Dashboard',
      titleKey: 'dashboard.title',
      descriptionKey: 'dashboard.welcomeMessage'
    }
  },
  {
    path: '/teams', name: 'Teams', component: () => import('@/views/user/TeamsView.vue'),
    meta: { requiresAuth: true, title: 'Team workspace', titleKey: 'teams.title' }
  },
  {
    path: '/teams/invite', name: 'TeamInvite', component: () => import('@/views/user/TeamInviteAcceptView.vue'),
    meta: { requiresAuth: false, title: 'Team invitation', titleKey: 'teams.ui.invitationTitle' }
  },
  {
    path: '/teams/:id', name: 'TeamWorkspace', component: () => import('@/views/user/TeamWorkspaceView.vue'),
    meta: { requiresAuth: true, title: 'Team workspace', titleKey: 'teams.title' }
  },
  {
    path: '/admin/teams', name: 'AdminTeams', component: () => import('@/views/admin/TeamsView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: 'Team Management', titleKey: 'admin.teams.title' }
  },
  {
    path: '/setup-assistant',
    name: 'SetupAssistant',
    component: () => import('@/views/user/SetupAssistantView.vue'),
    meta: { requiresAuth: true, title: 'Setup assistant', titleKey: 'assistant.title' }
  },
  {
    path: '/teacher-setup/start.html',
    redirect: to => ({ name: 'SetupAssistant', query: { from: 'skill', client: to.query.client === 'magpie' ? 'magpie' : 'ccswitch' } })
  },
  {
    path: '/keys',
    name: 'Keys',
    component: () => import('@/views/user/KeysView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'API Keys',
      titleKey: 'keys.title',
      descriptionKey: 'keys.description'
    }
  },
  {
    path: '/batch-image',
    name: 'BatchImageGuide',
    alias: '/docs/batch-image',
    component: () => import('@/views/user/BatchImageGuideView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Batch Image Guide',
      titleKey: 'batchImageGuide.title',
      descriptionKey: 'batchImageGuide.description'
    }
  },
  {
    path: '/usage',
    name: 'Usage',
    component: () => import('@/views/user/UsageView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Usage Records',
      titleKey: 'usage.title',
      descriptionKey: 'usage.description'
    }
  },
  // 用户端「实时号池」：与管理员同一个组件，服务端按身份强制脱敏。
  {
    path: '/pool',
    name: 'Pool',
    component: () => import('@/views/user/PoolView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Live Account Pool',
      titleKey: 'admin.pool.user.title'
    }
  },
  {
    path: '/redeem',
    name: 'Redeem',
    redirect: redeemCodeLocation,
  },
  {
    path: '/affiliate',
    name: 'Affiliate',
    component: () => import('@/views/user/AffiliateView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Affiliate',
      titleKey: 'affiliate.title',
      descriptionKey: 'affiliate.description'
    }
  },
  {
    path: '/available-channels',
    name: 'UserAvailableChannels',
    component: () => import('@/views/user/AvailableChannelsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Available Channels',
      titleKey: 'availableChannels.title',
      descriptionKey: 'availableChannels.description'
    }
  },
  {
    path: '/settings/mcp',
    name: 'MCP',
    component: () => import('@/views/user/MCPView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'MCP Connection',
      titleKey: 'mcp.title',
      descriptionKey: 'mcp.description'
    }
  },
  {
    path: '/oauth/mcp/authorize',
    name: 'MCPOAuthAuthorize',
    component: () => import('@/views/auth/MCPOAuthAuthorizeView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Authorize MCP Application',
      titleKey: 'mcp.consentTitle'
    }
  },
  {
    path: '/profile',
    name: 'Profile',
    component: () => import('@/views/user/ProfileView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Profile',
      titleKey: 'profile.title',
      descriptionKey: 'profile.description'
    }
  },
  {
    path: '/subscriptions',
    name: 'Subscriptions',
    redirect: mySubscriptionsLocation,
  },
  {
    path: '/purchase',
    name: PURCHASE_ROUTE_NAME,
    component: () => import('@/views/user/PaymentView.vue'),
    // 普通页签复用当前表单，进入或离开发票支付时各自恢复对应的订单状态。
    props: route => ({ key: invoiceID(route.query.invoice_id) || PURCHASE_ROUTE_NAME }),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Purchase Subscription',
      titleKey: 'nav.buySubscription',
      descriptionKey: 'purchase.description',
      requiresPayment: true
    }
  },
  {
    path: '/orders',
    name: 'OrderList',
    component: () => import('@/views/user/UserOrdersView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Billing',
      titleKey: 'nav.billingManagement'
    }
  },
  {
    path: '/invoices',
    name: 'Invoices',
    redirect: to => ({
      path: '/orders',
      query: {
        ...to.query,
        tab: to.query.merge === '1' || to.query.source_order ? undefined : 'invoices',
        merge: undefined,
      },
      hash: to.hash,
    })
  },
  {
    path: '/payment/qrcode',
    name: 'PaymentQRCode',
    component: () => import('@/views/user/PaymentQRCodeView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Payment',
      titleKey: 'payment.qr.scanToPay',
      requiresPayment: true
    }
  },
  {
    path: '/payment/result',
    name: 'PaymentResult',
    component: () => import('@/views/user/PaymentResultView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Payment Result',
      titleKey: 'payment.result.title',
      requiresPayment: false
    }
  },
  {
    path: '/payment/stripe',
    name: 'StripePayment',
    component: () => import('@/views/user/StripePaymentView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Stripe Payment',
      titleKey: 'payment.stripePay',
      requiresPayment: false
    }
  },
  {
    path: '/payment/airwallex',
    name: 'AirwallexPayment',
    component: () => import('@/views/user/AirwallexPaymentView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Airwallex Payment',
      titleKey: 'payment.airwallexPay',
      requiresPayment: false
    }
  },
  {
    path: '/payment/stripe-popup',
    name: 'StripePopup',
    component: () => import('@/views/user/StripePopupView.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Payment',
      requiresPayment: false
    }
  },
  {
    path: '/custom/:id',
    name: 'CustomPage',
    component: () => import('@/views/user/CustomPageView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Custom Page',
      titleKey: 'customPage.title',
    }
  },

  // ==================== Admin Routes ====================
  {
    path: '/admin',
    redirect: '/admin/dashboard'
  },
  {
    path: '/admin/dashboard',
    name: 'AdminDashboard',
    component: () => import('@/views/admin/DashboardView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Admin Dashboard',
      titleKey: 'admin.dashboard.title',
      descriptionKey: 'admin.dashboard.description'
    }
  },
  {
    path: '/admin/ops',
    name: 'AdminOps',
    component: () => import('@/views/admin/ops/OpsDashboard.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Ops Monitoring',
      titleKey: 'admin.ops.title',
      descriptionKey: 'admin.ops.description'
    }
  },
  {
    path: '/admin/connections',
    name: 'AdminConnectionDiagnostics',
    redirect: to => ({ name: 'AdminOps', query: { ...to.query, panel: 'connections' }, hash: to.hash }),
    meta: { requiresAuth: true, requiresAdmin: true, title: 'Connection diagnostics', titleKey: 'connections.title' }
  },
  {
    path: '/admin/audit-logs',
    name: 'AdminAuditLogs',
    redirect: to => ({ name: 'AdminOps', query: { ...to.query, tab: 'audit' }, hash: to.hash })
  },
  {
    path: '/admin/user-request-audit', name: 'AdminUserRequestAudit',
    redirect: to => ({ name: 'AdminSecurityAudit', query: { ...to.query, tab: 'requests' }, hash: to.hash })
  },
  {
    path: '/admin/receivables', name: 'AdminReceivables', component: () => import('@/views/admin/ReceivablesView.vue'), meta: { requiresAuth: true, requiresAdmin: true, title: '记账收款', titleKey: 'business.ledger' }
  },
  {
    path: '/admin/downstreams', name: 'AdminDownstreams', component: () => import('@/views/admin/DownstreamsView.vue'), meta: { requiresAuth: true, requiresAdmin: true, title: '下游管理', titleKey: 'business.downstreams' }
  },
  {
    path: '/admin/users',
    name: 'AdminUsers',
    component: () => import('@/views/admin/UsersView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'User Management',
      titleKey: 'admin.users.title',
      descriptionKey: 'admin.users.description'
    }
  },
  {
    path: '/admin/groups',
    name: 'AdminGroups',
    component: () => import('@/views/admin/GroupsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Group Management',
      titleKey: 'admin.groups.title',
      descriptionKey: 'admin.groups.description'
    }
  },
  {
    path: '/admin/channels',
    redirect: '/admin/channels/pricing'
  },
  {
    path: '/admin/channels/pricing',
    name: 'AdminChannels',
    component: () => import('@/views/admin/ChannelsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Channel pricing',
      titleKey: 'nav.channelPricing',
      descriptionKey: 'admin.channels.description'
    }
  },
  {
    path: '/admin/channels/monitor',
    name: 'AdminChannelMonitor',
    component: () => import('@/views/admin/ChannelMonitorView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Channel Monitor',
      titleKey: 'admin.channelMonitor.title',
      descriptionKey: 'admin.channelMonitor.description'
    }
  },
  {
    path: '/monitor',
    name: 'ChannelStatus',
    component: () => import('@/views/user/ChannelStatusCardsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Channel Status',
      titleKey: 'nav.channelStatus'
    }
  },
  {
    path: '/admin/subscriptions',
    name: 'AdminSubscriptions',
    component: () => import('@/views/admin/SubscriptionsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Subscription Management',
      titleKey: 'admin.subscriptions.title',
      descriptionKey: 'admin.subscriptions.description'
    }
  },
  {
    path: '/admin/accounts',
    name: 'AdminAccounts',
    component: () => import('@/views/admin/AccountsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Account Management',
      titleKey: 'admin.accounts.title',
      descriptionKey: 'admin.accounts.description'
    }
  },
  { path: '/admin/account-vault', name: 'AdminAccountVault', component: () => import('@/views/admin/AccountVaultView.vue'), meta: { requiresAuth: true, requiresAdmin: true, title: '资料与重登' } },
  { path: '/admin/account-warmup', redirect: { path: '/admin/accounts', query: { panel: 'automation' } } },
  {
    path: '/admin/upstream-balances',
    name: 'AdminUpstreamBalances',
    component: () => import('@/views/admin/UpstreamBalancesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: '上游余额'
    }
  },
  {
    path: '/admin/plugins',
    name: 'AdminPlugins',
    component: () => import('@/views/admin/PluginsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Plugin Management',
      titleKey: 'admin.plugins.title',
      descriptionKey: 'admin.plugins.description'
    }
  },
  {
    path: '/admin/announcements',
    name: 'AdminAnnouncements',
    component: () => import('@/views/admin/AnnouncementsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Announcements',
      titleKey: 'admin.announcements.title',
      descriptionKey: 'admin.announcements.description'
    }
  },
  {
    path: '/admin/proxies',
    name: 'AdminProxies',
    component: () => import('@/views/admin/ProxiesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Proxy Management',
      titleKey: 'admin.proxies.title',
      descriptionKey: 'admin.proxies.description'
    }
  },
  {
    path: '/admin/redeem',
    name: 'AdminRedeem',
    component: () => import('@/views/admin/RedeemView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Voucher Codes',
      titleKey: 'nav.codeManagement',
      descriptionKey: 'admin.codes.description'
    }
  },
  {
    path: '/admin/promo-codes',
    name: 'AdminPromoCodes',
    redirect: to => ({ name: 'AdminRedeem', query: { ...to.query, tab: 'promo' }, hash: to.hash })
  },
  {
    path: '/admin/settings',
    name: 'AdminSettings',
    component: () => import('@/views/admin/SettingsView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'System Settings',
      titleKey: 'admin.settings.title',
      descriptionKey: 'admin.settings.description'
    }
  },
  {
    path: '/admin/security-audit',
    name: 'AdminSecurityAudit',
    component: () => import('@/views/admin/SecurityAuditView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Security Audit',
      titleKey: 'nav.securityAudit',
    }
  },
  {
    path: '/admin/risk-control',
    name: 'AdminRiskControl',
    redirect: to => ({ name: 'AdminSecurityAudit', query: { ...to.query, tab: 'moderation' }, hash: to.hash })
  },
  {
    path: '/admin/prompt-audit',
    name: 'AdminPromptAudit',
    redirect: to => ({ name: 'AdminSecurityAudit', query: { ...to.query, tab: 'prompt' }, hash: to.hash })
  },
  // 「实时号池」是一个页面内两个标签（账号池 / 使用记录），按身份自适应数据源。
  {
    path: '/admin/pool',
    name: 'AdminPool',
    component: () => import('@/views/admin/PoolView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Live Account Pool',
      titleKey: 'admin.pool.title'
    }
  },
  {
    path: '/admin/usage',
    name: 'AdminUsage',
    component: () => import('@/views/admin/UsageView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Usage Records',
      titleKey: 'admin.usage.title',
      descriptionKey: 'admin.usage.description'
    }
  },
  {
    path: '/admin/affiliates',
    name: 'AdminAffiliates',
    component: () => import('@/views/admin/affiliates/AdminAffiliatesView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Management',
      titleKey: 'nav.affiliateManagement'
    }
  },
  {
    path: '/admin/affiliates/invites',
    name: 'AdminAffiliateInvites',
    redirect: to => ({ name: 'AdminAffiliates', query: { ...to.query, tab: 'invites' }, hash: to.hash })
  },
  {
    path: '/admin/affiliates/rebates',
    name: 'AdminAffiliateRebates',
    redirect: to => ({ name: 'AdminAffiliates', query: { ...to.query, tab: 'rebates' }, hash: to.hash })
  },
  {
    path: '/admin/affiliates/transfers',
    name: 'AdminAffiliateTransfers',
    redirect: to => ({ name: 'AdminAffiliates', query: { ...to.query, tab: 'transfers' }, hash: to.hash })
  },


  // ==================== Payment Admin Routes ====================
  {
    path: '/admin/orders/dashboard',
    name: 'AdminPaymentDashboard',
    component: () => import('@/views/admin/orders/AdminPaymentDashboardView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Payment Dashboard',
      titleKey: 'nav.paymentDashboard',
      requiresPayment: true
    }
  },
  {
    path: '/admin/orders',
    name: 'AdminOrders',
    component: () => import('@/views/admin/orders/AdminOrdersView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Order Management',
      titleKey: 'nav.orderManagement',
      requiresPayment: true
    }
  },
  {
    path: '/admin/business-report',
    name: 'AdminBusinessReport',
    component: () => import('@/views/admin/BusinessReportView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Business report',
      titleKey: 'nav.businessReport'
    }
  },
  {
    path: '/admin/orders/invoices',
    name: 'AdminInvoices',
    component: () => import('@/views/admin/orders/AdminInvoicesView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: 'Invoices', titleKey: 'invoices.adminTitle' }
  },
  {
    path: '/admin/orders/plans',
    name: 'AdminPaymentPlans',
    redirect: to => ({ name: 'AdminSubscriptions', query: { ...to.query, tab: 'plans' }, hash: to.hash })
  },

  // ==================== 404 Not Found ====================
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('@/views/NotFoundView.vue'),
    meta: {
      title: '404 Not Found'
    }
  }
]

/**
 * Create router instance
 */
const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior(to, _from, savedPosition) {
    // Scroll to saved position when using browser back/forward
    if (savedPosition) {
      return savedPosition
    }
    if (to.name === 'WorkspaceTutorial' && to.hash) {
      return { el: to.hash, top: 96 }
    }
    if (to.name === 'AdminUsage' && to.hash === '#usage-records') {
      return { el: to.hash, top: 72 }
    }
    if (to.name === 'Dashboard' && to.hash === '#checkin') {
      const checkin = document.getElementById('checkin')
      if (checkin) return { left: 0, top: window.scrollY + checkin.getBoundingClientRect().top - 96 }
    }
    if (to.name === 'AdminSettings' && _from.name === 'AdminSettings') return false
    // Scroll to top for new routes
    return { top: 0 }
  }
})

/**
 * Navigation guard: Authentication check
 */
let authInitialized = false

// 初始化导航加载状态和预加载
const navigationLoading = useNavigationLoadingState()
// 延迟初始化预加载，传入 router 实例
let routePrefetch: ReturnType<typeof useRoutePrefetch> | null = null
const BACKEND_MODE_ALLOWED_PATHS = ['/login', '/forgot-password', '/reset-password', '/key-usage', '/setup', '/payment/result', '/payment/airwallex', '/legal']
const BACKEND_MODE_CALLBACK_PATHS = [
  '/auth/callback',
  '/auth/linuxdo/callback',
  '/auth/dingtalk/callback',
  '/auth/dingtalk/email-completion',
  '/auth/oidc/callback',
  '/auth/wechat/callback',
  '/auth/wechat/payment/callback',
]
const BACKEND_MODE_PENDING_AUTH_PATHS = ['/register', '/email-verify']

function isBackendModePublicRouteAllowed(path: string, hasPendingAuthSession: boolean): boolean {
	if (path === '/share/pool') return true // Data still requires a scoped share token.
  // 欢迎页和使用文档仅展示公开内容；后台模式下也应允许用户先阅读教程。
  if (path === '/home' || path === '/tutorial' || path.startsWith('/tutorial/')) {
    return true
  }
  if (BACKEND_MODE_ALLOWED_PATHS.some((allowedPath) => path === allowedPath || path.startsWith(allowedPath))) {
    return true
  }

  if (BACKEND_MODE_CALLBACK_PATHS.some((callbackPath) => path === callbackPath)) {
    return true
  }

  if (hasPendingAuthSession && BACKEND_MODE_PENDING_AUTH_PATHS.some((allowedPath) => path === allowedPath)) {
    return true
  }

  return false
}

router.beforeEach(async (to, _from, next) => {
  // 开始导航加载状态
  navigationLoading.startNavigation()

  const authStore = useAuthStore()

  // Restore auth state from localStorage on first navigation (page refresh)
  if (!authInitialized) {
    authStore.checkAuth()
    authInitialized = true
  }

  if (authStore.isAdmin) {
    const { loadAdminLocaleMessages } = await import('@/i18n')
    await loadAdminLocaleMessages()
  }

  // Set page title
  const appStore = useAppStore()
  const adminSettingsStore = useAdminSettingsStore()
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  document.title = resolveRouteDocumentTitle(to, appStore.siteName, customMenuItems, { menuLabels: { ...appStore.cachedPublicSettings?.menu_labels, ...(authStore.isAdmin ? adminSettingsStore.menuLabels : {}) } })

  // Check if route requires authentication
  const requiresAuth = to.meta.requiresAuth !== false // Default to true
  const requiresAdmin = to.meta.requiresAdmin === true

  if (to.path === '/setup') {
    try {
      const status = await getSetupStatus()
      if (!status.needs_setup) {
        next(resolveCompletedSetupRedirectPath(authStore.isAuthenticated, authStore.isAdmin))
        return
      }
    } catch {
      // If setup status cannot be determined, keep the setup page reachable.
    }
  }

  // If route doesn't require auth, allow access
  if (!requiresAuth) {
    if (authStore.isAuthenticated && (to.path === '/login' || to.path === '/register')) {
      // In backend mode, non-admin users should NOT be redirected away from login
      // (they are blocked from all protected routes, so redirecting would cause a loop)
      if (appStore.backendModeEnabled && !authStore.isAdmin) {
        next()
        return
      }
      // Admin users go to admin dashboard, regular users go to user dashboard
      next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
      return
    }
    // Backend mode: block public pages for unauthenticated users (except login, key-usage, setup)
    if (appStore.backendModeEnabled && !authStore.isAuthenticated) {
      const isAllowed = isBackendModePublicRouteAllowed(to.path, authStore.hasPendingAuthSession)
      if (!isAllowed) {
        next('/login')
        return
      }
    }
    next()
    return
  }

  // Route requires authentication
  if (!authStore.isAuthenticated) {
    // Not authenticated, redirect to login
    next({
      path: '/login',
      query: { redirect: to.fullPath } // Save intended destination
    })
    return
  }

  // Check admin requirement
  if (requiresAdmin && !authStore.isAdmin) {
    // User is authenticated but not admin, redirect to user dashboard
    next('/dashboard')
    return
  }

  if (requiresAdmin && authStore.isAdmin) {
    const adminComplianceStore = useAdminComplianceStore()
    if (!adminComplianceStore.initialized) {
      try {
        await adminComplianceStore.fetchStatus()
      } catch (error) {
        const err = error as { status?: number; code?: string; metadata?: Record<string, string> }
        if (err.status === 423 && err.code === 'ADMIN_COMPLIANCE_ACK_REQUIRED') {
          adminComplianceStore.requireAcknowledgement(err.metadata)
        }
      }
    }
  }


  // 每次进入都核对当前开关，站内切换对话只更新哈希，不重复拉取设置。
  if (to.meta.requiresWebChat) {
    const settings = authStore.isSimpleMode ? null : _from.name === to.name
      ? appStore.cachedPublicSettings
      : await appStore.fetchPublicSettings(true).catch(() => null)
    if (!resolveFeatureFlag(settings, FeatureFlags.webChat)) {
      next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
      return
    }
  }

  // 公共设置可能尚未加载（App.vue 的 onMounted 异步拉取晚于首次导航，且纯静态部署
  // 无 __APP_CONFIG__ 注入）。此时 cachedPublicSettings 为空会把 payment/risk_control
  // 误判为“未启用”而错误拦截。账号今日错误下钻也需要站点时区。
  const accountErrorDrilldown = to.name === 'AdminUsage' && to.query.tab === 'errors' && to.query.error_phase === 'account_upstream'
  if ((to.meta.requiresPayment || to.meta.requiresRiskControl || to.name === 'AdminSecurityAudit' || accountErrorDrilldown) && !appStore.publicSettingsLoaded) {
    try {
      await appStore.fetchPublicSettings()
    } catch (error) {
      console.warn('Failed to load public settings in route guard', error)
    }
  }

  const purchasePage = to.name === PURCHASE_ROUTE_NAME
  const subscriptionDetails = purchasePage && to.query?.tab === MY_SUBSCRIPTIONS_TAB
  const redeemTab = purchasePage && to.query?.tab === REDEEM_CODE_TAB
  // 账户页签独立于在线支付开关。发票支付和支付回跳继续受支付开关约束。
  const accountPortal = purchasePage && !authStore.isSimpleMode && !to.query?.invoice_id &&
    !to.query?.wechat_resume && !to.query?.wechat_resume_token && !to.query?.resume_token && !to.query?.openid

  // Only an explicit value from successfully loaded settings can disable a route.
  // A transient settings failure is unknown state, not a confirmed feature toggle.
  if (
    to.meta.requiresPayment &&
    !accountPortal &&
    appStore.publicSettingsLoaded &&
    appStore.cachedPublicSettings?.payment_enabled === false
  ) {
    next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
    return
  }

  if (
    to.meta.requiresRiskControl &&
    appStore.publicSettingsLoaded &&
    appStore.cachedPublicSettings?.risk_control_enabled === false
  ) {
    next(authStore.isAdmin ? '/admin/settings' : '/dashboard')
    return
  }

  // 审核总开关只限制两套模型链路，不影响原本独立可访问的用户请求归档。
  if (to.name === 'AdminSecurityAudit' && appStore.publicSettingsLoaded &&
      appStore.cachedPublicSettings?.risk_control_enabled === false && to.query.tab && to.query.tab !== 'requests') {
    next({ name: 'AdminSecurityAudit', query: { ...to.query, tab: 'requests' }, hash: to.hash, replace: true })
    return
  }

  // 合并页的订阅详情沿用原页面的开关和简易模式限制。
  if (
    ((subscriptionDetails || redeemTab) && authStore.isSimpleMode) ||
    (subscriptionDetails && appStore.publicSettingsLoaded && appStore.cachedPublicSettings?.subscription_enabled === false)
  ) {
    next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
    return
  }

  // 简易模式下限制访问某些页面
  if (authStore.isSimpleMode) {
    const restrictedPaths = [
      '/admin/subscriptions',
      '/admin/redeem'
    ]

    if (restrictedPaths.some((path) => to.path.startsWith(path))) {
      // 简易模式下访问受限页面,重定向到仪表板
      next(authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
      return
    }
  }

  // Backend mode: admin gets full access, non-admin blocked
  if (appStore.backendModeEnabled) {
    if (authStore.isAuthenticated && authStore.isAdmin) {
      next()
      return
    }
    const isAllowed = isBackendModePublicRouteAllowed(to.path, authStore.hasPendingAuthSession)
    if (!isAllowed) {
      next('/login')
      return
    }
  }

  // All checks passed, allow navigation
  next()
})

/**
 * Navigation guard: End loading and trigger prefetch
 */
router.afterEach((to) => {
  // 结束导航加载状态
  navigationLoading.endNavigation()

  // 懒初始化预加载（首次导航时创建，传入 router 实例）
  if (!routePrefetch) {
    routePrefetch = useRoutePrefetch(router)
  }
  // 触发路由预加载（在浏览器空闲时执行）
  routePrefetch.triggerPrefetch(to)
})

/**
 * Navigation guard: Error handling
 * Handles dynamic import failures caused by deployment updates
 */
router.onError((error) => {
  console.error('Router error:', error)

  // Check if this is a dynamic import failure (chunk loading error)
  const isChunkLoadError =
    error.message?.includes('Failed to fetch dynamically imported module') ||
    error.message?.includes('Loading chunk') ||
    error.message?.includes('Loading CSS chunk') ||
    error.name === 'ChunkLoadError'

  if (isChunkLoadError) {
    // Avoid infinite reload loop by checking sessionStorage
    const reloadKey = 'chunk_reload_attempted'
    const lastReload = sessionStorage.getItem(reloadKey)
    const now = Date.now()

    // Allow reload if never attempted or more than 10 seconds ago
    if (!lastReload || now - parseInt(lastReload) > 10000) {
      sessionStorage.setItem(reloadKey, now.toString())
      console.warn('Chunk load error detected, reloading page to fetch latest version...')
      window.location.reload()
    } else {
      console.error('Chunk load error persists after reload. Please clear browser cache.')
    }
  }
})

export default router
