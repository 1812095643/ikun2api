package repository

import (
	"context"
	"encoding/json"

	entsql "entgo.io/ent/dialect/sql"
	dbaccount "github.com/MACOS-DO/sub4api/ent/account"
	"github.com/MACOS-DO/sub4api/internal/service"
)

// Automatic monitoring only includes active accounts with scheduling enabled.
func (r *accountRepository) ListClaudeCodeRiskAccounts(ctx context.Context) ([]service.Account, error) {
	accounts, err := r.client.Account.Query().Where(
		dbaccount.DeletedAtIsNil(),
		dbaccount.PlatformEQ(service.PlatformAnthropic),
		dbaccount.TypeEQ(service.AccountTypeOAuth),
		dbaccount.ParentAccountIDIsNil(),
		dbaccount.StatusEQ(service.StatusActive),
		dbaccount.SchedulableEQ(true),
		func(s *entsql.Selector) {
			s.Where(entsql.ExprP("extra @> '{\"claude_code_monitor_enabled\":true}'::jsonb"))
		},
	).Select(dbaccount.FieldID, dbaccount.FieldExtra).Order(dbaccount.ByID()).All(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]service.Account, 0, len(accounts))
	for _, a := range accounts {
		result = append(result, service.Account{ID: a.ID, Extra: a.Extra, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true})
	}
	return result, nil
}

// CompareAndSwapClaudeCodeRisk atomically reserves attempts and publishes their
// results without replacing unrelated extras. It also excludes deleted/shadow
// accounts and rejects results after an OAuth account identity replacement.
func (r *accountRepository) CompareAndSwapClaudeCodeRisk(ctx context.Context, expected *service.Account, state *service.ClaudeCodeRisk) (bool, error) {
	previous, err := json.Marshal(expected.Extra[service.ClaudeCodeRiskExtraKey])
	if err != nil {
		return false, err
	}
	payload, err := json.Marshal(state)
	if err != nil {
		return false, err
	}
	identityFields := map[string]any{"account_uuid": expected.Credentials["account_uuid"], "org_uuid": expected.Credentials["org_uuid"]}
	if v, ok := expected.Credentials["_token_version"]; ok {
		identityFields["_token_version"] = v
	}
	identity, err := json.Marshal(identityFields)
	if err != nil {
		return false, err
	}
	result, err := clientFromContext(ctx, r.client).ExecContext(ctx, `
		UPDATE accounts
		SET extra = jsonb_set(COALESCE(extra, '{}'::jsonb), '{claude_code_risk}', $1::jsonb, true),
		    updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
		  AND platform = 'anthropic' AND type = 'oauth' AND parent_account_id IS NULL
		  AND COALESCE(extra -> 'claude_code_risk', 'null'::jsonb) = $3::jsonb
		  AND credentials ->> 'account_uuid' IS NOT DISTINCT FROM $4::jsonb ->> 'account_uuid'
		  AND credentials ->> 'org_uuid' IS NOT DISTINCT FROM $4::jsonb ->> 'org_uuid'
		  AND credentials ->> '_token_version' IS NOT DISTINCT FROM $4::jsonb ->> '_token_version'
		  AND status = $5 AND schedulable = $6 AND proxy_id IS NOT DISTINCT FROM $7
		  AND COALESCE(extra @> '{"claude_code_monitor_enabled":true}'::jsonb,false) = $8
	`, string(payload), expected.ID, string(previous), string(identity), expected.Status, expected.Schedulable, expected.ProxyID, expected.Extra[service.ClaudeCodeMonitorExtraKey] == true)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// SetClaudeCodeMonitorEnabled 单语句判断主账号类型，只写观察设置。
func (r *accountRepository) SetClaudeCodeMonitorEnabled(ctx context.Context, id int64, enabled bool) (bool, error) {
	result, err := clientFromContext(ctx, r.client).ExecContext(ctx, `
		UPDATE accounts
		SET extra = jsonb_set(COALESCE(extra,'{}'::jsonb), '{claude_code_monitor_enabled}', to_jsonb($2::boolean), true), updated_at=NOW()
		WHERE id=$1 AND deleted_at IS NULL AND platform='anthropic' AND type='oauth' AND parent_account_id IS NULL
	`, id, enabled)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func stripClaudeCodeRiskExtra(extra map[string]any) map[string]any {
	_, observed := extra[service.ClaudeCodeRiskExtraKey]
	_, opted := extra[service.ClaudeCodeMonitorExtraKey]
	if !observed && !opted {
		return extra
	}
	out := make(map[string]any, len(extra))
	for key, value := range extra {
		if key != service.ClaudeCodeRiskExtraKey && key != service.ClaudeCodeMonitorExtraKey {
			out[key] = value
		}
	}
	return out
}

func preserveClaudeCodeRiskExtra(incoming, current map[string]any) map[string]any {
	incoming = stripClaudeCodeRiskExtra(incoming)
	for _, key := range []string{service.ClaudeCodeRiskExtraKey, service.ClaudeCodeMonitorExtraKey} {
		value, ok := current[key]
		if !ok {
			continue
		}
		if incoming == nil {
			incoming = make(map[string]any)
		}
		incoming[key] = value
	}
	return incoming
}
