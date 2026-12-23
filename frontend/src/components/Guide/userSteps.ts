import { userMenuPath } from '@/components/layout/userSidebarGroups'

export interface UserTourPage {
  path: string
  label: string
  external?: boolean
}

interface Guide {
  id: string
  target: string
  drawer?: 'create' | 'connect'
  interactive?: boolean
}

export interface UserTourStep extends Guide {
  path?: string
  label?: string
  menu?: boolean
  chapter?: boolean
}

// 先完成一次接入，再按实际用途介绍工作台、监控、账户服务。找不到模型或没有密钥也可以继续。
const pages: Record<string, Guide[]> = {
  '/dashboard': [
    { id: 'dashboard', target: '.dash-page--personal .dash-section' },
    { id: 'checkin', target: '[data-tour="dashboard-checkin"]' },
  ],
  '/model-square': [{ id: 'models', target: '[data-tour="model-catalog-toolbar"]' }],
  '/purchase': [{ id: 'purchase', target: '.billing-topbar, .redeem-code-form, .billing-account' }],
  '/keys': [
    { id: 'create', target: '[data-tour="keys-create-btn"]', interactive: true },
    { id: 'keyName', target: '[data-tour="key-form-name"]', drawer: 'create', interactive: true },
    { id: 'keyFunding', target: '.keys-editor-fields', drawer: 'create', interactive: true },
    { id: 'keyProvider', target: '[data-tour="key-form-provider"]', drawer: 'create', interactive: true },
    { id: 'keyGroup', target: '#key-form-group .picker-results', drawer: 'create', interactive: true },
    { id: 'keyDetail', target: '#key-form-group .group-detail', drawer: 'create', interactive: true },
    { id: 'keyLimits', target: '.keys-advanced', drawer: 'create' },
    { id: 'keySubmit', target: '[data-tour="key-form-submit"]', drawer: 'create', interactive: true },
    { id: 'connect', target: '[data-tour="keys-connect-button"]', drawer: 'connect', interactive: true },
  ],
  '/usage': [{ id: 'usage', target: '[data-tour="usage-records-head"]' }],
  '/teams': [{ id: 'teams', target: '.team-list-controls' }],
  '/available-channels': [{ id: 'channels', target: '.layout-toolbar' }],
  '/monitor': [{ id: 'monitor', target: '.channel-toolbar' }],
  '/pool': [{ id: 'pool', target: '[data-tour="user-page-content"] [role="tablist"]' }],
  '/reset-monitor': [{ id: 'resetMonitor', target: '.reset-feed-toolbar' }],
  '/chat': [{ id: 'chat', target: '.chat-shell .compose-wrap' }],
  '/image-studio': [{ id: 'studio', target: '[data-tour="sidebar-image-studio"]', interactive: true }],
  '/batch-image': [{ id: 'batch', target: '.layout-toolbar' }],
  '/news': [{ id: 'news', target: '.news-toolbar' }],
  '/orders': [{ id: 'orders', target: '.ikun-billing-history .ikun-page-switcher' }],
  '/affiliate': [{ id: 'affiliate', target: '.affiliate-share, .affiliate-state' }],
  '/lottery': [{ id: 'lottery', target: '[data-tour="lottery-tabs"]' }],
  '/tickets': [{ id: 'tickets', target: '.ikun-ticket-toolbar' }],
  '/profile': [{ id: 'profile', target: '.profile-tabs .ant-tabs-nav' }],
}

export function getUserSteps(items: readonly UserTourPage[], menuVisible: (path: string) => boolean): UserTourStep[] {
  const steps: UserTourStep[] = []
  const available = new Map(items.filter(item => menuVisible(item.path)).map(item => [userMenuPath(item.path), item]))
  for (const path of new Set([...Object.keys(pages), ...available.keys()])) {
    const page = available.get(path)
    if (!page) continue
    const label = page.label
    // 独立画布在新标签页打开，不让引导替用户跳走或执行任务。
    if (page.external || path === '/image-studio') {
      steps.push({ ...pages['/image-studio'][0], path, label, menu: true, chapter: true })
      continue
    }
    steps.push({ id: 'navigate', target: '', path, label, menu: true, chapter: true, interactive: true })
    const guides = pages[path] ?? [{ id: 'custom', target: '.custom-page-layout' }]
    for (const guide of guides) steps.push({ ...guide, path, label })
  }
  if (menuVisible('/announcements')) {
    steps.push(
      { id: 'announcements', target: '[data-tour="header-announcements"]', menu: true, interactive: true },
      { id: 'notices', target: '.announcement-panel-tools' },
    )
  }
  if (menuVisible('/tutorial')) {
    steps.push({ id: 'tutorial', target: '[data-tour="sidebar-tutorial"]', menu: true, interactive: true })
  }
  steps.push({ id: 'account', target: '[data-tour="header-user-menu"]', menu: true })
  return steps
}
