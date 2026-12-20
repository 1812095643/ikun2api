package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type businessCostInput struct {
	Amount      json.Number `json:"amount"`
	Currency    string      `json:"currency"`
	OccurredAt  string      `json:"occurred_at"`
	Description string      `json:"description"`
	Category    string      `json:"category,omitempty"`
}

type businessCostDraft struct {
	Amount, Rate, Credits                decimal.Decimal
	Currency, Day, Description, Category string
}

type businessCostRecord struct {
	ID          int64      `json:"id"`
	Type        string     `json:"type"`
	Category    string     `json:"category"`
	Email       *string    `json:"email"`
	ProxyID     *int64     `json:"proxy_id"`
	Name        string     `json:"name"`
	Amount      float64    `json:"amount"`
	Currency    string     `json:"currency"`
	Rate        float64    `json:"exchange_rate"`
	Credits     float64    `json:"credit_amount"`
	Day         string     `json:"occurred_at"`
	Description string     `json:"description"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	VoidedAt    *time.Time `json:"voided_at,omitempty"`
	VoidReason  string     `json:"void_reason,omitempty"`
}

const businessCostColumns = `id, cost_type, category, account_email, proxy_id, subject_name,
	source_amount, currency, exchange_rate, credit_amount, TO_CHAR(occurred_at, 'YYYY-MM-DD'),
	description, created_at, updated_at, voided_at, void_reason`

type businessCostScanner interface{ Scan(...any) error }

func scanBusinessCost(row businessCostScanner) (businessCostRecord, error) {
	var item businessCostRecord
	err := row.Scan(&item.ID, &item.Type, &item.Category, &item.Email, &item.ProxyID, &item.Name,
		&item.Amount, &item.Currency, &item.Rate, &item.Credits, &item.Day, &item.Description,
		&item.CreatedAt, &item.UpdatedAt, &item.VoidedAt, &item.VoidReason)
	return item, err
}

var businessMoneyPattern = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,6})?$`)
var businessPurchaseEmailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+$`)

func businessCostInvalid(message string) error {
	return infraerrors.BadRequest("BUSINESS_COST_INVALID", message)
}

func normalizeBusinessCost(input businessCostInput, expense bool) (businessCostDraft, error) {
	var draft businessCostDraft
	if !businessMoneyPattern.MatchString(input.Amount.String()) {
		return draft, businessCostInvalid("请输入非负金额，最多保留 6 位小数")
	}
	draft.Amount, _ = decimal.NewFromString(input.Amount.String())
	draft.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if draft.Currency != "CNY" && draft.Currency != "CREDIT" {
		return draft, businessCostInvalid("请选择人民币或站内额度")
	}
	draft.Day = strings.TrimSpace(input.OccurredAt)
	day, err := time.Parse(businessDateLayout, draft.Day)
	if err != nil || day.Year() < 1900 || day.Year() > 9998 {
		return draft, businessCostInvalid("请选择费用发生日期")
	}
	draft.Description = strings.TrimSpace(input.Description)
	if utf8.RuneCountInString(draft.Description) > 1000 || (expense && draft.Description == "") {
		return draft, businessCostInvalid("请填写支出说明，最多 1000 字")
	}
	draft.Category = input.Category
	if expense {
		switch draft.Category {
		case "server", "traffic", "tax", "other":
		default:
			return draft, businessCostInvalid("请选择支出类型")
		}
	}
	return draft, nil
}

func (h *BusinessReportHandler) currentExchangeRate(ctx context.Context) (decimal.Decimal, error) {
	cfg, err := h.paymentConfig.GetPaymentConfig(ctx)
	if err != nil {
		return decimal.Zero, err
	}
	rate := decimal.NewFromFloat(cfg.BalanceRechargeMultiplier).Round(6)
	if !rate.IsPositive() || rate.GreaterThanOrEqual(decimal.NewFromInt(100000000000000)) {
		return decimal.Zero, businessCostInvalid("请先在系统设置中配置有效的余额充值比例")
	}
	return rate, nil
}

func (h *BusinessReportHandler) rateBusinessCost(ctx context.Context, draft *businessCostDraft, oldCurrency string, oldRate decimal.Decimal) error {
	var err error
	switch {
	case draft.Currency == "CREDIT":
		draft.Rate = decimal.NewFromInt(1)
	case draft.Currency == oldCurrency:
		draft.Rate = oldRate
	default:
		draft.Rate, err = h.currentExchangeRate(ctx)
	}
	if err != nil {
		return err
	}
	draft.Credits = draft.Amount.Mul(draft.Rate).Round(6)
	if draft.Credits.GreaterThanOrEqual(decimal.NewFromInt(100000000000000)) {
		return businessCostInvalid("换算后的金额过大，请核对金额和比例")
	}
	return nil
}

func (h *BusinessReportHandler) ExchangeRate(c *gin.Context) {
	rate, err := h.currentExchangeRate(c.Request.Context())
	if err != nil {
		businessReportRespondError(c, err)
		return
	}
	response.Success(c, gin.H{"cny_to_credit": rate.InexactFloat64()})
}

func (h *BusinessReportHandler) ListCosts(c *gin.Context) {
	page, size := response.ParsePagination(c)
	filter := c.Query("type")
	switch filter {
	case "", "account_purchase", "proxy_purchase", "operating_expense":
	default:
		response.BadRequest(c, "费用类型不正确")
		return
	}
	search := strings.TrimSpace(c.Query("search"))
	if utf8.RuneCountInString(search) > 120 {
		response.BadRequest(c, "搜索内容不能超过 120 字")
		return
	}
	where := ` WHERE ($1 = '' OR cost_type = $1)
		AND ($2 = '' OR STRPOS(LOWER(COALESCE(account_email, '') || ' ' || subject_name || ' ' || description), LOWER($2)) > 0)
		AND ($3 OR voided_at IS NULL)`
	ctx := c.Request.Context()
	args := []any{filter, search, c.Query("include_voided") == "true"}
	var total int64
	if err := h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM business_cost_entries"+where, args...).Scan(&total); err != nil {
		businessReportError(c, err)
		return
	}
	rows, err := h.db.QueryContext(ctx, "SELECT "+businessCostColumns+" FROM business_cost_entries"+where+
		" ORDER BY occurred_at DESC, id DESC LIMIT $4 OFFSET $5", append(args, size, int64(page-1)*int64(size))...)
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer rows.Close()
	items := make([]businessCostRecord, 0, size)
	for rows.Next() {
		item, err := scanBusinessCost(rows)
		if err != nil {
			businessReportError(c, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		businessReportError(c, err)
		return
	}
	response.Paginated(c, items, total, page, size)
}

func (h *BusinessReportHandler) CreateOperatingExpense(c *gin.Context) {
	var input businessCostInput
	if c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "请核对支出信息")
		return
	}
	actor, _ := businessReportAdminID(c)
	executeAdminIdempotentJSON(c, "admin.business_report.expense", input, service.DefaultWriteIdempotencyTTL(), func(ctx context.Context) (any, error) {
		draft, err := normalizeBusinessCost(input, true)
		if err != nil {
			return nil, err
		}
		if err := h.rateBusinessCost(ctx, &draft, "", decimal.Zero); err != nil {
			return nil, err
		}
		return scanBusinessCost(h.db.QueryRowContext(ctx, `INSERT INTO business_cost_entries
			(cost_type, category, source_amount, currency, exchange_rate, credit_amount, occurred_at, description, created_by)
			VALUES ('operating_expense', $1, $2, $3, $4, $5, $6::date, $7, $8)
			RETURNING `+businessCostColumns, draft.Category, draft.Amount, draft.Currency, draft.Rate, draft.Credits,
			draft.Day, draft.Description, actor))
	})
}

func (h *BusinessReportHandler) UpdateCost(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var input businessCostInput
	if c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "请核对费用信息")
		return
	}
	ctx := c.Request.Context()
	actor, _ := businessReportAdminID(c)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer tx.Rollback()
	item, err := h.reviseBusinessCost(ctx, tx, id, actor, input)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		businessReportRespondError(c, err)
		return
	}
	response.Success(c, item)
}

func (h *BusinessReportHandler) reviseBusinessCost(ctx context.Context, tx *sql.Tx, id, actor int64, input businessCostInput) (businessCostRecord, error) {
	var before string
	var oldCurrency, oldCategory, costType string
	var oldRate decimal.Decimal
	err := tx.QueryRowContext(ctx, `SELECT to_jsonb(cost)::text, currency, exchange_rate, category, cost_type
		FROM business_cost_entries AS cost WHERE id=$1 AND voided_at IS NULL FOR UPDATE`, id).
		Scan(&before, &oldCurrency, &oldRate, &oldCategory, &costType)
	if errors.Is(err, sql.ErrNoRows) {
		return businessCostRecord{}, infraerrors.NotFound("BUSINESS_COST_NOT_FOUND", "这笔费用已不存在或已作废")
	}
	if err != nil {
		return businessCostRecord{}, err
	}
	if input.Category == "" {
		input.Category = oldCategory
	}
	draft, err := normalizeBusinessCost(input, costType == "operating_expense")
	if err != nil {
		return businessCostRecord{}, err
	}
	if costType != "operating_expense" {
		draft.Category = oldCategory
	}
	if err := h.rateBusinessCost(ctx, &draft, oldCurrency, oldRate); err != nil {
		return businessCostRecord{}, err
	}
	// 同币种改价沿用原比例；不变的保存不会创建新的历史版本。
	_, err = tx.ExecContext(ctx, `WITH changed AS (
		UPDATE business_cost_entries SET category=$2, source_amount=$3, currency=$4,
		exchange_rate=$5, credit_amount=$6, occurred_at=$7::date, description=$8, updated_at=NOW()
		WHERE id=$1 AND (category, source_amount, currency, exchange_rate, credit_amount, occurred_at, description)
			IS DISTINCT FROM ($2, $3::numeric, $4, $5::numeric, $6::numeric, $7::date, $8)
		RETURNING *
	) INSERT INTO business_cost_entry_revisions (cost_entry_id, before_value, after_value, changed_by)
	SELECT id, $9::jsonb, to_jsonb(changed), $10 FROM changed`,
		id, draft.Category, draft.Amount, draft.Currency, draft.Rate, draft.Credits, draft.Day, draft.Description, before, actor)
	if err != nil {
		return businessCostRecord{}, err
	}
	return scanBusinessCost(tx.QueryRowContext(ctx, "SELECT "+businessCostColumns+" FROM business_cost_entries WHERE id=$1", id))
}

func (h *BusinessReportHandler) VoidCost(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Reason) == "" || utf8.RuneCountInString(input.Reason) > 300 {
		response.BadRequest(c, "请填写作废原因，最多 300 字")
		return
	}
	actor, _ := businessReportAdminID(c)
	result, err := h.db.ExecContext(c.Request.Context(), `WITH previous AS (
		SELECT * FROM business_cost_entries WHERE id=$1 AND voided_at IS NULL AND cost_type='operating_expense' FOR UPDATE
	), changed AS (
		UPDATE business_cost_entries cost SET voided_at=NOW(), void_reason=$2, updated_at=NOW()
		FROM previous WHERE cost.id=previous.id RETURNING cost.*
	) INSERT INTO business_cost_entry_revisions (cost_entry_id, before_value, after_value, changed_by)
	SELECT changed.id, to_jsonb(previous), to_jsonb(changed), $3 FROM changed JOIN previous USING (id)`,
		id, strings.TrimSpace(input.Reason), actor)
	if err != nil {
		businessReportError(c, err)
		return
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		response.BadRequest(c, "只能作废尚未作废的其他支出")
		return
	}
	response.Success(c, gin.H{"voided": true})
}

func (h *BusinessReportHandler) GetProxyPurchase(c *gin.Context) {
	proxyID, ok := parseIDParam(c, "proxy_id")
	if !ok {
		return
	}
	item, err := scanBusinessCost(h.db.QueryRowContext(c.Request.Context(), "SELECT "+businessCostColumns+
		" FROM business_cost_entries WHERE cost_type='proxy_purchase' AND proxy_id=$1", proxyID))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		response.Success(c, gin.H{"exists": false})
	case err != nil:
		businessReportError(c, err)
	default:
		response.Success(c, gin.H{"exists": true, "cost": item})
	}
}

func (h *BusinessReportHandler) UpsertProxyPurchase(c *gin.Context) {
	proxyID, ok := parseIDParam(c, "proxy_id")
	if !ok {
		return
	}
	var input businessCostInput
	if c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "请核对 IP 采购费用")
		return
	}
	actor, _ := businessReportAdminID(c)
	item, err := h.saveProxyPurchase(c.Request.Context(), proxyID, actor, input)
	if err != nil {
		businessReportRespondError(c, err)
		return
	}
	response.Success(c, item)
}

func (h *BusinessReportHandler) saveProxyPurchase(ctx context.Context, proxyID, actor int64, input businessCostInput) (businessCostRecord, error) {
	draft, err := normalizeBusinessCost(input, false)
	if err != nil {
		return businessCostRecord{}, err
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return businessCostRecord{}, err
	}
	defer tx.Rollback()
	var name string
	err = tx.QueryRowContext(ctx, "SELECT name FROM proxies WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", proxyID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return businessCostRecord{}, infraerrors.NotFound("BUSINESS_PROXY_NOT_FOUND", "代理不存在，已入账的历史成本仍会保留")
	}
	if err != nil {
		return businessCostRecord{}, err
	}
	var id int64
	var item businessCostRecord
	err = tx.QueryRowContext(ctx, "SELECT id FROM business_cost_entries WHERE cost_type='proxy_purchase' AND proxy_id=$1", proxyID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if err := h.rateBusinessCost(ctx, &draft, "", decimal.Zero); err != nil {
			return businessCostRecord{}, err
		}
		item, err = scanBusinessCost(tx.QueryRowContext(ctx, `INSERT INTO business_cost_entries
			(cost_type, category, proxy_id, subject_name, source_amount, currency, exchange_rate, credit_amount,
			occurred_at, description, created_by)
			VALUES ('proxy_purchase', 'proxy', $1, $2, $3, $4, $5, $6, $7::date, $8, $9)
			RETURNING `+businessCostColumns, proxyID, name, draft.Amount, draft.Currency, draft.Rate,
			draft.Credits, draft.Day, draft.Description, actor))
	} else if err == nil {
		item, err = h.reviseBusinessCost(ctx, tx, id, actor, input)
	}
	if err != nil {
		return businessCostRecord{}, err
	}
	return item, tx.Commit()
}

type accountPurchaseResult struct {
	Created int `json:"created"`
	Skipped int `json:"skipped"`
	Missing int `json:"missing"`
}

func (h *BusinessReportHandler) CreateAccountPurchaseBatch(c *gin.Context) {
	var input struct {
		businessCostInput
		AccountIDs []int64     `json:"account_ids"`
		Emails     []string    `json:"emails"`
		Total      json.Number `json:"total_amount"`
	}
	if c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "请核对账号采购信息")
		return
	}
	input.Amount = input.Total
	actor, _ := businessReportAdminID(c)
	result, err := h.saveAccountPurchases(c.Request.Context(), actor, input.businessCostInput, input.AccountIDs, input.Emails)
	if err != nil {
		businessReportRespondError(c, err)
		return
	}
	response.Success(c, result)
}

func (h *BusinessReportHandler) saveAccountPurchases(ctx context.Context, actor int64, input businessCostInput, ids []int64, emails []string) (accountPurchaseResult, error) {
	var result accountPurchaseResult
	draft, err := normalizeBusinessCost(input, false)
	if err != nil {
		return result, err
	}
	if len(ids)+len(emails) == 0 || len(ids)+len(emails) > 10000 {
		return result, businessCostInvalid("请选择 1 到 10000 个 OAuth 账号")
	}
	ids = append([]int64{}, ids...)
	emailKeys := make([]string, 0, len(emails))
	for _, email := range emails {
		email = strings.TrimSpace(email)
		if len(email) > 320 || !businessPurchaseEmailPattern.MatchString(email) {
			return result, businessCostInvalid("账号邮箱格式不正确")
		}
		emailKeys = append(emailKeys, email)
	}
	if err := h.rateBusinessCost(ctx, &draft, "", decimal.Zero); err != nil {
		return result, err
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	// 先串行锁定已付成本集合，再计算实际分母。并发导入不会挤占另一批的尾差。
	if _, err := tx.ExecContext(ctx, "LOCK TABLE business_cost_entries IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return result, err
	}
	rows, err := tx.QueryContext(ctx, `WITH requested AS (
		SELECT DISTINCT LOWER(UNNEST($2::text[])) AS email
	), candidates AS (
		SELECT a.id, a.name, business_oauth_email(a.type, a.credentials, a.extra) AS email
		FROM accounts a WHERE a.type='oauth' AND a.parent_account_id IS NULL AND a.deleted_at IS NULL
	)
	SELECT candidate.email, MIN(candidate.name), cost.id IS NOT NULL, COUNT(*)
	FROM candidates candidate
	LEFT JOIN business_cost_entries cost ON cost.cost_type='account_purchase' AND cost.account_email=candidate.email
	WHERE candidate.id=ANY($1) OR candidate.email IN (SELECT email FROM requested)
	GROUP BY candidate.email, cost.id ORDER BY candidate.email`, pq.Array(ids), pq.Array(emailKeys))
	if err != nil {
		return result, err
	}
	type target struct{ email, name string }
	var eligible []target
	for rows.Next() {
		var item target
		var exists bool
		var count int
		if err := rows.Scan(&item.email, &item.name, &exists, &count); err != nil {
			rows.Close()
			return result, err
		}
		if item.email == "" {
			result.Missing += count
			continue
		}
		if exists {
			result.Skipped++
			continue
		}
		eligible = append(eligible, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, err
	}
	if len(eligible) == 0 && result.Skipped == 0 && result.Missing == 0 {
		return result, businessCostInvalid("没有匹配到可登记成本的 OAuth 邮箱")
	}
	if len(eligible) > 0 {
		count := len(eligible)
		q, r := draft.Amount.Shift(6).QuoRem(decimal.NewFromInt(int64(count)), 0)
		emails, names := make([]string, count), make([]string, count)
		amounts, credits := make([]string, count), make([]string, count)
		previous := decimal.Zero
		for i, item := range eligible {
			emailMicro := q
			if int64(i) < r.IntPart() {
				emailMicro = emailMicro.Add(decimal.NewFromInt(1))
			}
			emails[i], names[i], amounts[i] = item.email, item.name, emailMicro.Shift(-6).StringFixed(6)
			// 按累计换算额取差，逐行额度之和与本批总价折算额严格相同。
			cumulative := q.Mul(decimal.NewFromInt(int64(i + 1))).Add(decimal.NewFromInt(min(int64(i+1), r.IntPart()))).Shift(-6)
			total := cumulative.Mul(draft.Rate).Round(6)
			credits[i], previous = total.Sub(previous).StringFixed(6), total
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO business_cost_entries
			(cost_type, category, account_email, subject_name, source_amount, currency, exchange_rate,
			credit_amount, occurred_at, description, created_by)
			SELECT 'account_purchase', 'oauth', row.email, row.name, row.amount, $5, $6, row.credits, $7::date, $8, $9
			FROM UNNEST($1::text[], $2::text[], $3::numeric[], $4::numeric[]) AS row(email, name, amount, credits)`,
			pq.Array(emails), pq.Array(names), pq.Array(amounts), pq.Array(credits),
			draft.Currency, draft.Rate, draft.Day, draft.Description, actor); err != nil {
			return result, err
		}
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	result.Created = len(eligible)
	return result, nil
}

