//go:build unit

package service

import (
	"context"
	"errors"
	"os"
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
