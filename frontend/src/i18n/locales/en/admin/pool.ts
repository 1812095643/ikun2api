import sharedAdmin from '../sharedAdmin'

export default {
  pool: {
    ...sharedAdmin.pool,
    groupScopeHint: 'Select multiple groups. None selected means all groups.',
    updatedAt: 'Updated {time}',
    autoRefresh: 'Automatic refresh interval',
    refreshOff: 'Pause auto refresh',
    refreshEvery: 'Every {seconds} seconds',
    refreshPaused: 'Auto refresh is paused. Refresh manually.',
    displaySettings: 'Display settings',
    moreFilters: 'More filters',
    settingsSaved: 'Pool display settings saved',
    saving: 'Saving…',
    extra: {
      ...sharedAdmin.pool.extra,
      synthetic: {
        title: 'User-facing display',
        count: 'Synthetic accounts',
        countHint: '0 to disable. Up to 50.',
        banned: 'Of which banned',
        platform: 'Synthetic platform',
        visibleGroup: 'Visible group',
        save: 'Save settings',
        loadFailed: 'Failed to load pool display settings',
        saveFailed: 'Failed to save pool display settings',
        noRequests: 'Synthetic accounts have no request log',
      },
      capacity: 'Capacity',
      window5h: '5h',
      window7d: '7d',
      windowRequests: '{n} req',
      windowResetsAt: 'resets {time}',
      windowCostLimitHint: '5h window cost limit',
      reasoningEffort: 'Reasoning',
      userAgent: 'User-Agent',
      ipAddress: 'IP',
      quotaWarningShort: 'Limit full but schedulable',
      quotaWarning: {
        quota_exceeded_but_schedulable: 'Quota exhausted, yet this account is still being scheduled (quota_* does not gate this account type)',
        window_cost_exceeded_but_schedulable: '5h window cost is at its limit, yet this account is still being scheduled',
        window_rejected_but_schedulable: 'Upstream rejected the 5h window, yet this account is still being scheduled',
        window_exhausted_but_schedulable: 'Upstream 5h usage is exhausted, yet this account is still being scheduled'
      }
    },

    // Regular-user view: only the accounts they actually used, no internal scheduling fields.
    user: {
      ...sharedAdmin.pool.user,
      title: 'My pool usage',
      overview: {
        accounts: 'Accounts I used',
        accountsHint: '{active} currently healthy',
      },
    },

    overview: {
      accounts: 'Accounts',
      schedulable: 'Schedulable',
      inUse: 'In flight',
      todayRequests: 'Requests today',
      todayTokens: 'Tokens today',
      todayCost: 'Cost today',
      weekRequests: 'Requests (7d)',
      activeHint: 'Active {active} · Error {error} · Disabled {disabled}',
      weekRequestsHint: 'Includes today',
    },

    filters: {
      ...sharedAdmin.pool.filters,
      search: 'Keyword',
      searchPlaceholder: 'Account name / notes',
      type: 'Type',
      status: 'Status',
      allPlatform: 'All platforms',
      allType: 'All types',
      allStatus: 'All statuses',
      group: 'Group',
      allGroups: 'All groups',
    },

    columns: {
      ...sharedAdmin.pool.columns,
      platformType: 'Platform / Type',
      groups: 'Groups',
      todayRequests: 'Requests today',
      todayTokens: 'Tokens today',
      todayCost: 'Cost today',
      rateMultiplier: 'Multiplier',
      priority: 'Priority',
      lastUsed: 'Last used',
      availability: 'Availability',
      actions: 'Actions',
    },

    status: sharedAdmin.pool.status,

    availability: {
      normal: 'Normal',
      rateLimited: 'Rate limited until {time}',
      overload: 'Overloaded until {time}',
      tempUnschedulable: 'Unschedulable until {time}',
      notScheduled: 'Not participating in scheduling',
      never: 'Never used',
      detail: 'Availability detail',
    },

    actions: {
      requests: 'Requests',
    },

    empty: 'No accounts match the current filters',
    loadFailed: 'Failed to load pool accounts',
    overviewFailed: 'Failed to load pool overview',

    dialog: {
      title: 'Recent requests for account #{id}',
      empty: 'This account has no requests in the selected time range',
      loadFailed: 'Failed to load account requests',
      columns: {
        time: 'Time',
        model: 'Model',
        endpoint: 'Endpoint',
        tokens: 'In / Out',
        cost: 'Cost',
        duration: 'Duration',
        requestId: 'Request ID',
      },
    },

    usage: {
      ...sharedAdmin.pool.usage,
      title: 'Pool Usage Records',
      userTitle: 'My pool usage records',
      filters: {
        accountId: 'Account ID',
        userId: 'User ID',
        apiKeyId: 'Key ID',
        model: 'Model',
        requestId: 'Request ID',
        accountPlaceholder: 'Exact match',
        modelPlaceholder: 'e.g. claude-sonnet-4-5',
        requestIdPlaceholder: 'Full value or prefix',
      },
      columns: {
        ...sharedAdmin.pool.usage.columns,
        account: 'Account',
        platform: 'Platform',
        upstreamModel: 'Upstream model',
        user: 'User',
        apiKey: 'Key',
        tokens: 'In / Out',
        cost: 'Cost',
        duration: 'Duration',
        requestId: 'Request ID',
      },
      accountDeleted: 'Account deleted',
      noSnapshot: 'No snapshot',
      loadFailed: 'Failed to load pool usage records',
    },
  },
}
