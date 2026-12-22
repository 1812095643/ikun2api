package agenttools

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"

	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type Discount struct {
	User    int64   `json:"user_id"`
	Groups  []int64 `json:"group_ids"`
	Base    string  `json:"base"`
	Percent int     `json:"percent"`
}

type RateChange struct {
	Group   int64   `json:"group_id"`
	Name    string  `json:"group_name"`
	Current string  `json:"current"`
	Public  string  `json:"public"`
	Manual  bool    `json:"manual"`
	After   float64 `json:"after"`
}

type DiscountPlan struct {
	Discount
	Changes []RateChange `json:"changes"`
}

// 与下游页面一致：专属倍率优先，其次按入驻快照、默认价、公开倍率及消费档位计算。
func PreviewDiscount(ctx context.Context, tx *sql.Tx, body any) (DiscountPlan, error) {
	var p DiscountPlan
	raw, err := json.Marshal(body)
	if err != nil || json.Unmarshal(raw, &p.Discount) != nil || len(p.Groups) == 0 || len(p.Groups) > 20 || p.User < 1 || p.Percent < 1 || p.Percent > 100 || p.Base != "public" && p.Base != "current" {
		return p, ErrApprovalBindingChanged
	}
	rows, err := tx.QueryContext(ctx, `SELECT g.id,g.name,g.rate_multiplier::text,
 COALESCE(m.rate_multiplier,COALESCE(s.base_rate_multiplier,d.rate_multiplier,g.rate_multiplier)*COALESCE(t.discount_percent,100)/100)::text,
 m.rate_multiplier IS NOT NULL FROM users u CROSS JOIN groups g
 LEFT JOIN user_group_rate_multipliers m ON m.user_id=u.id AND m.group_id=g.id
 LEFT JOIN downstream_user_group_rate_snapshots s ON s.user_id=u.id AND s.group_id=g.id
 LEFT JOIN downstream_group_rate_defaults d ON d.group_id=g.id
 LEFT JOIN downstream_user_tier_overrides pin ON pin.user_id=u.id
 LEFT JOIN LATERAL (SELECT discount_percent FROM downstream_rate_tiers
 WHERE CASE WHEN pin.user_id IS NOT NULL THEN id=pin.tier_id ELSE spend_threshold<=(SELECT COALESCE(SUM(actual_cost),0) FROM usage_logs WHERE user_id=u.id) END
 ORDER BY spend_threshold DESC LIMIT 1)t ON TRUE
 WHERE u.id=$1 AND u.is_downstream AND u.deleted_at IS NULL AND u.role='user'
 AND g.deleted_at IS NULL AND g.id=ANY($2) ORDER BY g.id FOR SHARE OF g,u`, p.User, pq.Array(p.Groups))
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var c RateChange
		if err = rows.Scan(&c.Group, &c.Name, &c.Public, &c.Current, &c.Manual); err != nil {
			return p, err
		}
		base := c.Current
		if p.Base == "public" {
			base = c.Public
		}
		value, e := decimal.NewFromString(base)
		if e != nil {
			return p, e
		}
		c.After = value.Mul(decimal.NewFromInt(int64(p.Percent))).Shift(-2).Round(4).InexactFloat64()
		if c.After <= 0 || c.After > 100000 {
			return p, ErrApprovalBindingChanged
		}
		p.Changes = append(p.Changes, c)
	}
	if err = rows.Err(); err != nil {
		return p, err
	}
	if len(p.Changes) != len(p.Groups) {
		return p, ErrApprovalBindingChanged
	}
	return p, nil
}

type planKey struct{}

func WithDiscount(ctx context.Context, p DiscountPlan) context.Context {
	return context.WithValue(ctx, planKey{}, p)
}
func ExpectedDiscount(ctx context.Context) (DiscountPlan, bool) {
	p, ok := ctx.Value(planKey{}).(DiscountPlan)
	return p, ok
}

func (p DiscountPlan) Matches(ctx context.Context, tx *sql.Tx, users []int64, rates map[int64]*float64) bool {
	if len(users) != 1 || users[0] != p.User || len(rates) != len(p.Changes) {
		return false
	}
	for _, c := range p.Changes {
		if rates[c.Group] == nil || *rates[c.Group] != c.After {
			return false
		}
	}
	current, err := PreviewDiscount(ctx, tx, p.Discount)
	return err == nil && reflect.DeepEqual(current, p)
}
