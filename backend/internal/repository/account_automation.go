package repository

import (
	"context"
	"encoding/json"

	"github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
)

func (r *accountRepository) ListAccountAutomationIDs(ctx context.Context, syncEnabled bool, now, after int64) ([]int64, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT id FROM accounts
		WHERE deleted_at IS NULL AND type='apikey' AND status='active' AND id>$1 AND
		(extra #>> '{account_automation,rate_guard}' IN ('selling_price','custom','both') OR
		($2 AND extra #>> '{account_automation,model_sync}'='true' AND
		COALESCE(extra #> '{account_automation_state,next_sync}', '0'::jsonb) <= to_jsonb($3::bigint)))
		ORDER BY id LIMIT 64`, after, syncEnabled, now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *accountRepository) UpdateAccountAutomation(ctx context.Context, account *service.Account, updates, mapping map[string]any) (bool, error) {
	payload, err := json.Marshal(updates)
	if err != nil {
		return false, err
	}
	config, err := json.Marshal(account.Extra[service.AccountAutomationKey])
	if err != nil {
		return false, err
	}
	state, err := json.Marshal(account.Extra[service.AccountAutomationStateKey])
	if err != nil {
		return false, err
	}
	priorCredentials, err := json.Marshal(account.Credentials)
	if err != nil {
		return false, err
	}
	probe, err := json.Marshal(account.Extra[service.UpstreamBillingProbeExtraKey])
	if err != nil {
		return false, err
	}
	flag, err := json.Marshal(account.Extra[service.UpstreamBillingProbeEnabledExtraKey])
	if err != nil {
		return false, err
	}
	mapped, err := json.Marshal(mapping)
	if err != nil {
		return false, err
	}
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	c := tx.Client()
	result, err := c.ExecContext(ctx, `UPDATE accounts SET extra=COALESCE(extra,'{}'::jsonb)||$2::jsonb,
		credentials=CASE WHEN $3::jsonb='null'::jsonb THEN credentials
		ELSE jsonb_set(COALESCE(credentials,'{}'::jsonb),'{model_mapping}',$3::jsonb,true) END, updated_at=NOW()
		WHERE id=$1 AND deleted_at IS NULL AND type='apikey'
		AND COALESCE(extra->'account_automation','null'::jsonb)=$4::jsonb
		AND COALESCE(extra->'account_automation_state','null'::jsonb)=$5::jsonb
		AND COALESCE(extra->'upstream_billing_probe','null'::jsonb)=$6::jsonb
		AND COALESCE(extra->'upstream_billing_probe_enabled','null'::jsonb)=$7::jsonb
		AND COALESCE(rate_multiplier,1)=$8 AND proxy_id IS NOT DISTINCT FROM $9
		AND ($3::jsonb='null'::jsonb OR COALESCE(credentials,'{}'::jsonb)=$10::jsonb)`,
		account.ID, string(payload), string(mapped), string(config), string(state), string(probe), string(flag), account.BillingRateMultiplier(), account.ProxyID, string(priorCredentials))
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	id := account.ID
	changed := mapping != nil || account.UpstreamRatePaused() != (&service.Account{Type: service.AccountTypeAPIKey, Extra: updates}).UpstreamRatePaused()
	if changed {
		if err = enqueueSchedulerOutbox(ent.NewTxContext(ctx, tx), c, service.SchedulerOutboxEventAccountChanged, &id, nil, nil); err != nil {
			return false, err
		}
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	if changed {
		r.syncSchedulerAccountSnapshot(ctx, id)
	}
	return true, nil
}
