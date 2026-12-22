package agenttools

import "sort"

// PageCoverage 记录管理员页面在 Agent 中的开放范围。ManualFunctions 不是遗漏，
// 而是明确告诉协调器这些动作必须回到页面人工完成，不能通过聊天绕过现有安全门槛。
type PageCoverage struct {
	Page            string   `json:"page"`
	Label           string   `json:"label"`
	Route           string   `json:"route"`
	Aliases         []string `json:"aliases,omitempty"`
	ToolNames       []string `json:"tool_names"`
	ManualFunctions []string `json:"manual_functions,omitempty"`
	ManualRoutes    []string `json:"manual_routes,omitempty"`
}

// Coverage 返回当前管理员菜单的工具覆盖清单。工具名称从 Catalog 动态生成，
// 因此新增工具不会出现页面清单和实际注册表不一致。
func Coverage() []PageCoverage {
	labels := []struct {
		page, label, route string
		aliases            []string
		manual             []string
		manualRoutes       []string
	}{
		{"assistant", "AI 助理", "/admin/ai-assistant", nil, []string{"人物与模型设置、记忆、审批和任务授权仅允许管理员本人操作"}, nil},
		{"dashboard", "仪表盘", "/admin/dashboard", nil, []string{"批量回填聚合数据"}, nil},
		{"ops", "运维监控", "/admin/ops", []string{"/admin/connections", "/admin/audit-logs"}, []string{"修改监控阈值和全局开关", "清理系统日志", "处理需要改变系统状态的事件", "QPS WebSocket 实时流仅在运维页面查看"}, []string{"GET /admin/ops/ws/qps"}},
		{"users", "用户管理", "/admin/users", nil, []string{"创建用户", "改密码、角色或身份绑定", "批量禁用和余额变更"}, nil},
		{"teams", "团队管理", "/admin/teams", nil, []string{"团队余额、成员移除、解散团队"}, nil},
		{"groups", "分组管理", "/admin/groups", nil, []string{"创建、删除和批量修改分组", "直接发布倍率和路由变更"}, nil},
		{"accounts", "账号管理", "/admin/accounts", nil, []string{"导入、导出、查看或修改凭据", "重登、OAuth 授权和批量删除", "已停用的打票历史、事件、失效记录及节奏设置不提供工具"}, []string{"GET /admin/accounts/data", "GET /admin/accounts/:id/codex-ticket-invalidations/:event_id"}},
		{"account_vault", "资料与重登", "/admin/account-vault", nil, []string{"查看字段原文、导入含密资料、导出和删除", "执行重登和应用令牌"}, nil},
		{"account_warmup", "账号自动化", "/admin/accounts?panel=automation", []string{"/admin/account-warmup"}, []string{"修改自动化规则并立即运行"}, nil},
		{"pool", "实时号池", "/admin/pool", nil, []string{"改变号池展示和调度设置"}, nil},
		{"channels", "渠道管理", "/admin/channels/pricing", []string{"/admin/channels"}, []string{"创建、删除和修改渠道凭据", "直接覆盖渠道价格"}, nil},
		{"channel_pricing", "渠道定价", "/admin/channels/pricing", nil, []string{"同步上游价格和批量修改价格需审批"}, nil},
		{"model_metadata", "模型元数据", "/admin/channels/metadata", nil, []string{"查看、编辑及恢复模型广场元数据仅限管理员在页面操作"}, []string{"GET /admin/channels/model-metadata"}},
		{"channel_monitor", "渠道监控", "/admin/channels/monitor", nil, []string{"修改监控总开关和采集配置"}, nil},
		{"subscriptions", "订阅管理", "/admin/subscriptions", []string{"/admin/orders/plans"}, []string{"发放、暂停、撤销或恢复订阅"}, nil},
		{"payments", "订单管理", "/admin/orders", nil, []string{"退款、补发、支付渠道密钥和订单状态变更"}, nil},
		{"payment_overview", "支付概览", "/admin/orders/dashboard", nil, []string{"修改支付方式、套餐和收款配置"}, nil},
		{"invoices", "发票管理", "/admin/orders/invoices", nil, []string{"审核、驳回、上传发票和模板修改"}, nil},
		{"business_report", "经营报表", "/admin/business-report", nil, []string{"修改或作废成本记录、补录账号采购价"}, nil},
		{"receivables", "记账收款", "/admin/receivables", nil, []string{"收款、手工记账和冲销"}, nil},
		{"downstreams", "下游管理", "/admin/downstreams", nil, []string{"应用下游倍率和记账变更"}, nil},
		{"affiliates", "邀请返利", "/admin/affiliates", []string{"/admin/affiliates/invites", "/admin/affiliates/rebates", "/admin/affiliates/transfers"}, []string{"修改返利政策、提现和批量倍率"}, nil},
		{"lottery", "抽奖管理", "/admin/lottery", nil, []string{"发布、派奖和取消抽奖"}, nil},
		{"checkin", "签到管理", "/admin/checkin", nil, []string{"修改签到奖励和发放规则"}, nil},
		{"security_audit", "安全审计", "/admin/security-audit", []string{"/admin/user-request-audit", "/admin/risk-control", "/admin/prompt-audit"}, []string{"修改审计模型、Key、规则和清理审计记录", "原始审计导出文件需管理员在页面下载"}, []string{"GET /admin/user-request-audit/exports/:job_id/download"}},
		{"announcements", "公告管理", "/admin/announcements", nil, []string{"直接发布、删除或定向投放公告"}, nil},
		{"vouchers", "券码管理", "/admin/redeem", []string{"/admin/promo-codes"}, []string{"生成、兑换、作废和批量删除券码", "导出兑换码原文仅允许页面人工操作"}, []string{"GET /admin/redeem-codes/export"}},
		{"proxies", "IP 管理", "/admin/proxies", nil, []string{"导入导出代理原始认证信息、批量删除和绑定账号"}, []string{"GET /admin/proxies/data", "GET /admin/proxies/codex-ticket-pool"}},
		{"system", "系统管理", "/admin/system", nil, []string{"执行升级、回滚、重启和修改升级备份策略"}, nil},
		{"data_management", "数据管理", "/admin/data-management", nil, []string{"S3 凭据、备份目标和备份创建"}, nil},
		{"backup", "备份与恢复", "/admin/backups", nil, []string{"读取或修改 S3／图片存储密钥、下载、删除和恢复整库备份"}, []string{"GET /admin/backups/s3-config", "GET /admin/backups/image-storage", "GET /admin/backups/:id/download-url"}},
		{"plugins", "插件管理", "/admin/plugins", nil, []string{"上传、启用、禁用、安装和修改插件配置"}, []string{"GET /admin/plugins/:id/config"}},
		{"compliance", "合规确认", "/admin/compliance", nil, []string{"代表管理员接受部署合规承诺"}, nil},
		{"usage", "用量记录", "/admin/usage", nil, []string{"创建和取消清理任务"}, nil},
		{"settings", "系统设置", "/admin/settings", nil, []string{"SMTP、机器人、密钥、网关、功能开关和备份配置全部保留页面人工操作"}, []string{"GET /admin/settings", "GET /admin/settings/notifications/channels", "GET /admin/settings/admin-api-key", "GET /admin/settings/beta-policy", "GET /admin/settings/claude-telemetry", "GET /admin/settings/email-templates", "GET /admin/settings/email-templates/:event/:locale", "GET /admin/settings/openai-images-oauth-unavailable-cooldown", "GET /admin/settings/overload-cooldown", "GET /admin/settings/panel-rate-limit", "GET /admin/settings/rate-limit-429-cooldown", "GET /admin/settings/rectifier", "GET /admin/settings/registration-email-blacklist", "GET /admin/settings/stream-timeout", "GET /admin/settings/web-search-emulation"}},
		{"tickets", "工单管理", "/admin/tickets", nil, []string{"工单坐席配置、知识审核、人工接手和审稿发送", "关闭工单、删除附件和通知用户；坐席自动回复不属于群聊工具"}, nil},
		{"upstream_balances", "上游余额", "/admin/upstream-balances", nil, []string{"修改余额来源、监控和刷新策略"}, nil},
	}
	byPage := map[string][]string{}
	for _, tool := range Catalog() {
		byPage[tool.Page] = append(byPage[tool.Page], tool.Name)
	}
	result := make([]PageCoverage, 0, len(labels))
	for _, label := range labels {
		names := append([]string(nil), byPage[label.page]...)
		sort.Strings(names)
		result = append(result, PageCoverage{
			Page: label.page, Label: label.label, Route: label.route, Aliases: append([]string(nil), label.aliases...),
			ToolNames: names, ManualFunctions: append([]string(nil), label.manual...), ManualRoutes: append([]string(nil), label.manualRoutes...),
		})
	}
	return result
}
