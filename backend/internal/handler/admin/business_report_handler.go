package admin

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/adminaccess"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/pkg/timewindow"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type BusinessReportHandler struct {
	db            *sql.DB
	paymentConfig *service.PaymentConfigService
}

func NewBusinessReportHandler(db *sql.DB, paymentConfig *service.PaymentConfigService) *BusinessReportHandler {
	return &BusinessReportHandler{db: db, paymentConfig: paymentConfig}
}

func (h *BusinessReportHandler) RequireAdmin(c *gin.Context) {
	if _, ok := businessReportAdminID(c); !ok {
		response.Forbidden(c, "仅完整权限的管理员可查看或修改经营报表")
		c.Abort()
	}
}

func businessReportAdminID(c *gin.Context) (int64, bool) {
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		return 0, false
	}
	value, _ := c.Get(string(middleware.ContextKeyUser))
	subject, ok := value.(middleware.AuthSubject)
	return subject.UserID, ok && subject.UserID > 0
}

func businessReportError(c *gin.Context, err error) {
	response.ErrorFrom(c, infraerrors.InternalServer("BUSINESS_REPORT_UNAVAILABLE", "暂时无法处理经营报表，请稍后重试").WithCause(err))
}

func businessReportRespondError(c *gin.Context, err error) {
	var appErr *infraerrors.ApplicationError
	if errors.As(err, &appErr) {
		response.ErrorFrom(c, err)
		return
	}
	businessReportError(c, err)
}

const businessDateLayout = "2006-01-02"

func businessLocation(value string) (*time.Location, error) {
	if strings.TrimSpace(value) == "" {
		return time.UTC, nil
	}
	return timewindow.LoadLocation(value)
}

func parseBusinessReportRange(startRaw, endRaw string, loc *time.Location, now time.Time) (time.Time, time.Time, error) {
	local := now.In(loc)
	if startRaw == "" && endRaw == "" {
		startRaw = local.AddDate(0, 0, -29).Format(businessDateLayout)
		endRaw = local.Format(businessDateLayout)
	}
	startDay, startErr := time.Parse(businessDateLayout, startRaw)
	endDay, endErr := time.Parse(businessDateLayout, endRaw)
	if startErr != nil || endErr != nil || endDay.Before(startDay) ||
		endDay.Sub(startDay) >= 366*24*time.Hour || startDay.Year() < 1900 || endDay.Year() > 9998 {
		return time.Time{}, time.Time{}, fmt.Errorf("请选择 1 到 366 天的统计范围")
	}
	start, _ := time.ParseInLocation(businessDateLayout, startRaw, loc)
	end, _ := time.ParseInLocation(businessDateLayout, endDay.AddDate(0, 0, 1).Format(businessDateLayout), loc)
	return start, end, nil
}

