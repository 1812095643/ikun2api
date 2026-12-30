package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/handler/admin"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type creditUsers struct {
	service.UserRepository
	db *sql.DB
}

func (u creditUsers) GetByID(ctx context.Context, id int64) (*service.User, error) {
	user := &service.User{ID: id, TotpEnabled: true}
	err := u.db.QueryRowContext(ctx, "SELECT email,username,role,status,balance FROM users WHERE id=$1", id).Scan(&user.Email, &user.Username, &user.Role, &user.Status, &user.Balance)
	return user, err
}

func (u creditUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

type creditGrant struct {
	service.TotpCache
	verified string
}

func (c *creditGrant) HasStepUpGrant(_ context.Context, id int64, session string) (bool, error) {
	return id == 1 && session != "" && session == c.verified, nil
}

// 复用真实管理员处理器和加款事务，在本机隔离 schema 校验余额、流水、挂账和重复提交。
func TestAssistantCreditPostgres(t *testing.T) {
	db := localLedger(t)
	ctx := t.Context()
	_, err := db.Exec(`CREATE TABLE users(id bigint PRIMARY KEY,email text,username text DEFAULT '',role text DEFAULT 'user',status text DEFAULT 'active',balance numeric(20,8) DEFAULT 0,updated_at timestamptz DEFAULT now(),deleted_at timestamptz);
		CREATE TABLE redeem_codes(id bigserial PRIMARY KEY,code text UNIQUE,type text,value numeric(20,8),status text,used_by bigint,used_at timestamptz,notes text,credit_source text);
		CREATE TABLE channel_model_pricing(id bigserial PRIMARY KEY);
		INSERT INTO users(id,email,role) VALUES(1,'admin@example.invalid','admin'),(8,'alice@example.invalid','user')`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/272_admin_receivables_downstreams.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	s, user, cid := testStore(t)
	cfg := ModelConfig{LimitsVersion: 1, Permission: "full", KeyID: 1, GroupID: 1, Model: "offline", ContextTokens: 65536, OutputTokens: 1024}
	require.NoError(t, s.setConfig(ctx, user.UserID, Meijiaoyang, cfg))
	users := creditUsers{db: db}
	check := &creditGrant{}
	ledger, err := agenttools.NewExecutionLedger(db)
	require.NoError(t, err)
	r := &Runtime{store: s, db: db, auth: &testSession{}, ledger: ledger, ctx: ctx, models: localKeyReader{},
		users: service.NewUserService(users, nil, nil, nil), totp: service.NewTotpService(users, nil, check, nil, nil, nil)}
	r.online.Store(true)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	svc := service.NewAdminService(nil, users, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	handler := admin.NewUserHandler(svc, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	spec, ok := agenttools.Find(creditTool)
	require.True(t, ok)
	router.POST(spec.Path, r.BusinessGuard, handler.UpdateBalance)
	r.BindBusiness(router)
	require.False(t, r.available(spec, "read"))
	require.False(t, imTool(spec.Name))
	require.False(t, (lease{cfg: cfg}).automatic(spec))
	for _, key := range []string{"gift", "on_account", "operation_key", "notes"} {
		args := map[string]any{"id": float64(8), "body": map[string]any{"balance": float64(100), "operation": "add", key: true}, "idempotency_key": uuid.NewString()}
		require.Error(t, agenttools.ValidateCall(spec, args))
	}
	for i, method := range creditMethods {
		check.verified = ""
		req := dispatchTo(Meijiaoyang)
		req.Text = "给用户 #8 增加 100 额度"
		task, e := s.dispatch(ctx, user, cid, req)
		require.NoError(t, e)
		l, e := s.claim(ctx, Meijiaoyang, 2)
		require.NoError(t, e)
		grant, e := r.issueGrant(ctx, l, []string{spec.Name}, time.Now())
		require.NoError(t, e)
		_, pause, e := r.tool(ctx, l, &grant, []Tool{l.discovery(spec)}, &toolCall{Name: spec.Name, Arguments: map[string]any{"id": float64(8), "body": map[string]any{"balance": float64(100), "operation": "add"}}})
		require.NoError(t, e)
		require.True(t, pause)
		read := func() RunStatus {
			snap, _, err := s.read(ctx, user.UserID, cid, -1)
			require.NoError(t, err)
			for _, v := range snap.Tasks {
				if v.ID == task.ID {
					return v.Runs[0]
				}
			}
			t.Fatal("缺少任务")
			return RunStatus{}
		}
		question := read()
		require.Equal(t, "waiting_input", question.State)
		require.Equal(t, creditMethods, question.QuestionOptions)
		require.NotContains(t, question.Question, "alice@example.invalid")
		require.ErrorIs(t, s.resume(ctx, user, task.ID, l.agent, "随便", question.Updated), ErrInput)
		require.NoError(t, s.resume(ctx, user, task.ID, l.agent, method, question.Updated))
		require.Error(t, s.resume(ctx, user, task.ID, l.agent, "跑付", question.Updated))
		l, e = s.claim(ctx, Meijiaoyang, 2)
		require.NoError(t, e)
		w := worker{r: r, name: Meijiaoyang}
		w.execute(l)
		wait := read()
		require.Equal(t, "waiting_approval", wait.State, wait.Detail)
		require.True(t, wait.Approval.StepUp)
		require.Equal(t, method, wait.Approval.Preview["入账方式"])
		yes := true
		d := decision{ID: wait.Approval.ID, Approve: &yes}
		require.ErrorIs(t, r.decide(ctx, user, task.ID, l.agent, d), errStepUp)
		check.verified = user.ID
		require.NoError(t, r.decide(ctx, user, task.ID, l.agent, d))
		require.Error(t, r.decide(ctx, user, task.ID, l.agent, d))
		next := read()
		require.Equal(t, "queued", next.State, next.Detail)
		var balance, records, debt int
		require.NoError(t, db.QueryRow(`SELECT balance::int,(SELECT count(*) FROM redeem_codes),(SELECT COALESCE(sum(amount),0)::int FROM admin_receivable_entries) FROM users WHERE id=8`).Scan(&balance, &records, &debt))
		require.Equal(t, 100*(i+1), balance)
		require.Equal(t, i+1, records)
		if method == "跑付" {
			require.Equal(t, 100, debt)
		} else {
			require.Zero(t, debt)
		}
		var source string
		require.NoError(t, db.QueryRow("SELECT credit_source FROM redeem_codes ORDER BY id DESC LIMIT 1").Scan(&source))
		require.Equal(t, creditSource(method), source)
		l, e = s.claim(ctx, Meijiaoyang, 2)
		require.NoError(t, e)
		lines, e := r.restoreTools(ctx, l, &roundRequest{}, 8192)
		require.NoError(t, e)
		require.Len(t, lines, 2)
		raw, _ := json.Marshal(lines)
		require.Contains(t, string(raw), "credited")
		require.NotContains(t, string(raw), "alice@example.invalid")
		require.NoError(t, s.finish(ctx, l, "completed", "", "已核对入账结果"))
	}
	identity, _, _, err := service.AssistantCreditRecipient(ctx, db, 8, false)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET email='changed@example.invalid' WHERE id=8")
	require.NoError(t, err)
	c := service.WithExpectedCredit(ctx, service.AssistantCredit{UserID: 8, Identity: identity, Amount: "100", Source: "manual"})
	_, err = svc.UpdateUserBalance(c, 8, 100, "add", "")
	require.Error(t, err)
	var balance int
	require.NoError(t, db.QueryRow("SELECT balance::int FROM users WHERE id=8").Scan(&balance))
	require.Equal(t, 300, balance)
}
