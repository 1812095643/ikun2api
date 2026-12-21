package repository

import (
	"context"
	"database/sql"
	"github.com/MACOS-DO/sub4api/internal/service"
)

// A paid order remains a first payment even after a refund, or while its
// fulfillment is being retried. Never count a closed, unpaid attempt.
const rechargePaidPredicate = `(paid_at IS NOT NULL OR completed_at IS NOT NULL OR status IN
 ('PAID','RECHARGING','COMPLETED','REFUND_REQUESTED','REFUNDING','REFUND_PENDING','REFUNDED','PARTIALLY_REFUNDED','REFUND_FAILED'))`

func (r *affiliateRepository) RechargeHistory(ctx context.Context, userID int64) (service.RechargeHistory, error) {
	var h service.RechargeHistory
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client), `
 SELECT a.inviter_id, inviter.aff_first_rebate_percent, inviter.aff_repeat_rebate_percent,
 EXISTS (SELECT 1 FROM payment_orders WHERE user_id=$1 AND order_type='balance' AND `+rechargePaidPredicate+`),
 COALESCE((SELECT min(id) FROM payment_orders WHERE user_id=$1 AND order_type='balance' AND status='PENDING'),0)
 FROM user_affiliates a JOIN users u ON u.id=a.inviter_id
 LEFT JOIN user_affiliates inviter ON inviter.user_id=a.inviter_id
 WHERE a.user_id=$1 AND a.inviter_id<>$1 AND u.status=$2 AND u.deleted_at IS NULL`, []any{userID, service.StatusActive}, &h.InviterID, &h.First, &h.Repeat, &h.Paid, &h.PendingID)
	if err == sql.ErrNoRows {
		return service.RechargeHistory{}, nil
	}
	return h, err
}

// Called inside the same transaction as order creation, before inserting
// the pending order. A second checkout must not replace a reservation.
func (r *affiliateRepository) PrepareFirstRecharge(ctx context.Context, userID int64, g service.AffiliateFirstRechargeGrant) (bool, error) {
	res, err := clientFromContext(ctx, r.client).ExecContext(ctx, `
 INSERT INTO affiliate_first_recharges(user_id,inviter_id,pay_percent,max_discount_usd,rebate_after_first)
 SELECT a.user_id,a.inviter_id,$3,$4,$5 FROM user_affiliates a
 JOIN users u ON u.id=a.inviter_id
 WHERE a.user_id=$1 AND a.inviter_id=$2 AND u.status=$6 AND u.deleted_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM payment_orders WHERE user_id=$1 AND order_type='balance'
 AND (status='PENDING' OR `+rechargePaidPredicate+`))
 ON CONFLICT(user_id) DO UPDATE SET pay_percent=excluded.pay_percent,
 max_discount_usd=excluded.max_discount_usd, rebate_after_first=excluded.rebate_after_first
 WHERE affiliate_first_recharges.order_id IS NULL AND affiliate_first_recharges.redeemed_at IS NULL
 AND affiliate_first_recharges.inviter_id=excluded.inviter_id`, userID, g.InviterID, g.PayPercent, g.MaxDiscountUSD, g.RepeatRebatePercent > 0, service.StatusActive)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
