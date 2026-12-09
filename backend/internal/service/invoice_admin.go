package service

import (
	"context"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
	"github.com/shopspring/decimal"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type InvoiceApplicant struct {
	Username       string            `json:"username"`
	Email          string            `json:"email"`
	Notes          string            `json:"notes"`
	TotalRecharged float64           `json:"total_recharged"`
	PaidRecharges  map[string]string `json:"paid_recharges,omitempty"`
}

func invoiceReadColumns(admin bool) string {
	if !admin {
		return invoiceColumns + ", NULL::jsonb"
	}
	return invoiceColumns + `,(SELECT jsonb_build_object('username',u.username,'email',u.email,'notes',COALESCE(u.notes,''),'total_recharged',u.total_recharged) FROM users u WHERE u.id=invoice_requests.user_id)`
}

type InvoiceListFilter struct{ Search, From, To string }

func (f InvoiceListFilter) apply(clauses *[]string, args *[]any) error {
	bind := func(v any) string { *args = append(*args, v); return "$" + strconv.Itoa(len(*args)) }
	add := func(v string) { *clauses = append(*clauses, v) }
	term := strings.TrimSpace(f.Search)
	if utf8.RuneCountInString(term) > 150 {
		return infraerrors.BadRequest("INVOICE_SEARCH", "搜索内容最多 150 字")
	}
	if term != "" {
		text := bind("%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(term) + "%")
		parts := []string{
			"(header->>'name') ILIKE " + text, "(header->>'email') ILIKE " + text, "(header->>'tax_id') ILIKE " + text, "(preview->'header'->>'name') ILIKE " + text, "invoice_number ILIKE " + text,
			"EXISTS(SELECT 1 FROM users u WHERE u.id=invoice_requests.user_id AND (u.username ILIKE " + text + " OR u.email ILIKE " + text + " OR u.notes ILIKE " + text + "))"}
		if id, err := strconv.ParseInt(strings.TrimPrefix(term, "#"), 10, 64); err == nil && id > 0 {
			v := bind(id)
			parts = append(parts, "id="+v, "user_id="+v, "source_order_id="+v, "EXISTS(SELECT 1 FROM invoice_order_allocations a WHERE a.invoice_id=invoice_requests.id AND a.order_id="+v+")")
		}
		if value, ok := strings.CutPrefix(strings.ToUpper(term), "R-"); ok {
			if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
				key := bind(-id)
				parts = append(parts, "EXISTS(SELECT 1 FROM invoice_order_allocations a WHERE a.invoice_id=invoice_requests.id AND a.funding_id="+key+")")
			}
		}
		add("(" + strings.Join(parts, " OR ") + ")")
	}
	var from time.Time
	for _, d := range []struct {
		value string
		end   bool
	}{{f.From, false}, {f.To, true}} {
		if d.value == "" {
			continue
		}
		day, err := time.ParseInLocation("2006-01-02", d.value, timezone.Location())
		if err != nil || d.end && !from.IsZero() && day.Before(from) {
			return infraerrors.BadRequest("INVOICE_DATE", "请选择正确的申请日期范围")
		}
		if d.end {
			add("created_at<" + bind(day.AddDate(0, 0, 1)))
		} else {
			from = day
			add("created_at>=" + bind(day))
		}
	}
	return nil
}

type InvoiceStats struct {
	Today         int64             `json:"today"`
	Pending       int64             `json:"pending"`
	Payment       int64             `json:"payment"`
	Issue         int64             `json:"issue"`
	Completed     int64             `json:"completed"`
	IssuedAmounts map[string]string `json:"issued_amounts"`
}

func (s *InvoiceService) Stats(ctx context.Context) (*InvoiceStats, error) {
	start := timezone.StartOfDay(time.Now())
	rows, err := s.db.QueryContext(ctx, `SELECT currency,COUNT(*) FILTER(WHERE created_at >= $1 AND created_at < $2),COUNT(*) FILTER(WHERE status IN ('pending_review','needs_revision')),COUNT(*) FILTER(WHERE status='awaiting_payment'),COUNT(*) FILTER(WHERE status='awaiting_issue'),COUNT(*) FILTER(WHERE status='completed'),COALESCE(SUM(requested_minor) FILTER(WHERE invoice_number IS NOT NULL AND status IN ('awaiting_delivery','delivery_failed','completed')),0) FROM invoice_requests WHERE removed_at IS NULL GROUP BY currency`, start, start.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := &InvoiceStats{IssuedAmounts: map[string]string{}}
	for rows.Next() {
		var currency string
		var today, pending, pay, issue, completed int64
		var amount decimal.Decimal
		if err := rows.Scan(&currency, &today, &pending, &pay, &issue, &completed, &amount); err != nil {
			return nil, err
		}
		result.Today += today
		result.Pending += pending
		result.Payment += pay
		result.Issue += issue
		result.Completed += completed
		if amount.IsPositive() {
			result.IssuedAmounts[currency] = amount.Shift(-int32(payment.CurrencyMinorUnit(currency))).StringFixed(int32(payment.CurrencyMaxFractionDigits(currency)))
		}
	}
	return result, rows.Err()
}

func (s *InvoiceService) RemoveRejected(ctx context.Context, adminID, id int64, version int) error {
	return invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		inv, err := loadInvoice(ctx, q, 0, id, true)
		if err != nil {
			return err
		}
		if inv.Status != invoiceRejected || inv.Version != version {
			return errInvoiceChanged
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET removed_at=NOW(),updated_at=NOW() WHERE id=$1`, id); err != nil {
			return err
		}
		return invoiceEvent(ctx, q, id, adminID, "removed", "")
	})
}

// 实付充值按订单原币统计，扣除已完成的退款；账户入账总额仍使用用户账本。
func (s *InvoiceService) paidRecharges(ctx context.Context, userID int64) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.currency,SUM(c.credit) FROM invoice_order_credit c JOIN payment_orders p ON p.id=c.id WHERE c.user_id=$1 AND p.order_type='balance' GROUP BY c.currency`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]string{}
	for rows.Next() {
		var currency string
		var value decimal.Decimal
		if err := rows.Scan(&currency, &value); err != nil {
			return nil, err
		}
		result[currency] = value.StringFixed(int32(payment.CurrencyMaxFractionDigits(currency)))
	}
	return result, rows.Err()
}
