package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/lib/pq"
	"github.com/shopspring/decimal"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
)

func (r *affiliateRepository) FirstRechargeInviterLabels(ctx context.Context, ids []int64) ([]service.AffiliateInviterLabel, error) {
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, `
SELECT id, COALESCE(email,''), COALESCE(username,'') FROM users
WHERE id = ANY($1) AND deleted_at IS NULL ORDER BY id`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var labels []service.AffiliateInviterLabel
	for rows.Next() {
		var label service.AffiliateInviterLabel
		if err := rows.Scan(&label.ID, &label.Email, &label.Username); err != nil {
			return nil, err
		}
		labels = append(labels, label)
	}
	return labels, rows.Err()
}

func (r *affiliateRepository) CanPromoteFirstRecharge(ctx context.Context, inviterID int64) (bool, error) {
	var active bool
	err := scanSingleRow(ctx, clientFromContext(ctx, r.client),
		"SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND status = $2 AND deleted_at IS NULL)",
		[]any{inviterID, service.StatusActive}, &active)
	return active, err
}

func (r *affiliateRepository) BindInviterWithFirstRecharge(ctx context.Context, userID int64, grant service.AffiliateFirstRechargeGrant) (bool, error) {
	var bound bool
	err := r.withTx(ctx, func(txCtx context.Context, client *dbent.Client) error {
		ok, err := r.BindInviter(txCtx, userID, grant.InviterID)
		if err != nil || !ok {
			return err
		}
		res, err := client.ExecContext(txCtx, `
INSERT INTO affiliate_first_recharges (user_id, inviter_id, pay_percent, max_discount_usd, rebate_after_first)
SELECT $1, id, $3, $4, $5 FROM users
WHERE id = $2 AND status = $6 AND deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM payment_orders WHERE user_id = $1 AND order_type = 'balance')`,
			userID, grant.InviterID, grant.PayPercent, grant.MaxDiscountUSD, grant.RebateAfterFirst, service.StatusActive)
		if err != nil {
			return err
		}
		count, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("first recharge registration eligibility changed")
		}
		bound = true
		return nil
	})
	return bound, err
}

