package workspace

import (
	"context"
	"database/sql"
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
		SELECT id, name, spend_threshold, discount_percent
		FROM downstream_rate_tiers
		ORDER BY spend_threshold, id`)
	if err != nil {
		return config, err
	}
	defer tierRows.Close()
	for tierRows.Next() {
		var tier downstreamPricingTier
		if err = tierRows.Scan(&tier.ID, &tier.Name, &tier.SpendThreshold, &tier.DiscountPercent); err != nil {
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
		if tier.Name == "" || len([]rune(tier.Name)) > 32 || !validDownstreamSpendThreshold(tier.SpendThreshold) ||
			math.IsNaN(tier.DiscountPercent) || math.IsInf(tier.DiscountPercent, 0) || tier.DiscountPercent <= 0 || tier.DiscountPercent > 100 {
			return badRequest("下游等级名称、累计消费门槛或折扣比例无效")
		}
		percent, err := decimal.NewFromString(strconv.FormatFloat(tier.DiscountPercent, 'f', -1, 64))
		if err != nil || percent.Exponent() < -2 {
			return badRequest("等级折扣比例最多保留两位小数")
		}
		for j := 0; j < i; j++ {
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

func (h *Handler) updateDownstreamPricing(c *gin.Context) {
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
	tx, err := h.db.BeginTx(ctx, nil)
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
			INSERT INTO downstream_rate_tiers(name, spend_threshold, discount_percent, sort_order, updated_at)
			VALUES($1, $2, $3, $4, NOW())`, tier.Name, tier.SpendThreshold, tier.DiscountPercent, i); err != nil {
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
