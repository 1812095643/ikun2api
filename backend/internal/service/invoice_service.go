package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

type InvoiceService struct {
	db           *dbent.Client
	settings     *SettingService
	email        invoiceMailer
	users        UserRepository
	billingCache *BillingCacheService
	authCache    APIKeyAuthCacheInvalidator
}

func NewInvoiceService(db *dbent.Client, settings *SettingService, email *EmailService, billingCache *BillingCacheService, authCache APIKeyAuthCacheInvalidator, users UserRepository) *InvoiceService {
	return &InvoiceService{db: db, settings: settings, email: email, billingCache: billingCache, authCache: authCache, users: users}
}

func (s *InvoiceService) Template(ctx context.Context) (InvoiceTemplate, error) {
	values, err := s.settings.settingRepo.GetMultiple(ctx, []string{SettingInvoiceEnabled, settingInvoiceTemplate})
	var tpl InvoiceTemplate
	if err != nil {
		return tpl, err
	}
	if raw := values[settingInvoiceTemplate]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &tpl); err != nil {
			return tpl, err
		}
	}
	if tpl.Policy == nil {
		tpl.Policy = defaultInvoicePolicy()
	}
	if tpl.DefaultTaxRate == "" {
		tpl.DefaultTaxRate = defaultInvoiceTaxRate
	}
	tpl.Enabled = values[SettingInvoiceEnabled] == "true"
	return tpl, nil
}

func (s *InvoiceService) balanceRechargeMultiplier(ctx context.Context) (decimal.Decimal, error) {
	values, err := s.settings.settingRepo.GetMultiple(ctx, []string{SettingBalanceRechargeMult})
	if err != nil {
		return decimal.Zero, err
	}
	multiplier := normalizeBalanceRechargeMultiplier(pcParseFloat(values[SettingBalanceRechargeMult], defaultBalanceRechargeMultiplier))
	rate := decimal.NewFromFloat(multiplier).Round(6)
	if !rate.IsPositive() {
		return decimal.NewFromFloat(defaultBalanceRechargeMultiplier), nil
	}
	return rate, nil
}

func (s *InvoiceService) SaveTemplate(ctx context.Context, tpl InvoiceTemplate) error {
	if !checkInvoiceText(&tpl.SellerName, 160, tpl.Enabled) ||
		!checkInvoiceText(&tpl.SellerTaxID, 48, false) ||
		!checkInvoiceText(&tpl.ItemName, 160, tpl.Enabled) ||
		!checkInvoiceText(&tpl.Notes, 1000, false) {
		return infraerrors.BadRequest("INVOICE_TEMPLATE", "请填写开票单位及默认开票项目，并检查字段长度")
	}
	if tpl.FinanceEmail = strings.TrimSpace(tpl.FinanceEmail); tpl.FinanceEmail != "" {
		address, err := normalizeInvoiceEmail(tpl.FinanceEmail)
		if err != nil {
			return infraerrors.BadRequest("INVOICE_FINANCE_EMAIL", "请填写一个有效的财务通知邮箱")
		}
		tpl.FinanceEmail = address
	}
	tpl.DefaultTaxRate = strings.TrimSpace(tpl.DefaultTaxRate)
	if tpl.Policy == nil || tpl.DefaultTaxRate == "" {
		current, err := s.Template(ctx)
		if err != nil {
			return err
		}
		if tpl.Policy == nil {
			tpl.Policy = current.Policy
		}
		if tpl.DefaultTaxRate == "" {
			tpl.DefaultTaxRate = current.DefaultTaxRate
		}
	}
	taxRate, err := parseInvoiceTaxRate(tpl.DefaultTaxRate)
	if err != nil {
		return err
	}
	tpl.DefaultTaxRate = taxRate.String()
	if tpl.Policy.BalancePayEnabled {
		rate, err := parseInvoiceBalanceRate(tpl.Policy.BalanceCNYPerUSD)
		if err != nil {
			return err
		}
		tpl.Policy.BalanceCNYPerUSD = rate.String()
	}
	if err := tpl.Policy.validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(tpl)
	if err != nil {
		return err
	}
	if err := s.settings.settingRepo.SetMultiple(ctx, map[string]string{
		SettingInvoiceEnabled: strconv.FormatBool(tpl.Enabled), settingInvoiceTemplate: string(raw),
	}); err != nil {
		return err
	}
	if s.settings.onUpdate != nil {
		s.settings.onUpdate()
	}
	return nil
}

