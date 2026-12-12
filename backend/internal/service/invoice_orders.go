package service

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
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
func invoiceSelection(single int64, ids, redeemIDs []int64) ([]int64, error) {
	if single != 0 {
		ids = append(slices.Clone(ids), single)
	}
	if len(ids)+len(redeemIDs) > 250 {
		return nil, infraerrors.BadRequest("INVOICE_ORDER_LIMIT", "一次最多勾选 250 笔订单")
	}
	result := make([]int64, 0, len(ids)+len(redeemIDs))
	for _, id := range ids {
		if id <= 0 {
			return nil, infraerrors.BadRequest("INVOICE_ORDER", "请检查所选订单编号")
		}
		result = append(result, id)
	}
	for _, id := range redeemIDs {
		if id <= 0 {
			return nil, infraerrors.BadRequest("INVOICE_ORDER", "请检查所选入账流水编号")
		}
		// 用不同的内部键区分支付订单与入账流水，两个表的原始编号可能相同。
		result = append(result, -id)
	}
	slices.Sort(result)
	for i, id := range result {
		if i > 0 && result[i-1] == id {
			return nil, infraerrors.BadRequest("INVOICE_ORDER", "请检查所选订单编号，避免重复勾选")
		}
	}
	return result, nil
}

type InvoiceOrderOption struct {
	ID        int64     `json:"id"`
	Available string    `json:"available"`
	Currency  string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}
type InvoiceOrderPage struct {
	Orders     []InvoiceOrderOption `json:"orders"`
	Currencies []string             `json:"currencies"`
	Policy     *InvoicePolicy       `json:"policy"`
	More       bool                 `json:"more"`
}

// 每笔占用以入账原币保存，避免更改充值倍率后释放已开额度。
// 旧申请未分配到来源的金额仍要抵扣，按申请单的金额计算，避免汇率变动造成重复抵扣。
const invoiceBalanceQuery = `WITH credits AS (
 SELECT id,created_at,currency,credit FROM invoice_order_credit WHERE user_id=$1
 UNION ALL
 SELECT -redeem_id,created_at,'USD',CASE WHEN $3='CNY' THEN amount ELSE trunc(amount,2) END
 FROM invoice_recharge_credits WHERE user_id=$1
), active_requests AS (
 SELECT id,currency,requested_minor FROM invoice_requests
 WHERE user_id=$1 AND id<>$2 AND status<>'rejected'
), allocations AS (
 SELECT a.funding_id,a.invoice_id,a.amount,COALESCE(a.invoice_amount,a.amount) AS invoice_amount
 FROM invoice_order_allocations a JOIN active_requests r ON r.id=a.invoice_id
), reserved AS (
 SELECT funding_id,SUM(amount) AS amount FROM allocations GROUP BY funding_id
), billed AS (
 SELECT invoice_id,SUM(invoice_amount) AS amount FROM allocations GROUP BY invoice_id
), balances AS (
 SELECT c.id,c.created_at,c.currency,GREATEST(0,c.credit-COALESCE(reserved.amount,0)) AS free_native
 FROM credits c LEFT JOIN reserved ON reserved.funding_id=c.id
 WHERE c.currency=$3 OR ($3='CNY' AND c.currency='USD')
), converted AS (
 SELECT id,created_at,currency,
        CASE WHEN $3='CNY' AND currency='CNY' THEN free_native*$4::numeric ELSE free_native END AS free
 FROM balances
), history AS (
 SELECT COALESCE(SUM(CASE WHEN r.currency='USD' AND $3='CNY'
   THEN GREATEST(0,r.requested_minor/100::numeric-COALESCE(b.amount,0))
   ELSE GREATEST(0,r.requested_minor/$5::numeric-COALESCE(b.amount,0)) *
        CASE WHEN $3='CNY' THEN $4::numeric ELSE 1 END END),0) AS unmatched
 FROM active_requests r LEFT JOIN billed b ON b.invoice_id=r.id
 WHERE r.currency=$3 OR ($3='CNY' AND r.currency='USD')
), adjusted AS (
 SELECT id,created_at,currency,
        div(LEAST(free,GREATEST(0,SUM(free) OVER(ORDER BY (id<0),abs(id)) -
          (SELECT unmatched FROM history)))*$6::numeric,
          CASE WHEN $3='CNY' THEN $4::numeric ELSE 1 END)/$6::numeric AS available
 FROM converted
) SELECT id,created_at,currency,available FROM adjusted WHERE available>0`

