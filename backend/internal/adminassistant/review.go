package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/google/uuid"
)

type Review struct {
	Automatic  bool           `json:"automatic,omitempty"`
	ID         string         `json:"id"`
	Invocation string         `json:"invocation"`
	Tool       string         `json:"tool"`
	Title      string         `json:"title"`
	Expires    int64          `json:"expires_at_ms"`
	StepUp     bool           `json:"step_up"`
	Preview    map[string]any `json:"preview"`
}
type decision struct {
	ID       string `json:"approval_id"`
	Approve  *bool  `json:"approve"`
	Evidence string `json:"evidence,omitempty"`
}

func safeParams(args map[string]any) map[string]any {
	result := map[string]any{}
	for k, v := range args {
		switch k {
		case "id", "group_id", "user_id", "api_key_id", "account_id", "query", "rule_id", "model", "platform", "status", "page", "page_size", "from", "to", "start_date", "end_date", "type", "date", "agent", "limit", "offset", "time_range", "sort", "start_at", "end_at", "start_time", "end_time", "payment_type", "order_type", "easypay_review", "window", "source", "pricing_source", "event", "locale", "period", "timezone":
			if inner, ok := v.(map[string]any); ok {
				result[k] = safeParams(inner)
			} else if s, ok := v.(string); !ok || !secretLike.MatchString(s) {
				result[k] = v
			}
		case "search", "keyword", "q":
			result[k] = "已隐藏查询词"
		}
	}
	return result
}

