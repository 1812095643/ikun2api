package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

type imPeer struct {
	client *notify.PrivateIM
	cancel context.CancelFunc
}

func (r *Runtime) imPeer(channel string) *imPeer {
	v, _ := r.imConnections.Load(channel)
	p, _ := v.(*imPeer)
	return p
}

func (r *Runtime) connectIM() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(r.ctx, 4*time.Second)
		current := map[string]domain.Channel{}
		if r.CanRun() && r.reports != nil && r.reports.Sender != nil {
			items, e := r.reports.Store.Channels(ctx)
			if e == nil {
				for _, c := range items {
					if c.AssistantIM() && len(current) < 8 {
						current[c.ID] = c
					}
				}
			}
		}
		r.imConnections.Range(func(k, v any) bool {
			p := v.(*imPeer)
			if c, ok := current[k.(string)]; !ok || imStamp(c) != imStamp(p.client.Channel) {
				p.cancel()
				r.imConnections.Delete(k)
			}
			return true
		})
		for id, c := range current {
			if r.imPeer(id) != nil {
				continue
			}
			ch, secret, e := r.reports.Store.ChannelSecret(ctx, id, r.reports.Cipher)
			if e != nil || imStamp(ch) != imStamp(c) {
				continue
			}
			life, stop := context.WithCancel(r.ctx)
			limiter := rate.NewLimiter(4, 12)
			client := notify.NewPrivateIM(r.reports, ch, secret, func(ctx context.Context, ev notify.IMEvent) error {
				if !limiter.Allow() {
					return ErrBusy
				}
				return r.acceptIM(ctx, ch, ev)
			})
			r.imConnections.Store(id, &imPeer{client, stop})
			r.wg.Go(func() {
				defer stop()
				defer client.Close()
				delay := time.Second * 2
				for life.Err() == nil {
					started := time.Now()
					_ = client.Connect(life)
					if time.Since(started) > time.Minute {
						delay = 2 * time.Second
					}
					select {
					case <-life.Done():
						return
					case <-time.After(delay):
					}
					delay = min(2*delay, 2*time.Minute)
				}
			})
		}
		r.expireIM(ctx)
		cancel()
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// 收件只接受已验证应用的新事件。群消息必须匹配发送人自己的私聊授权，不能代绑或审批。
func (r *Runtime) acceptIM(ctx context.Context, c domain.Channel, ev notify.IMEvent) error {
	if !r.CanRun() || !c.AssistantIM() || !validText(ev.Text, 4096, true) || ev.Created < nowMS()-300000 || ev.Created > nowMS()+60000 || ev.ID == "" || ev.Chat == "" || ev.Sender == "" {
		return nil
	}
	ev.Text = strings.TrimSpace(ev.Text)
	pair := strings.HasPrefix(ev.Text, "绑定 ")
	if ev.Group && (c.Kind != "feishu_app" || pair || ev.Action != "" || ev.Message != "") {
		return nil
	}
	if pair && (len(ev.Text) != len("绑定 ")+32 || ev.Action != "") {
		return nil
	}
	if ev.Action != "" && (c.Settings["im_cards"] != "true" || !validID(ev.Action) || ev.Message != "" && len(ev.Message) > 256 || ev.Message == "" || ev.Text != "") {
		return nil
	}
	if ev.Action == "" && ev.Text == "" {
		return nil
	}
	fingerprint := imHash(strings.Join([]string{c.Kind, c.Settings["tenant_id"], c.Settings["app_id"], ev.ID}, "\x00"))
	e := r.store.tx(ctx, func(tx *sql.Tx) error {
		var id string
		var err error
		if pair {
			err = tx.QueryRowContext(ctx, `SELECT id FROM im_bindings WHERE channel=? AND stamp=? AND challenge=? AND active=0 AND sender='' AND deadline>?`,
				c.ID, imStamp(c), imHash(strings.TrimPrefix(ev.Text, "绑定 ")), nowMS()).Scan(&id)
		} else if ev.Group {
			err = tx.QueryRowContext(ctx, `SELECT b.id FROM im_bindings b LEFT JOIN im_feishu_groups g ON g.binding=b.id
 WHERE b.channel=? AND b.stamp=? AND b.platform='feishu_app' AND b.active=1 AND b.sender=? AND b.chat<>?
 AND b.expires>? AND b.created<=? AND json_extract(b.options,'$.mode') IN ('request','approve')
 AND json_extract(b.options,'$.group')=1 AND (g.binding IS NULL OR g.chat_hash=?)`,
				c.ID, imStamp(c), ev.Sender, ev.Chat, nowMS(), ev.Created, imHash(ev.Chat)).Scan(&id)
		} else {
			chat := ev.Chat
			if c.Kind == "dingtalk" && ev.Action != "" {
				// 钉钉机器人卡片由已验证的 IM_ROBOT 个人空间标识，文本仍须原会话号。
				if ev.Chat != ev.Sender {
					return errIMSkip
				}
				err = tx.QueryRowContext(ctx, "SELECT chat FROM im_bindings WHERE channel=? AND sender=?", c.ID, ev.Sender).Scan(&chat)
				if err != nil {
					return errIMSkip
				}
			}
			err = tx.QueryRowContext(ctx, `SELECT id FROM im_bindings WHERE channel=? AND stamp=? AND active=1 AND sender=? AND chat=? AND expires>? AND created<=? AND json_extract(options,'$.mode') IN ('request','approve')`,
				c.ID, imStamp(c), ev.Sender, chat, nowMS(), ev.Created+999).Scan(&id)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return errIMSkip
		}
		if err != nil {
			return err
		}
		var seen, full bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM im_inbox WHERE event_id=?),
  (SELECT count(*) FROM im_inbox WHERE state='pending')>=64 OR (SELECT count(*) FROM im_inbox WHERE received>? AND binding=?)>=12 OR (SELECT count(*) FROM im_inbox WHERE received>?)>=120`,
			fingerprint, nowMS()-60000, id, nowMS()-60000).Scan(&seen, &full); err != nil {
			return err
		}
		if seen {
			return nil
		}
		if full {
			return ErrQueue
		}
		if err = r.store.admit(ctx, tx); err != nil {
			return err
		}
		state := "pending"
		content := ""
		if pair {
			res, e := tx.ExecContext(ctx, "UPDATE OR IGNORE im_bindings SET sender=?,chat=?,challenge='' WHERE id=?", ev.Sender, ev.Chat, id)
			if e != nil {
				return e
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return errIMSkip
			}
			if _, e = tx.ExecContext(ctx, `INSERT INTO im_outbox(binding,task,agent,stage,updated,state,due)VALUES(?,'','','pair',?,'pending',?)`, id, nowMS(), nowMS()); e != nil {
				return e
			}
			state = "paired"
		} else {
			// 不保存事件的原始报文、附件、回调 URL 和身份字段。
			input := imCommand{Text: ev.Text, Created: ev.Created}
			if ev.Group {
				input.GroupHash, input.ReplyTo = imHash(ev.Chat), ev.ID
			}
			if ev.Action != "" {
				err = tx.QueryRowContext(ctx, `UPDATE im_outbox SET action='' WHERE binding=? AND action=? AND message=? AND state='accepted'
     AND stage='waiting_approval' AND EXISTS(SELECT 1 FROM reviews a JOIN runs r ON a.task=r.task AND a.agent=r.agent
     WHERE a.approval=im_outbox.approval AND r.phase='approval' AND r.state='waiting_input' AND a.expires>?)
     RETURNING task,agent,approval`, id, ev.Action, ev.Message, nowMS()).Scan(&input.Task, &input.Agent, &input.Approval)
				if err != nil {
					return errIMSkip
				}
			}
			data, _ := json.Marshal(input)
			content = string(data)
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO im_inbox VALUES(?,?,?,?,?)", fingerprint, id, nowMS(), state, content)
		return err
	})
	if errors.Is(e, errIMSkip) {
		return nil
	}
	return e
}

type imCommand struct {
	Text, Task, Agent, Approval, GroupHash, ReplyTo string
	Created                                         int64
}

func (r *Runtime) processIM() {
	ticker := time.NewTicker(250 * time.Millisecond)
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
		ctx, stop := context.WithTimeout(r.ctx, 27*time.Second)
		r.processOneIM(ctx)
		stop()
	}
}
func (r *Runtime) processOneIM(ctx context.Context) {
	var event, id, raw string
	var received int64
	err := r.store.db.QueryRowContext(ctx, `UPDATE im_inbox SET state='working' WHERE rowid=(SELECT rowid FROM im_inbox WHERE state='pending' ORDER BY received,rowid LIMIT 1)
 RETURNING event_id,binding,body,received`).Scan(&event, &id, &raw, &received)
	if err != nil {
		return
	}
	state := "declined"
	defer func() {
		end, done := context.WithTimeout(r.ctx, 2*time.Second)
		defer done()
		_, _ = r.store.db.ExecContext(end, "UPDATE im_inbox SET state=?,body='' WHERE event_id=? AND state='working'", state, event)
	}()
	b, e := readBinding(ctx, r.store.db, id)
	if e != nil || !b.live() || b.Options.Mode == "notify" || b.session().check(ctx, r.auth) != nil || !r.imCurrent(ctx, b) || received < nowMS()-120000 {
		return
	}
	var cmd imCommand
	if json.Unmarshal([]byte(raw), &cmd) != nil {
		return
	}
	e = r.runIM(ctx, b, cmd, event)
	if e == nil {
		state = "handled"
		return
	}
	if e == ErrSession || e == ErrTool {
		return
	}
	if cmd.GroupHash != "" {
		// 无效指令只在本人已锁定的群回复用法，不泄露其他会话是否存在。
		_, _ = r.store.db.ExecContext(ctx, `INSERT OR IGNORE INTO im_outbox(binding,task,agent,stage,updated,state,due)
			SELECT ?,?,?,'group_help',?,'pending',? WHERE EXISTS(SELECT 1 FROM im_feishu_groups WHERE binding=? AND chat_hash=?)
			AND (SELECT count(*) FROM im_outbox WHERE state='pending')<128`, id, cmd.ReplyTo, b.Options.Agent, nowMS(), nowMS(), id, cmd.GroupHash)
		return
	}
	_, _ = r.store.db.ExecContext(ctx, `INSERT OR REPLACE INTO im_outbox(binding,task,agent,stage,updated,state,due)
 SELECT ?,'',?,'help',?,'pending',? WHERE EXISTS(SELECT 1 FROM im_bindings WHERE id=? AND active=1)`, id, b.Options.Agent, nowMS(), nowMS(), id)
}

func (r *Runtime) runIM(ctx context.Context, b imBinding, cmd imCommand, event string) error {
	if !b.live() || !r.imCurrent(ctx, b) || b.session().check(ctx, r.auth) != nil {
		return ErrSession
	}
	if cmd.Approval != "" {
		if b.Options.Mode != "approve" || cmd.GroupHash != "" {
			return ErrTool
		}
		yes := true
		return r.decide(ctx, b.session(), cmd.Task, cmd.Agent, decision{ID: cmd.Approval, Approve: &yes})
	}
	r.imGate.RLock()
	defer r.imGate.RUnlock()
	if !b.live() || !r.imCurrent(ctx, b) || b.session().check(ctx, r.auth) != nil {
		return ErrSession
	}
	if cmd.GroupHash != "" && !b.allowsFeishuGroup() {
		return ErrSession
	}
	parts := strings.Fields(cmd.Text)
	if len(parts) == 0 {
		return ErrInput
	}
	switch parts[0] {
	case "取消", "停止", "补充", "继续", "状态", "过程", "选择":
		if len(parts) < 2 || len(parts[1]) < 8 {
			return ErrInput
		}
		var task, agent string
		var updated int64
		var n int
		e := r.store.db.QueryRowContext(ctx, `SELECT count(*),o.task,r.agent,r.updated FROM im_origins o JOIN runs r ON r.task=o.task
  LEFT JOIN im_feishu_groups g ON g.binding=o.binding
  WHERE o.binding=? AND substr(o.task,1,?)=? AND ((?='' AND o.platform=?) OR (o.platform=? AND g.chat_hash=?))`,
			b.ID, len(parts[1]), parts[1], cmd.GroupHash, b.Platform, feishuGroup, cmd.GroupHash).Scan(&n, &task, &agent, &updated)
		if e != nil || n != 1 {
			return ErrNotFound
		}
		switch parts[0] {
		case "取消", "停止":
			if len(parts) != 2 {
				return ErrInput
			}
			if e = r.store.stop(ctx, b.Owner, task, agent); e == nil {
				r.interrupt(task, agent)
				r.cancelReview(task, agent)
			}
			return e
		case "状态", "过程":
			if len(parts) != 2 {
				return ErrInput
			}
			if b.Platform == "feishu_app" {
				_, e = r.store.db.ExecContext(ctx, `UPDATE im_outbox SET state='pending',due=?,attempts=0,action=''
					WHERE binding=? AND task=? AND agent=? AND state NOT IN ('sending','uncertain')`, nowMS(), b.ID, task, agent)
				return e
			}
			// 不支持原地更新的渠道只按需发进度。独立指针不覆盖原公告的卡片身份或确认动作。
			_, e = r.store.db.ExecContext(ctx, `INSERT INTO im_outbox(binding,task,agent,stage,updated,state,due)
				SELECT ?,?,'','status',?,'pending',? WHERE (SELECT count(*) FROM im_outbox WHERE state='pending')<128
				ON CONFLICT(binding,task,agent) DO UPDATE SET state='pending',due=excluded.due,updated=excluded.updated,attempts=0
				WHERE im_outbox.state NOT IN ('sending','uncertain')`, b.ID, task, nowMS(), nowMS())
			return e
		case "选择":
			// 企微的事件可能只有秒级精度。迟到的上一轮选择不应用于新问题。
			if len(parts) != 3 || len(parts[2]) != 1 || cmd.Created > 0 && cmd.Created+999 < updated {
				return ErrInput
			}
			index, err := strconv.Atoi(parts[2])
			if err != nil || index < 1 || index > 5 {
				return ErrInput
			}
			var current Task
			if err = r.store.tx(ctx, func(tx *sql.Tx) error {
				var e error
				current, e = loadTask(ctx, tx, task)
				return e
			}); err != nil {
				return err
			}
			if len(current.Runs) != 1 || current.Runs[0].Phase != "options" || current.Runs[0].Updated != updated {
				return ErrConflict
			}
			_, options := r.imQuestion(ctx, task, current.Runs[0])
			if index > len(options) {
				return ErrInput
			}
			return r.store.resume(ctx, b.session(), task, agent, options[index-1], updated)
		default:
			if len(parts) < 3 {
				return ErrInput
			}
			return r.store.resume(ctx, b.session(), task, agent, strings.Join(parts[2:], " "), updated)
		}
	case "确认", "批准", "同意", "绑定", "帮助":
		return ErrInput
	case "发布":
		if len(parts) < 2 || !strings.Contains(cmd.Text, "公告") {
			return ErrInput
		}
	}
	target := b.Options.Agent
	for _, a := range agents {
		name := map[string]string{Meijiaoyang: "煤胶羊", Zhengxiatou: "蒸虾头"}[a]
		cfg, _, _ := r.store.configIM(ctx, b.Owner, a)
		for _, label := range []string{name, cfg.Name} {
			if label != "" && (strings.HasPrefix(cmd.Text, "@"+label) || strings.HasPrefix(cmd.Text, "让"+label) || strings.HasPrefix(cmd.Text, label+" ")) {
				target = a
			}
		}
	}
	// 同一事件在同一会话内还有第二道请求幂等；即使进程中断也不重新提交审批。
	_, e := r.store.dispatch(ctx, b.session(), b.Options.Room, Dispatch{RequestID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(event)).String(), Text: cmd.Text, Agents: []string{target},
		groupHash: cmd.GroupHash, replyTo: cmd.ReplyTo})
	return e
}
func (s *store) configIM(ctx context.Context, owner int64, agent string) (cfg ModelConfig, rev int64, e error) {
	e = s.tx(ctx, func(tx *sql.Tx) error { cfg, rev, e = loadConfig(ctx, tx, owner, agent); return e })
	return
}
