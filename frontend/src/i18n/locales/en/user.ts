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
    dashboard: { timeRange: 'Time Range', granularity: 'Granularity', day: 'Day', hour: 'Hour' },
    usage: { allTypes: 'All Types', group: 'Group', billingType: 'Billing Type', billingMode: 'Billing Mode', allBillingTypes: 'All Billing Types', billingTypeBalance: 'Balance', billingTypeSubscription: 'Subscription', allBillingModes: 'All Billing Modes', billingModeToken: 'Token', billingModePerRequest: 'Per Request', billingModeImage: 'Image', billingModeVideo: 'Video', allGroups: 'All Groups', allModels: 'All Models' },
    users: { columnSettings: 'Column Settings', today: 'Today', total: 'Last 30d', platformBreakdown: 'Per-platform breakdown', platformOther: 'Other', roles: { user: 'User', admin: 'Admin' }, platformQuota: { cellNotConfigured: 'Not configured', windowDaily: 'Day', windowWeekly: 'Week', windowMonthly: 'Month' } },
    pool: { title: 'User-facing display' },
  },
}
