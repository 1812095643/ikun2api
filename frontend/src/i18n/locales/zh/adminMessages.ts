import adminTeams from './admin/teams'
import admin from './admin'

export default { admin: { ...admin, ...adminTeams } }
