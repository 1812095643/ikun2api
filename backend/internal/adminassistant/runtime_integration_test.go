package adminassistant

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// 只有显式指定本机测试配置时运行。独立搜索路径不包含主站表，结束后只清理本次生成的命名空间。
func localLedger(t *testing.T) *sql.DB {
	t.Helper()
	file := os.Getenv("ASSISTANT_TEST_LOCAL_CONFIG")
	if file == "" {
		t.Skip("未指定本机测试库")
	}
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	var cfg struct {
		Database struct {
			Host, User, Password, Dbname string
			Port                         int
		}
	}
	if yaml.Unmarshal(raw, &cfg) != nil {
		t.Fatal("测试配置无法读取")
	}
	d := cfg.Database
	if d.Host != "127.0.0.1" || d.Port < 1 || !(strings.Contains(d.Dbname, "preview") || strings.HasSuffix(d.Dbname, "_test")) {
		t.Fatal("只能使用本机测试库")
	}
	schemaName := "assistant_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	addr := url.URL{Scheme: "postgres", Host: fmt.Sprintf("%s:%d", d.Host, d.Port), User: url.UserPassword(d.User, d.Password), Path: "/" + d.Dbname, RawQuery: "sslmode=disable&connect_timeout=3&search_path=" + schemaName}
	db, err := sql.Open("postgres", addr.String())
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec("CREATE SCHEMA " + schemaName)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec("DROP SCHEMA " + schemaName + " CASCADE")
		require.NoError(t, err)
	})
	for _, file := range []string{"314_admin_ai_assistant_execution_ledger.sql", "315_admin_ai_assistant_coordinator.sql"} {
		body, err := os.ReadFile("../../migrations/" + file)
		require.NoError(t, err)
		_, err = db.Exec(string(body))
		require.NoError(t, err)
	}
	return db
}

type localKeyReader struct{}

func (localKeyReader) GetByID(context.Context, int64) (*service.APIKey, error) {
	id := int64(1)
	return &service.APIKey{ID: id, UserID: id, Key: "local-only", Status: service.StatusActive, GroupID: &id,
		User:  &service.User{ID: id, Role: service.RoleAdmin, Status: service.StatusActive},
		Group: &service.Group{ID: id, Status: service.StatusActive}}, nil
}

func TestCoordinatorWithPostgresAndTwoPiProcesses(t *testing.T) {
	testCoordinator(t, false)
}

func TestCoordinatorWithPostgresAndBuiltin(t *testing.T) {
	testCoordinator(t, true)
}

