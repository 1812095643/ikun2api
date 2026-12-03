import teams from './teams'
import invoices from './invoices'
import adminTeams from './admin/teams'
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
import admin from './admin'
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
  admin: { ...admin, ...adminTeams },
  ...misc,
}
