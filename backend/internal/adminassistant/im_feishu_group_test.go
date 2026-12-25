package adminassistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type groupSessions map[int64]Session

func (sessions groupSessions) ValidateManagedAdminSession(_ context.Context, id int64, sid string, version int64, expiry time.Time) error {
	s, ok := sessions[id]
	if !ok || s.ID != sid || s.Version != version || !expiry.After(time.Now()) || expiry.After(s.ExpiresAt) {
		return ErrSession
	}
	return nil
}

func groupRuntime(t *testing.T) (*Runtime, domain.Channel, imBinding, imBinding) {
	t.Helper()
	ctx := t.Context()
	s, owner, room := testStore(t)
	partner := Session{UserID: 2, ID: uuid.NewString(), Version: 1, ExpiresAt: owner.ExpiresAt}
	other, err := s.create(ctx, partner.UserID, "合伙管理员")
	require.NoError(t, err)
	cfg, _, err := s.configIM(ctx, owner.UserID, Meijiaoyang)
	require.NoError(t, err)
	for _, a := range agents {
		require.NoError(t, s.setConfig(ctx, partner.UserID, a, cfg))
	}
	r := &Runtime{store: s, db: s.db, ctx: ctx, auth: groupSessions{1: owner, 2: partner}, requests: make(chan struct{}, 1)}
	r.online.Store(true)
	c := domain.Channel{ID: "app", Kind: "feishu_app", Enabled: true, Revision: 1, UpdatedAt: time.Now().UTC().Truncate(time.Second), Settings: map[string]string{"app_id": "cli_app", "tenant_id": "tenant", "assistant_im": "true", "im_amounts": "true"}}
	_, err = s.db.ExecContext(ctx, `CREATE TABLE ops_monitor_channels(id TEXT,kind TEXT,enabled INTEGER,settings TEXT,revision INTEGER,updated_at DATETIME)`)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO ops_monitor_channels VALUES(?,?,1,'{"assistant_im":"true"}',?,?)`, c.ID, c.Kind, c.Revision, c.UpdatedAt.Format(time.RFC3339))
	require.NoError(t, err)
	bind := func(who Session, cid, sender string, amounts bool) imBinding {
		t.Helper()
		o := imOptions{Channel: c.ID, Room: cid, Agent: Meijiaoyang, Mode: "request", Group: true, Amounts: true, GroupAmounts: amounts, Minutes: 30}
		pair, e := r.beginBinding(ctx, who, o, c)
		require.NoError(t, e)
		e = r.acceptIM(ctx, c, notify.IMEvent{ID: "om_pair_" + sender, Sender: sender, Chat: "oc_" + sender, Text: "绑定 " + pair.Challenge, Created: nowMS()})
		require.NoError(t, e)
		b, e := readBinding(ctx, s.db, pair.ID)
		require.NoError(t, e)
		require.False(t, b.Active)
		msg, _, e := r.imMessage(ctx, imJob{stage: "pair", binding: pair.ID}, b)
		require.NoError(t, e)
		require.Empty(t, msg.ReplyTo)
		proof := strings.Fields(msg.Body)[1]
		confirm := func(session Session, code string) int {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/im/"+pair.ID+"/confirm", strings.NewReader(`{"proof":"`+code+`"}`))
			r.Serve(w, req, session, "im_confirm", pair.ID, "")
			return w.Code
		}
		// 未配置 TOTP 服务的站点仍需原管理员、原会话、有效且未使用的私聊配对码。
		otherLogin := who
		otherLogin.ID = uuid.NewString()
		require.Equal(t, http.StatusUnauthorized, confirm(otherLogin, proof))
		require.Equal(t, http.StatusBadRequest, confirm(who, "XXXXXXXX"))
		require.Equal(t, http.StatusNoContent, confirm(who, proof))
		require.Equal(t, http.StatusConflict, confirm(who, proof))
		b, e = readBinding(ctx, s.db, pair.ID)
		require.NoError(t, e)
		require.True(t, b.live())
		return b
	}
	return r, c, bind(owner, room, "ou_a", false), bind(partner, other.ID, "ou_b", true)
}

func TestFeishuGroupIndependentAdminsAndBoundaries(t *testing.T) {
	r, c, a, b := groupRuntime(t)
	ctx := t.Context()
	db := r.store.db
	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		require.NoError(t, db.QueryRowContext(ctx, query, args...).Scan(&n))
		return n
	}
	send := func(id, sender, chat, body string, group bool) {
		t.Helper()
		require.NoError(t, r.acceptIM(ctx, c, notify.IMEvent{ID: "om_" + id, Sender: sender, Chat: chat, Created: nowMS(), Text: body, Group: group}))
		r.processOneIM(ctx)
	}
	send("unbound", "ou_stranger", "oc_team", "查流水", true)
	send("bind", a.sender, "oc_team", "绑定 0123456789abcdef0123456789abcdef", true)
	require.NoError(t, r.acceptIM(ctx, c, notify.IMEvent{ID: "om_action", Sender: a.sender, Chat: "oc_team", Created: nowMS(), Group: true, Action: uuid.NewString(), Message: "om_card"}))
	require.Zero(t, count("SELECT count(*) FROM im_inbox WHERE state<>'paired'"))
	send("task_a", a.sender, "oc_team", "煤胶羊 查今日流水", true)
	send("task_a", a.sender, "oc_team", "煤胶羊 查今日流水", true)
	send("task_b", b.sender, "oc_team", "蒸虾头 查今日扣费", true)
	send("another", a.sender, "oc_other", "查今日流水", true)
	require.Equal(t, 2, count("SELECT count(*) FROM tasks"))
	require.Equal(t, 2, count("SELECT count(*) FROM im_feishu_groups WHERE chat_hash=?", imHash("oc_team")))
	require.Equal(t, 2, count("SELECT count(*) FROM im_feishu_replies"))
	var task string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT task FROM im_feishu_replies WHERE binding=? AND message_id='om_task_a'", a.ID).Scan(&task))
	send("private", a.sender, a.chat, "我的其他私聊内容", false)
	var private string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT task FROM im_origins WHERE binding=? AND platform='feishu_app'", a.ID).Scan(&private))
	send("wrong_owner", b.sender, "oc_team", "取消 "+task[:8], true)
	send("from_private", a.sender, a.chat, "取消 "+task[:8], false)
	send("from_group", a.sender, "oc_team", "取消 "+private[:8], true)
	send("approve", a.sender, "oc_team", "确认 "+task[:8], true)
	require.Equal(t, 3, count("SELECT count(*) FROM runs WHERE state='queued'"))
	require.Equal(t, 1, count("SELECT count(*) FROM runs WHERE agent=? AND session_id=?", Zhengxiatou, b.sessionID))
	require.Equal(t, 2, count("SELECT count(*) FROM runs WHERE agent=? AND session_id=?", Meijiaoyang, a.sessionID))
	_, err := r.store.db.ExecContext(ctx, "INSERT INTO memories VALUES(?,?,?,?)", a.Owner, "preferences", "私人偏好不外发", nowMS())
	require.NoError(t, err)
	send("stop", a.sender, a.chat, "取消 "+private[:8], false)
	l, err := r.store.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	require.True(t, l.group)
	require.Equal(t, task, l.task)
	require.Equal(t, a.ID, l.session.binding)
	lines, err := r.store.transcript(ctx, l, 8192)
	require.NoError(t, err)
	history, _ := json.Marshal(lines)
	require.Contains(t, string(history), "查今日流水")
	require.NotContains(t, string(history), "其他私聊内容")
	require.NotContains(t, string(history), "私人偏好不外发")
	for name, allowed := range map[string]bool{"admin_dashboard_stats": true, "admin_payment_dashboard": true, "admin_announcement_draft": true, "admin_announcement_publish": true, "admin_lottery_draft": true, "admin_lottery_publish": false, "admin_downstream_discount": false, "admin_user_balance_adjust": false} {
		spec, ok := agenttools.Find(name)
		require.True(t, ok)
		require.Equal(t, allowed, r.imCanUse(ctx, spec, l), name)
	}
	require.NoError(t, r.store.finish(ctx, l, "waiting_input", "", "请补充时间"))
	send("cannot_resume", b.sender, "oc_team", "补充 "+task[:8]+" 今天", true)
	require.Equal(t, 1, count("SELECT count(*) FROM runs WHERE task=? AND state='waiting_input'", task))
	send("resume", a.sender, "oc_team", "补充 "+task[:8]+" 今天", true)
	require.Equal(t, 1, count("SELECT count(*) FROM runs WHERE task=? AND state='queued'", task))
	send("cancel", a.sender, "oc_team", "取消 "+task[:8], true)
	require.Equal(t, 1, count("SELECT count(*) FROM runs WHERE task=? AND state='stopped'", task))
	require.NoError(t, r.revokeIM(ctx, a.Owner, a.ID))
	require.Zero(t, count("SELECT count(*) FROM im_feishu_replies WHERE binding=?", a.ID))
	require.Zero(t, count("SELECT count(*) FROM im_feishu_groups WHERE binding=?", a.ID))
	require.Zero(t, count("SELECT count(*) FROM im_outbox WHERE binding=?", a.ID))
	require.Equal(t, 1, count("SELECT count(*) FROM im_feishu_replies WHERE binding=?", b.ID))
	send("revoked", a.sender, "oc_team", "查流水", true)
	delete(r.auth.(groupSessions), b.Owner)
	send("expired", b.sender, "oc_team", "查流水", true)
	require.Equal(t, 3, count("SELECT count(*) FROM tasks"))
}

func TestFeishuGroupDoesNotInheritPrivateApproval(t *testing.T) {
	r, c, a, _ := groupRuntime(t)
	ctx, db := t.Context(), r.store.db
	invalid := a.Options
	invalid.Mode = "notify"
	_, err := r.beginBinding(ctx, a.session(), invalid, c)
	require.ErrorIs(t, err, ErrInput)
	invalid.Mode = "request"
	invalid.GroupAmounts = true
	invalid.Amounts = false
	_, err = r.beginBinding(ctx, a.session(), invalid, c)
	require.ErrorIs(t, err, ErrInput)
	_, err = db.ExecContext(ctx, `UPDATE im_bindings SET options=json_set(options,'$.mode','approve') WHERE id=?`, a.ID)
	require.NoError(t, err)
	a, err = readBinding(ctx, db, a.ID)
	require.NoError(t, err)
	req := dispatchTo(Meijiaoyang)
	req.groupHash, req.replyTo = imHash("oc_team"), "om_pending"
	task, err := r.store.dispatch(ctx, a.session(), a.Options.Room, req)
	require.NoError(t, err)
	list, err := r.imList(ctx, a.Owner)
	require.NoError(t, err)
	require.True(t, list.(map[string]any)["bindings"].([]imBinding)[0].GroupLinked)
	card := Review{ID: uuid.NewString(), Tool: "admin_announcement_draft", Expires: nowMS() + 60000, Preview: map[string]any{"标题": "公告", "正文": "未公开的正文"}}
	require.True(t, imApproval(card))
	data, err := json.Marshal(card)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO reviews VALUES(?,?,?,?,?)", task.ID, Meijiaoyang, card.ID, string(data), card.Expires)
	require.NoError(t, err)
	j := imJob{binding: a.ID, task: task.ID, agent: Meijiaoyang, stage: "waiting_approval", updated: nowMS()}
	_, err = db.ExecContext(ctx, `UPDATE runs SET state='waiting_input',phase='approval',updated=? WHERE task=?`, j.updated, task.ID)
	require.NoError(t, err)
	m, approval, err := r.imMessage(ctx, j, a)
	require.NoError(t, err)
	require.Equal(t, "om_pending", m.ReplyTo)
	require.Empty(t, m.Action+m.Button+m.URL+approval)
	require.Contains(t, m.Body, "站内")
	require.NotContains(t, m.Body, "未公开的正文")
	yes := true
	require.ErrorIs(t, r.decide(ctx, a.session(), task.ID, Meijiaoyang, decision{ID: card.ID, Approve: &yes}), ErrTool)
	_, err = db.ExecContext(ctx, "DELETE FROM im_feishu_replies WHERE task=?", task.ID)
	require.NoError(t, err)
	_, _, err = r.imMessage(ctx, j, a)
	require.ErrorIs(t, err, ErrSession)
}

func TestFeishuGroupResultsAreScopedToOriginalMessage(t *testing.T) {
	r, _, a, b := groupRuntime(t)
	ctx := t.Context()
	s := r.store
	do := func(binding imBinding, name, result, reply string) notify.IMPost {
		t.Helper()
		req := dispatchTo(Meijiaoyang)
		req.groupHash = imHash("oc_team")
		req.replyTo = "om_" + uuid.NewString()
		task, err := s.dispatch(ctx, binding.session(), binding.Options.Room, req)
		require.NoError(t, err)
		require.Equal(t, feishuGroup, task.Platform)
		l, err := s.claim(ctx, Meijiaoyang, 2)
		require.NoError(t, err)
		if name != "" {
			require.NoError(t, s.recordTool(ctx, l, &toolCall{ID: uuid.NewString(), Name: name}, time.Now(), json.RawMessage(result), true))
		}
		require.NoError(t, s.finish(ctx, l, "completed", "", reply))
		job := imJob{binding: binding.ID, task: task.ID, agent: l.agent}
		require.NoError(t, s.db.QueryRowContext(ctx, "SELECT stage,updated FROM im_outbox WHERE binding=? AND task=?", binding.ID, task.ID).Scan(&job.stage, &job.updated))
		require.Equal(t, "completed", job.stage)
		m, approval, err := r.imMessage(ctx, job, binding)
		require.NoError(t, err)
		require.Equal(t, req.replyTo, m.ReplyTo)
		require.Empty(t, approval+m.Action+m.Button+m.URL)
		return m
	}
	const payment = `{"已支付单数":12,"实收（按币种）":{"CNY":123.45},"其他":"不应回传"}`
	hidden := do(a, "admin_payment_dashboard", payment, "不应回传 123.45")
	require.Contains(t, hidden.Body, "12 单")
	require.NotContains(t, hidden.Body, "123.45")
	require.NotContains(t, hidden.Body, "不应回传")
	shown := do(b, "admin_payment_dashboard", payment, "不应回传")
	require.Contains(t, shown.Body, "CNY 123.45")
	require.NotContains(t, shown.Body, "不应回传")
	require.Contains(t, do(a, "tool_search", `{"tools":[]}`, "请先核对第 2 步").Body, "第 2 步")
	require.NotContains(t, do(a, "", "", "联系 admin@example.com").Body, "example.com")
	require.NotContains(t, do(a, "", "", "今日实收 999 元").Body, "999")
	req := dispatchTo(Meijiaoyang)
	req.groupHash, req.replyTo = imHash("oc_other"), "om_other"
	_, err := s.dispatch(ctx, a.session(), a.Options.Room, req)
	require.ErrorIs(t, err, ErrSession)
}
