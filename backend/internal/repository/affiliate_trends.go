package repository

import (
	"context"

	"github.com/MACOS-DO/sub4api/internal/service"
)

func (r *affiliateRepository) ListAffiliateTrends(ctx context.Context, q service.AffiliateTrendQuery) ([]service.AffiliateTrendPoint, error) {
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, `
WITH activity AS (
  SELECT ua.created_at AS occurred_at, 'invite' AS kind, 0::numeric AS amount
  FROM user_affiliates ua
  WHERE ua.inviter_id IS NOT NULL AND ua.created_at BETWEEN $1 AND $2
    AND ($5::bigint = 0 OR ua.inviter_id = $5 OR ua.user_id = $5)
  UNION ALL
  SELECT fr.redeemed_at, 'first_recharge', 0::numeric
  FROM affiliate_first_recharges fr
  WHERE fr.redeemed_at BETWEEN $1 AND $2
    AND ($5::bigint = 0 OR fr.inviter_id = $5 OR fr.user_id = $5)
  UNION ALL
  SELECT l.created_at, l.action, l.amount
  FROM user_affiliate_ledger l
  WHERE l.created_at BETWEEN $1 AND $2 AND l.action IN ('accrue', 'reverse', 'transfer', 'withdraw')
    AND ($5::bigint = 0 OR l.user_id = $5 OR (l.action IN ('accrue', 'reverse') AND l.source_user_id = $5))
), totals AS (
  SELECT date_trunc($4::text, occurred_at AT TIME ZONE $3::text) AS bucket,
         COUNT(*) FILTER (WHERE kind = 'invite') AS invitations,
         COUNT(*) FILTER (WHERE kind = 'first_recharge') AS first_recharge,
         SUM(amount) FILTER (WHERE kind IN ('accrue', 'reverse')) AS net_rebate,
         SUM(amount) FILTER (WHERE kind = 'transfer') AS transfer,
         SUM(amount) FILTER (WHERE kind = 'withdraw') AS withdraw
  FROM activity GROUP BY 1
), buckets AS (
  SELECT generate_series(
    date_trunc($4::text, $1::timestamptz AT TIME ZONE $3::text),
    date_trunc($4::text, $2::timestamptz AT TIME ZONE $3::text),
    ('1 ' || $4::text)::interval
  ) AS bucket
)
SELECT to_char(b.bucket, 'YYYY-MM-DD'), COALESCE(t.invitations, 0), COALESCE(t.first_recharge, 0),
       COALESCE(t.net_rebate, 0)::double precision, COALESCE(t.transfer, 0)::double precision, COALESCE(t.withdraw, 0)::double precision
FROM buckets b LEFT JOIN totals t USING (bucket) ORDER BY b.bucket`, q.StartAt, q.EndAt, q.Timezone, q.Bucket, q.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := make([]service.AffiliateTrendPoint, 0)
	for rows.Next() {
		var p service.AffiliateTrendPoint
		if err := rows.Scan(&p.Date, &p.Invitations, &p.FirstRecharge, &p.NetRebate, &p.Transfer, &p.Withdraw); err != nil {
			return nil, err
		}
		points = append(points, p)
	}
	return points, rows.Err()
}
