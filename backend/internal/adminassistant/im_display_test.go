package adminassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestIMProgressChoiceAndScopedResult(t *testing.T) {
	ctx := t.Context()
	r, _, b, other := groupRuntime(t)
	s := r.store
	r.reports = &notify.Center{DetailsURL: func(context.Context) string { return "https://example.org" }}
	task, err := s.dispatch(ctx, b.session(), b.Options.Room, dispatchTo(b.Options.Agent))
	require.NoError(t, err)
	number := task.ID[:8]
	message := func() notify.IMPost {
		t.Helper()
		j := imJob{task: task.ID, binding: b.ID, agent: b.Options.Agent}
		require.NoError(t, s.db.QueryRowContext(ctx, "SELECT stage,updated FROM im_outbox WHERE task=? AND agent=?", task.ID, j.agent).Scan(&j.stage, &j.updated))
		m, action, err := r.imMessage(ctx, j, b)
		require.NoError(t, err)
		require.Empty(t, action+m.Action)
		require.Contains(t, m.URL, "?room="+b.Options.Room+"&task="+task.ID)
		return m
	}
	require.Contains(t, message().Body, "排队")
	due := nowMS() + 2000
	_, err = s.db.ExecContext(ctx, "UPDATE im_outbox SET state='accepted',updated=updated-1,message='om_card',due=? WHERE task=?", due, task.ID)
	require.NoError(t, err)
	l, err := s.claim(ctx, b.Options.Agent, 2)
	require.NoError(t, err)
	require.NoError(t, s.delta(ctx, l, "不应外发的草稿"))
	require.NoError(t, s.phase(ctx, l, "searching"))
	require.NoError(t, s.recordTool(ctx, l, &toolCall{ID: uuid.NewString(), Name: "tool_search", Arguments: map[string]any{"query": "不应外发的参数"}}, time.Now(), json.RawMessage(`{"tools":[]}`), true))
	m := message()
	require.Contains(t, m.Body, "查找")
	require.Len(t, m.Process, 2)
	require.Equal(t, "搜索业务工具", m.Process[1].Title)
	var pending int64
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT due FROM im_outbox WHERE task=? AND state='pending' AND message='om_card'`, task.ID).Scan(&pending))
	require.Equal(t, due, pending)
	l.questionOptions = []string{"静默", "弹窗"}
	require.NoError(t, s.recordTool(ctx, l, &toolCall{ID: uuid.NewString(), Name: "ask_admin"}, time.Now(), json.RawMessage(`{}`), true))
	require.NoError(t, s.finish(ctx, l, "waiting_input", "", "公告提醒方式选哪种？"))
	m = message()
	require.Contains(t, m.Body, "公告提醒方式选哪种？\n1. 静默\n2. 弹窗")
	require.Contains(t, m.Hint, "选择 "+number)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT due FROM im_outbox WHERE task=?", task.ID).Scan(&pending))
	require.Less(t, pending, due)
	choose := func(binding imBinding, n string) error {
		return r.runIM(ctx, binding, imCommand{Text: "选择 " + number + " " + n}, uuid.NewString())
	}
	require.Error(t, choose(other, "1"))
	require.Error(t, choose(b, "3"))
	require.Error(t, r.runIM(ctx, b, imCommand{Text: "选择 " + number + " 1", Created: nowMS() - 60000}, uuid.NewString()))
	require.NoError(t, choose(b, "2"))
	require.Error(t, choose(b, "1"))
	l, err = s.claim(ctx, b.Options.Agent, 2)
	require.NoError(t, err)
	require.Equal(t, task.ID, l.task)
	var text string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT text FROM messages WHERE task=? AND agent='' ORDER BY pos DESC LIMIT 1", task.ID).Scan(&text))
	require.Equal(t, "弹窗", text)
	require.NoError(t, s.finish(ctx, l, "completed", "", "**已收到选择**\n- 弹窗"))
	m = message()
	require.Contains(t, m.Body, "**已收到选择**")
	require.Contains(t, m.Title, "用时")
	require.Equal(t, "已收到补充", m.Process[len(m.Process)-1].Title)
	data, _ := json.Marshal(m)
	require.NotContains(t, string(data), "不应外发")
}

func TestIMManualStatusDoesNotReplaceApproval(t *testing.T) {
	for _, kind := range []string{"dingtalk", "wecom_bot"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			r, _, b, _ := groupRuntime(t)
			s := r.store
			_, err := s.db.ExecContext(ctx, "UPDATE ops_monitor_channels SET kind=?", kind)
			require.NoError(t, err)
			_, err = s.db.ExecContext(ctx, "UPDATE im_bindings SET platform=?,options=json_set(options,'$.amounts',json('false'),'$.group',json('false')) WHERE id=?", kind, b.ID)
			require.NoError(t, err)
			b, err = readBinding(ctx, s.db, b.ID)
			require.NoError(t, err)
			task, err := s.dispatch(ctx, b.session(), b.Options.Room, dispatchTo(b.Options.Agent))
			require.NoError(t, err)
			l, err := s.claim(ctx, b.Options.Agent, 2)
			require.NoError(t, err)
			var n int
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT count(*) FROM im_outbox WHERE task=?", task.ID).Scan(&n))
			require.Zero(t, n)
			require.NoError(t, s.recordTool(ctx, l, &toolCall{ID: uuid.NewString(), Name: "admin_payment_dashboard"}, time.Now(), json.RawMessage(`{"已支付单数":12,"实收（按币种）":{"CNY":123.45},"其他":"不可见"}`), true))
			_, err = s.db.ExecContext(ctx, `INSERT INTO im_outbox(binding,task,agent,stage,updated,state,due,action) VALUES(?,?,?,'waiting_approval',?,'accepted',?,'preserve')`, b.ID, task.ID, l.agent, nowMS(), nowMS())
			require.NoError(t, err)
			require.NoError(t, r.runIM(ctx, b, imCommand{Text: "状态 " + task.ID[:8]}, uuid.NewString()))
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT count(*) FROM im_outbox WHERE task=? AND (action='preserve' OR stage='status' AND state='pending')", task.ID).Scan(&n))
			require.Equal(t, 2, n)
			m, approval, err := r.imMessage(ctx, imJob{stage: "status", task: task.ID, binding: b.ID}, b)
			require.NoError(t, err)
			require.Empty(t, m.Action+approval)
			require.Contains(t, m.Process[1].Detail, "12 单")
			require.NoError(t, s.finish(ctx, l, "completed", "", "不可见 123.45"))
			m, _, err = r.imMessage(ctx, imJob{stage: "status", task: task.ID, binding: b.ID}, b)
			require.NoError(t, err)
			require.Contains(t, m.Body, "12 单")
			data, _ := json.Marshal(m)
			require.NotContains(t, string(data), "123.45")
			require.NotContains(t, string(data), "不可见")
		})
	}
}

func TestIMGroupQuestionPrivacyAndWebCredit(t *testing.T) {
	r, _, b, _ := groupRuntime(t)
	ctx, s := t.Context(), r.store
	req := dispatchTo(b.Options.Agent)
	req.groupHash, req.replyTo = imHash("team"), "om_question"
	task, err := s.dispatch(ctx, b.session(), b.Options.Room, req)
	require.NoError(t, err)
	l, err := s.claim(ctx, b.Options.Agent, 2)
	require.NoError(t, err)
	l.questionOptions = []string{"隐藏金额 123.45 元", "另一个选项"}
	require.NoError(t, s.finish(ctx, l, "waiting_input", "", "请确认时间及 admin@example.org"))
	var updated int64
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT updated FROM runs WHERE task=?", task.ID).Scan(&updated))
	m, _, err := r.imMessage(ctx, imJob{task: task.ID, agent: l.agent, updated: updated, stage: "waiting_input"}, b)
	require.NoError(t, err)
	require.Empty(t, m.URL+m.Action)
	require.Equal(t, "om_question", m.ReplyTo)
	require.Contains(t, m.Body, "时间")
	require.NotContains(t, m.Body, "123.45")
	require.NotContains(t, m.Body, "example.org")
	require.NotContains(t, m.Hint, "选择")
	require.Error(t, r.runIM(ctx, b, imCommand{Text: "选择 " + task.ID[:8] + " 1", GroupHash: req.groupHash}, uuid.NewString()))
	session := b.session()
	session.binding = ""
	web, err := s.dispatch(ctx, session, b.Options.Room, dispatchTo(b.Options.Agent))
	require.NoError(t, err)
	l, err = s.claim(ctx, b.Options.Agent, 2)
	require.NoError(t, err)
	l.questionOptions, l.creditChoice = creditMethods, true
	require.NoError(t, s.finish(ctx, l, "waiting_input", "", "给用户 #111（admin@example.org）增加 $987.65，按哪种方式入账？"))
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT updated FROM runs WHERE task=?", web.ID).Scan(&updated))
	b.Options.Web = true
	m, _, err = r.imMessage(ctx, imJob{task: web.ID, agent: l.agent, updated: updated, stage: "waiting_input"}, b)
	require.NoError(t, err)
	require.Empty(t, m.Action+m.Hint)
	require.Empty(t, m.Process)
	require.Contains(t, m.Body, "站内选择入账方式")
	for _, word := range []string{"987.65", "example.org", "#111"} {
		require.NotContains(t, m.Body, word)
	}
	require.Error(t, r.runIM(ctx, b, imCommand{Text: "选择 " + web.ID[:8] + " 1"}, uuid.NewString()))
	for _, item := range []string{"[点我](/test)", "admin@example.com", "令牌：abcd", "https://example.org", "hello\u200bworld", strings.Repeat("a", 30)} {
		require.False(t, safeIMText(item))
	}
}

func TestIMLinkTargetsOlderTaskOnlyInOwnRoom(t *testing.T) {
	ctx := t.Context()
	s, owner, room := testStore(t)
	item, err := s.dispatch(ctx, owner, room, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	require.NoError(t, s.stop(ctx, owner.UserID, item.ID, Meijiaoyang))
	for range 32 {
		next, err := s.dispatch(ctx, owner, room, dispatchTo(Meijiaoyang))
		require.NoError(t, err)
		require.NoError(t, s.stop(ctx, owner.UserID, next.ID, Meijiaoyang))
	}
	snap, _, err := s.read(ctx, owner.UserID, room, -1, item.ID)
	require.NoError(t, err)
	require.Equal(t, item.ID, snap.Tasks[0].ID)
	other, err := s.create(ctx, owner.UserID, "另一个会话")
	require.NoError(t, err)
	snap, _, err = s.read(ctx, owner.UserID, other.ID, -1, item.ID)
	require.NoError(t, err)
	require.Empty(t, snap.Tasks)
	_, _, err = s.read(ctx, owner.UserID+1, room, -1, item.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

// 使用隔离的本机授权账本和本地流式响应，验证 IM 回复选项后仍由同一个任务继续调用工具。
func TestIMWorkerChoicePostgres(t *testing.T) {
	db, ctx := localLedger(t), t.Context()
	r, ch, b, _ := groupRuntime(t)
	r.db, r.models = db, localKeyReader{}
	_, err := db.Exec(`CREATE TABLE ops_monitor_channels(id TEXT,kind TEXT,enabled BOOLEAN,settings JSONB,revision INTEGER,updated_at TIMESTAMPTZ)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO ops_monitor_channels VALUES($1,$2,true,'{"assistant_im":true}',$3,$4)`, ch.ID, ch.Kind, ch.Revision, ch.UpdatedAt)
	require.NoError(t, err)
	r.ledger, err = agenttools.NewExecutionLedger(db)
	require.NoError(t, err)
	// 公共测试配置只够预留两轮，这条链路要依次提问、搜索和回答。
	cfg, _, err := r.store.configIM(ctx, b.Owner, b.Options.Agent)
	require.NoError(t, err)
	cfg.DailyTokens = 3 * int64(cfg.ContextTokens)
	require.NoError(t, r.store.setConfig(ctx, b.Owner, b.Options.Agent, cfg))
	input := func(id, text string) {
		t.Helper()
		require.NoError(t, r.acceptIM(ctx, ch, notify.IMEvent{ID: id, Text: text, Sender: b.sender, Chat: b.chat, Created: nowMS()}))
		r.processOneIM(ctx)
	}
	input("om_start", "查一下通知相关工具，先问我场景。")
	round := 0
	w := worker{r: r, name: b.Options.Agent, dial: dialBuiltin}
	w.gateway = http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		rw.Header().Set("Content-Type", "text/event-stream")
		round++
		var name, args string
		switch round {
		case 1:
			name, args = "ask_admin", `{"question":"想看哪种场景？","options":["告警","公告"]}`
		case 2:
			if !strings.Contains(string(body), "管理员：公告") {
				t.Error("续跑缺少选中的内容")
			}
			name, args = "tool_search", `{"query":"公告"}`
		case 3:
			if !strings.Contains(string(body), `"role":"tool"`) {
				t.Error("续跑没有接收工具结果")
			}
			fmt.Fprint(rw, "data: "+`{"choices":[{"index":0,"delta":{"content":"**公告**工具已核对。"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
			return
		default:
			t.Error("任务未正常结束")
			return
		}
		fmt.Fprintf(rw, "data: "+`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"type":"function","id":"call_local","function":{"name":%q,"arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n", name, args)
	})
	run := func() (string, notify.IMPost) {
		t.Helper()
		l, err := r.store.claim(ctx, b.Options.Agent, 2)
		require.NoError(t, err)
		w.execute(l)
		var detail string
		require.NoError(t, r.store.db.QueryRowContext(ctx, "SELECT detail FROM runs WHERE task=?", l.task).Scan(&detail))
		j := imJob{task: l.task, binding: b.ID, agent: l.agent}
		require.NoError(t, r.store.db.QueryRowContext(ctx, "SELECT stage,updated FROM im_outbox WHERE task=? AND agent=?", j.task, j.agent).Scan(&j.stage, &j.updated))
		require.NotEqual(t, "failed", j.stage, detail)
		msg, _, err := r.imMessage(ctx, j, b)
		require.NoError(t, err)
		return j.task, msg
	}
	task, question := run()
	require.Equal(t, "waiting_input", question.Stage)
	require.Contains(t, question.Body, "2. 公告")
	input("om_pick", "选择 "+task[:8]+" 2")
	next, answer := run()
	require.Equal(t, task, next)
	require.Equal(t, "completed", answer.Stage)
	require.Equal(t, 3, round)
	require.Contains(t, answer.Body, "**公告**工具已核对。")
	require.Len(t, answer.Process, 4)
	require.Equal(t, "搜索业务工具", answer.Process[3].Title)
}