func (r *affiliateRepository) GetFirstRecharge(ctx context.Context, userID int64) (*service.AffiliateFirstRechargeGrant, error) {
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, `
SELECT inviter_id, pay_percent, max_discount_usd::double precision, rebate_after_first, order_id, redeemed_at
FROM affiliate_first_recharges WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var grant service.AffiliateFirstRechargeGrant
	var orderID sql.NullInt64
	if err := rows.Scan(&grant.InviterID, &grant.PayPercent, &grant.MaxDiscountUSD, &grant.RebateAfterFirst, &orderID, &grant.RedeemedAt); err != nil {
		return nil, err
	}
	grant.OrderID = orderID.Int64
	return &grant, nil
}

func (r *affiliateRepository) ReserveFirstRecharge(ctx context.Context, userID, orderID int64) (bool, error) {
	return r.changeFirstRecharge(ctx,
		"UPDATE affiliate_first_recharges SET order_id = $2 WHERE user_id = $1 AND order_id IS NULL AND redeemed_at IS NULL",
		userID, orderID)
}

func (r *affiliateRepository) ReleaseFirstRecharge(ctx context.Context, userID, orderID int64) (bool, error) {
	return r.changeFirstRecharge(ctx,
		"UPDATE affiliate_first_recharges SET order_id = NULL WHERE user_id = $1 AND order_id = $2 AND redeemed_at IS NULL",
		userID, orderID)
}

func (r *affiliateRepository) ConsumeFirstRecharge(ctx context.Context, userID, orderID int64) (bool, error) {
	return r.changeFirstRecharge(ctx,
		"UPDATE affiliate_first_recharges SET redeemed_at = NOW() WHERE user_id = $1 AND order_id = $2 AND redeemed_at IS NULL",
		userID, orderID)
}

func (r *affiliateRepository) changeFirstRecharge(ctx context.Context, query string, userID, orderID int64) (bool, error) {
	res, err := clientFromContext(ctx, r.client).ExecContext(ctx, query, userID, orderID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// 退款先锁钱包再读流水，与解冻、转余额、提现使用同一锁顺序。
func (r *affiliateRepository) ReverseFirstRechargeRebate(ctx context.Context, orderID int64, amount float64) error {
	if amount <= 0 {
		return nil
	}
	return r.withTx(ctx, func(txCtx context.Context, client *dbent.Client) error {
		var id, inviterID int64
		var inviteeID sql.NullInt64
		var original decimal.Decimal
		err := scanSingleRow(txCtx, client, `
SELECT id, user_id, source_user_id, amount FROM user_affiliate_ledger
WHERE source_order_id = $1 AND action = 'accrue' LIMIT 1`, []any{orderID}, &id, &inviterID, &inviteeID, &original)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if err := lockAffiliateQuota(txCtx, client, inviterID); err != nil {
			return err
		}
		var stillFrozen bool
		if err := scanSingleRow(txCtx, client,
			"SELECT frozen_until IS NOT NULL FROM user_affiliate_ledger WHERE id = $1 FOR UPDATE",
			[]any{id}, &stillFrozen); err != nil {
			return err
		}
		charge := decimal.Min(original, decimal.NewFromFloat(amount))
		res, err := client.ExecContext(txCtx, `
INSERT INTO user_affiliate_ledger (user_id, action, amount, source_user_id, source_order_id)
VALUES ($1, 'reverse', -$2::numeric, $3, $4)
ON CONFLICT (source_order_id) WHERE action = 'reverse' DO NOTHING`, inviterID, charge, inviteeID, orderID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n == 0 {
			return err
		}
		if _, err := client.ExecContext(txCtx, "UPDATE user_affiliate_ledger SET reversed_amount = $1, updated_at = NOW() WHERE id = $2", charge, id); err != nil {
			return err
		}
		// 已解冻且已转出时，允许返利专用额度记负；未来返利先补差，不从充值余额扣款。
		_, err = client.ExecContext(txCtx, `
UPDATE user_affiliates
SET aff_frozen_quota = aff_frozen_quota - CASE WHEN $3::boolean THEN $2::numeric ELSE 0 END,
    aff_quota = aff_quota - CASE WHEN $3::boolean THEN 0 ELSE $2::numeric END,
    aff_history_quota = aff_history_quota - $2::numeric, updated_at = NOW()
WHERE user_id = $1`, inviterID, charge, stillFrozen)
		return err
	})
}

func lockAffiliateQuota(ctx context.Context, client *dbent.Client, userID int64) error {
	var id int64
	err := scanSingleRow(ctx, client, "SELECT user_id FROM user_affiliates WHERE user_id = $1 FOR UPDATE", []any{userID}, &id)
	if err == sql.ErrNoRows {
		return nil
	}
	return err
}

func (r *affiliateRepository) ListFirstRechargeInviteeStates(ctx context.Context, inviterID int64) (map[int64]string, error) {
	rows, err := r.client.QueryContext(ctx, `
SELECT fr.user_id, CASE
  WHEN p.status = 'REFUNDED' THEN 'refunded'
  WHEN p.status = 'PARTIALLY_REFUNDED' THEN 'partially_refunded'
  WHEN p.status IN ('REFUND_PENDING','REFUNDING') THEN 'refund_pending'
  WHEN fr.redeemed_at IS NULL THEN 'registered'
  WHEN p.completed_at IS NULL THEN 'processing'
  WHEN l.frozen_until > NOW() THEN 'frozen'
  WHEN l.id IS NOT NULL THEN 'settled'
  ELSE 'paid' END
FROM affiliate_first_recharges fr
LEFT JOIN payment_orders p ON p.id = fr.order_id
LEFT JOIN user_affiliate_ledger l ON l.source_order_id = p.id AND l.action = 'accrue'
WHERE fr.inviter_id = $1 ORDER BY fr.created_at DESC LIMIT 100`, inviterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]string)
	for rows.Next() {
		var id int64
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, err
		}
		result[id] = status
	}
	return result, rows.Err()
}

func (r *affiliateRepository) GetFirstRechargeStats(ctx context.Context, filter service.AffiliateRecordFilter) (service.AffiliateFirstRechargeStats, error) {
	where, args := buildAffiliateRecordWhere(filter, "fr.created_at", []string{"fr.inviter_id", "fr.user_id"}, nil)
	rows, err := r.client.QueryContext(ctx, `
WITH cohort AS (
  SELECT fr.redeemed_at, p.id, p.pay_amount,
         COALESCE(p.first_recharge_snapshot->>'currency', '') AS currency,
         COALESCE((p.first_recharge_snapshot->>'discount_usd')::numeric, 0) AS discount_usd,
         CASE WHEN p.refund_at IS NOT NULL AND p.amount > 0
              THEN LEAST(p.refund_amount / p.amount, 1) ELSE 0 END AS refund_fraction,
         COALESCE((p.first_recharge_snapshot->>'currency_digits')::integer, 2) AS currency_digits
  FROM affiliate_first_recharges fr LEFT JOIN payment_orders p ON p.id = fr.order_id
  `+where+`
)
SELECT currency, COUNT(*), COUNT(redeemed_at),
       COALESCE(SUM(pay_amount - ROUND(pay_amount * refund_fraction, currency_digits))
          FILTER (WHERE redeemed_at IS NOT NULL), 0)::double precision,
       COALESCE(SUM(discount_usd * (1 - refund_fraction)) FILTER (WHERE redeemed_at IS NOT NULL), 0)::double precision,
       COALESCE(SUM((SELECT SUM(amount) FROM user_affiliate_ledger l
                     WHERE l.source_order_id = cohort.id AND l.action IN ('accrue', 'reverse'))), 0)::double precision
FROM cohort GROUP BY currency`, args...)
	result := service.AffiliateFirstRechargeStats{NetPaid: map[string]float64{}}
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var currency string
		var registrations, paid int64
		var net, discount, rebate float64
		if err := rows.Scan(&currency, &registrations, &paid, &net, &discount, &rebate); err != nil {
			return result, err
		}
		result.Registrations += registrations
		result.Paid += paid
		result.DiscountUSD += discount
		result.RebateUSD += rebate
		if paid > 0 && strings.TrimSpace(currency) != "" {
			result.NetPaid[currency] = net
		}
	}
	return result, rows.Err()
}
