package incidents

import (
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/stretchr/testify/require"
)

func TestReportClockAndRecovery(t *testing.T) {
	now := time.Now().UTC()
	cfg := domain.DefaultConfig()
	cfg.Shadow = false
	p := &domain.ReportPolicy{Agent: "zhengxiatou", Owner: 7, Targets: []string{"duty"}, RepeatMinutes: 10, Escalation: true, Recovery: true}
	cfg.Rules["S01"] = domain.RuleConfig{Enabled: true, Version: 1, Owner: "monitor", Mode: "agent", Report: p}
	i := domain.Incident{Rule: "S01", ID: "test", Status: "firing", Quality: domain.Fresh, Severity: "P1", LastFault: now, Revision: 1}
	require.Len(t, withReport(nil, &i, cfg, now), 1)
	require.True(t, i.LastNotified.IsZero())
	require.Empty(t, withReport(nil, &i, cfg, now))
	i.LastFault = now.Add(8 * time.Minute)
	require.Empty(t, reportDue(i, cfg, i.LastFault))
	require.Equal(t, "reminder", reportDue(i, cfg, now.Add(10*time.Minute)))
	i.Acknowledged = true
	require.Empty(t, reportDue(i, cfg, now.Add(10*time.Minute)))
	i.Severity = "P0"
	require.Equal(t, "escalated", reportDue(i, cfg, i.LastFault))
	i.SilencedUntil = now.Add(9 * time.Minute)
	require.Empty(t, reportDue(i, cfg, i.LastFault))
	cfg.Shadow = true
	require.Empty(t, reportDue(i, cfg, now.Add(10*time.Minute)))
	cfg.Shadow = false
	i.Status = "resolved"
	require.Empty(t, reportDue(i, cfg, now.Add(12*time.Minute)))
	at := i.LastFault.Add(quietBeforeResolve)
	require.Equal(t, "resolved", reportDue(i, cfg, at))
	require.Len(t, withReport(nil, &i, cfg, at), 1)
	require.Empty(t, withReport(nil, &i, cfg, at))
}
