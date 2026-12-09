import { DEFAULT_SITE_NAME } from '@/utils/branding'
import type { DriveStep } from 'driver.js'

export interface UserTourStep extends DriveStep {
  route?: string
  action?: 'click' | 'group'
  keyForm?: boolean
  announcement?: boolean
  mobileMenu?: boolean
  section?: string
}

interface PageGuide {
  path: string
  title: string
  description: string
  target?: string
  followup?: { title: string; description: string; target: string }
}

// 只编排真实用户页面；支付、领奖和创建密钥均由用户自行确认。
const pageGuides: PageGuide[] = [
  {
    path: '/dashboard',
    title: '查看账户概况',
    description: '这里可以查看余额、请求量和消费趋势。需要核对某次调用时，请打开「使用记录」。',
    followup: {
      title: '在仪表盘完成每日签到',
      description: '签到开放时，可在这里领取当日奖励。月历标记已签到日期，下方可核对累计天数、连续天数和领取记录。签到按北京时间每日 00:00 重置。',
      target: '[data-tour="dashboard-checkin"]',
    },
  },
  { path: '/model-square', title: '先确定模型和分组', description: '按服务商和分组筛选，切换美元、人民币或按量、按次计费，比较实付价和官方原价。点击「详情」查看支持的接口、上下文长度和功能；创建密钥时请选择相应分组。', target: '.catalog-toolbar' },
  { path: '/purchase', title: '充值、订阅与权益', description: '按站点开放的方式充值或购买套餐。持有兑换码时，切换到「兑换码充值」并粘贴完整码。到账记录统一在「账单管理」核对，已领取的套餐在「我的订阅」查看。' },
  { path: '/keys', title: '创建自己的 API 密钥', description: '每个密钥绑定一个分组，客户端通过它使用该分组的模型。下面请实际打开创建窗口，了解名称、服务商和分组的设置。', target: '[data-tour="keys-create-btn"]' },
  { path: '/usage', title: '查询每次调用和消费', description: '按时间、密钥和模型筛选记录，查看输入输出 Token、费用、耗时等详情。客户端报错时，先核对时间范围与对应记录，再联系管理员。' },
  { path: '/teams', title: '在团队空间管理共同用量', description: '创建或接受邀请后进入团队。使用团队密钥时从团队钱包扣费，可复制自己的完整密钥；成员、邀请、用量和钱包分开查看。管理员可在「用量」按日期和成员筛选。' },
  { path: '/available-channels', title: '确认可用渠道', description: '这里列出当前账号可以使用的渠道和分组。先确认模型、计价和额度，再为客户端选择相应密钥。' },
  { path: '/monitor', title: '区分本站渠道和厂商状态', description: '页面展示本站渠道的监测结果。点击刷新旁的「官方状态」查看模型厂商的公告和状况；排查单次调用时，再到「使用记录」核对。', target: '[data-tour="official-status"]' },
  { path: '/orders', title: '核对订单和发票', description: '在「账单管理」查看充值与购买记录，勾选可开票的订单后提交申请。到「我的发票」查看办理进度，也可以在「常用抬头」保存开票信息。' },
  { path: '/affiliate', title: '邀请好友', description: '复制专属邀请链接或邀请码发给好友。这里可以查看邀请记录、返利和可用收益；转入余额前请先核对金额与规则。' },
  { path: '/lottery', title: '参与抽奖与每日盲盒', description: '从「抽奖大厅」查看活动条件和开奖时间，在「我的参与」和「中奖记录」核对结果。第四个页签「每日盲盒」独立展示本场奖池、价格、概率和开盒记录；参与前请先签到并核对当日消费条件。', target: '[data-tour="lottery-tabs"]' },
  { path: '/tickets', title: '通过工单获得帮助', description: '点击新建工单描述问题，可附上时间、模型和报错截图。每人每天可新建一单，同一问题请在原工单继续回复；管理员来信也在这里查看，侧边栏红点提示未读消息。' },
  { path: '/news', title: '阅读时事新闻', description: '查看新闻列表，按来源或关键词寻找内容，点击新闻阅读详情。这里只浏览信息，不需要配置 API 密钥。' },
  { path: '/reset-monitor', title: '查看 FUCK TIBO 监测', description: '这里展示额度重置相关的监测信息。可切换页面提供的分类和刷新查看，具体状态以当前监测结果为准。' },
  { path: '/batch-image', title: '批量生图', description: '选择可用密钥和模型，填写提示词、数量等参数后再提交任务。任务会实际调用模型并产生消费，引导期间只需了解输入与结果区域。' },
]

