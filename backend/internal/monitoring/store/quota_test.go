package store_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/detectors"
	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/incidents"
	"github.com/MACOS-DO/sub4api/internal/monitoring/store"
	"github.com/MACOS-DO/sub4api/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestQuotaSnapshotsPostgres(t *testing.T) {
	dsn := os.Getenv("OPS_MONITOR_STORE_TEST_DSN")
	if dsn == "" {
		t.Skip("需要独立的本地 OPS_MONITOR_STORE_TEST_DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	s := store.New(db)
	manager := &incidents.Manager{Store: s}
	cfg, err := s.Config(ctx)
	require.NoError(t, err)
	site := uuid.NewString()
	start := time.Now().UTC().Truncate(time.Millisecond)
	var after int64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT COALESCE(max(seq),0) FROM ops_monitor_observations").Scan(&after))
	var fingerprint string
	poll := func(minute int, remaining float64, want int) *domain.Incident {
		t.Helper()
		at := start.Add(time.Duration(minute) * time.Minute)
		o := domain.Observation{Schema: 1, Site: site, Source: "postgres.balances", UserID: 1, EventID: fmt.Sprintf("%s:%d", site, minute),
			Kind: "quota.snapshot", Reason: "balance", OccurredAt: at, ObservedAt: at, Quality: domain.Fresh, Metrics: map[string]float64{"remaining": remaining}}
		cursor := domain.Cursor{Source: o.Source, Quality: domain.Fresh, LastSuccess: at}
		require.NoError(t, s.Ingest(ctx, []domain.Observation{o}, cursor))
		rows, next, err := s.Page(ctx, after, 100)
		require.NoError(t, err)
		require.Len(t, rows, want)
		after = next
		active, err := s.ActiveIncidents(ctx)
		require.NoError(t, err)
		for _, f := range detectors.Evaluate(rows, at, cfg, active...) {
			if f.Rule == "Q01" {
				fingerprint = fmt.Sprintf("%s:v%d", f.Fingerprint, f.RuleVersion)
				require.NoError(t, manager.Apply(ctx, f, cfg, at))
			}
		}
		i, err := s.Incident(ctx, fingerprint)
		require.NoError(t, err)
		require.NotNil(t, i)
		return i
	}
	first := poll(0, 0, 1)
	require.Equal(t, "firing", first.Status)
	require.NoError(t, manager.Control(ctx, first.ID, "ack", "test", uuid.NewString(), first.Revision, time.Time{}, "", start.Add(time.Second)))
	poll(1, 0, 0)
	// 模拟重启，内存去重记录丢失后，持久化状态仍然生效。
	manager = &incidents.Manager{Store: store.New(db)}
	poll(2, 0, 0)
	last := poll(15, 0, 1)
	require.True(t, last.LastFault.Equal(start.Add(15*time.Minute)))
	require.True(t, last.Acknowledged)
	require.Equal(t, 1, last.Count)
	history, err := s.IncidentHistory(ctx, first.ID, 0, 10, "observations")
	require.NoError(t, err)
	require.Len(t, history.Items, 1)
	hits, err := s.EvidenceHits(ctx, first.ID, start)
	require.NoError(t, err)
	require.Len(t, hits, 1)
	recovered := poll(16, 5, 1)
	require.Equal(t, "resolved", recovered.Status)
	require.Equal(t, first.ID, recovered.ID)
	reopened := poll(17, 0, 1)
	require.Equal(t, "firing", reopened.Status)
	require.NotEqual(t, first.ID, reopened.ID)
	poll(17, 0, 0)
}
