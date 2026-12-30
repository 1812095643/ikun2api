package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/google/uuid"
)

var executableTools = [...]string{"admin_dashboard_stats", "admin_payment_dashboard"}

func object(fields map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": fields, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}
func textField(max int) map[string]any { return map[string]any{"type": "string", "maxLength": max} }
func roundTools(l lease) []Tool {
	tools := []Tool{
		{"ask_admin", "缺少必要信息时暂停，在原任务提问。可提供 2 到 5 个简短选项。加款方式由加款工具专门询问，不要重复询问。", object(map[string]any{
			"question": textField(1500), "options": map[string]any{"type": "array", "items": textField(80), "minItems": 2, "maxItems": 5},
		}, "question")},
		{"tool_search", "搜索管理业务工具，关键词请用简短词语，命中的工具将在下一轮可用。", object(map[string]any{"query": textField(256)}, "query")},
		{"team_status", "查看本群另一个助理是否正在执行以及同任务的当前公开进度，不读取其他会话。", object(map[string]any{})},
	}
	if l.session.binding != "" {
		tools = tools[:2]
	}
	if l.handoff && l.session.binding == "" {
		tools = append(tools, Tool{"handoff", "将当前任务交给另一位助理，由对方继续；最多一层，仅在管理员已允许时有效。", object(map[string]any{"brief": textField(1500)}, "brief")})
	}
	if l.session.binding == "" {
		tools = append(tools, Tool{"assistant_memory_append", "把已由管理员说明或任务结果核实的稳定规则与偏好，追加到当前管理员的共享 MEMORY.md，两位助理都可读取。不得保存猜测、一次性数据、个人敏感资料、密码、密钥、Token、请求体或用户工单内容。", object(map[string]any{"entry": textField(1800)}, "entry")})
	}
	if l.cfg.Permission == "chat" {
		return tools
	}
	tools = append(tools,
		Tool{executableTools[0], "查今日站内请求、Token、API 实际扣费和账号成本。扣费不是支付实收。", object(map[string]any{})},
		Tool{executableTools[1], "按站点时区查今日各币种支付实收和已支付单数，不混算币种。", object(map[string]any{})})
	return tools
}

func (r *Runtime) newGrant(ctx context.Context, l lease) (string, error) {
	return r.issueGrant(ctx, l, executableTools[:], time.Now())
}

func roundGrantScope(tools []Tool) []string {
	names := make([]string, 0, len(executableTools)+len(tools))
	seen := make(map[string]struct{}, len(executableTools)+len(tools))
	for _, name := range executableTools {
		names = append(names, name)
		seen[name] = struct{}{}
	}
	for _, tool := range tools {
		if _, ok := agenttools.Find(tool.Name); !ok {
			continue
		}
		if _, ok := seen[tool.Name]; ok {
			continue
		}
		names = append(names, tool.Name)
		seen[tool.Name] = struct{}{}
	}
	return names
}

func (r *Runtime) issueGrant(ctx context.Context, l lease, names []string, now time.Time) (string, error) {
	if l.session.binding != "" {
		if r.checkIM(ctx, l.session) != nil {
			return "", ErrSession
		}
		for _, name := range names {
			if !imTool(name) {
				return "", ErrTool
			}
		}
	}
	var bytes int64
	err := r.db.QueryRowContext(ctx, "SELECT pg_total_relation_size('admin_ai_task_authorizations')").Scan(&bytes)
	if err != nil {
		return "", ErrUnavailable
	}
	if bytes > 64<<20 {
		return "", ErrCapacity
	}
	var taskDeadline time.Time
	if l.deadline > 0 {
		taskDeadline = time.UnixMilli(l.deadline)
	}
	expiresAt := agenttools.TaskAuthorizationExpiry(now, l.session.ExpiresAt, taskDeadline)
	grant, token, err := agenttools.IssueTaskAuthorization(agenttools.TaskAuthorizationRequest{
		TaskID: l.task, AgentID: l.agent, AdminUserID: l.session.UserID, SessionID: l.session.ID,
		TokenVersion: l.session.Version, SessionExpiresAt: l.session.ExpiresAt,
		ToolNames: names, ExpiresAt: expiresAt,
	}, now)
	if err != nil {
		return "", ErrUnavailable
	}
	if err = r.ledger.CreateTaskAuthorization(ctx, r.auth, grant); err != nil {
		if l.session.check(ctx, r.auth) != nil {
			return "", ErrSession
		}
		return "", ErrUnavailable
	}
	return token, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// 退出时即使任务上下文已取消，也只撤销本轮持有的凭证。撤销失败时保留凭证供退出清理重试。
func (r *Runtime) revokeGrant(l lease, grant *string) error {
	if *grant == "" {
		return nil
	}
	cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	if err := r.ledger.RevokeIssuedGrant(cleanup, l.task, l.agent, *grant, time.Now()); err != nil {
		return err
	}
	*grant = ""
	return nil
}

func (r *Runtime) tool(ctx context.Context, l lease, grant *string, tools []Tool, call *toolCall) (result string, terminal bool, err error) {
	if err = r.check(ctx, l); err != nil {
		return "", false, err
	}
	toolCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ctx = toolCtx
	var selected *Tool
	for i := range tools {
		if tools[i].Name == call.Name {
			selected = &tools[i]
			break
		}
	}
	if selected == nil || (l.session.binding != "" && call.Name != "ask_admin" && call.Name != "tool_search" && !imTool(call.Name)) {
		return "", false, ErrTool
	}
	raw, err := json.Marshal(call.Arguments)
	if err != nil || len(raw) > 4096 {
		return "", false, ErrTool
	}
	var params struct {
		Query    string `json:"query"`
		Brief    string `json:"brief"`
		Question string `json:"question"`
		Entry    string `json:"entry"`
	}
	switch call.Name {
	case "tool_search":
		if decodeStrict(raw, &params) != nil || len(call.Arguments) != 1 || !validText(params.Query, 256, false) {
			return "", false, ErrTool
		}
	case "ask_admin":
		var question struct {
			Text    string   `json:"question"`
			Options []string `json:"options"`
		}
		if decodeStrict(raw, &question) != nil || !validText(question.Text, 1500, false) || len(question.Options) == 1 || len(question.Options) > 5 {
			return "", false, ErrTool
		}
		seen := map[string]bool{}
		for _, option := range question.Options {
			option = strings.TrimSpace(option)
			if !validText(option, 240, false) || seen[option] || secretLike.MatchString(option) {
				return "", false, ErrTool
			}
			seen[option] = true
			l.questionOptions = append(l.questionOptions, option)
		}
		params.Question = question.Text
	case "handoff":
		if decodeStrict(raw, &params) != nil || len(call.Arguments) != 1 || !validText(params.Brief, 1500, false) {
			return "", false, ErrTool
		}
	case "team_status":
		if len(call.Arguments) != 0 {
			return "", false, ErrTool
		}
	case "assistant_memory_append":
		if l.session.binding != "" || decodeStrict(raw, &params) != nil || len(call.Arguments) != 1 || !validText(params.Entry, 1800, false) {
			return "", false, ErrTool
		}
	}
	// 搜索、交接和补问也必须持有本轮仍有效的授权，不能只看登录状态。
	var bound agenttools.TaskAuthorization
	switch call.Name {
	case "ask_admin", "handoff", "team_status", "tool_search", "assistant_memory_append":
		bound, err = r.ledger.ValidateTask(ctx, r.auth, *grant, l.task, l.agent, time.Now())
	default:
		bound, err = r.ledger.AuthorizeTaskTool(ctx, r.auth, *grant, l.task, l.agent, call.Name, time.Now())
	}
	if err != nil || bound.AdminUserID != l.session.UserID || bound.SessionID != l.session.ID || bound.TokenVersion != l.session.Version {
		return "", false, ErrSession
	}
	phase := "checking"
	if call.Name == "tool_search" {
		phase = "searching"
	} else if call.Name == "assistant_memory_append" {
		phase = "memory"
	} else if call.Name == "admin_payment_dashboard" {
		phase = "receipts"
	} else if call.Name == "admin_dashboard_stats" {
		phase = "usage"
	}
	if err = r.store.phase(ctx, l, phase); err != nil {
		return "", false, err
	}
	started := time.Now()
	call.ID = "call_" + uuid.NewString()
	var value any
	switch call.Name {
	case "ask_admin":
		if e := r.store.recordTool(ctx, l, call, started, json.RawMessage(`{"status":"等待管理员补充"}`), true); e != nil {
			return "", false, e
		}
		return "", true, r.store.finish(ctx, l, "waiting_input", "等待管理员补充", params.Question)
	case "handoff":
		// 交接会在同一笔事务里结束原助理的执行并排入下一位助理的任务。
		if err := r.revokeGrant(l, grant); err != nil {
			return "", false, ErrUnavailable
		}
		target := Meijiaoyang
		if l.agent == target {
			target = Zhengxiatou
		}
		return "", true, r.store.handoff(ctx, l, target, params.Brief, call)
	case "team_status":
		value, err = r.store.teamStatus(ctx, l)
	case "tool_search":
		allowed := []string{}
		for _, spec := range r.search(ctx, params.Query, l) {
			allowed = append(allowed, spec.Name)
		}
		value = map[string]any{"tools": allowed}
	case "assistant_memory_append":
		if err = r.store.appendSharedMemory(ctx, l, call.ID, params.Entry); err == nil {
			value = map[string]string{"status": "已追加到两位助理共用的本地记忆"}
		}
	default:
		spec, ok := agenttools.Find(call.Name)
		if !ok || !r.available(spec, l.cfg.Permission) || !r.imCanUse(ctx, spec, l) || call.Arguments == nil {
			return "", false, ErrTool
		}
		if _, ok := call.Arguments["idempotency_key"]; ok {
			return "", false, ErrTool
		}
		if spec.Risk == agenttools.RiskHigh || spec.Risk == agenttools.RiskWrite {
			call.Arguments["idempotency_key"] = uuid.NewString()
		}
		if isTicketVisual(spec.Name) {
			if err = r.resolveTicketVisual(ctx, l, spec, call.Arguments); err != nil {
				return "", false, err
			}
		}
		if agenttools.ValidateCall(spec, call.Arguments) != nil {
			return "", false, ErrTool
		}
		if spec.Name == creditTool {
			return "", true, r.askCreditMethod(ctx, l, call)
		}
		if spec.Approval != agenttools.ApprovalNone {
			return "", true, r.requestReview(ctx, l, *grant, spec, call.Arguments)
		}
		if err = r.check(ctx, l); err != nil {
			return "", false, err
		}
		switch {
		case call.Name == "admin_dashboard_stats" && len(call.Arguments) == 0:
			var data map[string]any
			if v, e := r.dashboard.GetDashboardStats(ctx); e != nil || v == nil {
				err = ErrUnavailable
			} else {
				data = map[string]any{"请求": v.TodayRequests, "Token": v.TodayTokens, "实际扣费": v.TodayActualCost,
					"上游账号成本": v.TodayAccountCost, "数据时间": v.StatsUpdatedAt, "数据滞后": v.StatsStale}
			}
			value = data
		case call.Name == "admin_payment_dashboard" && len(call.Arguments) == 0:
			if v, e := r.payment.GetTodayReceipts(ctx); e != nil || v == nil {
				err = ErrUnavailable
			} else {
				value = map[string]any{"区间": "站点时区 00:00 至次日 00:00", "时区": time.Local.String(), "实收（按币种）": v.TodayAmount, "已支付单数": v.TodayCount}
			}
		default:
			value, err = r.invoke(ctx, l, spec, call.Arguments, "", nil, "")
			value = projectTool(spec.Name, value)
			if value == nil && err == nil {
				value = map[string]string{"提示": "原页面没有可供助理读取的摘要字段"}
			}
		}
	}
	if checkErr := r.check(ctx, l); checkErr != nil {
		return "", false, checkErr
	}
	success := err == nil
	if !success {
		value = map[string]string{"status": "暂未查到真实结果"}
	}
	payload, mErr := json.Marshal(value)
	if mErr != nil || len(payload) > 60<<10 {
		payload = json.RawMessage(`{"status":"结果过大，请缩小筛选范围或分页查询"}`)
		success = false
	}
	// 工具回执与流事件同事务，仅保留白名单业务字段；不会展示模型隐藏推理。
	e := r.store.recordTool(ctx, l, call, started, payload, success)
	return string(payload), false, e
}

type toolEvent struct {
	Label      string          `json:"label,omitempty"`
	Automatic  bool            `json:"automatic,omitempty"`
	Created    int64           `json:"created_at_ms,omitempty"`
	Platform   string          `json:"approval_platform,omitempty"`
	Params     any             `json:"parameters,omitempty"`
	Actor      int64           `json:"actor_id,omitempty"`
	Operation  string          `json:"operation_id,omitempty"`
	TaskID     string          `json:"task_id"`
	Agent      string          `json:"agent"`
	Invocation string          `json:"invocation_id"`
	Name       string          `json:"tool"`
	Duration   int64           `json:"duration_ms"`
	Success    bool            `json:"ok"`
	Result     json.RawMessage `json:"result"`
}

func (s *store) recordTool(ctx context.Context, l lease, call *toolCall, start time.Time, body json.RawMessage, success bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		platform := ""
		if l.session.binding != "" {
			if err := tx.QueryRowContext(ctx, "SELECT o.platform FROM im_origins o JOIN im_bindings b ON b.id=o.binding WHERE o.task=? AND b.id=? AND b.owner=?", l.task, l.session.binding, l.session.UserID).Scan(&platform); err != nil {
				return ErrSession
			}
		}
		event := toolEvent{Platform: platform, TaskID: l.task, Agent: l.agent, Invocation: call.ID, Name: call.Name, Duration: time.Since(start).Milliseconds(), Success: success, Result: body, Params: safeParams(call.Arguments), Actor: l.session.UserID}
		return saveReceipt(ctx, tx, l, event)
	})
}