// 单次查询生成每日收支，汇总直接由同一份日序列得出；每条用量只分类一次。
const businessOverviewSQL = `
WITH identity_periods AS (
	SELECT account_id, email, effective_at,
		LEAD(effective_at) OVER (PARTITION BY account_id ORDER BY effective_at) AS effective_until
	FROM business_account_identities
), purchased_periods AS MATERIALIZED (
	SELECT p.account_id, p.effective_at, p.effective_until FROM identity_periods p
	JOIN business_cost_entries cost ON cost.cost_type='account_purchase' AND cost.account_email=p.email
		AND cost.voided_at IS NULL
), self_use_periods AS MATERIALIZED (
	SELECT api_key_id, owner_user_id, effective_from, effective_until
	FROM business_self_use_api_keys
	WHERE effective_from < $2
		AND (effective_until IS NULL OR effective_until > $1)
), usage_daily AS MATERIALIZED (
	SELECT (ul.created_at AT TIME ZONE $3)::date AS day,
		SUM(ul.actual_cost) FILTER (WHERE self_use.api_key_id IS NULL) AS revenue,
		SUM(prices.amount) FILTER (WHERE purchase.account_id IS NULL) AS usage_cost,
		SUM(prices.amount) FILTER (WHERE purchase.account_id IS NULL AND self_use.api_key_id IS NOT NULL) AS self_use_cost
	FROM usage_logs ul
	LEFT JOIN accounts a ON a.id = ul.account_id
	LEFT JOIN purchased_periods purchase ON purchase.account_id=COALESCE(a.parent_account_id, ul.account_id)
		AND purchase.effective_at <= ul.created_at
		AND (purchase.effective_until IS NULL OR purchase.effective_until > ul.created_at)
	LEFT JOIN self_use_periods self_use ON self_use.api_key_id = ul.api_key_id
		AND self_use.owner_user_id = ul.user_id
		AND self_use.effective_from <= ul.created_at
		AND (self_use.effective_until IS NULL OR self_use.effective_until > ul.created_at)
	CROSS JOIN LATERAL (
		SELECT COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1) AS amount
	) prices
	WHERE ul.created_at >= $1 AND ul.created_at < $2
	GROUP BY 1
), costs_daily AS (
	SELECT occurred_at AS day,
		SUM(credit_amount) FILTER (WHERE cost_type = 'account_purchase') AS account_purchase,
		SUM(credit_amount) FILTER (WHERE cost_type = 'proxy_purchase') AS proxy_purchase,
		SUM(credit_amount) FILTER (WHERE cost_type = 'operating_expense') AS operating
	FROM business_cost_entries
	WHERE voided_at IS NULL AND occurred_at >= $4::date AND occurred_at < $5::date
	GROUP BY 1
)
SELECT TO_CHAR(days.day, 'YYYY-MM-DD'),
	COALESCE(usage_daily.revenue, 0), COALESCE(usage_daily.usage_cost, 0), COALESCE(usage_daily.self_use_cost, 0),
	COALESCE(costs_daily.account_purchase, 0), COALESCE(costs_daily.proxy_purchase, 0), COALESCE(costs_daily.operating, 0)
FROM generate_series($4::date::timestamp, ($5::date - 1)::timestamp, '1 day') AS days(day)
LEFT JOIN usage_daily ON usage_daily.day = days.day
LEFT JOIN costs_daily ON costs_daily.day = days.day
ORDER BY days.day
`

func (h *BusinessReportHandler) Overview(c *gin.Context) {
	loc, err := businessLocation(c.Query("timezone"))
	if err != nil {
		response.BadRequest(c, "时区不正确")
		return
	}
	start, end, err := parseBusinessReportRange(c.Query("start_date"), c.Query("end_date"), loc, time.Now())
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	startDate, endDate := start.Format(businessDateLayout), end.Format(businessDateLayout)
	rows, err := h.db.QueryContext(c.Request.Context(), businessOverviewSQL, start, end, loc.String(), startDate, endDate)
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer rows.Close()

	trend := make([]gin.H, 0)
	var revenue, usageCost, selfUse, accountCost, proxyCost, operating decimal.Decimal
	for rows.Next() {
		var date string
		var dayRevenue, dayUsage, daySelfUse, dayAccount, dayProxy, dayOperating decimal.Decimal
		if err := rows.Scan(&date, &dayRevenue, &dayUsage, &daySelfUse, &dayAccount, &dayProxy, &dayOperating); err != nil {
			businessReportError(c, err)
			return
		}
		revenue = revenue.Add(dayRevenue)
		usageCost = usageCost.Add(dayUsage)
		selfUse = selfUse.Add(daySelfUse)
		accountCost = accountCost.Add(dayAccount)
		proxyCost = proxyCost.Add(dayProxy)
		operating = operating.Add(dayOperating)
		cost := dayUsage.Add(dayAccount).Add(dayProxy).Add(dayOperating)
		trend = append(trend, gin.H{
			"date": date, "revenue": dayRevenue.InexactFloat64(), "cost": cost.InexactFloat64(),
			"profit": dayRevenue.Sub(cost).InexactFloat64(),
		})
	}
	if err := rows.Err(); err != nil {
		businessReportError(c, err)
		return
	}
	total := usageCost.Add(accountCost).Add(proxyCost).Add(operating)
	profit := revenue.Sub(total)
	var margin *float64
	if revenue.IsPositive() {
		value := profit.Mul(decimal.NewFromInt(100)).DivRound(revenue, 6).InexactFloat64()
		margin = &value
	}
	response.Success(c, gin.H{
		"start_date": startDate, "end_date": end.AddDate(0, 0, -1).Format(businessDateLayout),
		"revenue": revenue.InexactFloat64(), "usage_cost": usageCost.InexactFloat64(), "self_use_cost": selfUse.InexactFloat64(),
		"account_purchase_cost": accountCost.InexactFloat64(), "proxy_purchase_cost": proxyCost.InexactFloat64(),
		"operating_cost": operating.InexactFloat64(), "total_cost": total.InexactFloat64(),
		"profit": profit.InexactFloat64(), "profit_margin": margin, "trend": trend,
	})
}
