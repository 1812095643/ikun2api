package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	"github.com/google/uuid"
)

// 发件箱只记投递指针，不存正文、凭据、完整回执或模型回复。每人每项任务只保留一个最新节点。
func queueIM(ctx context.Context, tx *sql.Tx, t Task) error {
	if t.Report != nil {
		return nil
	}
	for _, run := range t.Runs {
		switch run.State {
		case "waiting_approval", "waiting_input", "completed", "stopped", "failed", "paused_auth", "review_required", "queued", "running", "executing":
		default:
			continue
		}
		stage := imStage(run.State)
		_, e := tx.ExecContext(ctx, `INSERT INTO im_outbox(binding,task,agent,stage,updated,state,due)
  SELECT b.id,?,?,?,?,'pending',? FROM im_bindings b
  WHERE room=? AND active=1 AND expires>? AND created<=? AND (
   b.id=(SELECT binding FROM im_origins WHERE task=?) OR (?='' AND json_extract(options,'$.web')=1))
  AND (?<>'processing' OR b.platform='feishu_app' AND ?<>'')
  AND ((SELECT count(*) FROM im_outbox WHERE state='pending')<128 OR EXISTS(
    SELECT 1 FROM im_outbox WHERE binding=b.id AND task=? AND agent=? AND state='pending'))
  ON CONFLICT(binding,task,agent) DO UPDATE SET state='pending',stage=excluded.stage,updated=excluded.updated,
    due=CASE WHEN excluded.stage='processing' AND im_outbox.stage='processing' THEN max(im_outbox.due,excluded.due) ELSE excluded.due END,
    action='',approval='',attempts=0
  WHERE im_outbox.stage<>excluded.stage OR (im_outbox.updated<>excluded.updated AND
    (excluded.stage<>'processing' OR im_outbox.state IN ('accepted','sending','skipped')))`,
			t.ID, run.Agent, stage, run.Updated, nowMS(), t.Conversation, nowMS(), t.Created, t.ID, t.Platform, stage, t.Platform, t.ID, run.Agent)
		if e != nil {
			return e
		}
	}
	return nil
}

type imJob struct {
	binding, task, agent, stage, previous string
	updated                               int64
	attempts                              int
}

