import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import audit from './audit'
import promptAudit from './promptAudit'
import plugins from './plugins'
import userRequestAudit from './userRequestAudit'
import pool from './pool'
import businessReport from './businessReport'

export default {
  securityAudit: {
    moreFilters: 'More filters',
    runtime: 'Runtime',
    unavailable: 'Data could not be loaded.',
    resultCount: '{count} results',
    selectedGroups: '{count} groups selected',
    selected: '{count} selected',
    live: 'Active',
    settings: 'Audit settings',
    archiveSettings: 'Capture and storage',
    requests: 'User requests',
    models: 'Models and rules',
    moderationModels: 'Category scoring and moderation',
    promptModels: 'Guard decisions and prompt events',
    modelScope: 'These rules apply independently. Switching models does not change credentials, thresholds, or blocking rules in the other audit flow.',
    discard: 'Clear selection',
    editingEngine: 'Model to edit',
    engineWillRun: 'Active engine after saving: {engine}',
    useEngine: 'Activate this engine on save',
    policy: {
      entry: 'General settings',
      title: 'Security audit settings',
      gateway: 'Gateway enforcement',
      allowlist: 'Risk control allowlist',
      allowlistHint: 'Allowlisted users are exempt from automatic bans and local blocking. Upstream restrictions still apply.',
      sessionBlock: 'Block sessions after an upstream cyber policy rejection',
      sessionBlockHint: 'Applies only to sessions rejected by cyber_policy. Other sessions on the same key are unaffected.',
      duration: 'Block duration (seconds)',
      durationInvalid: 'Enter a positive whole number of seconds.',
      operationLogs: 'Operation logs',
      retention: 'Retention (days)',
      retentionHint: 'Expired logs are cleaned up automatically. Set to 0 to keep them indefinitely.',
      retentionInvalid: 'Enter 0 or a positive whole number.',
      loadError: 'Unable to load audit settings. Try again.',
      saveError: 'Unable to save audit settings. Try again.',
    },
  },
  ...overview,
  ...channels,
  ...accounts,
  ...resources,
  ...ops,
  ...settings,
  ...audit,
  ...promptAudit,
  ...plugins,
  ...userRequestAudit,
  ...pool,
  ...businessReport,
}
