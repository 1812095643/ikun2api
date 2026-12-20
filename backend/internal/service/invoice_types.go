package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/lib/pq"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const (
	SettingInvoiceEnabled  = "invoice_enabled"
	settingInvoiceTemplate = "invoice_preview_template"
	defaultInvoiceTaxRate  = "6"
	InvoiceFeeCurrency     = payment.DefaultPaymentCurrency
	InvoiceMaxFileSize     = 8 << 20
	invoiceFileTTL         = 72 * time.Hour
	invoicePending         = "pending_review"
	invoicePreview         = "awaiting_confirmation"
	invoiceRevision        = "needs_revision"
	invoiceRejected        = "rejected"
	invoicePayment         = "awaiting_payment"
	invoiceIssue           = "awaiting_issue"
	invoiceDelivery        = "awaiting_delivery"
	invoiceDeliveryFailed  = "delivery_failed"
	invoiceCompleted       = "completed"
)

var (
	errInvoiceNotFound       = infraerrors.NotFound("INVOICE_NOT_FOUND", "找不到这条发票记录")
	errInvoiceChanged        = infraerrors.Conflict("INVOICE_CHANGED", "申请状态或预览已变化，请刷新后再操作")
	errInvoiceTaxRateChanged = infraerrors.Conflict("INVOICE_TAX_RATE_CHANGED", "开票税率已更新，请刷新并核对金额后再提交")
	errInvoiceAmount         = infraerrors.BadRequest("INVOICE_AMOUNT", "请填写正确的金额和币种小数位数")
	invoiceDecimalPattern    = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,3})?$`)
)

type InvoiceHeader struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	TaxID       string `json:"tax_id"`
	Address     string `json:"address"`
	Phone       string `json:"phone"`
	Bank        string `json:"bank"`
	BankAccount string `json:"bank_account"`
	Email       string `json:"email"`
}

type InvoiceSavedHeader struct {
	InvoiceHeader
	ID      int64 `json:"id"`
	Default bool  `json:"is_default"`
}

type InvoiceApplication struct {
	HeaderID  int64         `json:"header_id"`
	Header    InvoiceHeader `json:"header"`
	OrderID   int64         `json:"order_id"`
	OrderIDs  []int64       `json:"order_ids"`
	RedeemIDs []int64       `json:"redeem_ids"`
	Amount    string        `json:"amount"`
	Currency  string        `json:"currency"`
}

type InvoicePolicy struct {
	Minimum           string `json:"minimum"`
	DailyLimit        int    `json:"daily_limit"`
	BalancePayEnabled bool   `json:"balance_pay_enabled"`
	BalanceCNYPerUSD  string `json:"balance_cny_per_usd,omitempty"`
}

type InvoiceTemplate struct {
	Policy         *InvoicePolicy `json:"policy,omitempty"`
	Enabled        bool           `json:"enabled"`
	FinanceEmail   string         `json:"finance_email,omitempty"`
	SellerName     string         `json:"seller_name"`
	SellerTaxID    string         `json:"seller_tax_id"`
	ItemName       string         `json:"item_name"`
	Notes          string         `json:"notes"`
	DefaultTaxRate string         `json:"default_tax_rate"`
}

type InvoicePreview struct {
	Header      InvoiceHeader `json:"header"`
	SellerName  string        `json:"seller_name"`
	SellerTaxID string        `json:"seller_tax_id"`
	InvoiceType string        `json:"invoice_type"`
	ItemName    string        `json:"item_name"`
	Notes       string        `json:"notes"`
	Currency    string        `json:"currency"`
	Subtotal    string        `json:"subtotal"`
	Tax         string        `json:"tax"`
	Total       string        `json:"total"`
	TaxRate     string        `json:"tax_rate,omitempty"`
}

type InvoiceReviewAmounts struct {
	Subtotal string `json:"subtotal"`
	Tax      string `json:"tax"`
	Total    string `json:"total"`
	TaxRate  string `json:"tax_rate"`
}

type InvoiceApproval struct {
	Version      int            `json:"version"`
	Preview      InvoicePreview `json:"preview"`
	Fee          string         `json:"fee"`
	PlatformPays bool           `json:"platform_pays"`
	Note         string         `json:"note"`
}

type InvoiceEvent struct {
	Kind      string    `json:"kind"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type InvoiceRequest struct {
	ID                  int64                 `json:"id"`
	UserID              int64                 `json:"user_id"`
	SourceOrderIDs      []int64               `json:"source_order_ids,omitempty"`
	SourceRedeemIDs     []int64               `json:"source_redeem_ids,omitempty"`
	Applicant           *InvoiceApplicant     `json:"applicant,omitempty"`
	SourceOrderID       *int64                `json:"source_order_id"`
	RequestedAmount     string                `json:"requested_amount"`
	Currency            string                `json:"currency"`
	Header              InvoiceHeader         `json:"header"`
	Status              string                `json:"status"`
	Preview             *InvoicePreview       `json:"preview"`
	ReviewAmounts       *InvoiceReviewAmounts `json:"review_amounts,omitempty"`
	Version             int                   `json:"version"`
	ConfirmedAt         *time.Time            `json:"confirmed_at"`
	Fee                 string                `json:"fee"`
	FeeCurrency         string                `json:"fee_currency"`
	PlatformPays        bool                  `json:"platform_pays"`
	BalancePaymentUSD   string                `json:"balance_payment_usd,omitempty"`
	BalancePaidUSD      string                `json:"balance_paid_usd,omitempty"`
	PaymentOrderID      *int64                `json:"payment_order_id"`
	Number              *string               `json:"number"`
	AttachmentExpiresAt *time.Time            `json:"attachment_expires_at"`
	SentAt              *time.Time            `json:"sent_at"`
	ResendRequestedAt   *time.Time            `json:"resend_requested_at"`
	ResentAt            *time.Time            `json:"resent_at"`
	MailFailed          bool                  `json:"mail_failed"`
	Events              []InvoiceEvent        `json:"events,omitempty"`
	CreatedAt           time.Time             `json:"created_at"`
	UpdatedAt           time.Time             `json:"updated_at"`
}

