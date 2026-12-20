package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"time"

	"github.com/MACOS-DO/sub4api/ent"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

var invoiceBalanceDecimal = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,8})?$`)

type InvoiceBalancePaymentInput struct {
	Version int    `json:"version"`
	USD     string `json:"usd"`
}

func parseInvoiceBalanceRate(value string) (decimal.Decimal, error) {
	rate, err := decimal.NewFromString(value)
	if !invoiceBalanceDecimal.MatchString(value) || err != nil || rate.LessThan(decimal.New(1, -3)) ||
		rate.GreaterThan(decimal.NewFromInt(10_000)) || !rate.Equal(rate.Round(6)) {
		return decimal.Zero, infraerrors.BadRequest("INVOICE_BALANCE_RATE", "请填写有效的人民币兑美元余额汇率（最多六位小数）")
	}
	return rate, nil
}

func invoiceBalanceQuote(inv *InvoiceRequest, policy InvoicePolicy) (debit, rate decimal.Decimal, err error) {
	rate, err = parseInvoiceBalanceRate(policy.BalanceCNYPerUSD)
	if err != nil {
		return
	}
	var fee int64
	fee, err = invoiceFee(inv)
	if err == nil {
		// 余额字段保留八位小数；用整数商先舍去余数，再向上补足最小单位。
		whole, remainder := decimal.New(fee, 6).QuoRem(rate, 0)
		if !remainder.IsZero() {
			whole = whole.Add(decimal.NewFromInt(1))
		}
		debit = whole.Shift(-8)
	}
	return
}

func (s *InvoiceService) PayBalance(ctx context.Context, userID, id int64, input InvoiceBalancePaymentInput) (*InvoiceRequest, error) {
	if userID <= 0 {
		return nil, errInvoiceNotFound
	}
	quoted, err := decimal.NewFromString(input.USD)
	if !invoiceBalanceDecimal.MatchString(input.USD) || err != nil || !quoted.IsPositive() {
		return nil, errInvoiceChanged
	}
	charged := false
	err = invoiceTx(ctx, s.db, func(q *ent.Client) error {
		// 用户行先加锁，与开票额度分配及退款采用一致的锁顺序。
		var user int64
		if err := invoiceRow(ctx, q, `SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL AND status='active' FOR UPDATE`, []any{userID}, &user); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errInvoiceNotFound
			}
			return err
		}
		inv, err := loadInvoice(ctx, q, userID, id, true)
		if err != nil {
			return err
		}
		if inv.Version != input.Version {
			return errInvoiceChanged
		}
		if inv.BalancePaidUSD != "" {
			prior, err := decimal.NewFromString(inv.BalancePaidUSD)
			if err == nil && prior.Equal(quoted) {
				return nil
			}
			return errInvoiceChanged
		}
		var stored string
		if err := invoiceRow(ctx, q, `SELECT value FROM settings WHERE key=$1 FOR SHARE`, []any{settingInvoiceTemplate}, &stored); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var tpl InvoiceTemplate
		if stored != "" {
			if err := json.Unmarshal([]byte(stored), &tpl); err != nil {
				return err
			}
		}
		if tpl.Policy == nil || !tpl.Policy.BalancePayEnabled {
			return infraerrors.Conflict("INVOICE_BALANCE_DISABLED", "余额支付暂未开放，请选择在线支付")
		}
		// 已有外部订单时仍可能收到延迟的支付回调，不并行开放第二种扣款。
		if inv.Status != invoicePayment || inv.ConfirmedAt == nil || inv.PaymentOrderID != nil {
			return errInvoiceChanged
		}
		debit, rate, err := invoiceBalanceQuote(inv, *tpl.Policy)
		if err != nil {
			return err
		}
		if !debit.Equal(quoted) {
			return infraerrors.Conflict("INVOICE_BALANCE_QUOTE_CHANGED", "余额支付金额已变化，请刷新后重新确认")
		}
		result, err := q.ExecContext(ctx, `UPDATE users SET balance=balance-$2::numeric, updated_at=NOW() WHERE id=$1 AND balance >= $2::numeric`, userID, debit.String())
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return infraerrors.Conflict("INVOICE_BALANCE_INSUFFICIENT", "余额不足，可充值后再试或改用在线支付")
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO invoice_balance_payments(invoice_id,fee_cents,debit_usd,cny_per_usd)
			SELECT id,fee_cents,$2::numeric,$3::numeric FROM invoice_requests WHERE id=$1`, id, debit.String(), rate.String()); err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,updated_at=NOW() WHERE id=$1`, id, invoiceIssue); err != nil {
			return err
		}
		if err := invoiceStatusEvent(ctx, q, id, userID, "paid_balance", "", invoiceIssue); err != nil {
			return err
		}
		charged = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if charged {
		cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if s.billingCache != nil {
			if err := s.billingCache.InvalidateUserBalance(cacheCtx, userID); err != nil {
				slog.Warn("invalidate invoice balance cache", "user_id", userID, "error", err)
			}
		}
		if s.authCache != nil {
			s.authCache.InvalidateAuthCacheByUserID(cacheCtx, userID)
		}
	}
	return s.Get(ctx, userID, id)
}