func (r *Runtime) requestReview(ctx context.Context, l lease, grant string, s agenttools.ToolSpec, args map[string]any) error {
	now := time.Now()
	card := Review{Tool: s.Name, Title: s.Description, Invocation: uuid.NewString(), StepUp: s.Approval == agenttools.ApprovalStepUp, Preview: map[string]any{}}
	card.Automatic = l.automatic(s)
	var version any = map[string]any{"revision": l.revision}
	body, _ := args["body"].(map[string]any)
	switch s.Name {
	case creditTool:
		plan, err := r.previewCredit(ctx, l, &card, args)
		if err != nil {
			return err
		}
		version = changeObject(plan)
	case ticketImageTool, ticketAvatarTool:
		if l.session.binding != "" || s.Risk != agenttools.RiskSensitiveRead {
			return ErrTool
		}
		card.Title = "识别工单图片"
		if s.Name == ticketAvatarTool {
			card.Title = "查看工单消息头像"
			card.Preview["消息编号"] = args["message"]
		} else {
			card.Preview["图片编号"] = args["image"]
		}
		card.Preview["工单编号"] = args["id"]
		card.Preview["识图模型"] = l.cfg.Model
		card.Preview["范围"] = "确认后仅将这张原图发送给所选模型，按站内规则计费。请先检查图片是否包含密钥或隐私。"
	case "admin_model_metadata_save", "admin_model_catalog_price_save", "admin_affiliate_user_rates_update", "admin_affiliate_policy_update", "admin_affiliate_first_recharge_update", easyPayReviewTool:
		plan, err := r.prepareChange(ctx, l, &card, args)
		if err != nil {
			return err
		}
		version = plan
	case "admin_downstream_discount":
		tx, e := r.db.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		plan, e := agenttools.PreviewDiscount(ctx, tx, body)
		_ = tx.Rollback()
		if e != nil {
			return ErrInput
		}
		card.Title = "调整下游专属倍率"
		encoded, _ := json.Marshal(plan)
		if json.Unmarshal(encoded, &version) != nil {
			return ErrInput
		}
		card.Preview["调价"] = version
	case "admin_lottery_draft", "admin_lottery_publish":
		if r.lotteryReview == nil {
			return ErrTool
		}
		if _, e := r.ledger.AuthorizeTaskTool(ctx, r.auth, grant, l.task, l.agent, s.Name, time.Now()); e != nil {
			return ErrTool
		}
		var id int64
		if s.Name == "admin_lottery_publish" {
			value, ok := args["id"].(float64)
			if !ok || value <= 0 {
				return ErrInput
			}
			id = int64(value)
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return ErrInput
		}
		summary, revision, err := r.lotteryReview(ctx, l.session.UserID, id, raw)
		if err != nil || summary["spec"] == nil {
			return ErrConflict
		}
		card.Title = "创建抽奖草稿"
		card.Preview = lotteryPreview(summary)
		if id > 0 {
			if revision == "" {
				return ErrConflict
			}
			card.Title = "发布抽奖并同步公告"
			card.Preview["活动编号"] = id
			version = revision
		}
	case "admin_announcement_publish", "admin_announcement_draft":
		card.Title = "保存公告草稿 · 不通知用户"
		if s.Name == "admin_announcement_publish" {
			card.Title = "发布公告 · 全部用户"
		}
		if body["title"] == nil || body["content"] == nil {
			return ErrInput
		}
		card.Preview["标题"] = body["title"]
		card.Preview["正文"] = body["content"]
		if mode, ok := body["notify_mode"]; ok {
			card.Preview["提醒方式"] = map[bool]string{true: "弹窗", false: "静默"}[mode == "popup"]
		}
	case "admin_ops_alert_silence_create":
		id, _ := body["rule_id"].(float64)
		deadline, _ := body["until"].(string)
		until, e := time.Parse(time.RFC3339, deadline)
		if id < 1 || e != nil || !until.After(now) || until.After(now.Add(24*time.Hour)) || body["reason"] == nil {
			return ErrInput
		}
		card.Title = "限时静默指定告警规则"
		card.Preview["规则及范围"] = body
	default:
		if s.Risk != agenttools.RiskSensitiveRead {
			return ErrTool
		}
		card.Preview["查询条件"] = args
		card.Preview["范围"] = "只读取本次筛选的脱敏摘要，不更改业务数据"
	}
	expiry := minTime(now.Add(10*time.Minute), l.session.ExpiresAt)
	if l.deadline > 0 {
		expiry = minTime(expiry, time.UnixMilli(l.deadline))
	}
	snapshot, e := agenttools.BuildApprovalPreview(agenttools.ApprovalPreviewRequest{
		TaskID: l.task, InvocationID: card.Invocation, AgentID: l.agent, AdminUserID: l.session.UserID, SessionID: l.session.ID, Tool: s,
		Arguments: args, Target: card.Preview, ResourceVersion: version, ExpiresAt: expiry}, now)
	if e != nil {
		return ErrTool
	}
	card.ID = snapshot.ID
	card.Expires = expiry.UnixMilli()
	data, e := json.Marshal(card)
	if e != nil || len(data) > 24<<10 {
		return ErrLarge
	}
	var size int64
	if e = r.db.QueryRowContext(ctx, "SELECT pg_total_relation_size('admin_ai_tool_approvals')+pg_total_relation_size('admin_ai_tool_operations')").Scan(&size); e != nil || size > 96<<20 {
		return ErrCapacity
	}
	if e = r.ledger.CreateTaskApproval(ctx, r.auth, grant, snapshot, time.Now()); e != nil {
		return ErrConflict
	}
	return r.store.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		if card.Tool == creditTool {
			res, err := tx.ExecContext(ctx, `UPDATE credit_requests SET approval=? WHERE task=? AND agent=? AND method<>'' AND approval=''`, card.ID, l.task, l.agent)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return ErrConflict
			}
		}
		if card.Automatic {
			if err := requireAssistantEnabled(ctx, tx); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO reviews VALUES(?,?,?,?,?)", l.task, l.agent, card.ID, string(data), card.Expires); err != nil {
			return err
		}
		if !card.Automatic {
			if err := saveStep(ctx, tx, l, "approval", card.Title); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE runs SET state='waiting_input',phase='approval',detail='等待管理员确认',draft='',question='',lease_until=0,updated=? WHERE task=? AND agent=?`, nowMS(), l.task, l.agent); err != nil {
			return err
		}
		if err := settleClock(ctx, tx, l.task, nowMS()); err != nil {
			return err
		}
		return emitTask(ctx, tx, l.task)
	})
}

func lotteryPreview(item map[string]any) map[string]any {
	return map[string]any{"活动规则": item["spec"], "符合资格": item["eligible_count"], "奖品份数": item["prize_count"], "奖励总额": item["prize_total"]}
}

// 固定的业务预览只返回规则和汇总，不能拿尚未审批的请求编号调用敏感明细工具。
type LotteryReviewer func(context.Context, int64, int64, []byte) (map[string]any, string, error)

func (r *Runtime) ConfigureLotteryReview(review LotteryReviewer) { r.lotteryReview = review }

func (r *Runtime) decide(ctx context.Context, session Session, task, agent string, d decision) (err error) {
	return r.decideReview(ctx, session, task, agent, d, nil)
}

func (w *worker) completeAutomatic(parent context.Context, l lease) {
	ctx, cancel := context.WithTimeout(parent, 29*time.Second)
	defer cancel()
	var id string
	if err := w.r.store.db.QueryRowContext(ctx, `SELECT v.approval FROM reviews v JOIN runs r USING(task,agent)
		WHERE r.task=? AND r.agent=? AND r.generation=? AND r.state='waiting_input' AND r.phase='approval'
		AND json_extract(v.card,'$.automatic')=1`, l.task, l.agent, l.generation).Scan(&id); err != nil {
		return
	}
	yes := true
	err := w.r.decideReview(ctx, l.session, l.task, l.agent, decision{ID: id, Approve: &yes}, w)
	if err == nil {
		return
	}
	// 校验阶段被拒绝时结束这张自动卡；已提交、停止或已转待核实的状态不得覆盖。
	end, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	_ = w.r.store.tx(end, func(tx *sql.Tx) error {
		var pending bool
		if e := tx.QueryRowContext(end, `SELECT EXISTS(SELECT 1 FROM reviews v JOIN runs r USING(task,agent)
			WHERE v.approval=? AND r.state='waiting_input' AND r.phase='approval')`, id).Scan(&pending); e != nil || !pending {
			return e
		}
		return recordFinish(end, tx, l, "failed", publicError(err).Error(), "", nowMS())
	})
}

func (r *Runtime) decideReview(ctx context.Context, session Session, task, agent string, d decision, automatic *worker) (err error) {
	if !isAgent(agent) || !validID(task) || !validID(d.ID) || d.Approve == nil {
		return ErrInput
	}
	if automatic != nil {
		r.decisions.Lock()
	} else if !r.decisions.TryLock() {
		return ErrBusy
	}
	locked := true
	defer func() {
		if locked {
			r.decisions.Unlock()
		}
	}()
	var l lease
	l.task, l.agent, l.session.UserID = task, agent, session.UserID
	var raw, config string
	var exp, rev int64
	e := r.store.db.QueryRowContext(ctx, `SELECT v.card,t.conversation,COALESCE(o.binding,''),COALESCE(o.platform='feishu_group',0),r.session_id,r.token_version,r.session_exp,r.config,r.revision,a.revision
 FROM reviews v JOIN runs r ON r.task=v.task AND r.agent=v.agent JOIN tasks t ON t.id=r.task JOIN conversations c ON c.id=t.conversation
 LEFT JOIN im_origins o ON o.task=v.task
 JOIN agent_settings a ON a.agent=r.agent AND a.owner=c.owner
 WHERE v.approval=? AND v.task=? AND v.agent=? AND c.owner=? AND r.state='waiting_input' AND r.phase='approval'`, d.ID, task, agent, session.UserID).
		Scan(&raw, &l.conversation, &l.session.binding, &l.group, &l.session.ID, &l.session.Version, &exp, &config, &l.revision, &rev)
	if e != nil {
		return lookup(e)
	}
	l.session.ExpiresAt = time.UnixMilli(exp)
	if l.group && session.binding != "" {
		return ErrTool
	}
	if l.session.binding != "" {
		r.imGate.RLock()
		defer r.imGate.RUnlock()
		if e := r.checkIM(ctx, l.session); e != nil {
			return ErrSession
		}
	}
	var card Review
	if json.Unmarshal([]byte(raw), &card) != nil || json.Unmarshal([]byte(config), &l.cfg) != nil || card.ID != d.ID {
		return ErrConflict
	}
	spec, ok := agenttools.Find(card.Tool)
	if !ok || !r.available(spec, l.cfg.Permission) {
		return ErrTool
	}
	if card.Automatic != (automatic != nil) || card.Automatic && (!l.automatic(spec) || !*d.Approve ||
		session.ID != l.session.ID || session.binding != "" || automatic.r != r || !r.CanRun()) {
		return ErrTool
	}
	d.Evidence = strings.TrimSpace(d.Evidence)
	if !validateEvidence(spec.Name, *d.Approve, d.Evidence) {
		return ErrInput
	}
	if *d.Approve && spec.Approval == agenttools.ApprovalStepUp && (session.binding != "" || l.session.binding != "") {
		return ErrTool
	}
	var visualWorker *worker
	if isTicketVisual(spec.Name) && *d.Approve {
		if session.binding != "" || l.session.binding != "" || !r.CanRun() {
			return ErrTool
		}
		visualWorker = automatic
		if visualWorker == nil {
			r.workGate.RLock()
			defer r.workGate.RUnlock()
			visualWorker = r.reserveVisualWorker(agent)
			if visualWorker == nil {
				return ErrBusy
			}
			defer visualWorker.busy.Unlock()
		}
	}
	platform := ""
	if session.binding != "" {
		b, e := readBinding(ctx, r.store.db, session.binding)
		if e != nil || !*d.Approve || !b.matches(session) || !b.live() || b.Options.Mode != "approve" || l.session.binding != b.ID || !imApproval(card) || r.checkIM(ctx, session) != nil {
			return ErrTool
		}
		platform = b.Platform
	}
	if *d.Approve {
		if r.checkIM(ctx, l.session) != nil {
			return ErrSession
		}
		if card.Expires <= nowMS() || l.revision != rev {
			return ErrConflict
		}
		if l.session.check(ctx, r.auth) != nil {
			return ErrSession
		}
		if _, e = r.key(ctx, l.session.UserID, l.cfg); e != nil {
			return e
		}
		if spec.Approval == agenttools.ApprovalStepUp {
			if r.totp == nil || r.users == nil {
				return ErrTool
			}
			u, e := r.users.GetByID(ctx, session.UserID)
			if e != nil || !u.TotpEnabled {
				return errNoTotp
			}
			if ok, e := r.totp.HasStepUpGrant(ctx, session.UserID, session.ID); e != nil || !ok {
				return errStepUp
			}
		}
	}
	reviewCtx, cancelReview := context.WithCancel(ctx)
	reviewKey := task + "/" + agent
	r.reviewMu.Lock()
	if r.reviewCancels == nil {
		r.reviewCancels = map[string]context.CancelFunc{}
	}
	r.reviewCancels[reviewKey] = cancelReview
	r.reviewMu.Unlock()
	defer func() { cancelReview(); r.reviewMu.Lock(); delete(r.reviewCancels, reviewKey); r.reviewMu.Unlock() }()
	// 单事务取得唯一确认权。停单、配置变更和另一台设备的确认均不能越过这条边界。
	e = r.store.tx(ctx, func(tx *sql.Tx) error {
		res, e := tx.ExecContext(ctx, `UPDATE runs SET state='review_required',phase='confirming',detail='正在核对审批',updated=?
  WHERE task=? AND agent=? AND state='waiting_input' AND phase='approval'
  AND EXISTS(SELECT 1 FROM reviews WHERE task=? AND agent=? AND approval=?)
  AND (?=0 OR EXISTS(SELECT 1 FROM agent_settings WHERE owner=? AND agent=? AND revision=?))`, nowMS(), task, agent, task, agent, d.ID, *d.Approve, session.UserID, agent, l.revision)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrConflict
		}
		return emitTask(ctx, tx, task)
	})
	if e != nil {
		return e
	}
	state, detail := "failed", "审批已中断，未提交业务操作"
	receipt := toolEvent{Platform: platform, TaskID: task, Agent: agent, Invocation: card.Invocation, Name: spec.Name, Actor: session.UserID, Result: json.RawMessage("null"), Automatic: card.Automatic}
	start := time.Now()
	defer func() {
		receipt.Duration = time.Since(start).Milliseconds()
		if recover() != nil {
			state, detail, err = "review_required", "请到原页面核实，系统不会重复提交", ErrUnavailable
		}
		finish, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if e := r.store.finishReview(finish, l, state, detail, receipt); e != nil {
			err = ErrUnavailable
		}
	}()
	if card.Automatic && spec.Risk == agenttools.RiskWrite {
		// 两位助理或恢复后的模型可能再次发出同一个变更。比较已绑定参数，排除每次生成的幂等键。
		var duplicate bool
		if e = r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM admin_ai_tool_approvals a
			JOIN admin_ai_tool_operations o ON o.approval_id=a.id JOIN admin_ai_tool_approvals curr ON curr.id=$1
			WHERE a.task_id=curr.task_id AND a.tool_name=curr.tool_name AND a.admin_user_id=curr.admin_user_id
			AND o.status IN ('executing','completed','uncertain')
			AND (a.arguments_json-'idempotency_key')=(curr.arguments_json-'idempotency_key'))`, card.ID).Scan(&duplicate); e != nil {
			return ErrUnavailable
		}
		if duplicate {
			state, detail = "review_required", "同一任务已有相同变更记录，已阻止重复提交，请核对执行详情"
			return nil
		}
	}
	if e = r.ledger.DecideApproval(ctx, d.ID, session.UserID, session.ID, *d.Approve, spec.Approval == agenttools.ApprovalStepUp, time.Now()); e != nil {
		return ErrConflict
	}
	if !*d.Approve {
		state, detail = "stopped", "已驳回，未执行"
		return nil
	}
	var a, v []byte
	if e = r.db.QueryRowContext(ctx, `SELECT arguments_json,resource_version_json FROM admin_ai_tool_approvals WHERE id=$1 AND admin_user_id=$2 AND session_id=$3`, card.ID, session.UserID, l.session.ID).Scan(&a, &v); e != nil {
		return ErrConflict
	}
	var args map[string]any
	var version any
	if json.Unmarshal(a, &args) != nil || json.Unmarshal(v, &version) != nil {
		return ErrConflict
	}
	params := safeParams(args)
	receipt.Params = params
	if spec.Name == ticketImageTool {
		if id, ok := args["image"].(string); ok && ticketImageID.MatchString(id) {
			params["image"] = id
		}
	} else if spec.Name == ticketAvatarTool {
		params["message"] = args["message"]
	}
	l.deadline = card.Expires
	grant, e := r.issueGrant(ctx, l, []string{spec.Name}, time.Now())
	if e != nil {
		return e
	}
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = r.ledger.RevokeIssuedGrant(end, task, agent, grant, time.Now())
	}()
	op, fresh, e := r.ledger.BeginTaskOperation(reviewCtx, r.auth, grant, agenttools.BeginOperationRequest{ApprovalID: d.ID, TaskID: task, AgentID: agent, InvocationID: card.Invocation, AdminUserID: session.UserID, Tool: spec, Arguments: args, Target: card.Preview, ResourceVersion: version, Now: time.Now()})
	if e != nil || !fresh {
		return ErrConflict
	}
	receipt.Operation = op.ID
	if session.check(ctx, r.auth) != nil || l.session.check(ctx, r.auth) != nil {
		return ErrSession
	}
	if _, e = r.ledger.AuthorizeTaskTool(ctx, r.auth, grant, task, agent, spec.Name, time.Now()); e != nil {
		return ErrSession
	}
	state, detail = "review_required", "提交状态待核实，请到原页面查看，不会自动重试"
	var result any
	if visualWorker != nil {
		// 审批已单次消费。识图不持有全站审批锁，管理员仍可随时暂停，另一位助理也能继续工作。
		locked = false
		r.decisions.Unlock()
		result, e = visualWorker.readApprovedVisual(reviewCtx, l, spec, args, op.ID, card.ID, session)
	} else {
		result, e = r.executeReview(reviewCtx, l, spec, args, v, op.ID, d.Evidence)
	}
	status := agenttools.OperationUncertain
	if visualWorker != nil && e != nil {
		status, state, detail = agenttools.OperationFailed, "failed", publicError(e).Error()
		switch {
		case errors.Is(e, errDeclined):
			detail = errTicketVisualMissing.Error()
		case errors.Is(e, ErrModel), errors.Is(e, ErrWorker), errors.Is(e, ErrTool):
			detail = "没有获得有效的识图结果，请核对模型是否支持图片输入、分组和额度"
		case errors.Is(e, context.DeadlineExceeded):
			detail = "识图超时，未自动重试"
		}
	} else if errors.Is(e, errDeclined) || errors.Is(e, ErrConflict) {
		status, state, detail = agenttools.OperationFailed, "failed", "业务条件不满足或对象已变化，请重新预览"
		if spec.Risk == agenttools.RiskSensitiveRead {
			receipt.Result = json.RawMessage(`{"status":"查询条件不满足，未获得结果。请向管理员补问，不能用其他对象或全站统计替代。"}`)
			state = "query_declined"
		}
	} else if e == nil {
		status = agenttools.OperationCompleted
		receipt.Success = true
		receipt.Result, _ = json.Marshal(result)
		state, detail = "completed", "已执行，查看业务回执"
		if spec.Risk == agenttools.RiskSensitiveRead {
			detail = "查询完成，查看脱敏结果"
			if visualWorker != nil {
				detail = "识图完成"
			}
		}
	}
	if e = r.ledger.FinishTaskOperation(ctx, r.auth, grant, task, agent, spec.Name, op.ID, status, receipt, time.Now()); e != nil {
		state, detail = "review_required", "业务回执未完整记录，请到原页面核实"
		return ErrUnavailable
	}
	return nil
}

