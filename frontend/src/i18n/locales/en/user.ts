import assistant from './assistant'
import teams from './teams'
import invoices from './invoices'
import operations from './operations'
import openaiServiceTiers from './openaiServiceTiers'
import business from './business'
import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import channelCards from './channelCards'
import batchImage from './batchImage'
import misc from './misc'
import sharedAdmin from './sharedAdmin'

export default {
  assistant,
  ...operations,
  openaiServiceTiers,
  business,
  adminAccessKeys,
  mcp,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...channelCards,
  ...batchImage,
  teams,
  invoices,
  ...misc,
  // 普通用户也会打开这些共享组件；保留原键，但不加载管理端语言包。
  admin: {
    ...sharedAdmin,
    users: { ...sharedAdmin.users, columnSettings: 'Column Settings', today: 'Today', total: 'Last 30d', platformBreakdown: 'Per-platform breakdown', platformOther: 'Other', roles: { user: 'User', admin: 'Admin' }, platformQuota: { cellNotConfigured: 'Not configured', windowDaily: 'Day', windowWeekly: 'Week', windowMonthly: 'Month' } },
  },
}
