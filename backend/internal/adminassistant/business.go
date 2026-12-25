package adminassistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

type businessKey struct{}
type businessIdentity struct {
	session                                                  Session
	agent, task, conversation, operation, tool, method, path string
}

// 私有路由没有监听端口。身份只能由协调器在本进程注入，不能从请求头或模型参数继承。
func (r *Runtime) BusinessGuard(c *gin.Context) {
	b, ok := c.Request.Context().Value(businessKey{}).(businessIdentity)
	if !ok || !r.Enabled() || r.disabled.Load() || !isAgent(b.agent) || b.path != c.FullPath() || b.method != c.Request.Method || b.session.check(c.Request.Context(), r.auth) != nil || r.checkIM(c.Request.Context(), b.session) != nil {
		c.AbortWithStatus(403)
		return
	}
	if b.session.binding != "" {
		r.imGate.RLock()
		defer r.imGate.RUnlock()
		if r.checkIM(c.Request.Context(), b.session) != nil {
			c.AbortWithStatus(403)
			return
		}
	}
	spec, registered := agenttools.Find(b.tool)
	if !registered || (isTicketVisual(b.tool) && b.session.binding != "") || spec.Path != b.path || spec.Method != b.method || (spec.Approval == agenttools.ApprovalNone) != (b.operation == "") {
		c.AbortWithStatus(403)
		return
	}
	var active bool
	if b.operation == "" {
		e := r.store.db.QueryRowContext(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM runs WHERE task=? AND agent=? AND state='running' AND session_id=? AND token_version=? AND session_exp>?)`, b.task, b.agent, b.session.ID, b.session.Version, nowMS()).Scan(&active)
		if e != nil || !active {
			c.AbortWithStatus(403)
			return
		}
	} else {
		e := r.db.QueryRowContext(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM admin_ai_tool_operations o JOIN admin_ai_tool_approvals a ON a.id=o.approval_id JOIN users u ON u.id=o.admin_user_id WHERE o.id=$1 AND o.task_id=$2 AND o.agent_id=$3 AND o.admin_user_id=$4 AND o.tool_name=$5 AND o.status='executing' AND a.state='consumed' AND a.tool_name=o.tool_name AND a.decided_by=o.admin_user_id AND a.operation_id=o.id AND a.approval_mode=$6 AND a.session_id=$7 AND a.decision_session_id IS NOT NULL AND a.admin_user_id=o.admin_user_id AND a.agent_id=o.agent_id AND a.task_id=o.task_id AND u.deleted_at IS NULL)`, b.operation, b.task, b.agent, b.session.UserID, b.tool, spec.Approval, b.session.ID).Scan(&active)
		if e != nil || !active {
			c.AbortWithStatus(403)
			return
		}
		if e = r.store.db.QueryRowContext(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM runs WHERE task=? AND agent=? AND state='review_required' AND phase='confirming')`, b.task, b.agent).Scan(&active); e != nil || !active {
			c.AbortWithStatus(403)
			return
		}
	}
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: b.session.UserID})
	c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
	c.Set(middleware.ContextKeySessionID, b.session.ID)
	c.Set("auth_method", "ai_assistant")
	if b.tool == "admin_model_catalog_price_save" && spec.Approval == agenttools.ApprovalStepUp && b.operation != "" && b.session.binding == "" {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), approvedPriceKey{}, b))
	}
	middleware.SetAuditExtra(c, map[string]any{"agent_id": b.agent, "assistant_tool": b.tool, "task_id": b.task, "conversation_id": b.conversation, "operation_id": b.operation, "im_binding": b.session.binding})
	c.Next()
}

// 只认可私有路由完成身份、审批账本与当前执行状态复核后的这一个调价操作。
type approvedPriceKey struct{}

func ApprovedCatalogPrice(c *gin.Context) bool {
	b, ok := c.Request.Context().Value(approvedPriceKey{}).(businessIdentity)
	return ok && b.operation != "" && b.tool == "admin_model_catalog_price_save" &&
		b.session.binding == "" && c.GetString("auth_method") == "ai_assistant" &&
		c.FullPath() == b.path && c.Request.Method == b.method
}

func (r *Runtime) BindBusiness(engine *gin.Engine) {
	r.business = engine
	r.registered = map[string]bool{}
	for _, route := range engine.Routes() {
		r.registered[route.Method+" "+route.Path] = true
	}
}

type boundedResponse struct {
	header http.Header
	status int
	data   bytes.Buffer
	over   bool
}

func (b *boundedResponse) Header() http.Header { return b.header }
func (b *boundedResponse) WriteHeader(n int)   { b.status = n }
func (b *boundedResponse) Write(p []byte) (int, error) {
	if b.over || len(p)+b.data.Len() > 1<<20 {
		b.over = true
		return 0, ErrLarge
	}
	return b.data.Write(p)
}

func (r *Runtime) available(s agenttools.ToolSpec, permission string) bool {
	if permission == "" {
		permission = "read"
	}
	if (permission != "read" && permission != "confirm" && permission != "full") || s.Approval == agenttools.ApprovalManual {
		return false
	}
	if s.Risk == agenttools.RiskWrite || s.Risk == agenttools.RiskHigh {
		if permission != "confirm" && permission != "full" {
			return false
		}
		switch s.Name {
		case creditTool, "admin_model_metadata_save", "admin_model_catalog_price_save", "admin_affiliate_user_rates_update", "admin_affiliate_policy_update", "admin_affiliate_first_recharge_update", "admin_announcement_publish", "admin_announcement_draft", "admin_lottery_draft", "admin_lottery_publish", "admin_downstream_discount", "admin_ops_alert_silence_create", "admin_payment_easypay_first_recharge_review":
		default:
			return false
		}
	}
	return s.Name == executableTools[0] || s.Name == executableTools[1] || r.registered[s.Method+" "+s.Path]
}

var errDeclined = errors.New("业务校验未通过，请核对筛选条件、对象或原页面限制")

// 只在内存中调用原有管理处理器；绝不把 Worker 提供的地址、认证头或响应原文转发出去。
func (r *Runtime) invoke(ctx context.Context, l lease, s agenttools.ToolSpec, args map[string]any, op string, override any, revision string) (any, error) {
	if r.business == nil || !r.available(s, l.cfg.Permission) || !strings.HasPrefix(s.Path, "/api/v1/admin/") {
		return nil, ErrTool
	}
	call, err := agenttools.PrepareInternal(s.Name, args, op)
	if err != nil {
		return nil, ErrTool
	}
	if override != nil {
		call.Body, err = json.Marshal(override)
		if err != nil {
			return nil, ErrInput
		}
	}
	b := businessIdentity{l.session, l.agent, l.task, l.conversation, op, s.Name, s.Method, s.Path}
	req, err := http.NewRequestWithContext(context.WithValue(ctx, businessKey{}, b), call.Method, call.Path, bytes.NewReader(call.Body))
	if err != nil {
		return nil, ErrTool
	}
	req.URL.RawQuery = call.Query.Encode()
	req.Header.Set("Content-Type", "application/json")
	if op != "" {
		req.Header.Set("Idempotency-Key", op)
	}
	if revision != "" {
		req.Header.Set("If-Match", revision)
	}
	out := &boundedResponse{header: make(http.Header), status: 200}
	r.business.ServeHTTP(out, req)
	if out.over {
		return nil, ErrLarge
	}
	if out.status >= 400 && out.status < 500 {
		return nil, errDeclined
	}
	if isTicketVisual(s.Name) {
		if op == "" || l.session.binding != "" || out.status != http.StatusOK {
			return nil, ErrTool
		}
		return parseTicketVisual(s.Name, out.header.Get("Content-Type"), out.data.Bytes())
	}
	var envelope struct {
		Code *int `json:"code"`
		Data any  `json:"data"`
	}
	if out.status < 200 || out.status >= 300 || json.Unmarshal(out.data.Bytes(), &envelope) != nil || envelope.Code == nil || *envelope.Code != 0 {
		return nil, ErrUnavailable
	}
	return envelope.Data, nil
}

// 返回值按已审核字段重建。未知对象不递归透传；名称、标题仅作短文本，禁止回显凭据、邮箱、日志正文。
func fieldSet(fields string) map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Fields(fields) {
		m[k] = true
	}
	return m
}

var containers = fieldSet("items data records rows list summary totals stats overview trend series points accounts groups models users orders payments subscriptions channels entries teams requests alerts alerts_summary errors dimensions breakdown providers plans costs group_rates tiers permissions platforms groups_usage balances invoices account_stats daily hourly pagination metrics rules events history prices pricing limits quotas options results activity snapshots tasks schedules jobs filters config counters status health indicators stats_by_model by_model by_group by_platform by_status by_currency by_type by_channel by_method distribution realtime throughput latency usage details overview_stats revenue expenses daily_trend summary_by_currency refunds prizes spec")
var publicFields = fieldSet(`
id user_id group_id account_id api_key_id team_id order_id channel_id rule_id tier_id plan_id model_id provider_id subscription_id invoice_id ticket_id
page page_size total total_pages count size limit offset has_more enabled active disabled visible available running ready success ok healthy stale schedulable online verified unread pending total_count
created_at updated_at started_at finished_at expires_at paid_at last_used_at last_check_at start_at end_at last_active_at date day hour time timestamp start_date end_date from to timezone
name username email user_email group_name account_name tier_name title model platform provider type kind role status state mode method payment_method payment_type order_type currency unit version severity level category action scope region billing_type billing_mode source
rate rate_multiplier discount_percent base_rate public_rate inherited_rate manual_override tier_discount_percent tier_fixed is_downstream is_exclusive rpm rpm_limit rpm_override concurrency max_concurrency current_concurrency capacity priority weight
balance outstanding frozen_balance amount price cost profit income revenue total_cost actual_cost total_actual_cost upstream_cost account_cost account_balance self_use_cost gross_profit net_profit operating_profit margin profit_margin exchange_rate paid_amount paid_count refund_amount refund_count total_amount total_revenue total_income total_profit total_paid total_refund total_orders amount_usd total_usd CNY USD EUR HKD JPY USDT
requests request_count total_requests today_requests success_count failure_count error_count errors failed completed successes success_rate failure_rate error_rate upstream_errors upstream_error_count status_code http_status latency_ms duration_ms avg_latency_ms p50 p90 p95 p99 tps qps ttft_ms
tokens input_tokens output_tokens total_tokens cache_creation_tokens cache_read_tokens today_tokens actual_amount today_cost today_actual_cost total_users total_accounts total_groups total_keys active_users active_accounts users_count users accounts_count account_count member_count group_count active_count pending_count used remaining quota quota_used spend_threshold lifetime_spend start_time end_time
eligible_count prize_count prize_total draw_mode draw_at business_date notify_mode affected user_count total_invites total_rebate total_transferred rebate_rate total_balance total_spent total_invoices paid refunded pending_amount total_refund_amount
input_price output_price cache_read_price cache_creation_price input_price_per_million output_price_per_million input_cost_per_token output_cost_per_token daily_limit_usd weekly_limit_usd monthly_limit_usd daily_usage_usd weekly_usage_usd monthly_usage_usd
`)
var secretLike = regexp.MustCompile(`(?i)(@|://|bearer |(?:sk|pk|ghp|xoxb)[-_][a-z0-9]|[a-z0-9_-]{32,}|[[:cntrl:]])`)

func project(v any, level int) any {
	if level > 5 {
		return nil
	}
	switch x := v.(type) {
	case []any:
		out := []any{}
		for _, row := range x[:min(len(x), 20)] {
			if item := project(row, level+1); item != nil {
				out = append(out, item)
			}
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			switch y := val.(type) {
			case map[string]any, []any:
				if containers[k] {
					if child := project(y, level+1); child != nil {
						out[k] = child
					}
				}
			case string:
				if (publicFields[k] || k == "email" || k == "user_email") && len(y) <= 140 && (!secretLike.MatchString(y) || (k == "email" || k == "user_email") && strings.Count(y, "@") == 1) {
					out[k] = y
				}
			case bool, float64:
				if publicFields[k] {
					out[k] = y
				}
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	return nil
}

func imTool(name string) bool {
	switch name {
	case "admin_dashboard_stats", "admin_payment_dashboard", "admin_announcement_draft", "admin_announcement_publish", "admin_lottery_draft":
		return true
	}
	return false
}

func (r *Runtime) imCanUse(ctx context.Context, spec agenttools.ToolSpec, l lease) bool {
	if l.session.binding == "" {
		return true
	}
	b, err := readBinding(ctx, r.store.db, l.session.binding)
	if err != nil || !b.live() || !b.matches(l.session) || b.Options.Mode == "notify" || !imTool(spec.Name) {
		return false
	}
	// 群里可提出公告或抽奖草稿的预览，只有站内本人能确认，不依赖私聊卡片回调权限。
	if l.group {
		return b.allowsFeishuGroup() && (spec.Approval == agenttools.ApprovalNone || spec.Approval == agenttools.ApprovalPreview)
	}
	if spec.Approval != agenttools.ApprovalNone && (b.Options.Mode != "approve" || b.Platform == "wecom_bot" || !b.OptionsCards(r)) {
		return false
	}
	return spec.Approval != agenttools.ApprovalStepUp
}

func (b imBinding) OptionsCards(r *Runtime) bool {
	p := r.imPeer(b.Options.Channel)
	return p != nil && p.client.Channel.Settings["im_cards"] == "true"
}

func (r *Runtime) search(ctx context.Context, query string, l lease) []agenttools.ToolSpec {
	var out []agenttools.ToolSpec
	for _, spec := range agenttools.Search(query, 50) {
		if r.available(spec, l.cfg.Permission) && r.imCanUse(ctx, spec, l) {
			out = append(out, spec)
		}
		if len(out) == 5 {
			break
		}
	}
	return out
}

func (l lease) automatic(spec agenttools.ToolSpec) bool {
	// 完全访问仅作用于当前管理员的站内任务，不转授给 IM，也不能代替二次验证和人工凭据。
	return l.cfg.Permission == "full" && l.session.binding == "" && !l.group &&
		spec.Approval == agenttools.ApprovalPreview && (spec.Risk == agenttools.RiskSensitiveRead || spec.Risk == agenttools.RiskWrite)
}

func discovered(spec agenttools.ToolSpec) Tool {
	schema := spec.InputSchema
	if isTicketVisual(spec.Name) {
		// 只对模型允许省略图片或消息编号；审批与执行始终要求完整、固定的路径。
		schema = maps.Clone(schema)
		schema["required"] = []string{"id"}
	}
	if spec.Risk == agenttools.RiskWrite || spec.Risk == agenttools.RiskHigh {
		schema = maps.Clone(schema)
		fields := maps.Clone(schema["properties"].(map[string]any))
		delete(fields, "idempotency_key")
		schema["properties"] = fields
		req := []string{}
		for _, v := range schema["required"].([]string) {
			if v != "idempotency_key" {
				req = append(req, v)
			}
		}
		schema["required"] = req
	}
	return Tool{spec.Name, spec.Description, schema}
}

func (l lease) discovery(spec agenttools.ToolSpec) Tool {
	tool := discovered(spec)
	if l.automatic(spec) {
		tool.Description += " 当前站内完全访问已授权执行，严格按管理员明确意图调用。"
	} else if spec.Approval != agenttools.ApprovalNone {
		tool.Description += " 由管理员决定是否执行，确认后将返回真实回执。"
	}
	return tool
}

func (r *Runtime) rotateTools(ctx context.Context, l lease, query string, req *roundRequest) (string, error) {
	req.Tools = roundTools(l)
	names := append([]string{}, executableTools[:]...)
	for _, s := range r.search(ctx, query, l) {
		if s.Name == executableTools[0] || s.Name == executableTools[1] {
			continue
		}
		req.Tools = append(req.Tools, l.discovery(s))
		names = append(names, s.Name)
	}
	return r.issueGrant(ctx, l, names, time.Now())
}

func (r *Runtime) CanUse(tool agenttools.ToolSpec) bool {
	return r.Enabled() && !r.disabled.Load() && r.available(tool, "confirm")
}
