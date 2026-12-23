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
      ['codex', 'gatewayForwarding.codexHardeningTitle'],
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
    ['channels', 'workspace.notificationChannels', 'workspace.channelsHint'],
    ['notifications', 'workspace.notificationRules', 'subscriptionExpiryNotify.title', 'balanceNotify.title', 'quotaNotify.title'],
    ['email-templates', 'emailTemplates.title', 'emailTemplates.description'],
  ] }],
  backup: [{ entries: [
    ['backup-s3', 'admin.backup.s3.title', 'admin.backup.s3.description', 'admin.backup.s3.bucket'],
    ['backup-images', 'admin.backup.imageStorage.title', 'admin.backup.imageStorage.description'],
    ['backup-schedule', 'admin.backup.schedule.title', 'admin.backup.schedule.description', 'admin.backup.archive.title'],
    ['backup-records', 'admin.backup.operations.title', 'admin.backup.operations.description', 'admin.backup.actions.restore'],
  ] }],
}

export const settingsEntries = settingsTabs.flatMap(({ key }) =>
  settingsGroups[key].flatMap(({ entries }) => entries.map(([id, label, ...search]) => ({ id, label, search, tab: key }))),
)

type FieldSearchEntry = [field: string, label: string, description?: string, ...aliases: string[]]

// 此处补充延迟挂载的备份项和常用别称。其他表单的字段和说明直接复用页面文案。
export const settingsSearchFields: Record<string, FieldSearchEntry[]> = {
  'feature-switches': [
    ['assistant-master', 'workspace.aiAssistant', undefined, 'AI助理', 'Agent', '煤胶羊', '蒸虾头', '助理配置', '助理并发', '对话保留天数'],
  ],
  codex: [
    ['codex-probe-template', 'gatewayForwarding.codexProbeTemplate', 'gatewayForwarding.codexProbeTemplateDesc', '打票', '降智', '探测模板', 'JSONL'],
    ['codex-modeltrace', 'modelTrace.title', 'modelTrace.description', '模型指纹', '指纹同步', 'fingerprint sync'],
    ['codex-auto-degradation-models', 'gatewayForwarding.codexAutoDegradationModels', 'gatewayForwarding.codexAutoDegradationModelsDesc', '指纹', 'fingerprint', 'ModelTrace'],
  ],
  channels: [
    ['settings-notification-channels', 'workspace.notificationChannels', 'workspace.channelsHint', 'Webhook', '飞书', '钉钉', '企业微信', 'Telegram', 'Lark', 'QQ', '机器人', '主动汇报'],
  ],
  smtp: [
    ['settings-smtp-host', 'smtp.host', 'smtp.description', 'SMTP Host', '发信服务器', '邮件服务器'],
  ],
  captcha: [
    ['settings-captcha-enabled', 'captcha.enable', 'captcha.enableHint', 'Turnstile', '腾讯天御', '阿里云验证码', '人机校验'],
  ],
  'payment-rules': [
    ['settings-payment-enabled', 'payment.enabled', 'payment.enabledHint', '支付总开关', '启用充值'],
  ],
  'backup-s3': [
    ['backup-s3-endpoint', 'admin.backup.s3.endpoint', undefined, 'S3 Endpoint', 'Cloudflare R2'],
    ['backup-s3-region', 'admin.backup.s3.region', undefined, 'AWS Region'],
    ['backup-s3-bucket', 'admin.backup.s3.bucket', undefined, 'bucket', 'S3 存储桶'],
    ['backup-s3-prefix', 'admin.backup.s3.prefix'],
    ['backup-s3-access-key', 'admin.backup.s3.accessKeyId', undefined, 'access', 'access_key_id', 'AK', '访问密钥 ID'],
    ['backup-s3-secret', 'admin.backup.s3.secretAccessKey', undefined, 'secret_access_key', 'SK', '访问密钥'],
    ['backup-s3-path-style', 'admin.backup.s3.forcePathStyle', undefined, 'path style'],
  ],
  'backup-images': [
    ['backup-images-enabled', 'admin.backup.imageStorage.enabled', 'admin.backup.imageStorage.description'],
    ['backup-image-reuse-s3', 'admin.backup.imageStorage.reuseBackupS3'],
    ['backup-image-bucket', 'admin.backup.imageStorage.bucket', 'admin.backup.imageStorage.bucketInherited'],
    ['backup-image-prefix', 'admin.backup.imageStorage.prefix'],
    ['backup-image-url', 'admin.backup.imageStorage.publicBaseUrl', 'admin.backup.imageStorage.publicBaseUrlPlaceholder'],
    ['backup-image-expiry', 'admin.backup.imageStorage.presignExpiryHours'],
  ],
  'backup-schedule': [
    ['backup-schedule-enabled', 'admin.backup.schedule.enabled'],
    ['backup-cron', 'admin.backup.schedule.cronExpr', 'admin.backup.schedule.cronHint'],
    ['backup-retain-days', 'admin.backup.schedule.retainDays', 'admin.backup.schedule.retainDaysHint'],
    ['backup-retain-count', 'admin.backup.schedule.retainCount', 'admin.backup.schedule.retainCountHint'],
    ['backup-archive-title', 'admin.backup.archive.title', 'admin.backup.archive.independentHint'],
    ['backup-archive-dates', 'admin.backup.archive.dates', 'admin.backup.archive.datesHint', '月末'],
  ],
}

export const settingsSearchFallbacks: Partial<Record<string, string>> = {
  'backup-archive-dates': 'backup-archive-enabled',
}
