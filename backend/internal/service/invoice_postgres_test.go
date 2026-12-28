//go:build unit

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type invoiceRecordedMail struct {
	attempts   int
	to         string
	attachment emailAttachment
	config     *SMTPConfig
	notices    []invoiceRecordedNotice
	failTo     string
}

type invoiceRecordedNotice struct{ to, subject, body string }

func (m *invoiceRecordedMail) GetSMTPConfig(context.Context) (*SMTPConfig, error) {
	if m.config == nil {
		return nil, ErrEmailNotConfigured
	}
	return m.config, nil
}

func (m *invoiceRecordedMail) SendEmailWithConfig(_ *SMTPConfig, to, subject, body string) error {
	if to == m.failTo {
		m.failTo = ""
		return errors.New("temporary local mailbox failure")
	}
	m.notices = append(m.notices, invoiceRecordedNotice{to, subject, body})
	return nil
}

func (m *invoiceRecordedMail) sendEmailWithAttachment(_ context.Context, to, _, _ string, file emailAttachment) error {
	m.attempts++
	if m.attempts == 1 {
		return errors.New("temporary local mailbox failure")
	}
	m.to, m.attachment = to, file
	return nil
}

func TestInvoicePostgresWorkflow(t *testing.T) {
	dsn := os.Getenv("INVOICE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("INVOICE_TEST_POSTGRES_DSN must point to an isolated migrated database")
	}
	driver, err := entsql.Open(dialect.Postgres, dsn)
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(driver))
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	addUser := func() *dbent.User {
		u, err := client.User.Create().SetEmail(uuid.NewString() + "@example.test").SetPasswordHash("integration-test").SetBalance(7.50).Save(ctx)
		require.NoError(t, err)
		t.Cleanup(func() {
			cleanupCtx := context.Background()
			_, cleanupErr := client.ExecContext(cleanupCtx, "DELETE FROM invoice_requests WHERE user_id=$1", u.ID)
			require.NoError(t, cleanupErr)
			_, cleanupErr = client.ExecContext(cleanupCtx, "DELETE FROM payment_orders WHERE user_id=$1", u.ID)
			require.NoError(t, cleanupErr)
			require.NoError(t, client.User.DeleteOneID(u.ID).Exec(cleanupCtx))
		})
		return u
	}
	owner, other := addUser(), addUser()
	settings := newMockSettingRepo()
	sender := &invoiceRecordedMail{}
	invoices := &InvoiceService{db: client, settings: NewSettingService(settings, nil), email: sender}
	require.NoError(t, invoices.SaveTemplate(ctx, InvoiceTemplate{Enabled: true, SellerName: "示例公司", ItemName: "技术服务"}))
	invoiceTestOrder(t, client, owner, 4500, "CNY")
	h := InvoiceHeader{Kind: "company", Name: "用户验收企业", TaxID: "TAXQA-001", Email: "receipt@example.test"}
	require.NoError(t, invoices.SaveHeader(ctx, owner.ID, 0, InvoiceSavedHeader{InvoiceHeader: h, Default: true}))
	headers, err := invoices.Headers(ctx, owner.ID)
	require.NoError(t, err)
	require.Len(t, headers, 1)
	result, err := invoices.Create(ctx, owner.ID, InvoiceApplication{HeaderID: headers[0].ID, Amount: "3750.11", Currency: "CNY"})
	require.NoError(t, err)
	require.Nil(t, result.SourceOrderID)
	require.Equal(t, "3750.11", result.RequestedAmount)
	id := result.ID
	t.Cleanup(func() {
		_, _ = client.ExecContext(context.Background(), "DELETE FROM invoice_requests WHERE id=$1", id)
	})
	_, err = invoices.Get(ctx, other.ID, id)
	require.ErrorIs(t, err, errInvoiceNotFound)

	detail, err := invoices.GetAdminDetail(ctx, id)
	require.NoError(t, err)
	require.Equal(t, &InvoiceReviewAmounts{Total: "3750.11", Subtotal: "3537.84", Tax: "212.27", TaxRate: "6"}, detail.ReviewAmounts)
	approval := InvoiceApproval{Fee: "3.25", Preview: InvoicePreview{Header: h, SellerName: "示例公司", ItemName: "技术服务", InvoiceType: "电子发票", Tax: "25.11", Total: "3750.11", TaxRate: "13"}}
	_, err = invoices.Review(ctx, other.ID, id, approval)
	require.ErrorIs(t, err, errInvoiceTaxRateChanged)
	approval.Preview.TaxRate = detail.ReviewAmounts.TaxRate
	result, err = invoices.Review(ctx, other.ID, id, approval)
	require.NoError(t, err)
	require.False(t, result.PlatformPays)
	require.Equal(t, "3750.11", result.Preview.Total)
	require.Equal(t, "3537.84", result.Preview.Subtotal)
	require.Equal(t, "212.27", result.Preview.Tax)
	require.Equal(t, "212.27", result.Fee)
	require.NoError(t, invoices.SaveTemplate(ctx, InvoiceTemplate{Enabled: true, SellerName: "示例公司", ItemName: "技术服务", DefaultTaxRate: "13"}))
	result, err = invoices.RequestRevision(ctx, owner.ID, id, 1, "修改金额", "revised@example.test", "3700.00")
	require.NoError(t, err)
	require.Equal(t, invoiceRevision, result.Status)
	approval.Version = 1
	_, err = invoices.Review(ctx, other.ID, id, approval)
	require.ErrorIs(t, err, errInvoiceChanged)
	approval.Preview.Total = "3700.00"
	result, err = invoices.Review(ctx, other.ID, id, approval)
	require.NoError(t, err)
	require.Equal(t, "3700.00", result.Preview.Total)
	require.Equal(t, "6", result.Preview.TaxRate)
	require.Equal(t, "209.43", result.Fee)
	_, err = invoices.Confirm(ctx, owner.ID, id, 1)
	require.ErrorIs(t, err, errInvoiceChanged)
	result, err = invoices.Confirm(ctx, owner.ID, id, 2)
	require.NoError(t, err)
	require.Equal(t, invoicePayment, result.Status)
	approval.Version = 2
	_, err = invoices.Review(ctx, other.ID, id, approval)
	require.ErrorIs(t, err, errInvoiceChanged)

	payments := &PaymentService{entClient: client}
	req := CreateOrderRequest{UserID: owner.ID, InvoiceID: id, Amount: .01, PaymentType: payment.TypeAlipay, OrderType: payment.OrderTypeInvoiceFee, SrcHost: "127.0.0.1"}
	_, err = payments.prepareInvoicePayment(ctx, &req)
	require.NoError(t, err)
	require.Equal(t, 209.43, req.Amount)
	user := &User{ID: owner.ID, Email: owner.Email, Username: owner.Username}
	order, err := payments.createOrderInTx(ctx, req, user, nil, &PaymentConfig{}, req.Amount, req.Amount, 0, req.Amount, 0, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = client.ExecContext(context.Background(), "DELETE FROM invoice_requests WHERE id=$1", id)
		_ = client.PaymentOrder.DeleteOneID(order.ID).Exec(context.Background())
	})
	_, err = payments.createOrderInTx(ctx, req, user, nil, &PaymentConfig{}, req.Amount, req.Amount, 0, req.Amount, 0, nil)
	require.ErrorIs(t, err, errInvoiceChanged)
	_, _, err = payments.PrepareRefund(ctx, order.ID, 0, "", false, false)
	require.Equal(t, "INVOICE_FINALIZED", infraerrors.Reason(err))
	require.ErrorContains(t, payments.confirmPayment(ctx, order.ID, "test-payment", 209.42, "", nil), "amount mismatch")
	require.NoError(t, payments.confirmPayment(ctx, order.ID, "test-payment", 209.43, "", nil))
	require.NoError(t, payments.confirmPayment(ctx, order.ID, "test-payment", 209.43, "", nil))
	actual, err := client.User.Get(ctx, owner.ID)
	require.NoError(t, err)
	require.Equal(t, owner.Balance, actual.Balance)
	result, err = invoices.Get(ctx, owner.ID, id)
	require.NoError(t, err)
	require.Equal(t, invoiceIssue, result.Status)

	const pdf = "%PDF-1.7\ninvoice QA"
	result, err = invoices.Upload(ctx, other.ID, id, "TEST-"+uuid.NewString(), []byte(pdf))
	require.NoError(t, err)
	require.Equal(t, invoiceDelivery, result.Status)
	require.WithinDuration(t, time.Now().Add(72*time.Hour), *result.AttachmentExpiresAt, time.Minute)
	job, err := invoices.claimDelivery(ctx)
	require.NoError(t, err)
	require.Equal(t, id, job.id)
	require.NoError(t, invoices.deliver(ctx, job))
	result, err = invoices.Get(ctx, owner.ID, id)
	require.NoError(t, err)
	require.Equal(t, invoiceDelivery, result.Status)
	_, err = client.ExecContext(ctx, `UPDATE invoice_requests SET mail_next_at=NOW() WHERE id=$1`, id)
	require.NoError(t, err)
	job, err = invoices.claimDelivery(ctx)
	require.NoError(t, err)
	require.NoError(t, invoices.deliver(ctx, job))
	require.Equal(t, "revised@example.test", sender.to)
	require.Equal(t, pdf, string(sender.attachment.content))
	result, err = invoices.Resend(ctx, owner.ID, id)
	require.NoError(t, err)
	require.NotNil(t, result.ResendRequestedAt)
	_, err = invoices.Resend(ctx, owner.ID, id)
	require.Equal(t, "INVOICE_RESEND_USED", infraerrors.Reason(err))
	job, err = invoices.claimDelivery(ctx)
	require.NoError(t, err)
	require.True(t, job.resend)
	require.NoError(t, invoices.deliver(ctx, job))
	_, err = client.ExecContext(ctx, `UPDATE invoice_files SET expires_at=NOW()-INTERVAL '1 second' WHERE invoice_id=$1`, id)
	require.NoError(t, err)
	invoices.RunDelivery(ctx)
	var exists bool
	require.NoError(t, invoiceRow(ctx, client, `SELECT EXISTS(SELECT 1 FROM invoice_files WHERE invoice_id=$1)`, []any{id}, &exists))
	require.False(t, exists)
	result, err = invoices.Get(ctx, owner.ID, id)
	require.NoError(t, err)
	require.Equal(t, invoiceCompleted, result.Status)
	require.NotNil(t, result.ResentAt)
	require.Equal(t, 3, sender.attempts)

	_, err = invoices.Create(ctx, owner.ID, InvoiceApplication{Header: h, Amount: "500.00", Currency: "CNY"})
	require.Equal(t, "INVOICE_DAILY_LIMIT", infraerrors.Reason(err))
	require.NoError(t, invoices.SaveTemplate(ctx, InvoiceTemplate{Enabled: true, SellerName: "示例公司", ItemName: "服务", Policy: &InvoicePolicy{Minimum: "500", DailyLimit: 2}}))
	covered, err := invoices.Create(ctx, owner.ID, InvoiceApplication{Header: h, Amount: "500.00", Currency: "CNY"})
	require.NoError(t, err)
	approval.Version, approval.PlatformPays = 0, true
	approval.Preview.Total, approval.Preview.TaxRate = "500.00", "13"
	covered, err = invoices.Review(ctx, other.ID, covered.ID, approval)
	require.NoError(t, err)
	require.Equal(t, "57.52", covered.Preview.Tax)
	require.Equal(t, "0.00", covered.Fee)
	covered, err = invoices.Confirm(ctx, owner.ID, covered.ID, 1)
	require.NoError(t, err)
	require.Equal(t, invoiceIssue, covered.Status)
	require.Nil(t, covered.PaymentOrderID)
}

