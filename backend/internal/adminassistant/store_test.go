package adminassistant

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func testStore(t *testing.T) (*store, Session, string) {
	t.Helper()
	ctx := t.Context()
	s, err := openStore(ctx, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { s.db.Close() })
	_, err = s.db.Exec("UPDATE assistant_switch SET enabled=1 WHERE singleton=1")
	require.NoError(t, err)
	user := Session{UserID: 1, ID: uuid.NewString(), Version: 1, ExpiresAt: time.Now().Add(time.Hour)}
	cfg := ModelConfig{KeyID: 1, GroupID: 1, Model: "offline", ContextTokens: 16384, OutputTokens: 1024, MaxSteps: 30, DailyTokens: 32768, MonthlyTokens: 65536}
	for _, a := range agents {
		require.NoError(t, s.setConfig(ctx, user.UserID, a, cfg))
	}
	c, err := s.create(ctx, user.UserID, "管理群")
	require.NoError(t, err)
	return s, user, c.ID
}

func dispatchTo(a ...string) Dispatch {
	return Dispatch{RequestID: uuid.NewString(), Text: "核对今日流水", Agents: a}
}

func TestDispatchSlotsAndReplay(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	req := dispatchTo(agents[:]...)
	task, err := s.dispatch(ctx, user, cid, req)
	require.NoError(t, err)
	device := user
	device.ID = uuid.NewString()
	retry, err := s.dispatch(ctx, device, cid, req)
	require.NoError(t, err)
	require.Equal(t, task.ID, retry.ID)
	req.Text = "另一个任务"
	_, err = s.dispatch(ctx, user, cid, req)
	require.ErrorIs(t, err, ErrConflict)
	other := user
	other.UserID++
	_, err = s.dispatch(ctx, other, cid, req)
	require.ErrorIs(t, err, ErrNotFound)
	_, _, err = s.read(ctx, other.UserID, cid, -1)
	require.ErrorIs(t, err, ErrNotFound)
	require.ErrorIs(t, s.stop(ctx, other.UserID, task.ID, ""), ErrNotFound)
	var wg sync.WaitGroup
	var leases [2]lease
	var errs [2]error
	for i, a := range agents {
		wg.Go(func() { leases[i], errs[i] = s.claim(ctx, a, 2) })
	}
	wg.Wait()
	for i, l := range leases {
		require.NoError(t, errs[i])
		require.Equal(t, task.ID, l.task)
		require.NoError(t, s.beginRound(ctx, l))
		require.NoError(t, s.delta(ctx, l, "正在查询"))
		_, err = s.claim(ctx, l.agent, 2)
		require.ErrorIs(t, err, ErrNotFound)
	}
	n, q, _, err := s.status(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Zero(t, q)
	snapshot, _, err := s.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	require.Len(t, snapshot.Tasks, 1)
	require.Equal(t, "正在查询", snapshot.Tasks[0].Runs[1].Draft)
	require.NoError(t, s.stop(ctx, user.UserID, task.ID, agents[0]))
	require.ErrorIs(t, s.delta(ctx, leases[0], "过期回包"), ErrLease)
	require.NoError(t, s.finish(ctx, leases[1], "completed", "", "汇总结果"))
	_, events, err := s.read(ctx, user.UserID, cid, snapshot.Conversation.Seq)
	require.NoError(t, err)
	require.Len(t, events, 3)
	for i, event := range events {
		require.Equal(t, snapshot.Conversation.Seq+int64(i+1), event.Seq)
	}
	require.Equal(t, "message", events[1].Kind)
}

func TestResumeSharedSlotHandoffAndMemory(t *testing.T) {
	s, user, cid := testStore(t)
	ctx := t.Context()
	other := user
	other.UserID++
	note := "使用本站时区"
	_, err := s.memory(ctx, user, cid, &note)
	require.NoError(t, err)
	_, err = s.memory(ctx, other, cid, nil)
	require.ErrorIs(t, err, ErrNotFound)
	req := dispatchTo(Meijiaoyang)
	req.AllowHandoff = true
	task, err := s.dispatch(ctx, user, cid, req)
	require.NoError(t, err)
	l, err := s.claim(ctx, "", 1)
	require.NoError(t, err)
	_, err = s.claim(ctx, "", 1)
	require.ErrorIs(t, err, ErrNotFound)
	require.NoError(t, s.finish(ctx, l, "waiting_input", "", "哪种币种？"))
	n, q, _, err := s.status(ctx)
	require.NoError(t, err)
	require.Zero(t, n)
	require.Equal(t, 1, q)
	snap, _, err := s.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	rev := snap.Tasks[0].Runs[0].Updated
	require.ErrorIs(t, s.resume(ctx, other, task.ID, l.agent, "人民币", rev), ErrNotFound)
	require.NoError(t, s.resume(ctx, user, task.ID, l.agent, "人民币", rev))
	require.ErrorIs(t, s.resume(ctx, user, task.ID, l.agent, "美元", rev), ErrConflict)
	fresh, err := s.claim(ctx, "", 1)
	require.NoError(t, err)
	require.Greater(t, fresh.generation, l.generation)
	require.ErrorIs(t, s.renew(ctx, l), ErrLease)
	require.NoError(t, s.handoff(ctx, fresh, Zhengxiatou, "查支付"))
	next, err := s.claim(ctx, "", 1)
	require.NoError(t, err)
	require.Equal(t, Zhengxiatou, next.agent)
	require.False(t, next.handoff)
	require.ErrorIs(t, s.handoff(ctx, next, Meijiaoyang, "重复转交"), ErrConflict)
	require.NoError(t, s.tx(ctx, func(tx *sql.Tx) error {
		for range 20 {
			if e := addMessage(ctx, tx, cid, uuid.NewString(), "", "无关消息"); e != nil {
				return e
			}
		}
		return nil
	}))
	lines, err := s.transcript(ctx, next, 8192)
	require.NoError(t, err)
	require.Contains(t, lines[0].Text, note)
	for _, word := range []string{"人民币", "哪种币种", "查支付"} {
		require.Contains(t, lines[len(lines)-1].Text, word)
	}
	require.NoError(t, s.control(ctx, "all", true))
	require.ErrorIs(t, s.live(ctx, next), ErrLease)
	_, err = s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.ErrorIs(t, err, ErrPaused)
	require.NoError(t, s.control(ctx, "all", false))
}

func TestConversationRenameDeleteAndActiveProtection(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	require.NoError(t, s.renameConversation(ctx, user.UserID, cid, "  新标题  "))
	snapshot, _, err := s.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	require.Equal(t, "新标题", snapshot.Conversation.Title)
	other := user
	other.UserID++
	require.ErrorIs(t, s.renameConversation(ctx, other.UserID, cid, "越权"), ErrNotFound)
	task, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	require.NoError(t, s.renameConversation(ctx, user.UserID, cid, "运行中"))
	require.ErrorIs(t, s.deleteConversation(ctx, user.UserID, cid), ErrBusy)
	require.NoError(t, s.finish(ctx, l, "completed", "", "已完成"))
	require.NoError(t, s.renameConversation(ctx, user.UserID, cid, "归档对话"))
	require.NoError(t, s.deleteConversation(ctx, user.UserID, cid))
	_, _, err = s.read(ctx, user.UserID, cid, -1)
	require.ErrorIs(t, err, ErrNotFound)
	err = s.resume(ctx, user, task.ID, Meijiaoyang, "继续", 1)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestAssistantSharedMemoryIsOwnerScopedAndAssistantMaintained(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	_, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang, Zhengxiatou))
	require.NoError(t, err)
	entry := "管理员指定人民币按币种分开汇报。"
	content, err := s.memory(ctx, user, "shared", nil)
	require.NoError(t, err)
	require.Empty(t, content)
	l1, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	require.NoError(t, s.appendSharedMemory(ctx, l1, "call_first", entry))
	require.NoError(t, s.appendSharedMemory(ctx, l1, "call_first", entry))
	l2, err := s.claim(ctx, Zhengxiatou, 2)
	require.NoError(t, err)
	second := "管理员要求先校验统计日期。"
	require.NoError(t, s.appendSharedMemory(ctx, l2, "call_second", second))
	content, err = s.memory(ctx, user, "shared", nil)
	require.NoError(t, err)
	require.Contains(t, content, entry)
	require.Contains(t, content, second)
	require.Contains(t, content, "<!-- assistant-memory:call_first -->")
	require.Equal(t, 1, strings.Count(content, entry))
	other := user
	other.UserID++
	content, err = s.memory(ctx, other, "shared", nil)
	require.NoError(t, err)
	require.Empty(t, content)
	require.ErrorIs(t, s.appendSharedMemory(ctx, l2, "call_secret", "请记住 api_key: secret-value"), ErrInput)
	changed := "管理员指定美元按币种分开汇报。"
	_, err = s.memory(ctx, user, "shared", &changed)
	require.NoError(t, err)
	content, err = s.memory(ctx, user, "shared", nil)
	require.NoError(t, err)
	require.Equal(t, changed, strings.TrimRight(content, "\n"))
}