func invoiceOrderBalances(ctx context.Context, q *dbent.Client, userID, exclude int64, currency string, ids []int64, before int64, limit int, paymentOnly bool, multiplier decimal.Decimal) ([]InvoiceOrderOption, error) {
	query := invoiceBalanceQuery
	digits := int32(payment.CurrencyMaxFractionDigits(currency))
	args := []any{userID, exclude, currency, multiplier.String(),
		decimal.New(1, int32(payment.CurrencyMinorUnit(currency))).String(), decimal.New(1, digits).String()}
	if paymentOnly {
		query += " AND id>0"
	}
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
		query += " ORDER BY (id<0),abs(id)"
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
		if err := rows.Scan(&o.ID, &o.CreatedAt, &o.Currency, &value); err != nil {
			return nil, err
		}
		o.Available = value.StringFixed(digits)
		items = append(items, o)
	}
	return items, rows.Err()
}
func (s *InvoiceService) EligibleOrders(ctx context.Context, userID int64, _ string, before, only int64) (*InvoiceOrderPage, error) {
	tpl, err := s.Template(ctx)
	if err != nil {
		return nil, err
	}
	multiplier, err := s.balanceRechargeMultiplier(ctx)
	if err != nil {
		return nil, err
	}
	result := &InvoiceOrderPage{Policy: tpl.Policy, Currencies: []string{payment.DefaultPaymentCurrency}}
	var ids []int64
	if only > 0 {
		ids = []int64{only}
	}
	result.Orders, err = invoiceOrderBalances(ctx, s.db, userID, 0, payment.DefaultPaymentCurrency, ids, before, 31, true, multiplier)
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
	id            int64
	amount        string
	invoiceAmount string
}

func reserveInvoiceAmount(ctx context.Context, q *dbent.Client, userID, exclude int64, currency string, amount int64, ids []int64, policy InvoicePolicy, multiplier decimal.Decimal) ([]invoicePart, error) {
	minimum, err := decimal.NewFromString(policy.Minimum)
	if err != nil {
		return nil, err
	}
	left := decimal.New(amount, -int32(payment.CurrencyMinorUnit(currency)))
	if left.LessThan(minimum) {
		return nil, infraerrors.BadRequest("INVOICE_MINIMUM", fmt.Sprintf("单张发票金额至少为 %s %s，可合并多笔订单", currency, minimum.String()))
	}
	options, err := invoiceOrderBalances(ctx, q, userID, exclude, currency, ids, 0, 0, false, multiplier)
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 && len(options) != len(ids) {
		return nil, infraerrors.Conflict("INVOICE_ORDER_UNAVAILABLE", "所选账单中有不可开票记录，请刷新后重新选择")
	}
	var parts []invoicePart
	for _, o := range options {
		available, err := decimal.NewFromString(o.Available)
		if err != nil {
			return nil, err
		}
		use := decimal.Min(available, left)
		nativeAmount := use
		if currency == payment.DefaultPaymentCurrency && o.Currency == "USD" {
			nativeAmount = use.Mul(multiplier)
		}
		parts = append(parts, invoicePart{id: o.ID, amount: nativeAmount.String(), invoiceAmount: use.String()})
		left = left.Sub(use)
		if left.IsZero() {
			break
		}
	}
	if left.IsPositive() {
		return nil, infraerrors.Conflict("INVOICE_AMOUNT_EXCEEDED", "申请金额超过可开余额，请减少金额或补选账单")
	}
	return parts, nil
}
func writeInvoiceParts(ctx context.Context, q *dbent.Client, id int64, parts []invoicePart) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM invoice_order_allocations WHERE invoice_id=$1`, id); err != nil {
		return err
	}
	fundingIDs := make([]int64, len(parts))
	amounts := make([]string, len(parts))
	invoiceAmounts := make([]string, len(parts))
	for i, p := range parts {
		fundingIDs[i], amounts[i], invoiceAmounts[i] = p.id, p.amount, p.invoiceAmount
	}
	_, err := q.ExecContext(ctx, `INSERT INTO invoice_order_allocations(invoice_id,order_id,redeem_id,amount,invoice_amount)
SELECT $1,CASE WHEN u.id>0 THEN u.id END,CASE WHEN u.id<0 THEN -u.id END,u.amount,u.invoice_amount
FROM unnest($2::bigint[],$3::numeric[],$4::numeric[]) AS u(id,amount,invoice_amount)`, id, pq.Array(fundingIDs), pq.Array(amounts), pq.Array(invoiceAmounts))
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
