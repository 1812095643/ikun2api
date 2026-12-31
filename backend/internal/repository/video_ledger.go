package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/MACOS-DO/sub4api/internal/service"
)

// 与任务版本变更使用同一事务。余额和通用订阅按受理时的 Key 资金来源原路处理。
func (r *usageBillingRepository) VideoFunds(ctx context.Context, tx *sql.Tx, t *service.VideoTask, action string) error {
	id := t.ID
	if action != "capture" {
		id += ":" + action
	}
	cmd := &service.UsageBillingCommand{RequestID: id, UserID: t.User, APIKeyID: t.Key, AccountID: t.Account, AccountType: t.AccountType, Model: t.Model, MediaType: "video", RequestPayloadHash: t.ID}
	if action == "capture" {
		if t.Quota {
			cmd.APIKeyQuotaCost = t.Charge
		}
		if t.RateLimit {
			cmd.APIKeyRateLimitCost = t.Charge
		}
		if t.BaseCost != nil {
			cmd.AccountQuotaCost = *t.BaseCost * t.CostRate
		}
		cmd.AccountQuotaHasDailyLimit = t.Daily
		cmd.AccountQuotaHasWeeklyLimit = t.Weekly
	}
	cmd.Normalize()
	ok, err := r.claimUsageBillingKey(ctx, tx, cmd)
	if err != nil {
		return err
	}
	if !ok {
		return service.ErrVideoChanged
	}
	if action == "reserve" && t.Quota {
		var allow bool
		err = tx.QueryRowContext(ctx, `SELECT quota=0 OR quota_used+$2+COALESCE((SELECT SUM((snapshot->>'Hold')::numeric) FROM video_tasks WHERE api_key_id=$1 AND funds='reserved'),0)<=quota FROM api_keys WHERE id=$1 FOR UPDATE`, t.Key, t.Hold).Scan(&allow)
		if err != nil {
			return err
		}
		if !allow {
			return service.ErrVideoFunds
		}
	}
	switch t.Funding {
	case "universal":
		err = service.VideoUniversalFunds(ctx, tx, t, action, cmd)
	case "balance":
		hold := &service.BatchImageBalanceHoldCommand{UserID: t.User, APIKeyID: t.Key, HoldAmount: t.Hold, ActualAmount: t.Charge}
		switch action {
		case "reserve":
			_, err = reserveUsageBillingBatchImageBalance(ctx, tx, hold)
			if errors.Is(err, service.ErrBatchImageInsufficientBalance) {
				return service.ErrVideoFunds
			}
		case "capture", "release":
			_, err = captureUsageBillingBatchImageBalance(ctx, tx, hold)
		case "refund":
			_, err = tx.ExecContext(ctx, `UPDATE users SET balance=balance+$1,updated_at=now() WHERE id=$2`, t.Charge, t.User)
		}
	default:
		return errors.New("视频资金来源不支持")
	}
	if err != nil {
		return err
	}
	if action == "capture" {
		return r.applyUsageBillingEffects(ctx, tx, cmd, &service.UsageBillingApplyResult{})
	}
	if action == "refund" {
		if t.Quota {
			if _, err = tx.ExecContext(ctx, `UPDATE api_keys SET quota_used=greatest(0,quota_used-$1), status=CASE WHEN status='quota_exhausted' AND quota_used-$1<quota THEN 'active' ELSE status END WHERE id=$2`, t.Charge, t.Key); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE usage_logs SET actual_cost=0 WHERE api_key_id=$1 AND request_id=$2 AND user_id=$3`, t.Key, t.ID, t.User)
	}
	return err
}