func TestInvoiceBalancePaymentPostgres(t *testing.T) {
	dsn := os.Getenv("INVOICE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires isolated migrated PostgreSQL")
	}
	driver, err := entsql.Open(dialect.Postgres, dsn)
	require.NoError(t, err)
	driver.DB().SetMaxOpenConns(1)
	db := dbent.NewClient(dbent.Driver(driver))
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	user, err := db.User.Create().SetEmail(uuid.NewString() + "@example.test").SetPasswordHash("invoice-test").SetBalance(7.5).Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, cleanupErr := db.ExecContext(cleanupCtx, "DELETE FROM invoice_balance_payments WHERE invoice_id IN (SELECT id FROM invoice_requests WHERE user_id=$1)", user.ID)
		require.NoError(t, cleanupErr)
		_, cleanupErr = db.ExecContext(cleanupCtx, "DELETE FROM invoice_requests WHERE user_id=$1", user.ID)
		require.NoError(t, cleanupErr)
		_, cleanupErr = db.ExecContext(cleanupCtx, "DELETE FROM payment_orders WHERE user_id=$1", user.ID)
		require.NoError(t, cleanupErr)
		require.NoError(t, db.User.DeleteOneID(user.ID).Exec(cleanupCtx))
	})
	order := invoiceTestOrder(t, db, user, 1000, "CNY")
	settings := newMockSettingRepo()
	invoices := &InvoiceService{db: db, settings: NewSettingService(settings, nil)}
	require.NoError(t, invoices.SaveTemplate(ctx, InvoiceTemplate{
		Enabled:    true,
		SellerName: "本地财务",
		ItemName:   "技术服务",
		Policy:     &InvoicePolicy{Minimum: "500", DailyLimit: 2, BalancePayEnabled: true, BalanceCNYPerUSD: "7.2"},
	}))
	// 余额支付会在交易中锁定数据库配置。临时表隔离测试汇率，不改预览站配置。
	stored, err := settings.GetValue(ctx, settingInvoiceTemplate)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `CREATE TEMPORARY TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES($1,$2)`, settingInvoiceTemplate, stored)
	require.NoError(t, err)
	header := InvoiceHeader{Kind: "personal", Name: "余额支付验收", Email: user.Email}
	invoice, err := invoices.Create(ctx, user.ID, InvoiceApplication{
		OrderIDs: []int64{order.ID}, Header: header, Amount: "500.00", Currency: "CNY",
	})
	require.NoError(t, err)
	approval := InvoiceApproval{
		Preview: InvoicePreview{Header: header, SellerName: "本地财务", ItemName: "技术服务", InvoiceType: "电子发票", Total: "500.00", TaxRate: "6"},
	}
	invoice, err = invoices.Review(ctx, user.ID, invoice.ID, approval)
	require.NoError(t, err)
	require.False(t, invoice.PlatformPays)
	invoice, err = invoices.Confirm(ctx, user.ID, invoice.ID, invoice.Version)
	require.NoError(t, err)
	require.Equal(t, invoicePayment, invoice.Status)
	require.NotEmpty(t, invoice.BalancePaymentUSD)
	require.Nil(t, invoice.PaymentOrderID)

	input := InvoiceBalancePaymentInput{
		Version: invoice.Version,
		USD:     invoice.BalancePaymentUSD,
	}
	_, err = invoices.PayBalance(ctx, user.ID, invoice.ID, InvoiceBalancePaymentInput{Version: input.Version, USD: "0.01"})
	require.Equal(t, "INVOICE_BALANCE_QUOTE_CHANGED", infraerrors.Reason(err))

	require.NoError(t, db.User.UpdateOneID(user.ID).SetBalance(0.5).SetFrozenBalance(7).Exec(ctx))
	_, err = invoices.PayBalance(ctx, user.ID, invoice.ID, input)
	require.Equal(t, "INVOICE_BALANCE_INSUFFICIENT", infraerrors.Reason(err))
	require.NoError(t, db.User.UpdateOneID(user.ID).SetBalance(user.Balance).SetFrozenBalance(0).Exec(ctx))

	paid, err := invoices.PayBalance(ctx, user.ID, invoice.ID, input)
	require.NoError(t, err)
	require.Equal(t, invoiceIssue, paid.Status)
	require.Equal(t, invoice.BalancePaymentUSD, paid.BalancePaidUSD)
	require.Nil(t, paid.PaymentOrderID)

	actual, err := db.User.Get(ctx, user.ID)
	require.NoError(t, err)
	require.InDelta(t, user.Balance-3.93055556, actual.Balance, 0.00000001)
	duplicate, err := invoices.PayBalance(ctx, user.ID, invoice.ID, input)
	require.NoError(t, err)
	require.Equal(t, invoiceIssue, duplicate.Status)
	actual, err = db.User.Get(ctx, user.ID)
	require.NoError(t, err)
	require.InDelta(t, user.Balance-3.93055556, actual.Balance, 0.00000001)
}

