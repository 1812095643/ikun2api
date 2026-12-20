package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"sync"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/google/uuid"
)

type invoiceMailer interface {
	sendEmailWithAttachment(context.Context, string, string, string, emailAttachment) error
	GetSMTPConfig(context.Context) (*SMTPConfig, error)
	SendEmailWithConfig(*SMTPConfig, string, string, string) error
}

func invoiceFileType(data []byte) (string, error) {
	if len(data) == 0 || len(data) > InvoiceMaxFileSize {
		return "", infraerrors.BadRequest("INVOICE_FILE_SIZE", "请选择不超过 8 MB 的发票文件")
	}
	switch kind := http.DetectContentType(data); kind {
	case "application/pdf", "image/png", "image/jpeg", "image/webp":
		return kind, nil
	default:
		return "", infraerrors.BadRequest("INVOICE_FILE_TYPE", "发票附件支持 PDF、PNG、JPG 或 WEBP")
	}
}

func (s *InvoiceService) Upload(ctx context.Context, adminID, id int64, number string, data []byte) (*InvoiceRequest, error) {
	if !checkInvoiceText(&number, 64, true) {
		return nil, infraerrors.BadRequest("INVOICE_NUMBER", "请填写发票号码（最多 64 字）")
	}
	kind, err := invoiceFileType(data)
	if err != nil {
		return nil, err
	}
	err = invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		inv, err := loadInvoice(ctx, q, 0, id, true)
		if err != nil {
			return err
		}
		if inv.ConfirmedAt == nil || inv.Preview == nil || (inv.Status != invoiceIssue && inv.Status != invoiceDeliveryFailed) {
			return errInvoiceChanged
		}
		expires := time.Now().Add(invoiceFileTTL)
		if _, err := q.ExecContext(ctx, `INSERT INTO invoice_files(invoice_id,content_type,content,expires_at) VALUES($1,$2,$3,$4)
ON CONFLICT(invoice_id) DO UPDATE SET content_type=EXCLUDED.content_type,content=EXCLUDED.content,expires_at=EXCLUDED.expires_at`, id, kind, data, expires); err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET invoice_number=$2,attachment_expires_at=$3,status=$4,
mail_next_at=NOW(),mail_attempts=0,mail_error=NULL,mail_lease=NULL,updated_at=NOW() WHERE id=$1`, id, number, expires, invoiceDelivery); err != nil {
			return err
		}
		return invoiceEvent(ctx, q, id, adminID, "uploaded", "")
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, 0, id)
}

func (s *InvoiceService) Resend(ctx context.Context, userID, id int64) (*InvoiceRequest, error) {
	err := invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		inv, err := loadInvoice(ctx, q, userID, id, true)
		if err != nil {
			return err
		}
		if inv.Status != invoiceCompleted || inv.SentAt == nil {
			return errInvoiceChanged
		}
		if inv.ResendRequestedAt != nil {
			return infraerrors.Conflict("INVOICE_RESEND_USED", "这张发票已提交过补发，请查看邮件或联系客服")
		}
		var fileExists bool
		if err := invoiceRow(ctx, q, `SELECT EXISTS(SELECT 1 FROM invoice_files WHERE invoice_id=$1 AND expires_at>NOW())`, []any{id}, &fileExists); err != nil {
			return err
		}
		if !fileExists {
			return infraerrors.Conflict("INVOICE_FILE_EXPIRED", "附件已超出 3 天保留期限，请联系客服取回原票")
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET resend_requested_at=NOW(),mail_next_at=NOW(),
mail_attempts=0,mail_error=NULL,mail_lease=NULL,updated_at=NOW() WHERE id=$1`, id); err != nil {
			return err
		}
		return invoiceEvent(ctx, q, id, userID, "resend_requested", "")
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

const invoiceMailMaxAttempts = 5

var invoiceMailRetryDelays = [...]time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

type invoiceMailJob struct {
	id                   int64
	lease, email, number string
	resend               bool
	attempts             int
}

