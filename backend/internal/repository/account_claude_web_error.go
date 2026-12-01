package repository

import (
	"context"

	"github.com/MACOS-DO/sub4api/internal/service"
)

func (r *accountRepository) SetClaudeWebCredentialErrorIfMatch(ctx context.Context, account *service.Account, message string) (bool, error) {
	result, err := r.sql.ExecContext(ctx, `WITH updated AS (
		UPDATE accounts SET status='error',schedulable=false,error_message=$1,updated_at=NOW()
		WHERE id=$2 AND platform='anthropic' AND type='web' AND deleted_at IS NULL
			AND credentials->>'session_key'=$3 AND proxy_id IS NOT DISTINCT FROM $4
		RETURNING id
	) INSERT INTO scheduler_outbox(event_type,account_id) SELECT $5,id FROM updated`,
		message, account.ID, account.GetCredential("session_key"), account.ProxyID, service.SchedulerOutboxEventAccountChanged)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err == nil && count > 0 {
		r.syncSchedulerAccountSnapshot(ctx, account.ID)
	}
	return count > 0, err
}