func (r *Runtime) cancelReview(task, agent string) {
	r.reviewMu.Lock()
	defer r.reviewMu.Unlock()
	for key, cancel := range r.reviewCancels {
		if (task == "" || strings.HasPrefix(key, task+"/")) && (agent == "" || strings.HasSuffix(key, "/"+agent)) {
			cancel()
		}
	}
}

func (r *Runtime) executeReview(ctx context.Context, l lease, s agenttools.ToolSpec, args map[string]any, version []byte, op, evidence string) (any, error) {
	if isTicketVisual(s.Name) {
		return nil, ErrTool
	}
	var override any
	var match string
	switch s.Name {
	case creditTool:
		var err error
		ctx, override, err = approvedCredit(ctx, l, args, version, op)
		if err != nil {
			return nil, err
		}
	case "admin_affiliate_user_rates_update":
		var plan struct {
			Expected *service.AffiliateOverrides `json:"expected"`
		}
		if json.Unmarshal(version, &plan) != nil || plan.Expected == nil {
			return nil, ErrConflict
		}
		ctx = service.WithExpectedAffiliateRates(ctx, *plan.Expected)
	case "admin_model_metadata_save", "admin_model_catalog_price_save", "admin_affiliate_policy_update", "admin_affiliate_first_recharge_update", easyPayReviewTool:
		var err error
		override, match, err = approvedChange(s.Name, version, evidence)
		if err != nil {
			return nil, err
		}
	case "admin_announcement_publish", "admin_announcement_draft":
		body := map[string]any{}
		for k, v := range args["body"].(map[string]any) {
			body[k] = v
		}
		if s.Name == "admin_announcement_publish" {
			body["status"] = "active"
		} else {
			body["status"] = "draft"
		}
		override = body
	case "admin_downstream_discount":
		var p agenttools.DiscountPlan
		if json.Unmarshal(version, &p) != nil {
			return nil, ErrConflict
		}
		rates := map[int64]float64{}
		for _, c := range p.Changes {
			rates[c.Group] = c.After
		}
		ctx = agenttools.WithDiscount(ctx, p)
		override = map[string]any{"user_ids": []int64{p.User}, "operation_key": op, "group_rates": rates}
	case "admin_lottery_publish":
		if json.Unmarshal(version, &match) != nil || match == "" {
			return nil, ErrConflict
		}
		override = map[string]bool{"confirm": true}
	}
	result, e := r.invoke(ctx, l, s, args, op, override, match)
	if e != nil {
		return nil, e
	}
	projected := projectTool(s.Name, result)
	switch s.Name {
	case creditTool:
		row, _ := result.(map[string]any)
		balance, ok := row["balance"].(float64)
		if !ok || row["id"] != args["id"] {
			return nil, ErrUnavailable
		}
		body := override.(map[string]any)
		projected = map[string]any{"user_id": args["id"], "credited": body["balance"], "balance": balance, "gift": body["gift"], "on_account": body["on_account"]}
	case "admin_model_metadata_save", "admin_model_catalog_price_save":
		row, _ := projected.(map[string]any)
		if row["saved"] != true {
			return nil, ErrUnavailable
		}
		row["name"] = override.(map[string]any)["name"]
	case easyPayReviewTool:
		row, _ := projected.(map[string]any)
		if row["reviewed"] != true {
			return nil, ErrUnavailable
		}
		row["order_id"] = args["id"]
		row["decision"] = override.(map[string]any)["decision"]
	case "admin_affiliate_user_rates_update":
		row, _ := projected.(map[string]any)
		if row["user_id"] == nil || row["user_id"] != args["user_id"] {
			return nil, ErrUnavailable
		}
		row["saved"] = true
	case "admin_affiliate_policy_update", "admin_affiliate_first_recharge_update":
		row, _ := projected.(map[string]any)
		if len(row) == 0 || (s.Name == "admin_affiliate_first_recharge_update" && row["enabled"] == nil) {
			return nil, ErrUnavailable
		}
		row["saved"] = true
	}
	if projected == nil {
		projected = map[string]string{"说明": "没有可展示的摘要字段"}
	}
	b, e := json.Marshal(projected)
	if e != nil || len(b) > 48<<10 {
		return nil, ErrLarge
	}
	return projected, nil
}