func (s *InvoiceService) Headers(ctx context.Context, userID int64) ([]InvoiceSavedHeader, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,details,is_default FROM invoice_headers WHERE user_id=$1 ORDER BY is_default DESC,id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []InvoiceSavedHeader{}
	for rows.Next() {
		var item InvoiceSavedHeader
		var raw []byte
		if err := rows.Scan(&item.ID, &raw, &item.Default); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item.InvoiceHeader); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *InvoiceService) SaveHeader(ctx context.Context, userID, id int64, header InvoiceSavedHeader) error {
	if err := header.InvoiceHeader.normalize(); err != nil {
		return err
	}
	raw, err := json.Marshal(header.InvoiceHeader)
	if err != nil {
		return err
	}
	return invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		// 同一用户的抬头写入串行，双击保存也不会产生两个默认项。
		var owner int64
		if err := invoiceRow(ctx, q, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, []any{userID}, &owner); err != nil {
			return err
		}
		var count int
		if err := invoiceRow(ctx, q, `SELECT COUNT(*) FROM invoice_headers WHERE user_id=$1`, []any{owner}, &count); err != nil {
			return err
		}
		if id == 0 && count >= 50 {
			return infraerrors.BadRequest("INVOICE_HEADER_LIMIT", "最多保存 50 套抬头，请先删除不再使用的抬头")
		}
		header.Default = header.Default || count == 0
		if header.Default {
			if _, err := q.ExecContext(ctx, `UPDATE invoice_headers SET is_default=FALSE WHERE user_id=$1 AND is_default AND id<>$2`, userID, id); err != nil {
				return err
			}
		}
		if id == 0 {
			_, err := q.ExecContext(ctx, `INSERT INTO invoice_headers(user_id,details,is_default) VALUES($1,$2::jsonb,$3)`, userID, string(raw), header.Default)
			return err
		}
		var updated int64
		err := invoiceRow(ctx, q, `UPDATE invoice_headers SET details=$3::jsonb,is_default=$4,updated_at=NOW() WHERE id=$1 AND user_id=$2 RETURNING id`,
			[]any{id, userID, string(raw), header.Default}, &updated)
		if errors.Is(err, sql.ErrNoRows) {
			return errInvoiceNotFound
		}
		return err
	})
}

func (s *InvoiceService) DeleteHeader(ctx context.Context, userID, id int64) error {
	var deleted int64
	err := invoiceRow(ctx, s.db, `DELETE FROM invoice_headers WHERE id=$1 AND user_id=$2 RETURNING id`, []any{id, userID}, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return errInvoiceNotFound
	}
	return err
}