func invoiceTestOrder(t *testing.T, db *dbent.Client, u *dbent.User, amount float64, currency string) *dbent.PaymentOrder {
	t.Helper()
	o, err := db.PaymentOrder.Create().SetUserID(u.ID).SetUserEmail(u.Email).SetUserName(u.Username).SetAmount(amount).SetPayAmount(amount).SetRechargeCode(uuid.NewString()).SetPaymentType("alipay").SetPaymentTradeNo(uuid.NewString()).SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("localhost").SetStatus(OrderStatusCompleted).SetProviderSnapshot(map[string]any{"currency": currency}).Save(context.Background())
	require.NoError(t, err)
	return o
}
func TestInvoiceOrderAllocationPostgres(t *testing.T) {
	dsn := os.Getenv("INVOICE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires isolated migrated PostgreSQL")
	}
	driver, err := entsql.Open(dialect.Postgres, dsn)
	require.NoError(t, err)
	db := dbent.NewClient(dbent.Driver(driver))
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	addUser := func() *dbent.User {
		u, err := db.User.Create().SetEmail(uuid.NewString() + "@example.test").SetUsername(uuid.NewString()).SetPasswordHash("test").SetNotes("内部财务备注").SetTotalRecharged(123.45).Save(ctx)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = db.ExecContext(ctx, "DELETE FROM invoice_requests WHERE user_id=$1", u.ID)
			_, _ = db.ExecContext(ctx, "DELETE FROM payment_orders WHERE user_id=$1", u.ID)
			_ = db.User.DeleteOneID(u.ID).Exec(ctx)
		})
		return u
	}
	u, other := addUser(), addUser()
	a := invoiceTestOrder(t, db, u, 320, "CNY")
	b := invoiceTestOrder(t, db, u, 300, "CNY")
	usd := invoiceTestOrder(t, db, u, 800, "USD")
	foreign := invoiceTestOrder(t, db, other, 700, "CNY")
	s := &InvoiceService{db: db, settings: NewSettingService(newMockSettingRepo(), nil)}
	tpl := InvoiceTemplate{Enabled: true, SellerName: "财务", ItemName: "服务"}
	require.NoError(t, s.SaveTemplate(ctx, tpl))
	h := InvoiceHeader{Kind: "personal", Name: "合并验收", Email: u.Email}
	input := InvoiceApplication{Header: h, Currency: "CNY", Amount: "500.00", OrderIDs: []int64{a.ID, usd.ID}}
	for _, tc := range []struct {
		ids            []int64
		amount, reason string
	}{{[]int64{a.ID, usd.ID}, "499.99", "INVOICE_MINIMUM"}, {[]int64{a.ID, usd.ID}, "1120.01", "INVOICE_AMOUNT_EXCEEDED"}, {[]int64{foreign.ID}, "500", "INVOICE_ORDER_UNAVAILABLE"}, {[]int64{a.ID, a.ID}, "500", "INVOICE_ORDER"}} {
		bad := input
		bad.OrderIDs = tc.ids
		bad.Amount = tc.amount
		_, err = s.Create(ctx, u.ID, bad)
		require.Equal(t, tc.reason, infraerrors.Reason(err))
	}
	var wg sync.WaitGroup
	wg.Add(2)
	start := make(chan struct{})
	type result struct {
		inv *InvoiceRequest
		err error
	}
	out := make(chan result, 2)
	for range 2 {
		go func() { defer wg.Done(); <-start; v, e := s.Create(ctx, u.ID, input); out <- result{v, e} }()
	}
	close(start)
	wg.Wait()
	close(out)
	var inv *InvoiceRequest
	var denied int
	for r := range out {
		if r.err != nil {
			require.Equal(t, "INVOICE_DAILY_LIMIT", infraerrors.Reason(r.err))
			denied++
		} else {
			inv = r.inv
		}
	}
	require.Equal(t, 1, denied)
	require.NotNil(t, inv)
	require.ElementsMatch(t, []int64{a.ID, usd.ID}, inv.SourceOrderIDs)
	require.Nil(t, inv.Applicant)
	adm, err := s.Get(ctx, 0, inv.ID)
	require.NoError(t, err)
	require.Equal(t, u.Username, adm.Applicant.Username)
	require.Equal(t, u.Notes, adm.Applicant.Notes)
	require.Equal(t, 123.45, adm.Applicant.TotalRecharged)
	require.Equal(t, map[string]string{"CNY": "620.00", "USD": "800.00"}, adm.Applicant.PaidRecharges)
	for _, term := range []string{u.Email, u.Username, h.Name, "#" + fmt.Sprint(usd.ID)} {
		rows, _, err := s.List(ctx, 0, "", 0, 0, 0, 20, InvoiceListFilter{Search: term})
		require.NoError(t, err)
		require.Contains(t, invoiceRequestIDs(rows), inv.ID)
	}
	page, err := s.EligibleOrders(ctx, u.ID, "CNY", 0, 0)
	require.NoError(t, err)
	pageAvailable := map[int64]string{}
	for _, order := range page.Orders {
		pageAvailable[order.ID] = order.Available
	}
	require.Equal(t, "300.00", pageAvailable[b.ID])
	require.Equal(t, "620.00", pageAvailable[usd.ID])
	pay := &PaymentService{entClient: db}
	_, err = pay.changeRefundWithInvoiceCheck(ctx, usd, 621, func(*dbent.Client) (int, error) { return 1, nil })
	require.Equal(t, "INVOICE_REFUND_RESERVED", infraerrors.Reason(err))
	_, err = pay.changeRefundWithInvoiceCheck(ctx, usd, 620, func(*dbent.Client) (int, error) { return 1, nil })
	require.NoError(t, err)
	require.ErrorIs(t, s.RemoveRejected(ctx, other.ID, inv.ID, 0), errInvoiceChanged)
	_, err = s.Reject(ctx, other.ID, inv.ID, 0, "资料待更正")
	require.NoError(t, err)
	require.NoError(t, s.RemoveRejected(ctx, other.ID, inv.ID, 0))
	_, err = s.Get(ctx, u.ID, inv.ID)
	require.ErrorIs(t, err, errInvoiceNotFound)
	var events int
	require.NoError(t, invoiceRow(ctx, db, "SELECT COUNT(*) FROM invoice_events WHERE invoice_id=$1 AND kind='removed'", []any{inv.ID}, &events))
	require.Equal(t, 1, events)
	tpl.Policy = &InvoicePolicy{Minimum: "500", DailyLimit: 8}
	require.NoError(t, s.SaveTemplate(ctx, tpl))
	start = make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			limited := input
			limited.OrderIDs = []int64{a.ID, b.ID}
			_, e := s.Create(ctx, u.ID, limited)
			results <- e
		}()
	}
	close(start)
	success := 0
	for range 2 {
		if e := <-results; e == nil {
			success++
		} else {
			require.Contains(t, []string{"INVOICE_ORDER_UNAVAILABLE", "INVOICE_AMOUNT_EXCEEDED"}, infraerrors.Reason(e))
		}
	}
	require.Equal(t, 1, success)
	foreign.Status = OrderStatusPartiallyRefunded
	_, err = db.PaymentOrder.UpdateOneID(foreign.ID).SetStatus(foreign.Status).SetAmount(1400).SetRefundAmount(400).Save(ctx)
	require.NoError(t, err)
	eligible, err := s.EligibleOrders(ctx, other.ID, "CNY", 0, 0)
	require.NoError(t, err)
	require.Equal(t, "500.00", eligible.Orders[0].Available)
	initial, err := s.Stats(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE invoice_requests SET status='awaiting_delivery',invoice_number='test-issued' WHERE user_id=$1 AND status='pending_review'`, u.ID)
	require.NoError(t, err)
	after, err := s.Stats(ctx)
	require.NoError(t, err)
	require.NotEqual(t, initial.IssuedAmounts["CNY"], after.IssuedAmounts["CNY"])
	// Drive both public service operations against the same paid order. The
	// refund request only changes local state and never calls a payment provider.
	provider, err := db.PaymentProviderInstance.Create().SetProviderKey(payment.TypeAlipay).
		SetName("invoice-refund-test").SetConfig("{}").SetEnabled(true).
		SetAllowUserRefund(true).SetRefundEnabled(true).Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.PaymentProviderInstance.DeleteOneID(provider.ID).Exec(ctx) })
	for _, order := range []string{"invoice first", "refund first", "concurrent"} {
		t.Run(order, func(t *testing.T) {
			owner := addUser()
			first := invoiceTestOrder(t, db, owner, 320, "CNY")
			second := invoiceTestOrder(t, db, owner, 300, "CNY")
			_, err := db.PaymentOrder.UpdateOneID(second.ID).
				SetOrderType(payment.OrderTypeBalance).SetProviderInstanceID(fmt.Sprint(provider.ID)).
				SetProviderSnapshot(map[string]any{"currency": "CNY", "provider_instance_id": fmt.Sprint(provider.ID), "provider_key": payment.TypeAlipay}).Save(ctx)
			require.NoError(t, err)
			app := InvoiceApplication{Header: InvoiceHeader{Kind: "personal", Name: "合单", Email: owner.Email},
				Currency: "CNY", Amount: "500.00", OrderIDs: []int64{first.ID, second.ID}}
			payments := &PaymentService{entClient: db, userRepo: &mockUserRepo{getByIDUser: &User{Balance: 620}}}
			apply := func() error { _, err := s.Create(ctx, owner.ID, app); return err }
			refund := func() error { return payments.RequestRefund(ctx, second.ID, owner.ID, "refund test") }
			var invoiceErr, refundErr error
			switch order {
			case "invoice first":
				invoiceErr = apply()
				require.NoError(t, invoiceErr)
				refundErr = refund()
			case "refund first":
				refundErr = refund()
				require.NoError(t, refundErr)
				invoiceErr = apply()
			case "concurrent":
				start := make(chan struct{})
				refundDone := make(chan error, 1)
				go func() { <-start; refundDone <- refund() }()
				close(start)
				invoiceErr = apply()
				refundErr = <-refundDone
			}
			stored, err := db.PaymentOrder.Get(ctx, second.ID)
			require.NoError(t, err)
			var invoices int
			require.NoError(t, invoiceRow(ctx, db, "SELECT COUNT(*) FROM invoice_requests WHERE user_id=$1", []any{owner.ID}, &invoices))
			if invoiceErr == nil {
				require.Equal(t, "INVOICE_REFUND_RESERVED", infraerrors.Reason(refundErr))
				require.Equal(t, OrderStatusCompleted, stored.Status)
				require.Equal(t, 1, invoices)
			} else {
				require.NoError(t, refundErr)
				require.Equal(t, "INVOICE_ORDER_UNAVAILABLE", infraerrors.Reason(invoiceErr))
				require.Equal(t, OrderStatusRefundRequested, stored.Status)
				require.Zero(t, invoices)
			}
		})
	}

}
func TestInvoiceBillingOrdersPostgres(t *testing.T) {
	dsn := os.Getenv("INVOICE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires isolated migrated PostgreSQL")
	}
	driver, err := entsql.Open(dialect.Postgres, dsn)
	require.NoError(t, err)
	db := dbent.NewClient(dbent.Driver(driver))
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	addUser := func() *dbent.User {
		user, err := db.User.Create().SetEmail(uuid.NewString() + "@example.test").SetPasswordHash("invoice-test").Save(ctx)
		require.NoError(t, err)
		t.Cleanup(func() {
			cleanup := context.Background()
			_, _ = db.ExecContext(cleanup, "DELETE FROM invoice_requests WHERE user_id=$1", user.ID)
			_, _ = db.ExecContext(cleanup, "DELETE FROM invoice_recharge_credits WHERE user_id=$1", user.ID)
			_, _ = db.ExecContext(cleanup, "DELETE FROM redeem_codes WHERE used_by=$1", user.ID)
			_, _ = db.ExecContext(cleanup, "DELETE FROM payment_orders WHERE user_id=$1", user.ID)
			_ = db.User.DeleteOneID(user.ID).Exec(cleanup)
		})
		return user
	}
	user, other := addUser(), addUser()
	redeemCode := func() string {
		code, err := GenerateRedeemCode()
		require.NoError(t, err)
		return code
	}
	online := invoiceTestOrder(t, db, user, 180, "USD")
	online, err = db.PaymentOrder.UpdateOneID(online.ID).SetRechargeCode(redeemCode()).Save(ctx)
	require.NoError(t, err)
	subscription := invoiceTestOrder(t, db, user, 170, "USD")
	require.NoError(t, db.PaymentOrder.UpdateOneID(subscription.ID).SetOrderType(payment.OrderTypeSubscription).Exec(ctx))
	rmb := invoiceTestOrder(t, db, user, 600, "CNY")
	addCredit := func(owner int64, code, kind, source, amount string, delayed bool) int64 {
		var id int64
		status := "used"
		if delayed {
			status = "unused"
		}
		require.NoError(t, invoiceRow(ctx, db, `INSERT INTO redeem_codes(code,type,value,status,used_by,used_at,credit_source)
VALUES($1,$2,$3::numeric,$4::text,CASE WHEN $4='used' THEN $5::bigint END,CASE WHEN $4='used' THEN NOW() END,$6) RETURNING id`,
			[]any{code, kind, amount, status, owner, source}, &id))
		if delayed {
			_, err := db.ExecContext(ctx, "UPDATE redeem_codes SET status='used', used_at=NOW(), used_by=$1 WHERE id=$2", owner, id)
			require.NoError(t, err)
		}
		return id
	}
	addCredit(user.ID, online.RechargeCode, "balance", "redeem", "180", false)
	redeem := addCredit(user.ID, redeemCode(), "balance", "redeem", "142.259", true)
	manual := addCredit(user.ID, redeemCode(), "admin_balance", "manual", "123.75", false)
	gift := addCredit(user.ID, redeemCode(), "admin_balance", "gift", "700", false)
	onAccount := addCredit(user.ID, redeemCode(), "admin_balance", "on_account", "700", false)
	deduction := addCredit(user.ID, redeemCode(), "admin_balance", "manual", "-12.5", false)
	subRedeem := addCredit(user.ID, redeemCode(), "subscription", "legacy", "30", false)
	_, err = db.ExecContext(ctx, "UPDATE redeem_codes SET subscription_snapshot=$2::jsonb, validity_days=30 WHERE id=$1",
		subRedeem, `{"name":"本地订阅"}`)
	require.NoError(t, err)
	addCredit(user.ID, redeemCode(), "concurrency", "legacy", "3", false)
	addCredit(user.ID, redeemCode(), "admin_concurrency", "legacy", "4", false)
	addCredit(user.ID, redeemCode(), "admin_rpm", "legacy", "60", false)
	foreign := addCredit(other.ID, redeemCode(), "balance", "redeem", "700", false)

	s := &InvoiceService{db: db, settings: NewSettingService(newMockSettingRepo(), nil)}
	require.NoError(t, s.settings.settingRepo.Set(ctx, SettingBalanceRechargeMult, "0.14"))
	template := InvoiceTemplate{Enabled: true, SellerName: "本地财务", ItemName: "服务", Policy: &InvoicePolicy{Minimum: "500", DailyLimit: 8}}
	require.NoError(t, s.SaveTemplate(ctx, template))
	orders, err := s.BillingOrders(ctx, user.ID, BillingOrderQuery{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, 9, orders.Total)
	available := map[int64]string{}
	activity := map[int64]BillingOrder{}
	for _, order := range orders.Items {
		if order.fundingID == 0 {
			activity[order.ID] = order
			require.Empty(t, order.Available)
			require.Empty(t, order.AmountCNY)
			require.Nil(t, order.InvoiceID)
		} else {
			available[order.fundingID] = order.Available
		}
	}
	require.Equal(t, map[int64]string{online.ID: "1285.71", subscription.ID: "1214.28", rmb.ID: "600.00", -redeem: "1016.13", -manual: "883.92"}, available)
	require.Len(t, activity, 4)
	require.Equal(t, BillingSourceBalanceGift, activity[gift].Source)
	require.Equal(t, BillingSourceOnAccount, activity[onAccount].Source)
	require.Equal(t, BillingSourceBalanceDebit, activity[deduction].Source)
	require.Equal(t, "-12.5", activity[deduction].Amount)
	require.Equal(t, BillingSourceSubscriptionRedeem, activity[subRedeem].Source)
	require.Equal(t, "本地订阅", activity[subRedeem].Description)
	require.NotNil(t, activity[subRedeem].SubscriptionDays)
	require.EqualValues(t, 30, *activity[subRedeem].SubscriptionDays)
	credits, err := s.BillingOrders(ctx, user.ID, BillingOrderQuery{
		Source: BillingSourceBalanceGift, Search: fmt.Sprintf("R-%d", gift), Page: 1, PageSize: 1,
	})
	require.NoError(t, err)
	require.Equal(t, 1, credits.Total)
	require.Equal(t, gift, credits.Items[0].ID)
	filtered, err := s.BillingOrders(ctx, user.ID, BillingOrderQuery{Search: fmt.Sprintf("R-%d", redeem), Source: BillingSourceRedeem, Page: 1, PageSize: 1})
	require.NoError(t, err)
	require.Equal(t, 1, filtered.Total)
	require.Equal(t, BillingSourceRedeem, filtered.Items[0].Source)
	require.Equal(t, "USD", filtered.Items[0].Currency)
	require.Equal(t, "142.259", filtered.Items[0].Amount)
	require.Equal(t, "1016.13", filtered.Items[0].AmountCNY)

	input := InvoiceApplication{
		OrderIDs: []int64{online.ID, subscription.ID, rmb.ID}, RedeemIDs: []int64{redeem, manual}, Amount: "5000.04", Currency: "CNY",
		Header: InvoiceHeader{Kind: "personal", Name: "合并开票验收", Email: user.Email},
	}
	for _, failed := range []struct {
		redeemIDs      []int64
		amount, reason string
	}{
		{[]int64{redeem, manual}, "5000.05", "INVOICE_AMOUNT_EXCEEDED"},
		{[]int64{redeem, foreign}, "600", "INVOICE_ORDER_UNAVAILABLE"},
		{[]int64{redeem, redeem}, "500", "INVOICE_ORDER"},
	} {
		bad := input
		bad.RedeemIDs, bad.Amount = failed.redeemIDs, failed.amount
		_, err := s.Create(ctx, user.ID, bad)
		require.Equal(t, failed.reason, infraerrors.Reason(err))
	}
	inv, err := s.Create(ctx, user.ID, input)
	require.NoError(t, err)
	require.Equal(t, "CNY", inv.Currency)
	require.Equal(t, "5000.04", inv.RequestedAmount)
	require.ElementsMatch(t, []int64{online.ID, subscription.ID, rmb.ID}, inv.SourceOrderIDs)
	require.ElementsMatch(t, []int64{redeem, manual}, inv.SourceRedeemIDs)
	_, err = db.ExecContext(ctx, "DELETE FROM redeem_codes WHERE id=$1", redeem)
	require.NoError(t, err)
	locked, err := s.BillingOrders(ctx, user.ID, BillingOrderQuery{Source: BillingSourceRedeem, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, 1, locked.Total)
	require.Empty(t, locked.Items[0].Available)
	require.NotNil(t, locked.Items[0].InvoiceID)
	require.Equal(t, inv.ID, *locked.Items[0].InvoiceID)
	require.NoError(t, s.settings.settingRepo.Set(ctx, SettingBalanceRechargeMult, "0.2"))
	_, err = s.Create(ctx, user.ID, input)
	require.Equal(t, "INVOICE_ORDER_UNAVAILABLE", infraerrors.Reason(err))
	_, err = s.Reject(ctx, other.ID, inv.ID, inv.Version, "请更新抬头")
	require.NoError(t, err)
	released, err := s.BillingOrders(ctx, user.ID, BillingOrderQuery{Source: BillingSourceRedeem, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, "711.29", released.Items[0].Available)
}

func invoiceRequestIDs(items []*InvoiceRequest) []int64 {
	ids := make([]int64, len(items))
	for i, r := range items {
		ids[i] = r.ID
	}
	return ids
}
