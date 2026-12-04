package service

import (
	"context"
	"fmt"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"slices"
	"strconv"
	"time"
)

func defaultInvoicePolicy() *InvoicePolicy { return &InvoicePolicy{Minimum: "500", DailyLimit: 1} }
func (p InvoicePolicy) validate() error {
	if !invoiceDecimalPattern.MatchString(p.Minimum) || p.DailyLimit < 1 || p.DailyLimit > 10000 {
		return infraerrors.BadRequest("INVOICE_RULES", "请填写非负起开金额和 1 至 10000 的每日张数")
	}
	return nil
}
func lockInvoiceOwner(ctx context.Context, q *dbent.Client, userID int64) error {
	var id int64
	return invoiceRow(ctx, q, `SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE`, []any{userID}, &id)
}
func checkInvoiceDaily(ctx context.Context, q *dbent.Client, userID int64, limit int) error {
	start := timezone.StartOfDay(time.Now())
	var count int
	if err := invoiceRow(ctx, q, `SELECT COUNT(*) FROM invoice_requests WHERE user_id=$1 AND status<>'rejected' AND created_at >= $2 AND created_at < $3`, []any{userID, start, start.AddDate(0, 0, 1)}, &count); err != nil {
		return err
	}
	if count >= limit {
		return infraerrors.Conflict("INVOICE_DAILY_LIMIT", fmt.Sprintf("今天已达到每人 %d 张的开票上限，请明天再申请", limit))
	}
	return nil
}
func invoiceSelection(single int64, ids []int64) ([]int64, error) {
	if single != 0 {
		ids = append(slices.Clone(ids), single)
	}
	if len(ids) > 250 {
		return nil, infraerrors.BadRequest("INVOICE_ORDER_LIMIT", "一次最多勾选 250 笔订单")
	}
	result := slices.Clone(ids)
	slices.Sort(result)
	for i, id := range result {
		if id <= 0 || i > 0 && result[i-1] == id {
			return nil, infraerrors.BadRequest("INVOICE_ORDER", "请检查所选订单编号，避免重复勾选")
		}
	}
	return result, nil
}

type InvoiceOrderOption struct {
	ID        int64     `json:"id"`
	Available string    `json:"available"`
	CreatedAt time.Time `json:"created_at"`
}
type InvoiceOrderPage struct {
	Orders     []InvoiceOrderOption `json:"orders"`
	Currencies []string             `json:"currencies"`
	Policy     *InvoicePolicy       `json:"policy"`
	More       bool                 `json:"more"`
}

// 旧版允许无订单、超额申请。未匹配的历史金额仍按用户和币种抵扣后续可开余额。
const invoiceBalanceQuery = `WITH balances AS (
 SELECT c.id,c.created_at,c.credit,GREATEST(0,c.credit-COALESCE((SELECT SUM(a.amount) FROM invoice_order_allocations a JOIN invoice_requests r ON r.id=a.invoice_id
 WHERE a.order_id=c.id AND r.status<>'rejected' AND r.id<>$2),0)) AS free
 FROM invoice_order_credit c WHERE c.user_id=$1 AND c.currency=$3
), history AS (
 SELECT COALESCE(SUM(requested_minor),0) / $4::numeric AS billed FROM invoice_requests WHERE user_id=$1 AND currency=$3 AND id<>$2 AND status<>'rejected'
), adjusted AS (
 SELECT id,created_at,LEAST(free,GREATEST(0,SUM(free) OVER(ORDER BY id) - GREATEST(0,(SELECT billed FROM history)-SUM(credit-free) OVER()))) AS available FROM balances
) SELECT id,created_at,available FROM adjusted WHERE available>0`

