export const settingsTabs = [
  { key: 'general', icon: 'home' },
  { key: 'security', icon: 'shield' },
  { key: 'users', icon: 'user' },
  { key: 'gateway', icon: 'server' },
  { key: 'features', icon: 'bolt' },
  { key: 'payment', icon: 'creditCard' },
  { key: 'email', icon: 'mail' },
  { key: 'backup', icon: 'database' },
] as const

export type SettingsTab = typeof settingsTabs[number]['key']

type SettingsEntry = [id: string, labelKey: string, ...searchKeys: string[]]
type SettingsGroup = { label?: string; entries: SettingsEntry[] }

export const settingsGroups: Record<SettingsTab, SettingsGroup[]> = {
  general: [{ entries: [
    ['identity', 'site.title', 'site.siteName', 'site.siteLogo', 'site.siteICPNumber', 'site.contactInfo', 'site.docUrl'],
    ['site-access', 'workspace.gatewayAccess', 'site.apiBaseUrl', 'site.apiBaseUrlHint', 'site.customEndpoints.title', 'site.hideCcsImportButton'],
    ['purchase-mode', 'features.siteBillingMode.label', 'features.siteBillingMode.description'],
    ['model-plaza-credits', 'features.modelPlaza.title', 'features.modelPlaza.rechargeRatio', 'features.modelPlaza.rechargeRatioHint'],
    ['homepage', 'workspace.homepage', 'site.homeMode', 'site.homeContent', 'site.compactHome'],
    ['display', 'site.tablePreferencesTitle', 'site.tablePageSizeOptions', 'site.tableDefaultPageSize'],
    ['menus', 'tabs.menus', 'menuTree.custom', 'menus.hint'],
    ['usage-display', 'usageRecords.title', 'usageRecords.description', 'user_error_view.label'],
  ] }],
  security: [
    { label: 'workspace.signIn', entries: [
      ['registration', 'registration.title', 'registration.description', 'registration.enableRegistration'],
      ['agreement', 'tabs.agreement'],
      ['captcha', 'captcha.title', 'captcha.description'],
      ['oauth', 'workspace.externalLogin', 'linuxdo.title', 'wechatConnect.title', 'dingtalk.title', 'oidc.title'],
    ] },
    { label: 'workspace.protection', entries: [
      ['key-acl', 'apiKeyAcl.title', 'apiKeyAcl.description'],
      ['panel-rate-limit', 'panelRateLimit.title', 'panelRateLimit.description'],
      ['admin-keys', 'adminApiKey.title', 'adminApiKey.description'],
    ] },
  ],
  users: [{ entries: [
    ['user-defaults', 'defaults.title', 'defaults.defaultBalance', 'defaults.defaultUserRpmLimit', 'defaults.defaultPlatformQuotas'],
    ['auth-source-defaults', 'authSourceDefaults.title', 'authSourceDefaults.description'],
  ] }],
  gateway: [
    { label: 'workspace.routing', entries: [
      ['scheduling', 'scheduling.title', 'scheduling.description'],
      ['cooldowns', 'workspace.cooldowns', 'overloadCooldown.title', 'rateLimit429Cooldown.title'],
      ['stream-timeout', 'streamTimeout.title', 'streamTimeout.description'],
      ['rectifier', 'rectifier.title', 'rectifier.description'],
    ] },
    { label: 'workspace.protocols', entries: [
      ['forwarding', 'gatewayForwarding.title', 'gatewayForwarding.description', 'gatewayForwarding.grokDefaultTextModel'],
      ['request-timezone', 'workspace.requestTimezone'],
      ['codex', 'gatewayForwarding.codexHardeningTitle', 'gatewayForwarding.codexTicketEnabled'],
      ['claude', 'workspace.claudeClients', 'claudeCode.title', 'claudeTelemetry.title'],
      ['beta-policy', 'betaPolicy.title', 'betaPolicy.description'],
      ['fast-policy', 'openaiFastPolicy.title', 'openaiFastPolicy.description'],
      ['web-search', 'webSearchEmulation.title', 'webSearchEmulation.description'],
    ] },
    { label: 'workspace.upstream', entries: [
      ['model-sync', 'workspace.modelSync'],
      ['billing-probe', 'upstreamBillingProbe.title', 'upstreamBillingProbe.description'],
      ['usage-refresh', 'workspace.upstreamUsage', 'ollamaCloudUsage.title', 'opencodeGoUsage.title'],
    ] },
  ],
  features: [{ entries: [
    ['feature-switches', 'workspace.productSwitches', 'features.channelMonitor.title', 'features.availableChannels.title', 'features.riskControl.enabled', 'features.affiliate.title', 'features.pluginManagement.title', 'site.backendMode'],
    ['web-tools', 'workspace.webTools', 'features.webChat.title', 'claudeWeb.title'],
  ] }],
  payment: [{ entries: [
    ['payment-rules', 'payment.title', 'payment.description'],
    ['payment-providers', 'workspace.paymentProviders'],
    ['recharge-bonus', 'workspace.rechargeBonus'],
  ] }],
  email: [{ entries: [
    ['smtp', 'smtp.title', 'smtp.description'],
    ['test-email', 'testEmail.title', 'testEmail.description'],
    ['notifications', 'workspace.notificationRules', 'subscriptionExpiryNotify.title', 'balanceNotify.title', 'quotaNotify.title'],
    ['email-templates', 'emailTemplates.title', 'emailTemplates.description'],
  ] }],
  backup: [{ entries: [] }],
}

export const settingsEntries = settingsTabs.flatMap(({ key }) =>
  settingsGroups[key].flatMap(({ entries }) => entries.map(([id, label, ...search]) => ({ id, label, search, tab: key }))),
)
