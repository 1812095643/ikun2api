import sharedAdmin from '../sharedAdmin'

export default {
  pool: {
    ...sharedAdmin.pool,
    groupScopeHint: '可多选；未选则不限分组。',
    updatedAt: '更新于 {time}',
    autoRefresh: '自动刷新间隔',
    refreshOff: '暂停自动刷新',
    refreshEvery: '每 {seconds} 秒刷新',
    refreshPaused: '自动刷新已暂停，可手动刷新',
    displaySettings: '展示设置',
    moreFilters: '更多筛选',
    settingsSaved: '号池展示设置已保存',
    saving: '保存中…',
    extra: {
      ...sharedAdmin.pool.extra,
      synthetic: {
        title: '用户视图展示',
        count: '合成账号数量',
        countHint: '0 表示关闭，最多 50 个。',
        banned: '其中封禁数量',
        platform: '合成账号平台',
        visibleGroup: '用户可见分组',
        save: '保存设置',
        loadFailed: '读取号池展示设置失败',
        saveFailed: '保存号池展示设置失败',
        noRequests: '合成账号没有请求流水',
      },
      capacity: '容量',
      window5h: '5 小时',
      window7d: '7 天',
      windowRequests: '{n} 次',
      windowResetsAt: '重置 {time}',
      windowCostLimitHint: '5 小时窗口费用限额',
      reasoningEffort: '推理强度',
      userAgent: 'User-Agent',
      ipAddress: 'IP',
      quotaWarningShort: '限额已满仍可调度',
      quotaWarning: {
        quota_exceeded_but_schedulable: '配额已用尽，但账号仍在被调度（quota_* 未拦截该账号类型）',
        window_cost_exceeded_but_schedulable: '5 小时窗口费用已达上限，但账号仍在被调度',
        window_rejected_but_schedulable: '上游 5 小时窗口已拒绝，但账号仍在被调度',
        window_exhausted_but_schedulable: '上游 5 小时额度已用满，但账号仍在被调度'
      }
    },

    // 普通用户视角：只看得到自己用过的账号，且不暴露内部调度字段。
    user: {
      ...sharedAdmin.pool.user,
      title: '实时号池',
      overview: {
        accounts: '我用过的账号',
        accountsHint: '其中 {active} 个当前正常',
      },
    },

    overview: {
      accounts: '账号总数',
      schedulable: '可调度',
      inUse: '当前并发',
      todayRequests: '今日请求',
      todayTokens: '今日 Tokens',
      todayCost: '今日费用',
      weekRequests: '近 7 天请求',
      activeHint: '活跃 {active} · 异常 {error} · 停用 {disabled}',
      weekRequestsHint: '含今日',
    },

    filters: {
      ...sharedAdmin.pool.filters,
      search: '关键字',
      searchPlaceholder: '账号名称 / 备注',
      type: '类型',
      status: '状态',
      allPlatform: '全部平台',
      allType: '全部类型',
      allStatus: '全部状态',
      group: '分组',
      allGroups: '全部分组',
    },

    columns: {
      ...sharedAdmin.pool.columns,
      platformType: '平台 / 类型',
      groups: '分组',
      todayRequests: '今日请求',
      todayTokens: '今日 Tokens',
      todayCost: '今日费用',
      rateMultiplier: '倍率',
      priority: '优先级',
      lastUsed: '最近使用',
      availability: '可用性',
      actions: '操作',
    },

    status: sharedAdmin.pool.status,

    availability: {
      normal: '正常',
      rateLimited: '限流至 {time}',
      overload: '过载至 {time}',
      tempUnschedulable: '暂不可调度至 {time}',
      notScheduled: '未参与调度',
      never: '从未使用',
      detail: '可用性详情',
    },

    actions: {
      requests: '请求流水',
    },

    empty: '号池中暂无匹配的账号',
    loadFailed: '加载号池账号失败',
    overviewFailed: '加载号池概览失败',

    dialog: {
      title: '账号 #{id} 近期请求',
      empty: '该账号在所选时间范围内没有请求',
      loadFailed: '加载账号请求流水失败',
      columns: {
        time: '时间',
        model: '模型',
        endpoint: '端点',
        tokens: '输入 / 输出',
        cost: '费用',
        duration: '耗时',
        requestId: '请求 ID',
      },
    },

    usage: {
      ...sharedAdmin.pool.usage,
      title: '号池使用记录',
      userTitle: '我的号池使用记录',
      filters: {
        accountId: '账号 ID',
        userId: '用户 ID',
        apiKeyId: '密钥 ID',
        model: '模型',
        requestId: '请求 ID',
        accountPlaceholder: '精确匹配',
        modelPlaceholder: '搜索模型名称',
        requestIdPlaceholder: '完整或前缀',
      },
      columns: {
        ...sharedAdmin.pool.usage.columns,
        account: '账号',
        platform: '平台',
        upstreamModel: '上游模型',
        user: '用户',
        apiKey: '密钥',
        tokens: '输入 / 输出',
        cost: '费用',
        duration: '耗时',
        requestId: '请求 ID',
      },
      accountDeleted: '账号已删除',
      noSnapshot: '无快照',
      loadFailed: '加载号池使用记录失败',
    },
  },
}
