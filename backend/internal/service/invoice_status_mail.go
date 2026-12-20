package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/google/uuid"
)

const (
	invoiceApplicantAudience = "applicant"
	invoiceFinanceAudience   = "finance"
)

type invoiceStatusNotices struct{ applicant, finance string }

func invoiceNoticesFor(kind, status string) invoiceStatusNotices {
	switch kind {
	case "submitted":
		return invoiceStatusNotices{"申请已收到，等待财务审核", "收到新发票申请，请审核"}
	case "preview":
		return invoiceStatusNotices{applicant: "票面预览已就绪，请核对并确认"}
	case "revision":
		return invoiceStatusNotices{"修改意见已收到，等待财务处理", "申请人提出了修改意见，请更新票面"}
	case "rejected":
		return invoiceStatusNotices{applicant: "申请已退回，请查看原因"}
	case "confirmed":
		if status == invoicePayment {
			return invoiceStatusNotices{applicant: "票面已确认，请支付税费"}
		}
		return invoiceStatusNotices{"票面已确认，等待财务开票", "票面已确认，无需等待税费，请办理开票"}
	case "paid", "paid_balance":
		return invoiceStatusNotices{"税费已支付，等待财务开票", "税费已到账，请办理开票"}
	case "sent":
		// 申请人已收到带附件的正式发票邮件，不再发一封进度通知。
		return invoiceStatusNotices{finance: "发票邮件已发送，办理完成"}
	case "smtp_send_failed", "attachment_unavailable":
		return invoiceStatusNotices{"发票暂未发出，请查看进度或联系财务", "发票邮件未能发出，请检查邮件设置或补传附件"}
	case "resend_smtp_send_failed", "resend_attachment_unavailable":
		return invoiceStatusNotices{"发票补发未完成，请联系财务", "发票邮件补发未完成，请检查邮件设置和附件"}
	default:
		return invoiceStatusNotices{}
	}
}

// 发票状态、办理记录和通知入队同事务提交；真实发信不在事务内。
func invoiceStatusEvent(ctx context.Context, q *dbent.Client, id, actorID int64, kind, note, status string) error {
	notices := invoiceNoticesFor(kind, status)
	if notices == (invoiceStatusNotices{}) {
		return invoiceEvent(ctx, q, id, actorID, kind, note)
	}
	_, err := q.ExecContext(ctx, `WITH event AS (
		INSERT INTO invoice_events(invoice_id,actor_id,kind,note) VALUES($1,NULLIF($2::bigint,0),$3,$4)
		RETURNING id,invoice_id
	)
	INSERT INTO invoice_status_mail_jobs(event_id,audience,invoice_status,invoice_version)
	SELECT e.id, a.audience, i.status, i.version FROM event e JOIN invoice_requests i ON i.id=e.invoice_id
	CROSS JOIN (VALUES ('applicant', $5::boolean), ('finance', $6::boolean)) a(audience,enabled)
	WHERE a.enabled`, id, actorID, kind, note, notices.applicant != "", notices.finance != "")
	return err
}

type invoiceStatusMailJob struct {
	eventID, invoiceID                   int64
	audience, kind, status, email, lease string
	attempts                             int
	current                              bool
}

func (s *InvoiceService) claimStatusMail(ctx context.Context) (invoiceStatusMailJob, error) {
	job := invoiceStatusMailJob{lease: uuid.NewString()}
	err := invoiceRow(ctx, s.db, `WITH candidate AS (
		SELECT event_id,audience FROM invoice_status_mail_jobs WHERE next_attempt_at<=NOW() AND expires_at>NOW()
		ORDER BY next_attempt_at,event_id,audience LIMIT 1 FOR UPDATE SKIP LOCKED
	), claimed AS (
		UPDATE invoice_status_mail_jobs j SET lease=$1,next_attempt_at=NOW()+INTERVAL '3 minutes',attempts=j.attempts+1
		FROM candidate c WHERE (j.event_id,j.audience)=(c.event_id,c.audience) RETURNING j.*
	)
	SELECT j.event_id,e.invoice_id,j.audience,e.kind,j.invoice_status,COALESCE(i.header->>'email',''),j.attempts,
		i.removed_at IS NULL AND i.status=j.invoice_status AND i.version=j.invoice_version
	FROM claimed j JOIN invoice_events e ON e.id=j.event_id JOIN invoice_requests i ON i.id=e.invoice_id`,
		[]any{job.lease}, &job.eventID, &job.invoiceID, &job.audience, &job.kind, &job.status, &job.email, &job.attempts, &job.current)
	return job, err
}