func TestAssistantSharedMemoryFileFeedsContextAndMigratesLegacyMemory(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	_, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)

	content := "管理员确认：执行前先核对统计日期。"
	_, err = s.db.Exec("INSERT INTO memories VALUES(?,?,?,?)", user.UserID, "shared", content, nowMS())
	require.NoError(t, err)
	lines, err := s.transcript(ctx, l, 8192)
	require.NoError(t, err)
	var prompt strings.Builder
	for _, line := range lines {
		prompt.WriteString(line.Text)
	}
	require.Contains(t, prompt.String(), content)

	file, err := os.ReadFile(s.sharedMemoryPath(user.UserID))
	require.NoError(t, err)
	require.Equal(t, content, string(file))
	var legacyRows int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM memories WHERE owner=? AND scope='shared'", user.UserID).Scan(&legacyRows))
	require.Zero(t, legacyRows)
}

func TestAssistantSharedMemoryFileHasHardSizeLimit(t *testing.T) {
	s, user, _ := testStore(t)
	path := s.sharedMemoryPath(user.UserID)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", 256*1024+1)), 0600))
	_, err := s.memory(t.Context(), user, "shared", nil)
	require.ErrorIs(t, err, ErrCapacity)
	require.ErrorIs(t, s.writeSharedMemory(user.UserID, strings.Repeat("x", 256*1024+1)), ErrCapacity)
}

