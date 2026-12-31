package service

import (
	"context"
	"database/sql"
	"github.com/google/uuid"
	"time"
)

func VideoUniversalFunds(ctx context.Context, tx *sql.Tx, t *VideoTask, action string, cmd *UsageBillingCommand) error {
	if err := universalLock(ctx, tx, t.User); err != nil {
		return err
	}
	switch action {
	case "reserve":
		x, e := universalCurrent(ctx, tx, t.User, time.Now(), true)
		if e != nil {
			return e
		}
		total, d, w, m, e := universalPending(ctx, tx, x)
		if e != nil {
			return e
		}
		if checkUniversalLimits(x, t.Hold, total, d, w, m) != nil {
			return ErrVideoFunds
		}
		// 预留须覆盖完整的上游轮询周期，再留出一小时完成异步结算。
		t.UniversalHold = uuid.NewString()
		_, e = tx.ExecContext(ctx, `INSERT INTO universal_subscription_holds(id,subscription_id,user_id,api_key_id,amount,daily_window_start,weekly_window_start,monthly_window_start,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,now()+$9*interval '1 second')`, t.UniversalHold, x.ID, t.User, t.Key, t.Hold, x.DailyWindowStart, x.WeeklyWindowStart, x.MonthlyWindowStart, int64((t.pollLimit()+time.Hour)/time.Second))
		return e
	case "refund":
		_, e := tx.ExecContext(ctx, `UPDATE universal_subscriptions s SET total_used_usd=greatest(0,total_used_usd-$1),daily_used_usd=greatest(0,daily_used_usd-CASE WHEN s.daily_window_start=h.daily_window_start THEN $1 ELSE 0 END),weekly_used_usd=greatest(0,weekly_used_usd-CASE WHEN s.weekly_window_start=h.weekly_window_start THEN $1 ELSE 0 END),monthly_used_usd=greatest(0,monthly_used_usd-CASE WHEN s.monthly_window_start=h.monthly_window_start THEN $1 ELSE 0 END),version=version+1 FROM universal_subscription_holds h WHERE h.id=$2 AND s.id=h.subscription_id`, t.Charge, t.UniversalHold)
		return e
	case "capture":
		cmd.UniversalHoldID = t.UniversalHold
		cmd.UniversalCost = t.Charge
		if err := ApplyUniversalCharge(ctx, tx, cmd); err != nil {
			return err
		}
		cmd.UniversalHoldID = ""
	}
	state := "released"
	if action == "capture" {
		state = "settled"
	}
	_, err := tx.ExecContext(ctx, "UPDATE universal_subscription_holds SET state=$1,updated_at=now() WHERE id=$2", state, t.UniversalHold)
	return err
}
