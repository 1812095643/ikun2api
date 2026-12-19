package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type downstreamPricingGroup struct {
	GroupID               int64    `json:"group_id"`
	GroupName             string   `json:"group_name"`
	Platform              string   `json:"platform"`
	GroupRateMultiplier   float64  `json:"group_rate_multiplier"`
	DefaultRateMultiplier *float64 `json:"default_rate_multiplier"`
}

type downstreamPricingTier struct {
	PinnedCount     int     `json:"pinned_count,omitempty"`
	ID              int64   `json:"id,omitempty"`
	Name            string  `json:"name"`
	SpendThreshold  float64 `json:"spend_threshold"`
	DiscountPercent float64 `json:"discount_percent"`
}

type downstreamPricingConfig struct {
	Groups []downstreamPricingGroup `json:"groups"`
	Tiers  []downstreamPricingTier  `json:"tiers"`
}

type downstreamPricingUpdate struct {
	GroupRates map[int64]*float64      `json:"group_rates"`
	Tiers      []downstreamPricingTier `json:"tiers"`
}

func (h *Handler) getDownstreamPricing(c *gin.Context) {
	config, err := h.loadDownstreamPricing(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, config)
}

func (h *Handler) loadDownstreamPricing(ctx context.Context) (downstreamPricingConfig, error) {
	config := downstreamPricingConfig{
		Groups: make([]downstreamPricingGroup, 0),
		Tiers:  make([]downstreamPricingTier, 0),
	}
	rows, err := h.db.QueryContext(ctx, `
		SELECT g.id, g.name, g.platform, g.rate_multiplier,
		       d.rate_multiplier
		FROM groups g
		LEFT JOIN downstream_group_rate_defaults d ON d.group_id = g.id
		WHERE g.deleted_at IS NULL
		ORDER BY g.platform, g.name, g.id`)
	if err != nil {
		return config, err
	}
	for rows.Next() {
		var group downstreamPricingGroup
		var defaultRate sql.NullFloat64
		if err = rows.Scan(&group.GroupID, &group.GroupName, &group.Platform, &group.GroupRateMultiplier, &defaultRate); err != nil {
			rows.Close()
			return config, err
		}
		if defaultRate.Valid {
			group.DefaultRateMultiplier = &defaultRate.Float64
		}
		config.Groups = append(config.Groups, group)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return config, err
	}
	rows.Close()

	tierRows, err := h.db.QueryContext(ctx, `
		SELECT id, name, spend_threshold, discount_percent, (SELECT COUNT(*) FROM downstream_user_tier_overrides p JOIN users u ON u.id=p.user_id WHERE p.tier_id=t.id AND u.deleted_at IS NULL AND u.is_downstream)
		FROM downstream_rate_tiers t
		ORDER BY spend_threshold, id`)
	if err != nil {
		return config, err
	}
	defer tierRows.Close()
	for tierRows.Next() {
		var tier downstreamPricingTier
		if err = tierRows.Scan(&tier.ID, &tier.Name, &tier.SpendThreshold, &tier.DiscountPercent, &tier.PinnedCount); err != nil {
			return config, err
		}
		config.Tiers = append(config.Tiers, tier)
	}
	return config, tierRows.Err()
}

func validDownstreamSpendThreshold(value float64) bool {
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 || value > 999_999_999_999 {
		return false
	}
	parsed, err := decimal.NewFromString(strconv.FormatFloat(value, 'f', -1, 64))
	return err == nil && parsed.Exponent() >= -8
}

func normalizeDownstreamPricing(req *downstreamPricingUpdate) error {
	// 等级按整套配置保存，仅显式空数组表示清空，防止遗漏字段误删已有等级。
	if req.Tiers == nil {
		return badRequest("请提交完整的等级配置，清空等级时请传入空数组")
	}
	if len(req.GroupRates) > 1000 {
		return badRequest("分组过多")
	}
	for groupID, rate := range req.GroupRates {
		if groupID <= 0 || (rate != nil && !validDownstreamRate(*rate)) {
			return badRequest("普通下游倍率无效")
		}
	}
	if len(req.Tiers) > 20 {
		return badRequest("等级最多配置 20 档")
	}
	for i := range req.Tiers {
		tier := &req.Tiers[i]
		tier.Name = strings.TrimSpace(tier.Name)
		if tier.ID < 0 || tier.Name == "" || len([]rune(tier.Name)) > 32 || !validDownstreamSpendThreshold(tier.SpendThreshold) ||
			math.IsNaN(tier.DiscountPercent) || math.IsInf(tier.DiscountPercent, 0) || tier.DiscountPercent <= 0 || tier.DiscountPercent > 100 {
			return badRequest("下游等级名称、累计消费门槛或折扣比例无效")
		}
		percent, err := decimal.NewFromString(strconv.FormatFloat(tier.DiscountPercent, 'f', -1, 64))
		if err != nil || percent.Exponent() < -2 {
			return badRequest("等级折扣比例最多保留两位小数")
		}
		for j := 0; j < i; j++ {
			if tier.ID > 0 && tier.ID == req.Tiers[j].ID {
				return badRequest("等级编号不能重复")
			}
			if strings.EqualFold(tier.Name, req.Tiers[j].Name) {
				return badRequest("下游等级名称不能重复")
			}
		}
	}
	sort.Slice(req.Tiers, func(i, j int) bool {
		return req.Tiers[i].SpendThreshold < req.Tiers[j].SpendThreshold
	})
	for i := range req.Tiers {
		if i > 0 && req.Tiers[i].SpendThreshold == req.Tiers[i-1].SpendThreshold {
			return badRequest("下游等级消费门槛不能重复")
		}
		if i > 0 && req.Tiers[i].DiscountPercent > req.Tiers[i-1].DiscountPercent {
			return badRequest("消费门槛更高的等级折扣不能变少")
		}
	}
	return nil
}

