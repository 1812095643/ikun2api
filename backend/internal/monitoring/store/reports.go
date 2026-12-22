package store

import (
	"context"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
)

func reportEvidence(i domain.Incident) domain.Incident {
	v := domain.Incident{ID: i.ID, Rule: i.Rule, RuleVersion: i.RuleVersion, Revision: i.Revision, FirstSeen: i.FirstSeen, LastSeen: i.LastSeen, Status: i.Status, Severity: i.Severity,
		RequestCount: i.RequestCount, AccountCount: i.AccountCount, UserCount: i.UserCount, GroupID: i.GroupID, Rate: i.Rate}
	if i.Sample != nil && i.Sample.AccountID > 0 {
		v.Sample = &domain.IncidentSample{AccountID: i.Sample.AccountID}
	}
	return v
}

func (s *Store) LeaseReport(ctx context.Context, agent string) (*domain.Delivery, error) {
	return s.lease(ctx, time.Now().UTC(), 2*time.Minute, domain.ReportJob, agent)
}

func (s *Store) LeaseSummary(ctx context.Context) (*domain.Delivery, error) {
	return s.lease(ctx, time.Now().UTC(), 2*time.Minute, domain.ReportSummary, "")
}

// 不追发停机期间的旧汇报；不明确平台是否已接收时只登记待核实。
func (s *Store) ExpireReports(ctx context.Context, now time.Time) error {
	// 回执最多保留七天，并按数量提前裁剪，避免高频通知积压在主站数据库。
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ops_monitor_notification_outbox WHERE id IN (
  SELECT id FROM ops_monitor_notification_outbox WHERE kind IN ('agent_report','agent_summary')
  AND state NOT IN ('report_pending','report_leased') ORDER BY next_attempt DESC,id DESC OFFSET 4096)`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE ops_monitor_notification_outbox SET
 state=CASE WHEN send_started_at>0 THEN 'uncertain' ELSE 'suppressed' END,
 body=body||jsonb_build_object('error_class',CASE WHEN send_started_at>0 THEN 'uncertain' ELSE 'report_expired' END)
 WHERE state IN ('report_pending','report_leased') AND lease_until<=$1 AND next_attempt<$2`, now.UnixMilli(), now.Add(-5*time.Minute).UnixMilli())
	return err
}

func (s *Store) ReportPolicy(ctx context.Context, d domain.Delivery) (*domain.ReportPolicy, error) {
	if d.Report == nil || time.Since(d.Report.Created) > 5*time.Minute || d.Report.Created.After(time.Now().Add(time.Minute)) {
		return nil, ErrConflict
	}
	cfg, err := s.Config(ctx)
	if err != nil {
		return nil, err
	}
	i, err := s.Incident(ctx, d.IncidentID)
	if err != nil {
		return nil, err
	}
	if i == nil || i.ParentID != "" || i.Rule != d.Payload.Rule || i.RuleVersion != d.Payload.RuleVersion || i.Revision < d.Revision ||
		i.LegacyEventID != 0 || cfg.Shadow || time.Now().Before(i.SilencedUntil) || cfg.Owner(i.Rule, i.Scope, i.GroupID, i.Model) != "monitor" ||
		i.Status == "closed" || i.Status == "superseded" || (i.Status == "resolved") != (d.Report.Trigger == "resolved") || d.Report.Trigger == "reminder" && i.Acknowledged {
		return nil, ErrConflict
	}
	r := cfg.Rule(i.Rule)
	if !r.Enabled || !r.Reporting() || r.Report == nil || r.Report.Digest() != d.Report.PolicyHash || r.Report.Agent != d.Report.Agent {
		return nil, ErrConflict
	}
	return r.Report, nil
}

func (s *Store) ReportTarget(ctx context.Context, id string) (channel string, revision int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT c.id,c.revision FROM ops_monitor_channels c JOIN ops_monitor_targets t ON c.id=t.channel_id WHERE t.id=$1 AND c.enabled AND t.enabled AND c.settings->>'allow_reports'='true'`, id).Scan(&channel, &revision)
	return
}
