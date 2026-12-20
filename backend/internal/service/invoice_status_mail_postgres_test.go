//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestInvoiceStatusMailPostgres(t *testing.T) {
	dsn := os.Getenv("INVOICE_STATUS_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("INVOICE_STATUS_TEST_POSTGRES_DSN is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = base.Close() })
	schema := "invoice_status_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = base.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		require.NoError(t, err)
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		dsn = u.String()
	} else {
		dsn += " search_path=" + schema
	}
	driver, err := entsql.Open(dialect.Postgres, dsn)
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(driver))
	t.Cleanup(func() { _ = client.Close() })
	_, err = client.ExecContext(ctx, `CREATE TABLE users(id bigint PRIMARY KEY);
		CREATE TABLE payment_orders(id bigint PRIMARY KEY,user_id bigint,created_at timestamptz,amount numeric,
		pay_amount numeric,refund_amount numeric,provider_snapshot jsonb,status text,order_type text);
		INSERT INTO users(id) VALUES (1);`)
	require.NoError(t, err)
	for _, file := range []string{"294_invoicing.sql", "296_invoice_order_allocations.sql", "310_invoice_status_mail_jobs.sql"} {
		raw, err := migrations.FS.ReadFile(file)
		require.NoError(t, err)
		_, err = client.ExecContext(ctx, string(raw))
		require.NoError(t, err)
	}
	settings := newMockSettingRepo()
	require.NoError(t, settings.Set(ctx, SettingKeyFrontendURL, "https://billing.example.test/"))
	sender := &invoiceRecordedMail{}
	svc := &InvoiceService{db: client, settings: NewSettingService(settings, nil), email: sender}
	tpl := InvoiceTemplate{FinanceEmail: "  finance@example.test  "}
	require.NoError(t, svc.SaveTemplate(ctx, tpl))
	stored, err := svc.Template(ctx)
	require.NoError(t, err)
	require.Equal(t, "finance@example.test", stored.FinanceEmail)
	require.Error(t, svc.SaveTemplate(ctx, InvoiceTemplate{FinanceEmail: "Finance <finance@example.test>"}))

	var id int64
	require.NoError(t, invoiceRow(ctx, client, `INSERT INTO invoice_requests(user_id,header,requested_minor,currency)
		VALUES (1,'{"email":"recipient@example.test","tax_id":"PRIVATE-TAX-ID"}',50000,'CNY') RETURNING id`, nil, &id))
	require.NoError(t, invoiceEvent(ctx, client, id, 1, "submitted", "旧记录"))
	countJobs := func() int {
		t.Helper()
		var count int
		require.NoError(t, invoiceRow(ctx, client, `SELECT COUNT(*) FROM invoice_status_mail_jobs`, nil, &count))
		return count
	}
	rollback := errors.New("rollback")
	require.ErrorIs(t, invoiceTx(ctx, client, func(q *dbent.Client) error {
		if err := invoiceStatusEvent(ctx, q, id, 1, "submitted", "", invoicePending); err != nil {
			return err
		}
		return rollback
	}), rollback)
	require.Zero(t, countJobs(), "历史事件与回滚均不应触发通知")
	require.NoError(t, invoiceStatusEvent(ctx, client, id, 1, "submitted", "", invoicePending))
	svc.runStatusMail(ctx)
	var attempts int
	require.NoError(t, invoiceRow(ctx, client, `SELECT SUM(attempts) FROM invoice_status_mail_jobs`, nil, &attempts))
	require.Zero(t, attempts, "SMTP 未配置时不能消耗重试次数")
	require.Equal(t, 2, countJobs())

	sender.config = &SMTPConfig{Host: "localhost", From: "billing@example.test"}
	sender.failTo = "finance@example.test"
	svc.runStatusMail(ctx)
	require.Len(t, sender.notices, 1)
	require.Equal(t, "recipient@example.test", sender.notices[0].to)
	require.Contains(t, sender.notices[0].body, "/orders?request=1&amp;tab=invoices")
	require.NotContains(t, sender.notices[0].body, "PRIVATE-TAX-ID")
	require.Equal(t, 1, countJobs())
	_, err = client.ExecContext(ctx, `UPDATE invoice_status_mail_jobs SET next_attempt_at=NOW()`)
	require.NoError(t, err)
	svc.runStatusMail(ctx)
	svc.runStatusMail(ctx)
	require.Len(t, sender.notices, 2, "重试只发送上一次未完成的收件方")
	require.Equal(t, "finance@example.test", sender.notices[1].to)
	require.Contains(t, sender.notices[1].body, "/admin/orders/invoices?request=1")
	require.Zero(t, countJobs())

	transition := func(status, kind string) {
		t.Helper()
		require.NoError(t, invoiceTx(ctx, client, func(q *dbent.Client) error {
			if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,version=version+1,
				header=jsonb_set(header,'{email}','"updated@example.test"') WHERE id=$1`, id, status); err != nil {
				return err
			}
			return invoiceStatusEvent(ctx, q, id, 1, kind, "私密备注", status)
		}))
	}
	transition(invoicePreview, "preview")
	transition(invoiceRejected, "rejected")
	svc.runStatusMail(ctx)
	require.Len(t, sender.notices, 3, "过时的票面提醒不得再发")
	require.Equal(t, "updated@example.test", sender.notices[2].to)
	require.Contains(t, sender.notices[2].subject, "申请已退回")
	require.NotContains(t, sender.notices[2].body, "私密备注")

	_, err = client.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,mail_lease='delivery-lease' WHERE id=$1`, id, invoiceDelivery)
	require.NoError(t, err)
	require.NoError(t, svc.finishDelivery(ctx, invoiceMailJob{id: id, lease: "delivery-lease"}, "", false))
	svc.runStatusMail(ctx)
	require.Len(t, sender.notices, 4)
	require.Equal(t, "finance@example.test", sender.notices[3].to, "正式附件已发出，不另给申请人发完成提醒")
	require.Contains(t, sender.notices[3].subject, "办理完成")

	require.NoError(t, svc.SaveTemplate(ctx, InvoiceTemplate{FinanceEmail: "UPDATED@example.test"}))
	transition(invoiceIssue, "paid_balance")
	svc.runStatusMail(ctx)
	require.Len(t, sender.notices, 5, "申请人和财务同一邮箱时只发送一次")
	require.Contains(t, sender.notices[4].subject, "税费已到账")
	require.Zero(t, countJobs())
}
