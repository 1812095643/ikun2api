package runtime

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/incidents"
	"github.com/MACOS-DO/sub4api/internal/monitoring/store"
	"github.com/MACOS-DO/sub4api/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type lifecycleClock struct{ at time.Time }

func (c *lifecycleClock) Now() time.Time { return c.at }

func TestGatewayLifecyclePostgres(t *testing.T) {
	dsn := os.Getenv("OPS_MONITOR_TEST_DSN")
	if dsn == "" {
		t.Skip("需要独立的本地 OPS_MONITOR_TEST_DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	// 每次使用唯一测试 schema，不读取其他测试的游标或事件。
	schema := "monitor_" + uuid.New().String()[:8]
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() {
		_, e := db.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, e)
	}()
	_, err = db.ExecContext(ctx, "SET search_path TO "+schema)
	require.NoError(t, err)
	for _, name := range []string{"282_ops_monitor_embedded.sql", "284_ops_monitor_incident_requests.sql"} {
		raw, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, string(raw))
		require.NoError(t, err)
	}
	s := store.New(db)
	now := time.Now().UTC()
	clock := &lifecycleClock{at: now}
	n := &Native{Instance: "new", Store: s}
	n.Health.Record("gateway.new", now, nil)
	old := domain.Cursor{Source: "gateway.old", Quality: domain.Fresh, LastSuccess: now.Add(-82 * time.Hour), BootID: "previous", Watermark: "42"}
	current := domain.Cursor{Source: "gateway.new", Quality: domain.Fresh, LastSuccess: now, BootID: "current"}
	require.NoError(t, s.Ingest(ctx, nil, old))
	require.NoError(t, s.Ingest(ctx, nil, current))
	snap, err := n.Snapshot(ctx)
	require.NoError(t, err)
	require.Equal(t, true, snap["complete"], "已退役的旧容器不应阻止当前健康判定")
	e := Evaluator{sources: n.sourceSet(), Store: s, Clock: clock, Manager: &incidents.Manager{Store: s}, lastRetention: now}
	require.NoError(t, e.Poll(ctx))
	rows, err := s.ActiveIncidents(ctx)
	require.NoError(t, err)
	require.Empty(t, rows)
	saved, err := s.Cursor(ctx, old.Source)
	require.NoError(t, err)
	require.Equal(t, old, saved)
	require.Equal(t, []domain.Cursor{current}, snap["sources"])

	// 即使游标停滞，仍在独立续约的副本必须报警；随后下线只归档其来源事件。
	presence := store.GatewayPresence{Source: old.Source, Started: now.Add(-time.Hour), Seen: now}
	require.NoError(t, s.RecordGatewayPresence(ctx, presence))
	cfg, err := s.Config(ctx)
	require.NoError(t, err)
	gap := domain.Observation{Schema: domain.SchemaVersion, Site: cfg.Site, Source: "monitor", TaskID: old.Source, EventID: "previous-gap", Kind: "source.unavailable", Quality: domain.Fresh, OccurredAt: now, ObservedAt: now}
	require.NoError(t, s.Ingest(ctx, []domain.Observation{gap}, old))
	require.NoError(t, e.Poll(ctx))
	rows, err = s.ActiveIncidents(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	alert := rows[0]
	require.Equal(t, "M01", alert.Rule)
	require.Equal(t, old.Source, alert.Scope)
	require.Equal(t, "firing", alert.Status)
	other := domain.Incident{ID: uuid.NewString(), Fingerprint: uuid.NewString(), Rule: "L02", Status: "firing", Scope: "request:old", LastFault: now.Add(-3 * time.Hour), LastSeen: now.Add(-3 * time.Hour)}
	require.NoError(t, s.SaveIncident(ctx, other, nil))
	clock.at = now.Add(30 * time.Second)
	require.NoError(t, e.Poll(ctx))
	check := func(id, status, closedBy string) {
		t.Helper()
		item, err := s.Incident(ctx, id)
		require.NoError(t, err)
		require.NotNil(t, item)
		require.Equal(t, status, item.Status)
		require.Equal(t, closedBy, item.ClosedBy)
	}
	check(other.ID, "firing", "")
	clock.at = now.Add(4 * time.Minute)
	current.LastSuccess = clock.at
	require.NoError(t, s.Ingest(ctx, nil, current))
	require.NoError(t, e.Poll(ctx))
	check(alert.ID, "closed", "retired")
	check(other.ID, "closed", "quiet")
	require.NoError(t, e.Poll(ctx))
	rows, err = s.ActiveIncidents(ctx)
	require.NoError(t, err)
	require.Empty(t, rows)
	saved, err = s.Cursor(ctx, old.Source)
	require.NoError(t, err)
	require.Equal(t, old, saved)
	// 新进程恢复时，窗口内仍有已归档的旧故障。回放不能把退役改成恢复。
	clock.at = clock.at.Add(10 * time.Second)
	presence.Started, presence.Seen = clock.at, clock.at
	require.NoError(t, s.RecordGatewayPresence(ctx, presence))
	old.BootID, old.LastSuccess = "returned", clock.at
	recovery := domain.Observation{Schema: domain.SchemaVersion, Site: cfg.Site, Source: "monitor", TaskID: old.Source, EventID: "rejoined", Kind: "source.recovered", Quality: domain.Fresh, OccurredAt: clock.at, ObservedAt: clock.at}
	require.NoError(t, s.Ingest(ctx, []domain.Observation{recovery}, old))
	require.NoError(t, e.Poll(ctx))
	check(alert.ID, "closed", "retired")
	// 相同实例名再次停采，告警可重新建立，恢复时使用实际采集时间。
	clock.at = clock.at.Add(3 * time.Minute)
	current.LastSuccess = clock.at
	require.NoError(t, s.Ingest(ctx, nil, current))
	presence.Seen = clock.at
	require.NoError(t, s.RecordGatewayPresence(ctx, presence))
	require.NoError(t, e.Poll(ctx))
	rows, err = s.ActiveIncidents(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	rejoined := rows[0]
	require.NotEqual(t, alert.ID, rejoined.ID)
	clock.at = clock.at.Add(10 * time.Second)
	old.LastSuccess = clock.at
	require.NoError(t, s.Ingest(ctx, nil, old))
	require.NoError(t, e.Poll(ctx))
	check(rejoined.ID, "resolved", "")
	check(alert.ID, "closed", "retired")
	var deliveries int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM ops_monitor_notification_outbox").Scan(&deliveries))
	require.Zero(t, deliveries)

	// 本机和数据库即使一起停采，也不能当作可退役副本忽略。
	clock.at = clock.at.Add(3 * time.Minute)
	dbSource := domain.Cursor{Source: "postgres.usage", Quality: domain.Fresh, LastSuccess: current.LastSuccess}
	require.NoError(t, s.Ingest(ctx, nil, dbSource))
	require.NoError(t, e.Poll(ctx))
	rows, err = s.ActiveIncidents(ctx)
	require.NoError(t, err)
	var scopes []string
	for _, row := range rows {
		require.Equal(t, "M01", row.Rule)
		require.Equal(t, "firing", row.Status)
		scopes = append(scopes, row.Scope)
	}
	require.ElementsMatch(t, []string{current.Source, dbSource.Source}, scopes)

	// 使用真实心跳循环，确认无需采集成功即可登记，并能随上下文取消。
	worker := &Native{Store: s, Instance: "live", startedAt: time.Now().UTC()}
	hbCtx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	go func() { defer close(done); worker.heartbeat(hbCtx) }()
	require.Eventually(t, func() bool { return worker.Health.Snapshot(time.Now()).Ready }, 5*time.Second, 10*time.Millisecond)
	stop()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("心跳循环未随取消退出")
	}
	peers, err := s.GatewayPresences(ctx)
	require.NoError(t, err)
	require.Len(t, peers, 2)
	require.Equal(t, "gateway.live", peers[0].Source)
	require.Equal(t, worker.startedAt, peers[0].Started)
	require.False(t, peers[0].Seen.Before(peers[0].Started))
}
