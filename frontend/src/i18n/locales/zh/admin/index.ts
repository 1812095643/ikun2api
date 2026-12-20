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
    moreFilters: '更多筛选',
    runtime: '运行状态',
    unavailable: '暂未读取到数据。',
    resultCount: '共 {count} 条',
    selectedGroups: '已选 {count} 个分组',
    selected: '已选 {count} 项',
    live: '已生效',
    settings: '审计设置',
    archiveSettings: '记录与存储',
    requests: '用户请求',
    models: '模型与规则',
    moderationModels: '分类打分与内容处置',
    promptModels: 'Guard 判定与提示词事件',
    modelScope: '两套规则独立生效。切换模型不会同步修改另一套审核的凭据、阈值或拦截策略。',
    discard: '取消选择',
    editingEngine: '编辑模型',
    engineWillRun: '保存后生效：{engine}',
    useEngine: '保存后启用此引擎',
    policy: {
      entry: '通用设置',
      title: '安全审计通用设置',
      gateway: '网关处置',
      allowlist: '风控白名单',
      allowlistHint: '白名单用户不触发自动封禁或本地屏蔽，上游限制仍有效。',
      sessionBlock: '上游网络安全命中后屏蔽会话',
      sessionBlockHint: '仅对 cyber_policy 命中的会话生效，同一个 Key 的其他会话不受影响。',
      duration: '屏蔽时长（秒）',
      durationInvalid: '请输入大于 0 的整数秒数。',
      operationLogs: '操作日志',
      retention: '保留天数',
      retentionHint: '到期自动清理，0 表示永久保留。',
      retentionInvalid: '请输入 0 或正整数。',
      loadError: '暂时无法读取审计设置，请重试。',
      saveError: '暂时无法保存审计设置，请重试。',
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
