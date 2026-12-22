package incidents

import (
	"fmt"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
)

// 普通通知与主动汇报使用独立时钟。门槛、静默、上下级归并和只记录模式仍由监控决定。
func reportDue(i domain.Incident, cfg domain.Config, now time.Time) string {
	r := cfg.Rule(i.Rule)
	p := r.Report
	if !r.Enabled || !r.Reporting() || p == nil || p.Owner <= 0 || cfg.Shadow || cfg.Owner(i.Rule, i.Scope, i.GroupID, i.Model) != "monitor" ||
		i.Quality != domain.Fresh || i.LegacyEventID != 0 || now.Before(i.SilencedUntil) || i.ParentID != "" || i.DigestOnly || i.Rule == "L02" || i.Rule == "Q04" {
		return ""
	}
	if i.Status == "resolved" {
		if p.Recovery && !i.RecoveryReported && i.ReportedAt != nil && now.Sub(i.LastFault) >= quietBeforeResolve && i.ClosedBy == "" {
			return "resolved"
		}
		return ""
	}
	if i.Status != "firing" || now.Sub(i.LastFault) > 10*time.Minute || i.LastFault.After(now) {
		return ""
	}
	if i.ReportedAt == nil || i.ReportedAt.Before(i.EpisodeStart) {
		if gated(i) && !thresholdMet(i) {
			return ""
		}
		return "firing"
	}
	if p.Escalation && i.Severity < i.ReportedSeverity {
		return "escalated"
	}
	if !i.Acknowledged && p.RepeatMinutes > 0 && now.Sub(*i.ReportedAt) >= time.Duration(p.RepeatMinutes)*time.Minute && i.LastFault.After(*i.ReportedAt) {
		return "reminder"
	}
	return ""
}

func withReport(ds []domain.Delivery, i *domain.Incident, cfg domain.Config, now time.Time) []domain.Delivery {
	trigger := reportDue(*i, cfg, now)
	if trigger == "" {
		return ds
	}
	p := cfg.Rule(i.Rule).Report
	i.ReportedAt = &now
	i.ReportedSeverity = i.Severity
	i.RecoveryReported = trigger == "resolved"
	// 专用状态不进入旧发送器，回退版本也不会把汇报当成普通告警再次发送。
	versions := map[string]int{}
	for _, id := range p.Targets {
		versions[id] = 0
	}
	return append(ds, domain.Delivery{
		ID: incidentID(fmt.Sprintf("report:%s:%d", i.ID, i.Revision)), IncidentID: i.ID, Revision: i.Revision,
		Kind: domain.ReportJob, Channel: "@assistant", Target: p.Agent, State: "report_pending", NextAttempt: now,
		Report: &domain.Report{TargetRevisions: versions, Agent: p.Agent, Trigger: trigger, PolicyHash: p.Digest(), Created: now},
	})
}