func testCoordinator(t *testing.T, builtin bool) {
	db := localLedger(t)
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	s, user, cid := testStore(t)
	lock := func() (*sql.Conn, bool) {
		conn, err := db.Conn(ctx)
		require.NoError(t, err)
		var ok bool
		require.NoError(t, conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", coordinatorLock).Scan(&ok))
		return conn, ok
	}
	conn, ok := lock()
	require.True(t, ok)
	defer discardLeader(conn)
	other, ok := lock()
	discardLeader(other)
	require.False(t, ok)
	require.NoError(t, bindStore(ctx, conn, s.id))
	require.ErrorIs(t, bindStore(ctx, conn, uuid.NewString()), ErrUnavailable)
	auth := &testSession{}
	ledger, err := agenttools.NewExecutionLedger(db)
	require.NoError(t, err)
	r := &Runtime{store: s, db: db, auth: auth, ledger: ledger, leader: conn, models: localKeyReader{}, ctx: ctx, slots: 2}
	r.online.Store(true)
	grantLease := lease{
		task: uuid.NewString(), agent: Meijiaoyang,
		session: Session{ID: uuid.NewString(), UserID: user.UserID, Version: user.Version, ExpiresAt: time.Now().Add(time.Hour)},
	}
	grant, err := r.newGrant(ctx, grantLease)
	require.NoError(t, err, "任务不限时也必须在长登录会话下生成有效的短期工具凭证")
	authorized, err := ledger.ValidateTask(ctx, auth, grant, grantLease.task, grantLease.agent, time.Now())
	require.NoError(t, err)
	require.LessOrEqual(t, authorized.ExpiresAt.Sub(time.Now()), 15*time.Minute)
	require.NoError(t, ledger.RevokeIssuedGrant(ctx, grantLease.task, grantLease.agent, grant, time.Now()))
	_, err = s.dispatch(ctx, user, cid, dispatchTo(agents[:]...))
	require.NoError(t, err)
	var started atomic.Int32
	both := make(chan struct{})
	gateway := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, err := io.ReadAll(req.Body)
		if err != nil || req.Header.Get("Authorization") != "Bearer local-only" || strings.Contains(string(raw), user.ID) {
			t.Error("请求未按站内身份隔离")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(string(raw), `"role":"tool"`) {
			fmt.Fprint(w, "data: "+`{"id":"local","model":"offline","choices":[{"index":0,"delta":{"role":"assistant","content":"已核对进度"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
			return
		}
		if started.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-req.Context().Done():
			return
		}
		fmt.Fprint(w, "data: "+`{"id":"local","model":"offline","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"type":"function","id":"call_one","function":{"name":"team_status","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
	})
	for _, name := range agents {
		w := &worker{r: r, gateway: gateway, name: name, dial: dialBuiltin}
		if !builtin {
			w.dial = launchPi(t)
		}
		r.workers = append(r.workers, w)
	}
	for _, w := range r.workers {
		r.wg.Go(w.work)
	}
	defer func() { stop(); r.wg.Wait() }()
	require.Eventually(t, func() bool {
		running, queued, _, err := s.status(ctx)
		return err == nil && running+queued == 0
	}, 8*time.Second, 30*time.Millisecond)
	snap, _, err := s.read(ctx, user.UserID, cid, -1)
	require.NoError(t, err)
	for _, run := range snap.Tasks[0].Runs {
		require.Equal(t, "completed", run.State, run.Detail)
		var pending int
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM admin_ai_task_authorizations WHERE revoked_at IS NULL AND agent_id=$1 AND admin_user_id=$2", run.Agent, user.UserID).Scan(&pending))
		cancel()
		require.Zero(t, pending, "任务结束后必须撤销最新的短期工具凭证")
	}
	require.EqualValues(t, 2, started.Load())
	require.Len(t, snap.Messages, 3)
	var calls int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM events WHERE kind='tool'").Scan(&calls))
	require.Equal(t, 2, calls)
	_, err = s.db.Exec("DELETE FROM events")
	require.NoError(t, err)
	items, err := s.receipts(ctx, user.UserID, snap.Tasks[0].ID, 0)
	require.NoError(t, err)
	require.Len(t, items, 2)
	require.NotEqual(t, items[0].Agent, items[1].Agent)
	_, err = s.receipts(ctx, user.UserID+1, snap.Tasks[0].ID, 0)
	require.ErrorIs(t, err, ErrNotFound)
	require.Eventually(t, func() bool {
		var n int
		return db.QueryRow("SELECT count(*) FROM admin_ai_task_authorizations WHERE revoked_at IS NOT NULL").Scan(&n) == nil && n == 5
	}, time.Second, 10*time.Millisecond)
}

func TestRoundGrantScopeContainsOnlyKnownToolsOnce(t *testing.T) {
	tools := []Tool{
		{Name: "team_status"},
		{Name: "tool_search"},
		{Name: "admin_dashboard_snapshot"},
		{Name: "admin_dashboard_snapshot"},
		{Name: "admin_announcement_draft"},
		{Name: "not_registered"},
	}
	require.ElementsMatch(t, []string{
		"admin_dashboard_stats",
		"admin_payment_dashboard",
		"admin_dashboard_snapshot",
		"admin_announcement_draft",
	}, roundGrantScope(tools))
}

func TestGrantRotationAndRecoveryPostgres(t *testing.T) {
	db := localLedger(t)
	ctx := t.Context()
	s, user, cid := testStore(t)
	ledger, err := agenttools.NewExecutionLedger(db)
	require.NoError(t, err)
	auth := &testSession{}
	r := &Runtime{store: s, db: db, auth: auth, ledger: ledger, ctx: ctx}
	r.online.Store(true)
	_, err = s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	old, err := r.newGrant(ctx, l)
	require.NoError(t, err)
	fresh, err := r.newGrant(ctx, l)
	require.NoError(t, err)
	require.NoError(t, ledger.RevokeIssuedGrant(ctx, l.task, l.agent, old, time.Now()))
	_, err = ledger.ValidateTask(ctx, auth, old, l.task, l.agent, time.Now())
	require.ErrorIs(t, err, agenttools.ErrInvalidTaskGrant)
	for _, name := range executableTools {
		spec, ok := agenttools.Find(name)
		require.True(t, ok)
		require.NoError(t, agenttools.ValidateCall(spec, map[string]any{}))
		_, err = ledger.AuthorizeTaskTool(ctx, auth, fresh, l.task, l.agent, name, time.Now())
		require.NoError(t, err)
	}
	call := &toolCall{Name: "tool_search", Arguments: map[string]any{"query": "今日流水"}}
	result, _, err := r.tool(ctx, l, &fresh, roundTools(l), call)
	require.NoError(t, err)
	require.Contains(t, result, "admin_payment_dashboard")
	auth.revoked.Store(true)
	_, _, err = r.tool(ctx, l, &fresh, roundTools(l), call)
	require.ErrorIs(t, err, ErrSession)
	_, err = s.db.Exec("UPDATE runs SET lease_until=?", nowMS())
	require.NoError(t, err)
	require.NoError(t, s.recover(ctx, db))
	resumed, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	require.Greater(t, resumed.generation, l.generation)
	require.ErrorIs(t, r.check(ctx, resumed), ErrSession)
}

func TestHandoffRevokesOutgoingGrantPostgres(t *testing.T) {
	db := localLedger(t)
	ctx := t.Context()
	s, user, cid := testStore(t)
	ledger, err := agenttools.NewExecutionLedger(db)
	require.NoError(t, err)
	r := &Runtime{store: s, db: db, auth: &testSession{}, ledger: ledger, ctx: ctx}
	r.online.Store(true)
	req := dispatchTo(Meijiaoyang)
	req.AllowHandoff = true
	_, err = s.dispatch(ctx, user, cid, req)
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 1)
	require.NoError(t, err)
	grant, err := r.newGrant(ctx, l)
	require.NoError(t, err)
	outgoing := grant
	call := &toolCall{Name: "handoff", Arguments: map[string]any{"brief": "请核对支付情况"}}
	_, terminal, err := r.tool(ctx, l, &grant, roundTools(l), call)
	require.NoError(t, err)
	require.True(t, terminal)
	_, err = ledger.ValidateTask(ctx, r.auth, outgoing, l.task, l.agent, time.Now())
	require.ErrorIs(t, err, agenttools.ErrInvalidTaskGrant)
	next, err := s.claim(ctx, Zhengxiatou, 1)
	require.NoError(t, err)
	fresh, err := r.newGrant(ctx, next)
	require.NoError(t, err)
	_, err = ledger.ValidateTask(ctx, r.auth, fresh, next.task, next.agent, time.Now())
	require.NoError(t, err)
}