func (h *Handler) updateDownstreamPricing(c *gin.Context)  { h.processDownstreamPricing(c, false) }
func (h *Handler) previewDownstreamPricing(c *gin.Context) { h.processDownstreamPricing(c, true) }

func (h *Handler) processDownstreamPricing(c *gin.Context, preview bool) {
	var req downstreamPricingUpdate
	if err := body(c, &req, 128<<10); err != nil {
		fail(c, err)
		return
	}
	if err := normalizeDownstreamPricing(&req); err != nil {
		fail(c, err)
		return
	}
	ctx := c.Request.Context()
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: preview})
	if err != nil {
		fail(c, err)
		return
	}
	defer tx.Rollback()
	groupIDs := make(map[int64]bool, len(req.GroupRates))
	for groupID := range req.GroupRates {
		groupIDs[groupID] = true
	}
	if err = validateDownstreamGroups(ctx, tx, groupIDs); err != nil {
		fail(c, err)
		return
	}
	if !preview {
		// 等级表原先整表重建；串行保存并保留原 ID，确保改名、改门槛时固定等级仍指向同一档。
		if _, err = tx.ExecContext(ctx, `LOCK TABLE downstream_rate_tiers IN EXCLUSIVE MODE`); err != nil {
			fail(c, err)
			return
		}
	}
	if err = resolveTierIDs(ctx, tx, req.Tiers); err != nil {
		fail(c, err)
		return
	}
	if preview {
		impact, previewErr := pricingImpact(ctx, tx, req)
		if previewErr != nil {
			fail(c, previewErr)
			return
		}
		response.Success(c, impact)
		return
	}
	for groupID, rate := range req.GroupRates {
		if rate == nil {
			_, err = tx.ExecContext(ctx, `DELETE FROM downstream_group_rate_defaults WHERE group_id=$1`, groupID)
		} else {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO downstream_group_rate_defaults(group_id, rate_multiplier, updated_at)
				VALUES($1, $2, NOW())
				ON CONFLICT(group_id) DO UPDATE
				SET rate_multiplier=EXCLUDED.rate_multiplier, updated_at=NOW()`, groupID, *rate)
		}
		if err != nil {
			fail(c, err)
			return
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM downstream_rate_tiers`); err != nil {
		fail(c, err)
		return
	}
	for i, tier := range req.Tiers {
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO downstream_rate_tiers(id,name, spend_threshold, discount_percent, sort_order, updated_at)
			VALUES(COALESCE(NULLIF($5::bigint,0),nextval(pg_get_serial_sequence('downstream_rate_tiers','id'))),$1,$2,$3,$4,NOW())`, tier.Name, tier.SpendThreshold, tier.DiscountPercent, i, tier.ID); err != nil {
			fail(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(c, err)
		return
	}
	service.InvalidateUserGroupRateCache()
	response.Success(c, gin.H{"updated": true})
}

func resolveTierIDs(ctx context.Context, tx *sql.Tx, tiers []downstreamPricingTier) error {
	rows, err := tx.QueryContext(ctx, `SELECT id,name,EXISTS(SELECT 1 FROM downstream_user_tier_overrides p WHERE p.tier_id=t.id) FROM downstream_rate_tiers t`)
	if err != nil {
		return err
	}
	defer rows.Close()
	existing := map[int64]bool{}
	names := map[string]int64{}
	for rows.Next() {
		var id int64
		var name string
		var pinned bool
		if err = rows.Scan(&id, &name, &pinned); err != nil {
			return err
		}
		existing[id] = pinned
		names[strings.ToLower(name)] = id
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, tier := range tiers {
		if tier.ID == 0 {
			continue
		}
		if _, ok := existing[tier.ID]; !ok {
			return badRequest("等级已变更，请刷新后重试")
		}
		delete(existing, tier.ID)
	}
	// 兼容未发送 ID 的旧客户端。
	for index, tier := range tiers {
		if id := names[strings.ToLower(tier.Name)]; tier.ID == 0 && id != 0 {
			if _, ok := existing[id]; ok {
				tiers[index].ID = id
				delete(existing, id)
			}
		}
	}
	for _, pinned := range existing {
		if pinned {
			return badRequest("仍有用户固定在此等级，请先切换用户等级")
		}
	}
	return nil
}

// 只读比较现价与草稿。已保存的入驻基准和个人专属倍率均不被默认倍率覆盖。
func pricingImpact(ctx context.Context, tx *sql.Tx, req downstreamPricingUpdate) (gin.H, error) {
	tiers, err := json.Marshal(req.Tiers)
	if err != nil {
		return nil, err
	}
	rates, err := json.Marshal(req.GroupRates)
	if err != nil {
		return nil, err
	}
	var affectedUsers, affectedGroups, priceChanges, tierChanges int
	var transitions json.RawMessage
	err = tx.QueryRowContext(ctx, `WITH draft AS (
 SELECT * FROM jsonb_to_recordset(NULLIF($1::jsonb,'null')) AS d(id bigint,name text,spend_threshold numeric,discount_percent numeric)
 ), users_spend AS (
 SELECT u.id,p.tier_id,p.user_id IS NOT NULL fixed,
 COALESCE((SELECT SUM(actual_cost) FROM usage_logs WHERE user_id=u.id),0) spend
 FROM users u LEFT JOIN downstream_user_tier_overrides p ON p.user_id=u.id WHERE u.is_downstream AND u.deleted_at IS NULL
 ), changes AS (
 SELECT u.id, COALESCE(a.name,'') old_name,COALESCE(b.name,'') new_name,
 COALESCE(a.discount_percent,100) old_discount,COALESCE(b.discount_percent,100) new_discount
 FROM users_spend u
 LEFT JOIN LATERAL (SELECT * FROM downstream_rate_tiers WHERE CASE WHEN u.fixed THEN id=u.tier_id ELSE spend_threshold<=u.spend END ORDER BY spend_threshold DESC LIMIT 1) a ON true
 LEFT JOIN LATERAL (SELECT * FROM draft WHERE CASE WHEN u.fixed THEN id=u.tier_id ELSE spend_threshold<=u.spend END ORDER BY spend_threshold DESC LIMIT 1) b ON true
 ), changed_tiers AS (SELECT * FROM changes WHERE old_name<>new_name OR old_discount<>new_discount),
 changed_prices AS (
 SELECT c.id,g.id group_id FROM changes c CROSS JOIN groups g
 LEFT JOIN downstream_user_group_rate_snapshots s ON s.user_id=c.id AND s.group_id=g.id
 LEFT JOIN downstream_group_rate_defaults d ON d.group_id=g.id
 LEFT JOIN user_group_rate_multipliers m ON m.user_id=c.id AND m.group_id=g.id
 WHERE g.deleted_at IS NULL AND m.rate_multiplier IS NULL AND
 (c.old_discount<>c.new_discount OR (s.user_id IS NULL AND $2::jsonb ? g.id::text)) AND
 COALESCE(s.base_rate_multiplier,d.rate_multiplier,g.rate_multiplier)*c.old_discount <>
 COALESCE(s.base_rate_multiplier,CASE WHEN $2::jsonb ? g.id::text THEN ($2::jsonb->>g.id::text)::numeric ELSE d.rate_multiplier END,g.rate_multiplier)*c.new_discount
 ), paths AS (
 SELECT old_name AS before,new_name AS after,old_discount,new_discount,count(*) users FROM changed_tiers GROUP BY old_name,new_name,old_discount,new_discount)
 SELECT (SELECT COUNT(*) FROM (SELECT id FROM changed_tiers UNION SELECT id FROM changed_prices) users_changed),
 COUNT(DISTINCT group_id),COUNT(DISTINCT id),(SELECT COUNT(*) FROM changed_tiers),COALESCE((SELECT json_agg(paths ORDER BY users DESC,before,after) FROM paths),'[]') FROM changed_prices`, string(tiers), string(rates)).Scan(&affectedUsers, &affectedGroups, &priceChanges, &tierChanges, &transitions)
	if err != nil {
		return nil, err
	}
	return gin.H{"affected_users": affectedUsers, "affected_groups": affectedGroups, "price_changes": priceChanges, "tier_changes": tierChanges, "transitions": transitions}, nil
}