func TestAssistantConfigZeroLimitsAllowUnboundedTaskIterations(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	cfg := ModelConfig{
		KeyID: 1, GroupID: 1, Model: "offline", ContextTokens: 1_000_000, OutputTokens: 100_000,
		MaxSteps: 0, TimeoutSeconds: 0, DailyTokens: 0, MonthlyTokens: 0,
	}
	require.True(t, cfg.valid())
	require.NoError(t, s.setConfig(ctx, user.UserID, Meijiaoyang, cfg))
	require.NoError(t, s.setConfig(ctx, user.UserID, Zhengxiatou, cfg))
	task, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	require.Zero(t, l.deadline)
	for range 300 {
		require.NoError(t, s.beginRound(ctx, l))
		require.NoError(t, s.phase(ctx, l, "checking"))
	}
	require.NoError(t, s.finish(ctx, l, "completed", "", "long task completed"))
	snapshot, _, err := s.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	require.Equal(t, task.ID, snapshot.Tasks[0].ID)
	require.Equal(t, "completed", snapshot.Tasks[0].Runs[0].State)
}

func TestLegacyLimitNormalizationKeepsExplicitTokenBudgets(t *testing.T) {
	cfg := ModelConfig{
		ContextTokens: 65_536, OutputTokens: 4096, MaxSteps: 30, TimeoutSeconds: 180,
		DailyTokens: 10_000_000, MonthlyTokens: 150_000_000,
	}
	normalizeModelConfigLimits(&cfg)
	require.Zero(t, cfg.ContextTokens)
	require.Zero(t, cfg.OutputTokens)
	require.Zero(t, cfg.MaxSteps)
	require.Zero(t, cfg.TimeoutSeconds)
	require.EqualValues(t, 10_000_000, cfg.DailyTokens)
	require.EqualValues(t, 150_000_000, cfg.MonthlyTokens)
	require.Equal(t, 1, cfg.LimitsVersion)
}

func TestRestartAndBudget(t *testing.T) {
	s, user, cid := testStore(t)
	ctx := t.Context()
	_, err := s.dispatch(ctx, user, cid, dispatchTo(agents[:]...))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	_, err = s.claim(ctx, Zhengxiatou, 2)
	require.NoError(t, err)
	require.NoError(t, s.beginRound(ctx, l))
	_, err = s.db.Exec("UPDATE runs SET lease_until=?,session_exp=CASE WHEN agent=? THEN 0 ELSE session_exp END", nowMS(), Zhengxiatou)
	require.NoError(t, err)
	require.NoError(t, s.db.Close())
	fresh, err := openStore(ctx, s.dir)
	require.NoError(t, err)
	defer fresh.db.Close()
	require.Equal(t, s.id, fresh.id)
	require.NoError(t, fresh.recover(ctx, nil))
	snap, _, err := fresh.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	require.Equal(t, "paused_auth", snap.Tasks[0].Runs[1].State)
	next, err := fresh.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	require.ErrorIs(t, fresh.finish(ctx, l, "completed", "", "迟到的结果"), ErrLease)
	require.NoError(t, fresh.beginRound(ctx, next))
	require.ErrorIs(t, fresh.beginRound(ctx, next), ErrBudget)
	_, err = fresh.db.Exec("UPDATE runs SET deadline=?,lease_until=? WHERE agent=?", nowMS()-1, nowMS(), Meijiaoyang)
	require.NoError(t, err)
	require.NoError(t, fresh.recover(ctx, nil))
	snap, _, err = fresh.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	require.Equal(t, "failed", snap.Tasks[0].Runs[0].State)
}