func checkInvoiceText(v *string, max int, required bool) bool {
	*v = strings.TrimSpace(*v)
	return (!required || *v != "") && utf8.RuneCountInString(*v) <= max && !strings.ContainsRune(*v, 0)
}

func normalizeInvoiceEmail(value string) (string, error) {
	value = strings.TrimSpace(value)
	addr, err := parseSMTPAddress(value, "recipient")
	if err != nil || addr.Address != value || len(value) > 254 {
		return "", infraerrors.BadRequest("INVOICE_EMAIL", "请填写一个可收件的邮箱地址")
	}
	return addr.Address, nil
}

func (h *InvoiceHeader) normalize() error {
	if (h.Kind != "company" && h.Kind != "personal") || !checkInvoiceText(&h.Name, 160, true) ||
		!checkInvoiceText(&h.TaxID, 48, h.Kind == "company") || !checkInvoiceText(&h.Address, 240, false) ||
		!checkInvoiceText(&h.Phone, 64, false) || !checkInvoiceText(&h.Bank, 160, false) ||
		!checkInvoiceText(&h.BankAccount, 64, false) {
		return infraerrors.BadRequest("INVOICE_HEADER", "请补全抬头；企业抬头需要填写税号")
	}
	if h.Kind == "personal" {
		h.TaxID, h.Address, h.Phone, h.Bank, h.BankAccount = "", "", "", "", ""
	}
	address, err := normalizeInvoiceEmail(h.Email)
	if err != nil {
		return err
	}
	h.Email = address
	return nil
}

func parseInvoiceMoney(value, currency string, zeroAllowed bool) (int64, error) {
	value = strings.TrimSpace(value)
	if !invoiceDecimalPattern.MatchString(value) {
		return 0, errInvoiceAmount
	}
	minor, err := payment.AmountToMinorUnit(value, currency)
	if err != nil || minor < 0 || (!zeroAllowed && minor == 0) {
		return 0, errInvoiceAmount
	}
	return minor, nil
}

func invoiceMoneyText(minor int64, currency string) string {
	return payment.FormatAmountForCurrency(payment.MinorUnitToAmount(minor, currency), currency)
}

func invoiceTx(ctx context.Context, db *dbent.Client, fn func(*dbent.Client) error) error {
	tx, err := db.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx.Client()); err != nil {
		return err
	}
	return tx.Commit()
}

func invoiceRow(ctx context.Context, db *dbent.Client, query string, args []any, dest ...any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		return rows.Scan(dest...)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return sql.ErrNoRows
}

const invoiceColumns = `id,user_id,source_order_id,requested_minor,currency,header,status,preview,version,confirmed_at,fee_cents,
platform_pays,payment_order_id,invoice_number,attachment_expires_at,sent_at,resend_requested_at,resent_at,mail_error IS NOT NULL,created_at,updated_at,
ARRAY(SELECT a.order_id FROM invoice_order_allocations a WHERE a.invoice_id=invoice_requests.id AND a.order_id IS NOT NULL ORDER BY a.order_id),
ARRAY(SELECT a.redeem_id FROM invoice_order_allocations a WHERE a.invoice_id=invoice_requests.id AND a.redeem_id IS NOT NULL ORDER BY a.redeem_id),
COALESCE((SELECT trim_scale(p.debit_usd)::text FROM invoice_balance_payments p WHERE p.invoice_id=invoice_requests.id), '')`

func invoiceScan(rows interface{ Scan(...any) error }) (*InvoiceRequest, error) {
	req := &InvoiceRequest{FeeCurrency: InvoiceFeeCurrency}
	var requested, fee int64
	var header, preview, applicant []byte
	if err := rows.Scan(&req.ID, &req.UserID, &req.SourceOrderID, &requested, &req.Currency, &header,
		&req.Status, &preview, &req.Version, &req.ConfirmedAt, &fee, &req.PlatformPays, &req.PaymentOrderID,
		&req.Number, &req.AttachmentExpiresAt, &req.SentAt, &req.ResendRequestedAt, &req.ResentAt, &req.MailFailed,
		&req.CreatedAt, &req.UpdatedAt, pq.Array(&req.SourceOrderIDs), pq.Array(&req.SourceRedeemIDs), &req.BalancePaidUSD, &applicant); err != nil {
		return nil, err
	}
	if len(applicant) > 0 {
		if err := json.Unmarshal(applicant, &req.Applicant); err != nil {
			return nil, err
		}
	}
	req.RequestedAmount = invoiceMoneyText(requested, req.Currency)
	req.Fee = invoiceMoneyText(fee, InvoiceFeeCurrency)
	if err := json.Unmarshal(header, &req.Header); err != nil {
		return nil, fmt.Errorf("decode invoice header: %w", err)
	}
	if len(preview) > 0 {
		if err := json.Unmarshal(preview, &req.Preview); err != nil {
			return nil, fmt.Errorf("decode invoice preview: %w", err)
		}
	}
	return req, nil
}

func invoiceEvent(ctx context.Context, q *dbent.Client, id, actorID int64, kind, note string) error {
	var actor *int64
	if actorID > 0 {
		actor = &actorID
	}
	_, err := q.ExecContext(ctx, `INSERT INTO invoice_events (invoice_id,actor_id,kind,note) VALUES ($1,$2,$3,$4)`, id, actor, kind, note)
	return err
}
