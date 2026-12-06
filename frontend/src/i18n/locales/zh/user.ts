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

export default {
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
  admin: {
    dashboard: { timeRange: '时间范围', granularity: '粒度', day: '按天', hour: '按小时' },
    usage: { allTypes: '全部类型', group: '分组', billingType: '计费类型', billingMode: '计费模式', allBillingTypes: '全部计费类型', billingTypeBalance: '钱包余额', billingTypeSubscription: '订阅套餐', allBillingModes: '全部计费模式', billingModeToken: '按量', billingModePerRequest: '按次', billingModeImage: '按次(图片)', billingModeVideo: '按次(视频)', allGroups: '全部分组', allModels: '全部模型' },
    users: { columnSettings: '列设置', today: '今日', total: '近30天', platformBreakdown: '按平台拆分', platformOther: '其他', roles: { user: '用户', admin: '管理员' }, platformQuota: { cellNotConfigured: '未配置', windowDaily: '日', windowWeekly: '周', windowMonthly: '月' } },
    pool: { title: '用户视图展示' },
  },
}