func invoiceOrderBalances(ctx context.Context, q *dbent.Client, userID, exclude int64, currency string, ids []int64, before int64, limit int) ([]InvoiceOrderOption, error) {
	query := invoiceBalanceQuery
	args := []any{userID, exclude, currency, decimal.New(1, int32(payment.CurrencyMinorUnit(currency))).String()}
	if len(ids) > 0 {
		args = append(args, pq.Array(ids))
		query += " AND id=ANY($" + strconv.Itoa(len(args)) + "::bigint[])"
	}
	if before > 0 {
		args = append(args, before)
		query += " AND id<$" + strconv.Itoa(len(args))
	}
	if limit > 0 {
		args = append(args, limit)
		query += " ORDER BY id DESC LIMIT $" + strconv.Itoa(len(args))
	} else {
		query += " ORDER BY id"
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []InvoiceOrderOption{}
	for rows.Next() {
		var o InvoiceOrderOption
		var value decimal.Decimal
		if err := rows.Scan(&o.ID, &o.CreatedAt, &value); err != nil {
			return nil, err
		}
		o.Available = value.StringFixed(int32(payment.CurrencyMaxFractionDigits(currency)))
		items = append(items, o)
	}
	return items, rows.Err()
}
func (s *InvoiceService) EligibleOrders(ctx context.Context, userID int64, currency string, before, only int64) (*InvoiceOrderPage, error) {
	currency, err := payment.NormalizePaymentCurrency(currency)
	if err != nil {
		return nil, errInvoiceAmount
	}
	tpl, err := s.Template(ctx)
	if err != nil {
		return nil, err
	}
	result := &InvoiceOrderPage{Policy: tpl.Policy, Currencies: []string{}}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT currency FROM invoice_order_credit WHERE user_id=$1 ORDER BY currency`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		result.Currencies = append(result.Currencies, c)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var ids []int64
	if only > 0 {
		ids = []int64{only}
	}
	result.Orders, err = invoiceOrderBalances(ctx, s.db, userID, 0, currency, ids, before, 31)
	if err != nil {
		return nil, err
	}
	if len(result.Orders) > 30 {
		result.More = true
		result.Orders = result.Orders[:30]
	}
	return result, nil
}

type invoicePart struct {
	id     int64
	amount string
}

func reserveInvoiceAmount(ctx context.Context, q *dbent.Client, userID, exclude int64, currency string, amount int64, ids []int64, policy InvoicePolicy) ([]invoicePart, error) {
	minimum, err := decimal.NewFromString(policy.Minimum)
	if err != nil {
		return nil, err
	}
	if decimal.New(amount, -int32(payment.CurrencyMinorUnit(currency))).LessThan(minimum) {
		return nil, infraerrors.BadRequest("INVOICE_MINIMUM", fmt.Sprintf("单张发票金额至少为 %s %s，可合并多笔订单", currency, minimum.String()))
	}
	options, err := invoiceOrderBalances(ctx, q, userID, exclude, currency, ids, 0, 0)
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 && len(options) != len(ids) {
		return nil, infraerrors.Conflict("INVOICE_ORDER_UNAVAILABLE", "所选订单中有不可开票或币种不同的订单，请刷新后重新选择")
	}
	var parts []invoicePart
	left := amount
	for _, o := range options {
		available, err := parseInvoiceMoney(o.Available, currency, false)
		if err != nil {
			return nil, err
		}
		use := min(available, left)
		parts = append(parts, invoicePart{o.ID, invoiceMoneyText(use, currency)})
		left -= use
		if left == 0 {
			break
		}
	}
	if left > 0 {
		return nil, infraerrors.Conflict("INVOICE_AMOUNT_EXCEEDED", "申请金额超过可开余额，请减少金额或补选同币种订单")
	}
	return parts, nil
}
func writeInvoiceParts(ctx context.Context, q *dbent.Client, id int64, parts []invoicePart) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM invoice_order_allocations WHERE invoice_id=$1`, id); err != nil {
		return err
	}
	orderIDs := make([]int64, len(parts))
	amounts := make([]string, len(parts))
	for i, p := range parts {
		orderIDs[i], amounts[i] = p.id, p.amount
	}
	_, err := q.ExecContext(ctx, `INSERT INTO invoice_order_allocations(invoice_id,order_id,amount) SELECT $1,u.id,u.amount FROM unnest($2::bigint[],$3::numeric[]) AS u(id,amount)`, id, pq.Array(orderIDs), pq.Array(amounts))
	return err
}

// 订单退款与开票共用同一用户行锁，先提交的一方决定可用金额；不在调用支付网关时持锁。
func (s *PaymentService) changeRefundWithInvoiceCheck(ctx context.Context, o *dbent.PaymentOrder, refund float64, change func(*dbent.Client) (int, error)) (int, error) {
	if s.entClient.Driver().Dialect() != "postgres" {
		return change(s.entClient)
	}
	var changed int
	err := invoiceTx(ctx, s.entClient, func(q *dbent.Client) error {
		if err := lockInvoiceOwner(ctx, q, o.UserID); err != nil {
			return err
		}
		var reserved decimal.Decimal
		if err := invoiceRow(ctx, q, `SELECT COALESCE(SUM(a.amount),0) FROM invoice_order_allocations a JOIN invoice_requests r ON r.id=a.invoice_id WHERE a.order_id=$1 AND r.status<>'rejected'`, []any{o.ID}, &reserved); err != nil {
			return err
		}
		if reserved.IsPositive() && decimal.NewFromFloat(o.PayAmount).Sub(decimal.NewFromFloat(refund)).LessThan(reserved) {
			return infraerrors.Conflict("INVOICE_REFUND_RESERVED", "退款金额与已申请发票的金额重叠，请先联系财务处理发票")
		}
		var err error
		changed, err = change(q)
		return err
	})
	return changed, err
}