const navSelector = (path: string) => `[data-tour-path="${path.replace(/["\\]/g, '\\$&')}"]`
const escapeHtml = (value: string) => value.replace(/[&<>"']/g, char => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char]!)

export function getUserSteps(t: (key: string) => string, siteName = DEFAULT_SITE_NAME): UserTourStep[] {
  const mobile = !!document.querySelector('.ikun-mobile-menu-trigger')
  const accountMenu = mobile ? '左上角导航菜单中的「我的账户」' : '头像菜单'
  const steps: UserTourStep[] = [{
    popover: {
      title: `开始使用 ${escapeHtml(siteName.trim() || DEFAULT_SITE_NAME)}`,
      description: `接下来会带您进入实际页面，重点练习创建密钥和选择分组，再了解充值、用量与其他功能。请点击高亮入口继续，可随时关闭并从${accountMenu}重新开始。`,
      nextBtnText: '开始操作',
    },
  }]

  const customPages: PageGuide[] = Array.from(document.querySelectorAll<HTMLElement>('[data-tour-path^="/custom/"]')).map(nav => ({
    path: nav.dataset.tourPath!,
    title: escapeHtml(nav.querySelector('.sidebar-label')?.textContent?.trim() || '自定义页面'),
    description: '这里展示管理员提供的扩展内容，请按照本页说明使用。页面后续更新时，可通过侧边栏提示重新查看。',
  }))
  for (const page of [...pageGuides, ...customPages]) {
    const nav = document.querySelector<HTMLElement>(navSelector(page.path))
    if (!nav) continue
    const label = nav.querySelector('.sidebar-label')?.textContent?.trim() || page.title
    steps.push({
      element: navSelector(page.path),
      route: page.path,
      action: 'click',
      section: label,
      popover: { title: `进入${escapeHtml(label)}`, description: `请点击高亮的「${escapeHtml(label)}」，进入页面后继续操作。`, side: 'right', showButtons: ['previous', 'close'] },
    }, {
      element: page.target || '[data-tour="user-page-content"]',
      route: page.path,
      section: label,
      popover: { title: page.title, description: page.description, side: 'bottom' },
    })

    if (page.followup) {
      const { target, title, description } = page.followup
      steps.push({ element: target, route: page.path, section: label, popover: { title, description, side: 'bottom' } })
    }

    if (page.path === '/keys') {
      steps.pop()
      steps.push(
        { element: '[data-tour="keys-create-btn"]', route: '/keys', action: 'click', section: label,
          popover: { title: '点击「创建密钥」', description: page.description, side: 'bottom', showButtons: ['previous', 'close'] } },
        { element: '[data-tour="key-form-name"]', route: '/keys', keyForm: true, section: label,
          popover: { title: '1. 为密钥命名', description: '填写便于区分用途的名称，例如「日常对话」或「代码助手」。这只是本站的备注名称，不是模型名称。填写后点击下一步。', side: 'bottom' } },
        { element: '[data-tour="key-form-provider"]', route: '/keys', keyForm: true, section: label,
          popover: { title: '2. 选择服务商', description: '请点击准备使用的服务商卡片。它会筛选下面的可选分组；不可选的卡片表示当前没有可用分组。选择后点击下一步。', side: 'bottom' } },
        { element: '[data-tour="key-form-group"]', route: '/keys', keyForm: true, action: 'group', section: label,
          popover: { title: '3. 选择一个分组', description: '请展开下拉框并点击一个可用分组。核对模型支持范围、计费倍率和订阅类型，选中后引导会继续。如果没有可用分组，可返回调整服务商或关闭引导联系管理员。', side: 'bottom', showButtons: ['previous', 'close'] } },
        { element: '[data-tour="key-form-submit"]', route: '/keys', keyForm: true, section: label,
          popover: { title: '4. 确认后创建', description: '名称和分组确认无误后，选择「普通余额」或「通用订阅」计费。订阅用尽、达限或到期后会停止，不会扣余额。核对后可点击「创建」保存；额度、有效期和 IP 限制按需要设置。若暂时不创建，点击「先了解导入」即可继续。', side: 'top', nextBtnText: '先了解导入' } },
        { element: '[data-tour="keys-connect-help"]', route: '/keys', section: label,
          popover: { title: '5. 将密钥接入客户端', description: '创建成功后，在列表复制自己的 API Key。客户端填写本站提供的 API 地址、API Key 和所选分组支持的模型；需要导入配置时，使用密钥行的配置或导入操作。不同客户端的地址格式请按新手教程设置，不要把密钥发给他人。', side: 'bottom' } },
      )
    }
  }

  if (document.querySelector('[data-tour="header-announcements"]')) steps.push(
    { element: '[data-tour="header-announcements"]', action: 'click', announcement: true, mobileMenu: true,
      popover: { title: '打开公告', description: '请点击高亮的「公告」，打开消息列表。', side: 'bottom', showButtons: ['previous', 'close'] } },
    { element: '[data-tour="announcements-panel"]', announcement: true, mobileMenu: true,
      popover: { title: '阅读通知和历史公告', description: '点击公告查看详情，打开后会标记已读。「公告」旁的数字表示未读数量。', side: 'bottom' } },
  )
  const extras = [
    { selector: '[data-tour="sidebar-image-studio"]', title: '打开生图工作室', description: '点击这里会在新标签页打开独立生图工作室。按工作室页面选择模型、填写提示词并查看作品；提交生成任务前请核对费用。' },
    { selector: '[data-tour="header-user-menu"]', mobileMenu: true, title: '管理个人资料', description: `打开${accountMenu}后选择「个人资料」，即可维护账号信息和安全设置。也可以在同一菜单中重新查看新手引导。` },
    { selector: '[data-tour="sidebar-tutorial"]', title: '需要详细步骤时查看教程', description: '侧栏底部的「新手教程」会在新标签页打开完整文档，包含网站使用、购买兑换、客户端导入和团队空间等操作说明。' },
  ]
  for (const extra of extras) {
    if (document.querySelector(extra.selector)) steps.push({ element: extra.selector, mobileMenu: extra.mobileMenu, popover: { title: extra.title, description: extra.description, side: 'bottom' } })
  }
  steps.push({ popover: { title: '可以开始使用了', description: '使用顺序是：确认模型与分组 → 准备余额或订阅 → 创建密钥 → 按教程接入客户端。调用后到用量查看记录，有问题在同一工单继续沟通。', nextBtnText: t('onboarding.finishTour') } })
  return steps
}
