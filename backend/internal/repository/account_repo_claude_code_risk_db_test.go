package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// 用会话临时表覆盖真实 PostgreSQL 的并发条件和 JSONB 操作。
func TestClaudeCodeRiskPostgresObservationLifecycle(t *testing.T) {
	dsn := os.Getenv("IKUN_FLAGS_TEST_DSN")
	if dsn == "" {
		t.Skip("需要本地独立 PostgreSQL")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE accounts(id bigint primary key, platform text,type text,parent_account_id bigint, status text,schedulable boolean, proxy_id bigint,extra jsonb,credentials jsonb, deleted_at timestamptz,updated_at timestamptz);
 INSERT INTO accounts(id,platform,type,status,schedulable,extra,credentials) VALUES
 (1,'anthropic','oauth','active',true,'{"keep":1}','{"_token_version":1}'),(2,'anthropic','apikey','active',true,'{}','{}')`)
	require.NoError(t, err)
	repo := newAccountRepositoryWithSQL(client, db, nil)
	list, err := repo.ListClaudeCodeRiskAccounts(ctx)
	require.NoError(t, err)
	require.Empty(t, list)
	ok, err := repo.SetClaudeCodeMonitorEnabled(ctx, 2, true)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = repo.SetClaudeCodeMonitorEnabled(ctx, 1, true)
	require.NoError(t, err)
	require.True(t, ok)
	list, err = repo.ListClaudeCodeRiskAccounts(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	acc := list[0]
	acc.Credentials = map[string]any{"_token_version": 1}
	state := &service.ClaudeCodeRisk{Status: "ok", Flagged: true, MatchedFlags: []string{"local"}}
	ok, err = repo.CompareAndSwapClaudeCodeRisk(ctx, &acc, state)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.CompareAndSwapClaudeCodeRisk(ctx, &acc, state)
	require.NoError(t, err)
	require.False(t, ok)
	acc.Extra[service.ClaudeCodeRiskExtraKey] = state
	_, err = db.ExecContext(ctx, `UPDATE accounts SET credentials='{"_token_version":2}' WHERE id=1`)
	require.NoError(t, err)
	ok, err = repo.CompareAndSwapClaudeCodeRisk(ctx, &acc, state)
	require.NoError(t, err)
	require.False(t, ok)
	acc.Credentials["_token_version"] = 2
	ok, err = repo.SetClaudeCodeMonitorEnabled(ctx, 1, false)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.CompareAndSwapClaudeCodeRisk(ctx, &acc, state)
	require.NoError(t, err)
	require.False(t, ok)
	var keep int
	var sched, flagged bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT (extra->>'keep')::int,schedulable,(extra->'claude_code_risk'->>'flagged')::boolean FROM accounts WHERE id=1`).Scan(&keep, &sched, &flagged))
	require.Equal(t, 1, keep)
	require.True(t, sched)
	require.True(t, flagged)
}