func (s *InvoiceService) finishStatusMail(ctx context.Context, job invoiceStatusMailJob, retry bool) error {
	if retry && job.attempts < invoiceMailMaxAttempts {
		_, err := s.db.ExecContext(ctx, `UPDATE invoice_status_mail_jobs SET next_attempt_at=$4,lease=NULL
		WHERE event_id=$1 AND audience=$2 AND lease=$3`, job.eventID, job.audience, job.lease, time.Now().Add(invoiceMailRetryDelays[job.attempts-1]))
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM invoice_status_mail_jobs WHERE event_id=$1 AND audience=$2 AND lease=$3`, job.eventID, job.audience, job.lease)
	return err
}

func (s *InvoiceService) financeInvoiceMailbox(ctx context.Context, configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		return normalizeInvoiceEmail(configured)
	}
	if s.users == nil {
		return "", nil
	}
	admin, err := s.users.GetFirstAdmin(ctx)
	if errors.Is(err, ErrUserNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	address, _ := normalizeInvoiceEmail(admin.Email)
	return address, nil
}

func invoiceStatusMailLink(base string, invoiceID int64, finance bool) string {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	query := url.Values{"request": {strconv.FormatInt(invoiceID, 10)}}
	if finance {
		u = u.JoinPath("admin/orders/invoices")
	} else {
		u = u.JoinPath("orders")
		query.Set("tab", "invoices")
	}
	u.RawQuery, u.Fragment, u.ForceQuery = query.Encode(), "", false
	return u.String()
}

func (s *InvoiceService) sendStatusMail(config *SMTPConfig, job invoiceStatusMailJob, financeEmail, site, base string) error {
	if !job.current || job.attempts > invoiceMailMaxAttempts {
		return nil
	}
	applicant, _ := normalizeInvoiceEmail(job.email)
	notices := invoiceNoticesFor(job.kind, job.status)
	finance := job.audience == invoiceFinanceAudience
	sameAddress := applicant != "" && strings.EqualFold(applicant, financeEmail)
	to, message, path := applicant, notices.applicant, "我的发票"
	if finance {
		if sameAddress && job.kind == "sent" {
			return nil
		}
		to, message, path = financeEmail, notices.finance, "财务管理 → 发票管理"
	} else if sameAddress && notices.finance != "" {
		return nil
	}
	if to == "" || message == "" {
		return nil
	}
	subject := fmt.Sprintf("[%s] 发票申请 #%d · %s", site, job.invoiceID, message)
	body := fmt.Sprintf("<p>发票申请 #%d：%s。</p>", job.invoiceID, html.EscapeString(message))
	if link := invoiceStatusMailLink(base, job.invoiceID, finance); link != "" {
		body += `<p><a href="` + html.EscapeString(link) + `">查看发票进度</a></p>`
	} else {
		body += "<p>请登录站点，进入「" + path + "」查看详情。</p>"
	}
	return s.email.SendEmailWithConfig(config, to, subject, body)
}

func (s *InvoiceService) runStatusMail(ctx context.Context) {
	if s.email == nil {
		return
	}
	var due bool
	err := invoiceRow(ctx, s.db, `WITH expired AS (DELETE FROM invoice_status_mail_jobs WHERE expires_at<=NOW())
	SELECT EXISTS(SELECT 1 FROM invoice_status_mail_jobs WHERE next_attempt_at<=NOW() AND expires_at>NOW())`, nil, &due)
	if err != nil {
		slog.Warn("read invoice status mail queue", "error", err)
		return
	}
	if !due {
		return
	}
	config, err := s.email.GetSMTPConfig(ctx)
	// 未配 SMTP 时先保留近期待发通知，不消耗重试次数。
	if err != nil || config == nil || config.From == "" {
		return
	}
	tpl, err := s.Template(ctx)
	if err != nil {
		slog.Warn("read invoice mail settings")
		return
	}
	finance, err := s.financeInvoiceMailbox(ctx, tpl.FinanceEmail)
	if err != nil {
		slog.Warn("resolve invoice finance mailbox")
		return
	}
	site, base := s.settings.GetSiteName(ctx), s.settings.GetFrontendURL(ctx)
	for range 10 {
		if ctx.Err() != nil {
			return
		}
		job, err := s.claimStatusMail(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return
		}
		if err != nil {
			slog.Warn("claim invoice status mail", "error", err)
			return
		}
		retry := s.sendStatusMail(config, job, finance, site, base) != nil
		if retry {
			slog.Warn("invoice status mail attempt failed", "invoice_id", job.invoiceID, "event_id", job.eventID, "audience", job.audience, "attempt", job.attempts)
		}
		if err := s.finishStatusMail(ctx, job, retry); err != nil {
			slog.Warn("complete invoice status mail job", "event_id", job.eventID, "error", err)
			return
		}
	}
}