func TestCapacityRetentionAndResync(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	var pages int
	require.NoError(t, s.db.QueryRow("PRAGMA max_page_count").Scan(&pages))
	require.Equal(t, 262144, pages)
	for range maxQueue / 2 {
		_, err := s.dispatch(ctx, user, cid, dispatchTo(agents[:]...))
		require.NoError(t, err)
	}
	_, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.ErrorIs(t, err, ErrQueue)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	for range maxEvents {
		require.NoError(t, s.delta(ctx, l, "流"))
	}
	require.ErrorIs(t, s.delta(ctx, l, strings.Repeat("x", maxReply)), ErrInput)
	snap, events, err := s.read(ctx, user.UserID, cid, 1)
	require.NoError(t, err)
	require.NotNil(t, snap)
	require.Empty(t, events)
	_, err = s.db.Exec("UPDATE conversations SET updated=0")
	require.NoError(t, err)
	require.NoError(t, s.cleanup(ctx, time.Hour))
	require.NoError(t, s.live(ctx, l))
	require.NoError(t, s.control(ctx, "all", true))
	_, err = s.db.Exec("UPDATE conversations SET updated=0")
	require.NoError(t, err)
	require.NoError(t, s.cleanup(ctx, time.Hour))
	_, _, err = s.read(ctx, user.UserID, cid, -1)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = s.db.Exec("PRAGMA max_page_count=500")
	require.NoError(t, err)
	_, err = s.create(ctx, user.UserID, "容量不足")
	require.ErrorIs(t, err, ErrCapacity)
}

func TestChangeConfigInvalidatesActiveRound(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	_, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	changed := l.cfg
	changed.Model = "new-model"
	require.NoError(t, s.setConfig(ctx, user.UserID, l.agent, changed))
	require.ErrorIs(t, s.beginRound(ctx, l), ErrConflict)
	require.ErrorIs(t, s.delta(ctx, l, "迟到的结果"), ErrConflict)
	require.ErrorIs(t, s.finish(ctx, l, "completed", "", "迟到的结果"), ErrConflict)
	require.NoError(t, s.finish(ctx, l, "paused_auth", ErrConflict.Error(), ""))
	snap, _, err := s.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	require.Len(t, snap.Messages, 1)
	require.NoError(t, s.resume(ctx, user, l.task, l.agent, "", snap.Tasks[0].Runs[0].Updated))
	retry, err := s.claim(ctx, l.agent, 2)
	require.NoError(t, err)
	require.Equal(t, changed.Model, retry.cfg.Model)
	require.ErrorIs(t, s.live(ctx, l), ErrLease)
}

func TestSharedReferencesExcludeDrafts(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()
	s.publicDB = db
	_, err = db.Exec("CREATE TABLE workspace_ai_support_knowledge(id TEXT, revision INTEGER, title TEXT, keywords TEXT, content TEXT, status TEXT, updated_at INTEGER, auto_reply_allowed INTEGER)")
	require.NoError(t, err)
	for id := range 5 {
		_, err := db.Exec("INSERT INTO workspace_ai_support_knowledge VALUES(?,2,'支付','到账，流水',?,?,?,0)", id, strings.Repeat("X", id+1), map[bool]string{true: "published", false: "draft"}[id < 4], id)
		require.NoError(t, err)
	}
	_, err = s.dispatch(ctx, user, cid, dispatchTo(agents[:]...))
	require.NoError(t, err)
	for _, agent := range agents {
		l, err := s.claim(ctx, agent, 2)
		require.NoError(t, err)
		lines, err := s.transcript(ctx, l, 4096)
		require.NoError(t, err)
		require.Equal(t, 3, strings.Count(lines[0].Text, `"version":2`))
		require.NotContains(t, lines[0].Text, "XXXXX")
	}
}