func (h *BusinessReportHandler) AccountCosts(c *gin.Context) {
	page, size := response.ParsePagination(c)
	search := strings.TrimSpace(c.Query("search"))
	filter := c.Query("state")
	if utf8.RuneCountInString(search) > 120 || (filter != "" && filter != "missing" && filter != "recorded") {
		response.BadRequest(c, "请核对筛选条件")
		return
	}
	base := `WITH live AS (
		SELECT email, COUNT(*)::int AS count, MIN(name) AS name,
			STRING_AGG(DISTINCT platform, ', ' ORDER BY platform) AS platforms,
			BOOL_OR(status='active') AS active
		FROM (
			SELECT name, platform, status, business_oauth_email(type, credentials, extra) AS email
			FROM accounts WHERE type='oauth' AND parent_account_id IS NULL AND deleted_at IS NULL
		) AS accounts WHERE email <> '' GROUP BY email
	), view AS (
		SELECT COALESCE(live.email, cost.account_email) AS email, COALESCE(live.count, 0) AS account_count,
			COALESCE(live.name, cost.subject_name) AS name, COALESCE(live.platforms, '') AS platforms,
			CASE WHEN live.email IS NULL THEN 'deleted' WHEN live.active THEN 'active' ELSE 'inactive' END AS status,
			cost.id AS cost_id, cost.source_amount, cost.currency, cost.exchange_rate, cost.credit_amount,
			TO_CHAR(cost.occurred_at, 'YYYY-MM-DD') AS occurred_at, cost.description
		FROM live FULL JOIN (SELECT * FROM business_cost_entries WHERE cost_type='account_purchase') cost
			ON cost.account_email=live.email
	)
	`
	where := ` WHERE ($1 = '' OR STRPOS(LOWER(email || ' ' || name || ' ' || platforms), LOWER($1)) > 0)
		AND ($2 = '' OR ($2 = 'missing' AND cost_id IS NULL) OR ($2 = 'recorded' AND cost_id IS NOT NULL))`
	ctx := c.Request.Context()
	var total, noEmail int64
	if err := h.db.QueryRowContext(ctx, base+" SELECT COUNT(*) FROM view"+where, search, filter).Scan(&total); err != nil {
		businessReportError(c, err)
		return
	}
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE type='oauth'
		AND deleted_at IS NULL AND parent_account_id IS NULL AND business_oauth_email(type, credentials, extra)=''`).Scan(&noEmail); err != nil {
		businessReportError(c, err)
		return
	}
	rows, err := h.db.QueryContext(ctx, base+` SELECT email, name, platforms, status, account_count, cost_id, source_amount,
		currency, exchange_rate, credit_amount, occurred_at, description FROM view`+where+
		" ORDER BY (cost_id IS NULL) DESC, email LIMIT $3 OFFSET $4", search, filter, size, int64(page-1)*int64(size))
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0, size)
	for rows.Next() {
		var email, name, platforms, status string
		var count int
		var id *int64
		var amount, rate, credits *float64
		var currency, date, description *string
		if err := rows.Scan(&email, &name, &platforms, &status, &count, &id, &amount, &currency, &rate, &credits, &date, &description); err != nil {
			businessReportError(c, err)
			return
		}
		items = append(items, gin.H{"email": email, "name": name, "platforms": platforms, "status": status,
			"account_count": count, "cost_id": id, "amount": amount, "currency": currency, "exchange_rate": rate,
			"credit_amount": credits, "occurred_at": date, "description": description})
	}
	if err := rows.Err(); err != nil {
		businessReportError(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "total": total, "page": page, "page_size": size, "no_email": noEmail})
}

func (h *BusinessReportHandler) CostHistory(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), `SELECT before_value, after_value, changed_by, changed_at
		FROM business_cost_entry_revisions WHERE cost_entry_id=$1 ORDER BY id DESC LIMIT 100`, id)
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var before, after json.RawMessage
		var actor int64
		var at time.Time
		if err := rows.Scan(&before, &after, &actor, &at); err != nil {
			businessReportError(c, err)
			return
		}
		items = append(items, gin.H{"before": before, "after": after, "changed_by": actor, "changed_at": at})
	}
	if err := rows.Err(); err != nil {
		businessReportError(c, fmt.Errorf("read cost revisions: %w", err))
		return
	}
	response.Success(c, items)
}
