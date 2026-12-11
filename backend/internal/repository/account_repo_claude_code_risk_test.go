package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestClaudeCodeRiskCASGuardsAndWriteErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		affected int64
		failure  error
	}{
		{"saved", 1, nil}, {"superseded", 0, nil}, {"database failure", 0, errors.New("write failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			t.Cleanup(func() { _ = client.Close() })
			repo := newAccountRepositoryWithSQL(client, db, nil)
			pattern := `(?s)UPDATE accounts.*jsonb_set.*WHERE id = \$2 AND deleted_at IS NULL.*platform = 'anthropic' AND type = 'oauth' AND parent_account_id IS NULL.*` +
				regexp.QuoteMeta("COALESCE(extra -> 'claude_code_risk', 'null'::jsonb) = $3::jsonb") + `.*` +
				regexp.QuoteMeta("credentials ->> 'account_uuid' IS NOT DISTINCT FROM $4::jsonb ->> 'account_uuid'") + `.*` +
				regexp.QuoteMeta("credentials ->> 'org_uuid' IS NOT DISTINCT FROM $4::jsonb ->> 'org_uuid'")
			expect := mock.ExpectExec(pattern).WithArgs(sqlmock.AnyArg(), int64(17), `{"status":"ok"}`, `{"account_uuid":"account-a","org_uuid":"org-a"}`, "", false, nil, false)
			if tc.failure != nil {
				expect.WillReturnError(tc.failure)
			} else {
				expect.WillReturnResult(sqlmock.NewResult(0, tc.affected))
			}
			a := &service.Account{ID: 17, Credentials: map[string]any{"account_uuid": "account-a", "org_uuid": "org-a"}, Extra: map[string]any{service.ClaudeCodeRiskExtraKey: map[string]any{"status": "ok"}}}
			ok, err := repo.CompareAndSwapClaudeCodeRisk(context.Background(), a, &service.ClaudeCodeRisk{Status: "failed", MatchedFlags: []string{}, LastAttemptAt: time.Now()})
			if tc.failure != nil {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.affected == 1, ok)
			require.NoError(t, mock.ExpectationsWereMet(), "observation writes must not enqueue scheduler changes")
		})
	}
}

func TestClaudeCodeRiskManagedExtraPreservesLatestState(t *testing.T) {
	current := map[string]any{service.ClaudeCodeRiskExtraKey: map[string]any{"flagged": true, "next_check_at": "2026-11-14T18:00:00Z"}}
	for _, incoming := range []map[string]any{nil, {"ordinary": "edit"}, {service.ClaudeCodeRiskExtraKey: map[string]any{"flagged": false}}} {
		merged := preserveClaudeCodeRiskExtra(incoming, current)
		require.Equal(t, current[service.ClaudeCodeRiskExtraKey], merged[service.ClaudeCodeRiskExtraKey])
	}
	forged := map[string]any{service.ClaudeCodeRiskExtraKey: map[string]any{"flagged": true}, "ordinary": "keep"}
	require.Equal(t, map[string]any{"ordinary": "keep"}, preserveClaudeCodeRiskExtra(forged, nil))
	require.Contains(t, forged, service.ClaudeCodeRiskExtraKey, "sanitization must not mutate caller's map")
	require.True(t, isSchedulerNeutralExtraKey(service.ClaudeCodeRiskExtraKey))
}

func TestClaudeCodeRiskGenericExtraWriteCannotReplaceMonitor(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	repo := newAccountRepositoryWithSQL(client, db, nil)
	require.NoError(t, repo.UpdateExtra(context.Background(), 17, map[string]any{service.ClaudeCodeRiskExtraKey: nil}))
	require.NoError(t, mock.ExpectationsWereMet(), "managed-only generic update must issue no SQL")
}