func (r *Runtime) deliverIM() {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		}
		if !r.CanRun() {
			continue
		}
		ctx, stop := context.WithTimeout(r.ctx, 9*time.Second)
		var j imJob
		e := r.store.db.QueryRowContext(ctx, `UPDATE im_outbox SET state='sending',attempts=attempts+1 WHERE rowid=(
   SELECT rowid FROM im_outbox WHERE state='pending' AND due<=? ORDER BY due,rowid LIMIT 1)
   RETURNING binding,task,agent,stage,message,updated,attempts`, nowMS()).Scan(&j.binding, &j.task, &j.agent, &j.stage, &j.previous, &j.updated, &j.attempts)
		if e == nil {
			r.sendOneIM(ctx, j)
		}
		stop()
	}
}
func (r *Runtime) sendOneIM(ctx context.Context, j imJob) {
	state := "skipped"
	message := j.previous
	action, approval := "", ""
	due := nowMS()
	defer func() {
		if state != "accepted" {
			action = ""
			approval = ""
		}
		end, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		// 若发送期间已推进到下一状态，保留新节点。飞书沿用刚送达的卡片，旧按钮不再生效。
		// 进度更新合并到同一张卡片，补问、审批和最终结果不等待下一次刷新。
		if state == "accepted" && j.stage == "processing" {
			due = nowMS() + 2000
		}
		_, _ = r.store.db.ExecContext(end, `UPDATE im_outbox SET state=?,due=?,message=?,action=?,approval=? WHERE binding=? AND task=? AND agent=? AND state='sending' AND updated=? AND stage=?`, state, due, message, action, approval, j.binding, j.task, j.agent, j.updated, j.stage)
		if state == "accepted" && message != "" {
			_, _ = r.store.db.ExecContext(end, `UPDATE im_outbox SET message=?,due=CASE WHEN stage='processing' THEN max(due,?) ELSE due END
				WHERE binding=? AND task=? AND agent=? AND state='pending' AND (message='' OR message=?)`, message, due, j.binding, j.task, j.agent, message)
		}
	}()
	b, e := readBinding(ctx, r.store.db, j.binding)
	if e != nil || !r.imCurrent(ctx, b) || b.session().check(ctx, r.auth) != nil || (j.stage != "pair" && !b.live()) {
		return
	}
	p := r.imPeer(b.Options.Channel)
	var m notify.IMPost
	if p == nil || !p.client.Ready() || imStamp(p.client.Channel) != b.Stamp {
		e = &notify.Failure{Class: "network"}
	} else {
		m, approval, e = r.imMessage(ctx, j, b)
		if e != nil {
			return
		}
		action = m.Action
		if b.Platform == "feishu_app" {
			m.Previous = j.previous
		}
		var res notify.Result
		res, e = r.postIM(ctx, p, b, j, m)
		if e == nil {
			state = "accepted"
			message = res.MessageID
			return
		}
	}
	var f *notify.Failure
	if errors.As(e, &f) {
		switch {
		case f.Uncertain || f.Class == "platform" || f.Class == "response":
			state = "uncertain"
		case f.Permanent || j.attempts >= 4:
			state = "failed"
		default:
			state = "pending"
			due = nowMS() + max(int64(1000<<j.attempts), f.RetryAfter.Milliseconds())
		}
	}
}
func (r *Runtime) postIM(ctx context.Context, p *imPeer, b imBinding, j imJob, m notify.IMPost) (notify.Result, error) {
	r.imGate.RLock()
	defer r.imGate.RUnlock()
	var live bool
	// 仅在提交前复核授权和卡片版本，网络等待不持有助理数据库事务或运维发送槽。
	if e := r.store.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM im_outbox o JOIN im_bindings b ON b.id=o.binding
  WHERE o.binding=? AND o.task=? AND o.agent=? AND o.state='sending' AND o.updated=? AND o.stage=? AND b.expires>? AND (b.active OR o.stage='pair' AND b.deadline>?))`, b.ID, j.task, j.agent, j.updated, j.stage, nowMS(), nowMS()).Scan(&live); e != nil || !live || !r.imCurrent(ctx, b) || b.session().check(ctx, r.auth) != nil {
		return notify.Result{}, ErrSession
	}
	if m.ReplyTo != "" {
		if !b.allowsFeishuGroup() || p.client.Channel.ID != b.Options.Channel || imStamp(p.client.Channel) != b.Stamp {
			return notify.Result{}, ErrSession
		}
		return p.client.ReplyGroup(ctx, m)
	}
	return p.client.SendPrivate(ctx, b.sender, m)
}

var privateUnsafe = regexp.MustCompile(`(?i)(@|://|www\.|bearer|密码|密钥|凭据|验证码|(?:sk|pk|ghp|xoxb)[-_]|[a-z0-9_-]{24,}|\d{7,}|[<>\x00-\x09\x0b-\x1f\x{200B}-\x{200F}\x{202A}-\x{202E}\x{2066}-\x{2069}])`)

func imApproval(card Review) bool {
	if card.StepUp || card.Expires <= nowMS() || (card.Tool != "admin_announcement_publish" && card.Tool != "admin_announcement_draft") {
		return false
	}
	title, ok := card.Preview["标题"].(string)
	content, body := card.Preview["正文"].(string)
	if !ok || !body || !validText(title, 160, false) || !validText(content, 900, false) || strings.Contains(title, "\n") || strings.ContainsAny(title+content, "[]()<>") || privateUnsafe.MatchString(title+content) {
		return false
	}
	if card.Tool == "admin_announcement_publish" && card.Preview["提醒方式"] != "弹窗" && card.Preview["提醒方式"] != "静默" {
		return false
	}
	return true
}
func (r *Runtime) imMessage(ctx context.Context, j imJob, b imBinding) (notify.IMPost, string, error) {
	m := notify.IMPost{Title: "AI 助理"}
	if j.stage == "group_help" {
		if !b.allowsFeishuGroup() || j.task == "" {
			return m, "", ErrSession
		}
		m.ReplyTo = j.task
		m.Body = "请 @机器人 后发送：助理名 + 任务、状态 编号、选择 编号 序号、补充 编号 内容、取消 编号。仅能操作自己在本群发起的任务，审批请回站内。"
		return m, "", nil
	}
	if j.stage == "pair" {
		code := strings.ToUpper(uuid.NewString()[:8])
		res, e := r.store.db.ExecContext(ctx, "UPDATE im_bindings SET proof=? WHERE id=? AND deadline>? AND active=0 AND sender<>''", imHash(code), b.ID, nowMS())
		if e != nil {
			return m, "", e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return m, "", ErrConflict
		}
		m.Body = "私聊已收到。请在刚才的网页输入 " + code + " 完成绑定，切勿转发。不是本人发起请忽略。"
		return m, "", nil
	}
	if r.reports != nil && r.reports.DetailsURL != nil {
		base := strings.TrimRight(r.reports.DetailsURL(ctx), "/")
		if u, e := url.Parse(base); e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !strings.ContainsAny(base, "()[]\n ") {
			m.URL = base + "/admin/ai-assistant?room=" + b.Options.Room
		}
	}
	if j.stage == "help" {
		m.Body = "请核对任务编号及选项。私聊支持：@助理名 + 任务、状态 编号、选择 编号 序号、补充 编号 内容、取消 编号。文字不能批准操作。"
		return m, "", nil
	}
	var task Task
	var cfg ModelConfig
	var raw string
	status := j.stage == "status"
	err := r.store.tx(ctx, func(tx *sql.Tx) error {
		var e error
		task, e = loadTask(ctx, tx, j.task)
		if e != nil {
			return e
		}
		if task.Platform == "" {
			if !b.Options.Web {
				return ErrSession
			}
		} else {
			var origin string
			if e = tx.QueryRowContext(ctx, "SELECT binding FROM im_origins WHERE task=?", task.ID).Scan(&origin); e != nil || origin != b.ID ||
				task.Platform != b.Platform && task.Platform != feishuGroup {
				return ErrSession
			}
		}
		if status {
			if len(task.Runs) != 1 || task.Platform != b.Platform || b.Platform == "feishu_app" {
				return ErrSession
			}
			j.agent = task.Runs[0].Agent
			j.stage = imStage(task.Runs[0].State)
			j.updated = task.Runs[0].Updated
		}
		return tx.QueryRowContext(ctx, "SELECT config FROM runs WHERE task=? AND agent=?", j.task, j.agent).Scan(&raw)
	})
	if err != nil || json.Unmarshal([]byte(raw), &cfg) != nil || !validID(task.ID) || task.Conversation != b.Options.Room {
		return m, "", ErrConflict
	}
	group := task.Platform == feishuGroup
	if group {
		// 路由只取服务端持久化的原消息。原授权失效时不降级为私聊，也不转发审批链接。
		m.URL = ""
		if !b.allowsFeishuGroup() || r.store.db.QueryRowContext(ctx,
			"SELECT message_id FROM im_feishu_replies WHERE binding=? AND task=?", b.ID, task.ID).Scan(&m.ReplyTo) != nil || m.ReplyTo == "" {
			return m, "", ErrSession
		}
	}
	var run RunStatus
	for _, v := range task.Runs {
		if v.Agent == j.agent {
			run = v
		}
	}
	if run.Agent == "" || imStage(run.State) != j.stage || (run.Updated != j.updated && j.stage != "processing") {
		return m, "", ErrConflict
	}
	if m.URL != "" {
		m.URL += "&task=" + task.ID
	}
	name := supportName(j.agent, cfg)
	if privateUnsafe.MatchString(name) || strings.Contains(name, "\n") {
		name = "AI 助理"
	}
	number := task.ID[:8]
	m.Title = name + " · 任务 " + number
	address := cfg.Address
	if group || address == "" || privateUnsafe.MatchString(address) || strings.Contains(address, "\n") {
		address = "老板"
	}
	m.Stage = j.stage
	m.Body = address + "，" + imStatusText(run)
	amounts := b.Options.Amounts && (!group || b.Options.GroupAmounts)
	if j.stage == "completed" || j.stage == "failed" || j.stage == "stopped" || j.stage == "review_required" {
		m.Title += " · 用时 " + imDuration(run.Updated-task.Created)
		facts, e := r.imFacts(ctx, j, amounts)
		if e != nil {
			return m, "", e
		}
		if facts != "" {
			m.Body += "\n\n" + facts
		} else if task.Platform != "" && j.stage == "completed" {
			m.Body += "\n\n" + r.imReply(ctx, j)
		}
	}
	// 网页任务只外发摘要；站外确认限定为本次私聊发起的公告。
	if task.Platform == "" {
		if run.Phase == "credit_choice" {
			m.Body += "\n请到站内选择入账方式：赠送、充值或跑付。尚未加款。"
		} else if run.Approval != nil && run.Approval.StepUp && run.State == "waiting_approval" {
			m.Body += "\n此操作需本人在站内完成二次验证。"
		} else if run.State == "waiting_input" {
			m.Body += "\n请到站内补充后继续。"
		}
		return m, "", nil
	}
	if b.Platform == "feishu_app" || status {
		m.Process, err = r.imProcess(ctx, j, amounts)
		if err != nil {
			return m, "", err
		}
	} else if j.stage == "completed" || j.stage == "failed" {
		m.Hint = "查看过程：状态 " + number
	}
	prefix := "回复："
	if group {
		prefix = "@机器人 "
	}
	switch j.stage {
	case "waiting_input":
		prompt, options := r.imQuestion(ctx, task.ID, run)
		m.Body += "\n\n" + prompt
		m.Hint = prefix + "补充 " + number + " 具体内容"
		for i, option := range options {
			m.Body += fmt.Sprintf("\n%d. %s", i+1, option)
		}
		if len(options) > 0 {
			m.Hint = prefix + "选择 " + number + " 序号，或补充 " + number + " 具体内容"
		}
	case "waiting_approval":
		if !status && !group && b.Options.Mode == "approve" && run.State == "waiting_approval" && run.Approval != nil && imApproval(*run.Approval) {
			v := run.Approval
			m.Button = "保存草稿"
			scope := "仅保存草稿，不通知用户"
			if v.Tool == "admin_announcement_publish" {
				m.Button = "发布公告"
				scope = "全部用户 · " + v.Preview["提醒方式"].(string)
			}
			m.Body = fmt.Sprintf("%s\n标题：%s\n正文：\n%s\n\n确认有效至 %s", scope, v.Preview["标题"], v.Preview["正文"], time.UnixMilli(v.Expires).Format("15:04:05 MST"))
			m.Action = uuid.NewString()
			return m, v.ID, nil
		}
	case "processing":
		m.Hint = prefix + "取消 " + number
	}
	return m, "", nil
}

var groupAmount = regexp.MustCompile(`(?i)([$¥￥]|人民币|美元|[0-9.]+\s*元|\b(?:cny|usd|rmb)\b|实收|流水|余额|扣费|金额|成本|营收|利润)`)

// 只有未读取业务数据的 IM 原任务可以展示对话正文；有业务回执时仅展示专用摘要。
func (r *Runtime) imReply(ctx context.Context, j imJob) string {
	var answer string
	err := r.store.db.QueryRowContext(ctx, `SELECT text FROM messages WHERE task=? AND agent=? ORDER BY pos DESC LIMIT 1`, j.task, j.agent).Scan(&answer)
	answer = strings.TrimSpace(answer)
	if err != nil || answer == "" || !r.imConversationOnly(ctx, j.task) || !safeIMText(answer) || groupAmount.MatchString(answer) {
		return "请发起人在站内查看详细答复。"
	}
	if len(answer) > 1500 {
		return snippet(answer, 1500) + "\n完整答复请在站内查看。"
	}
	return answer
}
func questionHint(q string) string {
	fields := []string{}
	for _, k := range []string{"时间", "标题", "正文", "范围", "提醒方式", "分组", "折扣", "倍率", "用户编号", "奖品", "数量", "日期", "币种"} {
		if strings.Contains(q, k) {
			fields = append(fields, k)
		}
	}
	if len(fields) == 0 {
		return "请在站内查看具体问题后补充。"
	}
	return "请补充：" + strings.Join(fields, "、") + "。"
}

var imCurrency = regexp.MustCompile("^[A-Z]{3}$")

func (r *Runtime) imFacts(ctx context.Context, j imJob, amounts bool) (string, error) {
	rows, e := r.store.db.QueryContext(ctx, `SELECT receipt FROM tool_receipts WHERE task=? AND json_extract(receipt,'$.agent')=? AND json_extract(receipt,'$.ok')=1
		AND json_extract(receipt,'$.tool') IN ('admin_payment_dashboard','admin_dashboard_stats','admin_lottery_draft','admin_announcement_draft','admin_announcement_publish','admin_user_balance_adjust')
		ORDER BY created DESC,rowid DESC LIMIT 30`, j.task, j.agent)
	if e != nil {
		return "", e
	}
	defer rows.Close()
	seen := map[string]bool{}
	lines := []string{}
	for rows.Next() {
		var raw []byte
		var ev toolEvent
		if e = rows.Scan(&raw); e != nil {
			return "", e
		}
		if json.Unmarshal(raw, &ev) != nil || seen[ev.Name] {
			continue
		}
		seen[ev.Name] = true
		lines = append(lines, imFactLines(ev, amounts)...)
	}
	return strings.Join(lines, "\n"), rows.Err()
}

func imFactLines(ev toolEvent, amounts bool) []string {
	var lines []string
	// 仅采用专用工具固定返回的数值，拒绝日志、订单、用户资料和通用结果。
	switch ev.Name {
	case creditTool:
		lines = append(lines, "已增加用户余额，入账明细请在站内查看")
	case "admin_announcement_publish":
		lines = append(lines, "公告已发布")
	case "admin_announcement_draft":
		lines = append(lines, "已保存公告草稿")
	case "admin_lottery_draft":
		lines = append(lines, "已保存抽奖草稿")
	case "admin_payment_dashboard":
		var d struct {
			Count *int               `json:"已支付单数"`
			Cash  map[string]float64 `json:"实收（按币种）"`
		}
		if json.Unmarshal(ev.Result, &d) != nil || d.Count == nil {
			return nil
		}
		lines = append(lines, fmt.Sprintf("今日已支付 %d 单", *d.Count))
		if amounts {
			values := []string{}
			for currency, value := range d.Cash {
				if imCurrency.MatchString(currency) {
					values = append(values, currency+" "+strconv.FormatFloat(value, 'f', 2, 64))
				}
			}
			slices.Sort(values)
			if len(values) > 0 && len(values) <= 12 {
				lines = append(lines, "实收："+strings.Join(values, " / "))
			}
		}
	case "admin_dashboard_stats":
		var d struct {
			Requests *int64   `json:"请求"`
			Tokens   *int64   `json:"Token"`
			Charge   *float64 `json:"实际扣费"`
			Cost     *float64 `json:"上游账号成本"`
			Stale    bool     `json:"数据滞后"`
		}
		if json.Unmarshal(ev.Result, &d) != nil || d.Requests == nil || d.Tokens == nil {
			return nil
		}
		lines = append(lines, fmt.Sprintf("今日请求 %d 次，Token %d", *d.Requests, *d.Tokens))
		if amounts && d.Charge != nil && d.Cost != nil {
			lines = append(lines, fmt.Sprintf("实际扣费 %.4f，上游成本 %.4f 额度", *d.Charge, *d.Cost))
		}
		if d.Stale {
			lines = append(lines, "数据有延迟")
		}
	}
	return lines
}
