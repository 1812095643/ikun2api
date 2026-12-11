package migrations

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestCodexRequestCompressionUpgrade(t *testing.T) {
	dsn := os.Getenv("IKUN_UPGRADE_TEST_DSN")
	if dsn == "" {
		t.Skip("需要独立的 PostgreSQL 升级测试库")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()

	exec := func(query string) {
		t.Helper()
		_, err := tx.ExecContext(ctx, query)
		require.NoError(t, err)
	}
	exec(`CREATE TEMP TABLE schema_migrations (filename text PRIMARY KEY, applied_at timestamptz NOT NULL);
		INSERT INTO schema_migrations VALUES ('304_ollama_cloud_channel_monitor_provider.sql', '2026-02-01 00:00:00Z');
		CREATE TEMP TABLE scheduler_outbox (event_type text NOT NULL, account_id bigint NOT NULL);
		CREATE TEMP TABLE accounts (id bigint PRIMARY KEY, platform text, type text, extra jsonb,
			created_at timestamptz DEFAULT '2026-01-01 00:00:00Z', updated_at timestamptz DEFAULT '-infinity', deleted_at timestamptz);
		INSERT INTO accounts (id, platform, type, extra) VALUES
			(1, 'openai', 'oauth', '{"label":"keep"}'),
			(2, 'openai', 'setup-token', '{}'),
			(3, 'openai', 'oauth', '{"codex_request_compression":false}'),
			(4, 'openai', 'oauth', '{"codex_request_compression":true}'),
			(5, 'openai', 'oauth', '{"codex_request_compression":null}'),
			(6, 'openai', 'apikey', '{"openai_apikey_request_compression":"gzip"}'),
			(7, 'openai_bps', 'oauth', '{}'),
			(8, 'anthropic', 'oauth', '{}'),
			(9, 'openai', 'setup-token', '{}'),
			(10, 'openai', 'oauth', '{}'),
			(11, 'openai', 'oauth', '{}');
		UPDATE accounts SET deleted_at = created_at WHERE id = 9;
		UPDATE accounts SET created_at = '2026-02-01 00:00:00Z' WHERE id = 10;
		UPDATE accounts SET created_at = '2026-03-01 00:00:00Z' WHERE id = 11;
		CREATE TEMP TABLE previous_accounts AS TABLE accounts`)

	migration, err := FS.ReadFile("305_preserve_codex_request_compression.sql")
	require.NoError(t, err)
	exec(string(migration))

	var correct bool
	err = tx.QueryRowContext(ctx, `SELECT bool_and(
		CASE WHEN a.id IN (1, 2)
			THEN a.extra = p.extra || '{"codex_request_compression":true}'::jsonb AND a.updated_at > p.updated_at
			ELSE a.extra = p.extra AND a.updated_at = p.updated_at END)
		FROM accounts a JOIN previous_accounts p USING (id)`).Scan(&correct)
	require.NoError(t, err)
	require.True(t, correct)

	// 管理员随后关闭压缩；即使再次执行迁移，也应保留其选择，且不会重复刷新调度缓存。
	exec(`UPDATE accounts SET extra = jsonb_set(extra, '{codex_request_compression}', 'false') WHERE id = 1`)
	exec(string(migration))
	err = tx.QueryRowContext(ctx, `SELECT extra = '{"label":"keep","codex_request_compression":false}'::jsonb FROM accounts WHERE id = 1`).Scan(&correct)
	require.NoError(t, err)
	require.True(t, correct)
	var events string
	err = tx.QueryRowContext(ctx, `SELECT string_agg(event_type || '/' || account_id, ',' ORDER BY account_id) FROM scheduler_outbox`).Scan(&events)
	require.NoError(t, err)
	require.Equal(t, "account_changed/1,account_changed/2", events)
}