func (s *InvoiceService) RunDelivery(ctx context.Context) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM invoice_files WHERE expires_at<=NOW()`); err != nil {
		slog.Warn("invoice file cleanup", "error", err)
		return
	}
	for range 10 {
		job, err := s.claimDelivery(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return
		}
		if err != nil {
			slog.Warn("claim invoice mail", "error", err)
			return
		}
		if err := s.deliver(ctx, job); err != nil {
			slog.Warn("write invoice mail result", "invoice_id", job.id, "error", err)
			return
		}
	}
}

func (s *InvoiceService) claimDelivery(ctx context.Context) (invoiceMailJob, error) {
	job := invoiceMailJob{lease: uuid.NewString()}
	// 租约比一次 SMTP 发送的超时长；多进程只会有一个领取同一封邮件。
	err := invoiceRow(ctx, s.db, `WITH candidate AS (
SELECT id FROM invoice_requests WHERE mail_next_at<=NOW() ORDER BY mail_next_at,id LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE invoice_requests i SET mail_lease=$1,mail_next_at=NOW()+INTERVAL '3 minutes',mail_attempts=mail_attempts+1
FROM candidate WHERE i.id=candidate.id
RETURNING i.id,i.preview->'header'->>'email',i.invoice_number,i.sent_at IS NOT NULL,i.mail_attempts`,
		[]any{job.lease}, &job.id, &job.email, &job.number, &job.resend, &job.attempts)
	return job, err
}

func (s *InvoiceService) deliver(ctx context.Context, job invoiceMailJob) error {
	var data []byte
	var kind string
	err := invoiceRow(ctx, s.db, `SELECT content_type,content FROM invoice_files WHERE invoice_id=$1 AND expires_at>NOW()`, []any{job.id}, &kind, &data)
	missing := errors.Is(err, sql.ErrNoRows)
	result := ""
	switch {
	case missing:
		result = "attachment_unavailable"
	case err != nil:
		return err
	default:
		ext := map[string]string{"application/pdf": ".pdf", "image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp"}[kind]
		label := "电子发票"
		if job.resend {
			label = "电子发票补发"
		}
		subject := fmt.Sprintf("%s · 申请 #%d", label, job.id)
		body := fmt.Sprintf("<p>您好，您的电子发票（发票号码：%s）见附件。</p><p>请下载并妥善保存。如有疑问，请联系站点客服。</p>", html.EscapeString(job.number))
		file := emailAttachment{filename: fmt.Sprintf("invoice-%d%s", job.id, ext), contentType: kind, content: data}
		if err := s.email.sendEmailWithAttachment(ctx, job.email, subject, body, file); err != nil {
			// 不把 SMTP 原始返回或收件信息记入日志。
			result = "smtp_send_failed"
			slog.Warn("invoice smtp delivery attempt failed", "invoice_id", job.id, "attempt", job.attempts)
		}
	}
	return s.finishDelivery(ctx, job, result, missing)
}

func (s *InvoiceService) finishDelivery(ctx context.Context, job invoiceMailJob, result string, missing bool) error {
	return invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		kind := ""
		status := invoiceCompleted
		var exec sql.Result
		var err error
		switch {
		case result == "":
			exec, err = q.ExecContext(ctx, `UPDATE invoice_requests SET status=$3,
sent_at=COALESCE(sent_at,NOW()),resent_at=CASE WHEN $4 THEN NOW() ELSE resent_at END,
mail_next_at=NULL,mail_lease=NULL,mail_error=NULL,updated_at=NOW() WHERE id=$1 AND mail_lease=$2`, job.id, job.lease, invoiceCompleted, job.resend)
			kind = "sent"
			if job.resend {
				kind = "resent"
			}
		case !missing && job.attempts < invoiceMailMaxAttempts:
			delay := invoiceMailRetryDelays[job.attempts-1]
			exec, err = q.ExecContext(ctx, `UPDATE invoice_requests SET mail_next_at=$3,mail_lease=NULL,updated_at=NOW()
WHERE id=$1 AND mail_lease=$2`, job.id, job.lease, time.Now().Add(delay))
		default:
			status = invoiceDeliveryFailed
			if job.resend {
				status = invoiceCompleted
			}
			exec, err = q.ExecContext(ctx, `UPDATE invoice_requests SET status=$3,mail_next_at=NULL,mail_lease=NULL,
mail_error=$4,updated_at=NOW() WHERE id=$1 AND mail_lease=$2`, job.id, job.lease, status, result)
			kind = result
			if job.resend {
				kind = "resend_" + result
			}
		}
		if err != nil {
			return err
		}
		count, err := exec.RowsAffected()
		if err == nil && count > 0 && kind != "" {
			err = invoiceStatusEvent(ctx, q, job.id, 0, kind, "", status)
		}
		return err
	})
}

func (s *InvoiceService) StartWorker() func() {
	ctx, cancel := context.WithCancel(context.Background())
	var done sync.WaitGroup
	for _, run := range []func(context.Context){s.RunDelivery, s.runStatusMail} {
		done.Add(1)
		go func() {
			defer done.Done()
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for ctx.Err() == nil {
				run(ctx)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
	return func() { cancel(); done.Wait() }
}
