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
		t.Cleanup(func() { _ = client.User.DeleteOneID(u.ID).Exec(context.Background()) })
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

	approval := InvoiceApproval{Fee: "3.25", Preview: InvoicePreview{Header: h, SellerName: "示例公司", ItemName: "技术服务", InvoiceType: "电子发票", Tax: "25.11"}}
	result, err = invoices.Review(ctx, other.ID, id, approval)
	require.NoError(t, err)
	require.False(t, result.PlatformPays)
	require.Equal(t, "3750.11", result.Preview.Total)
	require.Equal(t, "3725.00", result.Preview.Subtotal)
	result, err = invoices.RequestRevision(ctx, owner.ID, id, 1, "修改金额", "revised@example.test", "3700.00")
	require.NoError(t, err)
	require.Equal(t, invoiceRevision, result.Status)
	approval.Version = 1
	result, err = invoices.Review(ctx, other.ID, id, approval)
	require.NoError(t, err)
	require.Equal(t, "3700.00", result.Preview.Total)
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
	require.Equal(t, 3.25, req.Amount)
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
	require.ErrorContains(t, payments.confirmPayment(ctx, order.ID, "test-payment", 3.24, "", nil), "amount mismatch")
	require.NoError(t, payments.confirmPayment(ctx, order.ID, "test-payment", 3.25, "", nil))
	require.NoError(t, payments.confirmPayment(ctx, order.ID, "test-payment", 3.25, "", nil))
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
	_, err = invoices.Review(ctx, other.ID, covered.ID, approval)
	require.NoError(t, err)
	covered, err = invoices.Confirm(ctx, owner.ID, covered.ID, 1)
	require.NoError(t, err)
	require.Equal(t, invoiceIssue, covered.Status)
	require.Nil(t, covered.PaymentOrderID)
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
	input := InvoiceApplication{Header: h, Currency: "CNY", Amount: "500.00", OrderIDs: []int64{a.ID, b.ID}}
	for _, tc := range []struct {
		ids            []int64
		amount, reason string
	}{{[]int64{a.ID, b.ID}, "499.99", "INVOICE_MINIMUM"}, {[]int64{a.ID, b.ID}, "620.01", "INVOICE_AMOUNT_EXCEEDED"}, {[]int64{a.ID, usd.ID}, "500", "INVOICE_ORDER_UNAVAILABLE"}, {[]int64{foreign.ID}, "500", "INVOICE_ORDER_UNAVAILABLE"}, {[]int64{a.ID, a.ID}, "500", "INVOICE_ORDER"}} {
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
	require.ElementsMatch(t, []int64{a.ID, b.ID}, inv.SourceOrderIDs)
	require.Nil(t, inv.Applicant)
	adm, err := s.Get(ctx, 0, inv.ID)
	require.NoError(t, err)
	require.Equal(t, u.Username, adm.Applicant.Username)
	require.Equal(t, u.Notes, adm.Applicant.Notes)
	require.Equal(t, 123.45, adm.Applicant.TotalRecharged)
	require.Equal(t, map[string]string{"CNY": "620.00", "USD": "800.00"}, adm.Applicant.PaidRecharges)
	for _, term := range []string{u.Email, u.Username, h.Name, "#" + fmt.Sprint(b.ID)} {
		rows, _, err := s.List(ctx, 0, "", 0, 0, 0, 20, InvoiceListFilter{Search: term})
		require.NoError(t, err)
		require.Contains(t, invoiceRequestIDs(rows), inv.ID)
	}
	page, err := s.EligibleOrders(ctx, u.ID, "CNY", 0, 0)
	require.NoError(t, err)
	require.Len(t, page.Orders, 1)
	require.Equal(t, "120.00", page.Orders[0].Available)
	pay := &PaymentService{entClient: db}
	_, err = pay.changeRefundWithInvoiceCheck(ctx, b, 121, func(*dbent.Client) (int, error) { return 1, nil })
	require.Equal(t, "INVOICE_REFUND_RESERVED", infraerrors.Reason(err))
	_, err = pay.changeRefundWithInvoiceCheck(ctx, b, 120, func(*dbent.Client) (int, error) { return 1, nil })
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
		go func() { <-start; _, e := s.Create(ctx, u.ID, input); results <- e }()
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
}
func invoiceRequestIDs(items []*InvoiceRequest) []int64 {
	ids := make([]int64, len(items))
	for i, r := range items {
		ids[i] = r.ID
	}
	return ids
}