// 事件游标只负责短时重连；审查回执跟随所属任务保留，不能因其他任务刷屏而消失。
func (s *store) receipts(ctx context.Context, owner int64, task string, offset int) ([]toolEvent, error) {
	if !validID(task) || offset < 0 {
		return nil, ErrInput
	}
	result := []toolEvent{}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks t JOIN conversations c ON t.conversation=c.id
		WHERE t.id=? AND c.owner=?)`, task, owner).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		rows, err := tx.QueryContext(ctx, "SELECT receipt FROM tool_receipts WHERE task=? ORDER BY rowid LIMIT 8 OFFSET ?", task, offset)
		result, err = collect(rows, err, func(row *sql.Rows, item *toolEvent) error {
			var data []byte
			if err := row.Scan(&data); err != nil {
				return err
			}
			return json.Unmarshal(data, item)
		})
		return err
	})
	return result, err
}

func (s *store) teamStatus(ctx context.Context, l lease) (map[string]string, error) {
	target := Meijiaoyang
	if l.agent == target {
		target = Zhengxiatou
	}
	status := map[string]string{"agent": target, "state": "空闲"}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := fence(ctx, tx, l); err != nil {
			return err
		}
		var state, phase string
		err := tx.QueryRowContext(ctx, `SELECT state,phase FROM runs WHERE task=? AND agent=?`, l.task, target).Scan(&state, &phase)
		if err == nil {
			status["same_task_state"], status["phase"], status["state"] = state, phase, state
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var active bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM runs JOIN tasks ON tasks.id=runs.task WHERE agent=? AND state='running' AND conversation=?)`, target, l.conversation).Scan(&active); err != nil {
			return err
		}
		if active {
			status["state"] = "忙碌"
		}
		return nil
	})
	return status, err
}

func scaleHistory(base, extra []transcriptLine, budget int) ([]transcriptLine, error) {
	// 当前任务和最新工具回执不可丢；空间不足先丢旧摘要，不让模型反复查询。
	if len(base) == 0 || len(extra)%2 != 0 {
		return nil, ErrContext
	}
	last := len(base) - 1
	raw, _ := json.Marshal(base[last:])
	used := len(raw)
	if used > budget {
		return nil, ErrContext
	}
	start := len(extra)
	for i := len(extra) - 2; i >= 0; i -= 2 {
		raw, _ := json.Marshal(extra[i : i+2])
		if used+len(raw)+96 > budget {
			break
		}
		start = i
		used += len(raw) + 96
	}
	if start > 0 && start == len(extra) {
		return nil, ErrContext
	}
	result := make([]transcriptLine, 0, len(base)+len(extra)-start)
	for _, line := range base[:last] {
		raw, _ := json.Marshal(line)
		if used+len(raw)+1 <= budget {
			result = append(result, line)
			used += len(raw) + 1
		}
	}
	return append(append(result, base[last]), extra[start:]...), nil
}
