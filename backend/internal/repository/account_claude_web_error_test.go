package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaudeWebCredentialErrorPostgresIgnoresStaleCredentialsAndProxy(t *testing.T) {
	for _, change := range []string{"当前凭据", "更换凭据", "更换代理"} {
		t.Run(change, func(t *testing.T) {
			repo, db := openAIRecoveryPostgres(t)
			_, err := db.Exec("UPDATE accounts SET platform='anthropic',type='web',credentials=credentials||'{\"session_key\":\"sealed-fixture\"}'::jsonb")
			require.NoError(t, err)
			before := readOpenAIRecoveryAccount(t, db)
			switch change {
			case "更换凭据":
				_, err = db.Exec("UPDATE accounts SET credentials=credentials||'{\"session_key\":\"replaced-fixture\"}'::jsonb")
			case "更换代理":
				_, err = db.Exec("UPDATE accounts SET proxy_id=9")
			}
			require.NoError(t, err)
			changed, err := repo.SetClaudeWebCredentialErrorIfMatch(context.Background(), before, "Authentication failed (401)")
			require.NoError(t, err)
			require.Equal(t, change == "当前凭据", changed)
			current := readOpenAIRecoveryAccount(t, db)
			require.Equal(t, !changed, current.Schedulable)
			if changed {
				require.Equal(t, "error", current.Status)
			} else {
				require.Equal(t, "active", current.Status)
			}
			var count int
			require.NoError(t, db.QueryRow("SELECT count(*) FROM scheduler_outbox").Scan(&count))
			require.Equal(t, changed, count == 1)
		})
	}
}