func (s *InvoiceService) Create(ctx context.Context, userID int64, input InvoiceApplication) (*InvoiceRequest, error) {
	tpl, err := s.Template(ctx)
	if err != nil {
		return nil, err
	}
	if !tpl.Enabled {
		return nil, infraerrors.Forbidden("INVOICE_DISABLED", "本站暂未开放发票申请")
	}
	h := input.Header
	if input.HeaderID > 0 {
		var raw []byte
		if err := invoiceRow(ctx, s.db, `SELECT details FROM invoice_headers WHERE id=$1 AND user_id=$2`, []any{input.HeaderID, userID}, &raw); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, errInvoiceNotFound
			}
			return nil, err
		}
		if err := json.Unmarshal(raw, &h); err != nil {
			return nil, err
		}
		if input.Header.Email != "" {
			h.Email = input.Header.Email
		}
	}
	if err := h.normalize(); err != nil {
		return nil, err
	}
	currency, err := payment.NormalizePaymentCurrency(input.Currency)
	if err != nil || currency != payment.DefaultPaymentCurrency {
		return nil, infraerrors.BadRequest("INVOICE_CURRENCY", "请以人民币金额申请发票")
	}
	amount, err := parseInvoiceMoney(input.Amount, currency, false)
	if err != nil {
		return nil, err
	}
	multiplier, err := s.balanceRechargeMultiplier(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := invoiceSelection(input.OrderID, input.OrderIDs, input.RedeemIDs)
	if err != nil {
		return nil, err
	}
	var orderID *int64
	if len(ids) == 1 && ids[0] > 0 {
		orderID = &ids[0]
	}
	raw, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	var id int64
	err = invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		if err := lockInvoiceOwner(ctx, q, userID); err != nil {
			return err
		}
		if err := checkInvoiceDaily(ctx, q, userID, tpl.Policy.DailyLimit); err != nil {
			return err
		}
		parts, err := reserveInvoiceAmount(ctx, q, userID, 0, currency, amount, ids, *tpl.Policy, multiplier)
		if err != nil {
			return err
		}
		if err := invoiceRow(ctx, q, `INSERT INTO invoice_requests (user_id,source_order_id,header,requested_minor,currency)
VALUES ($1,$2,$3::jsonb,$4,$5) RETURNING id`, []any{userID, orderID, string(raw), amount, currency}, &id); err != nil {
			return err
		}
		if err := writeInvoiceParts(ctx, q, id, parts); err != nil {
			return err
		}
		return invoiceStatusEvent(ctx, q, id, userID, "submitted", "", invoicePending)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

func validInvoiceStatus(value string) bool {
	switch value {
	case "", invoicePending, invoicePreview, invoiceRevision, invoiceRejected, invoicePayment, invoiceIssue, invoiceDelivery, invoiceDeliveryFailed, invoiceCompleted:
		return true
	default:
		return false
	}
}

func (s *InvoiceService) List(ctx context.Context, userID int64, status string, sourceOrder, feeOrder int64, offset, limit int, filters ...InvoiceListFilter) ([]*InvoiceRequest, int, error) {
	if !validInvoiceStatus(status) {
		return nil, 0, infraerrors.BadRequest("INVOICE_STATUS", "请选择一个有效的状态")
	}
	clauses := []string{"removed_at IS NULL"}
	var args []any
	if userID > 0 {
		args = append(args, userID)
		clauses = append(clauses, "user_id=$"+strconv.Itoa(len(args)))
	}
	if status != "" {
		args = append(args, status)
		clauses = append(clauses, "status=$"+strconv.Itoa(len(args)))
	}
	if sourceOrder > 0 {
		args = append(args, sourceOrder)
		n := strconv.Itoa(len(args))
		clauses = append(clauses, "(source_order_id=$"+n+" OR EXISTS (SELECT 1 FROM invoice_order_allocations a WHERE a.invoice_id=invoice_requests.id AND a.order_id=$"+n+"))")
	}
	if feeOrder > 0 {
		args = append(args, feeOrder)
		clauses = append(clauses, "id=(SELECT invoice_id FROM invoice_payment_links WHERE order_id=$"+strconv.Itoa(len(args))+")")
	}
	if userID == 0 && len(filters) > 0 {
		if err := filters[0].apply(&clauses, &args); err != nil {
			return nil, 0, err
		}
	}
	filter := ""
	if len(clauses) > 0 {
		filter = " WHERE " + strings.Join(clauses, " AND ")
	}
	var total int
	if err := invoiceRow(ctx, s.db, `SELECT COUNT(*) FROM invoice_requests`+filter, args, &total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT `+invoiceReadColumns(userID == 0)+` FROM invoice_requests`+filter+
		` ORDER BY id DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	items := []*InvoiceRequest{}
	for rows.Next() {
		item, err := invoiceScan(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func loadInvoice(ctx context.Context, q *dbent.Client, userID, id int64, lock bool) (*InvoiceRequest, error) {
	query := `SELECT ` + invoiceReadColumns(userID == 0 && !lock) + ` FROM invoice_requests WHERE id=$1 AND removed_at IS NULL`
	args := []any{id}
	if userID > 0 {
		query += ` AND user_id=$2`
		args = append(args, userID)
	}
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, errInvoiceNotFound
	}
	return invoiceScan(rows)
}

func (s *InvoiceService) Get(ctx context.Context, userID, id int64) (*InvoiceRequest, error) {
	inv, err := loadInvoice(ctx, s.db, userID, id, false)
	if err != nil {
		return nil, err
	}
	if userID > 0 && inv.Status == invoicePayment && inv.PaymentOrderID == nil {
		tpl, policyErr := s.Template(ctx)
		if policyErr == nil && tpl.Policy.BalancePayEnabled {
			if debit, _, quoteErr := invoiceBalanceQuote(inv, *tpl.Policy); quoteErr == nil {
				inv.BalancePaymentUSD = debit.String()
			}
		}
	}
	if userID == 0 && inv.Applicant != nil {
		inv.Applicant.PaidRecharges, err = s.paidRecharges(ctx, inv.UserID)
		if err != nil {
			return nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT kind,note,created_at FROM invoice_events WHERE invoice_id=$1 ORDER BY id DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var event InvoiceEvent
		if err := rows.Scan(&event.Kind, &event.Note, &event.CreatedAt); err != nil {
			return nil, err
		}
		inv.Events = append(inv.Events, event)
	}
	return inv, rows.Err()
}
