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
    users: { ...sharedAdmin.users, columnSettings: '列设置', today: '今日', total: '近30天', platformBreakdown: '按平台拆分', platformOther: '其他', roles: { user: '用户', admin: '管理员' }, platformQuota: { cellNotConfigured: '未配置', windowDaily: '日', windowWeekly: '周', windowMonthly: '月' } },
  },
}