func (s *store) finishReview(ctx context.Context, l lease, state, detail string, event toolEvent) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if e := saveReceipt(ctx, tx, l, event); e != nil {
			return e
		}
		text := ""
		if event.Success && state == "completed" && isTicketVisual(event.Name) {
			var result struct {
				Analysis string `json:"analysis"`
			}
			if json.Unmarshal(event.Result, &result) != nil || result.Analysis == "" {
				return ErrTool
			}
			params, _ := event.Params.(map[string]any)
			text = fmt.Sprintf("%s#%v\n%s", ticketVisualPrefix, params["id"], result.Analysis)
		}
		var current, phase string
		if e := tx.QueryRowContext(ctx, "SELECT state,phase FROM runs WHERE task=? AND agent=?", l.task, l.agent).Scan(&current, &phase); e != nil {
			return e
		}
		if current == "review_required" && phase == "confirming" {
			// 工具完成不等于任务完成。回执、消费当前卡片和续跑同一任务必须一同提交。
			if _, e := tx.ExecContext(ctx, "DELETE FROM reviews WHERE task=? AND agent=?", l.task, l.agent); e != nil {
				return e
			}
			if (event.Success && state == "completed") || state == "query_declined" {
				if text != "" {
					if e := addMessage(ctx, tx, l.conversation, l.task, l.agent, text); e != nil {
						return e
					}
				}
				if _, e := tx.ExecContext(ctx, "UPDATE runs SET enqueued=? WHERE task=? AND agent=?", nowMS(), l.task, l.agent); e != nil {
					return e
				}
				return recordFinish(ctx, tx, l, "queued", "已收到回执，继续处理", "", nowMS())
			}
			return recordFinish(ctx, tx, l, state, detail, text, nowMS())
		}
		if current == "stopped" && state == "review_required" {
			if _, e := tx.ExecContext(ctx, "UPDATE runs SET state='review_required',phase='',detail=?,updated=? WHERE task=? AND agent=? AND state='stopped'", detail, nowMS(), l.task, l.agent); e != nil {
				return e
			}
		}
		return emitTask(ctx, tx, l.task)
	})
}

var errStepUp = errors.New("请先完成二次验证")
var errNoTotp = errors.New("请先在个人资料启用两步验证")

func (s *store) expireReviews(ctx context.Context) error {
	now := nowMS()
	return s.tx(ctx, func(tx *sql.Tx) error {
		rows, e := tx.QueryContext(ctx, `SELECT r.task,r.agent,r.phase,t.conversation FROM reviews a JOIN runs r ON r.task=a.task AND r.agent=a.agent JOIN tasks t ON t.id=r.task
        WHERE (r.phase='approval' AND a.expires<=?) OR (r.phase='confirming' AND r.updated<?) LIMIT 16`, now, now-90000)
		type row struct {
			lease
			phase string
		}
		data, e := collect(rows, e, func(r *sql.Rows, x *row) error { return r.Scan(&x.task, &x.agent, &x.phase, &x.conversation) })
		if e != nil {
			return e
		}
		for _, x := range data {
			status, detail := "stopped", "审批已过期，请重新预览"
			if x.phase == "confirming" {
				status, detail = "review_required", "确认期间发生中断，请核对业务记录，不会自动重试"
			}
			if e := recordFinish(ctx, tx, x.lease, status, detail, "", now); e != nil {
				return e
			}
		}
		return nil
	})
}
