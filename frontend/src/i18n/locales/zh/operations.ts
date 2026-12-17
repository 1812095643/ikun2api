export default {
  connections: {
    title: '连接诊断', search: '查询', refresh: '刷新', request: '请求 ID', account: '账号 ID', user: '用户 ID', group: '分组 ID', model: '模型', start: '开始时间', end: '结束时间', state: '结果', transport: '连接方式', all: '全部', http: 'HTTP', websocket: 'WebSocket', time: '时间', duration: '总耗时', firstByte: '上游首字节', firstToken: '首字', timeline: '时间线', detail: '连接详情', summaryOnly: '此成功请求仅保存摘要', previous: '上一页', next: '下一页', page: '第 {page} 页', loadError: '暂时无法读取，请刷新重试', invalidRange: '请选择七天以内的有效时间范围', empty: '这个时间范围没有连接记录', dropped: '未采集 {count} 条', bytes: '传输', requestBytes: '请求', responseBytes: '响应', attempt: '上游尝试 {number}', reused: '复用连接', newConnection: '新建连接', status: '状态码', auth: '鉴权', routing: '路由与排队', upstream: '上游响应', canceled: '客户端已断开', body: '接收请求', write: '下行写入', truncated: '时间线已达到记录上限', noDetail: '暂无分段数据', connectionLifetime: '连接时长', trace: '跟踪 ID', auditConfirmed: '语境复核确认', auditCleared: '语境复核已排除',
    states: { completed: '已完成', failed: '请求异常', client_disconnected: '客户端断开', downstream_write_failed: '下行写入中断', incomplete: '未完整结束', unknown: '结束标记未确认', websocket_closed: '连接已关闭' },
    phases: { connection: '获取连接', dns: 'DNS', tcp: 'TCP', tls: 'TLS', request: '发送请求', waiting: '等待上游首字节', response: '读取上游响应', content_audit: '内容审计', ops_auth_latency_ms: '鉴权', ops_routing_latency_ms: '路由与排队', ops_upstream_latency_ms: '上游响应', ops_response_latency_ms: '响应处理', ops_openai_ws_queue_wait_ms: 'WS 排队', ops_openai_ws_conn_pick_ms: 'WS 获取连接' }
  },
  accountTimer: {
    schedules: '定时任务', timerHistory: '启停记录', mode: '执行方式', delay: '延时时长',
    pending: '待执行计划', nextRun: '下次执行',
    replaceRecurring: '保存后将替换当前的周期计划。',
    replaceOneShot: '保存后将取消待执行的单次启停计划。',
    replaceAction: '保存后将替换已有的{action}计划。',
    title: '定时启停', open: '定时启用', close: '定时停用', recurring: '周期时间段', relative: '延时', absolute: '指定时间', action: '执行操作', hours: '小时', minutes: '分钟', date: '日期', time: '时间', timezone: '时区', weekdays: '仅工作日', period: '启用时间段', addPeriod: '添加时间段', plan: '计划', history: '执行记录', noPlan: '暂无待执行计划', noHistory: '暂无执行记录', preview: '预览时间', save: '保存计划', cancel: '取消计划', loading: '读取中…', loadError: '暂时无法读取，请重试', saveError: '未能保存，请重试', saved: '计划已保存', cancelled: '计划已取消', conflict: '该时间已有相反操作，请修改执行时间', invalidTimezone: '请填写有效的 IANA 时区', datetime: '请填写有效的日期和时间', past: '请选择将来的时间', version: '计划已变化，请重新查看后保存', duration: '请填写有效的延时时间', dst: '该时间不存在或存在歧义，请换一个时间', invalid: '请检查时间、时区及启用时间段', confirmation: '时间已变化，请重新预览', recurringWindow: '{start}–{end}', previewAt: '{date} {time}（{zone}）',
    statuses: { scheduled: '已安排', replaced: '已更新', pending: '待执行', executed: '已执行', skipped: '已跳过', cancelled: '已取消', failed: '执行异常' },
    reasons: { admin_cancelled: '管理员已取消', manual_override: '管理员已手动调整', one_shot_schedule_override: '已改为单次计划', recurring_schedule_replaced: '已改为周期计划', recurring_schedule_override: '已改为周期计划', account_deleted: '账号已删除', account_inactive: '账号当前不可用', account_expired: '账号已过期', open_expired: '启用计划已过期', quality_paused: '账号处于质量隔离', temporary_pause: '账号处于冷却期', rate_limited: '账号限流中', overloaded: '账号过载中', oauth_admission_paused: '账号准入暂停', manual_pause: '管理员手动暂停', other_pause: '账号仍需保持暂停', execution_error: '执行暂不可用', cancelled: '管理员已取消' }
  }
}
