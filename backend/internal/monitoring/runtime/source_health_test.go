package runtime

import (
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/incidents"
	"github.com/MACOS-DO/sub4api/internal/monitoring/sources"
	"github.com/MACOS-DO/sub4api/internal/monitoring/store"
	"github.com/stretchr/testify/require"
)

func TestGatewaySourceHealth(t *testing.T) {
	now := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	fresh := func(name string, age time.Duration) domain.Cursor {
		return domain.Cursor{Source: name, LastSuccess: now.Add(-age), Quality: domain.Fresh}
	}
	local := fresh("gateway.new", time.Second)
	old := fresh("gateway.old", 82*time.Hour)
	stalePeer := fresh("gateway.peer", 3*time.Minute)
	db := fresh("postgres.usage", 10*time.Second)
	evidence := []sources.EvidenceSource{&sources.Postgres{View: "usage"}}
	peer := store.GatewayPresence{Source: stalePeer.Source, Started: now.Add(-time.Hour), Seen: now}
	classify := func(cursors []domain.Cursor, live ...store.GatewayPresence) sourceHealth {
		return (sourceSet{local: local.Source, evidence: evidence}).classify(cursors, live, now)
	}
	t.Run("rebuild preserves raw cursors and all active replicas", func(t *testing.T) {
		recent := fresh("gateway.legacy", 2*time.Minute)
		raw := []domain.Cursor{old, local, db, recent}
		v := classify(raw)
		require.Equal(t, []domain.Cursor{local, db, recent}, v.active)
		require.Equal(t, map[string]bool{old.Source: true}, v.retired)
		require.Empty(t, v.overdue)
		require.True(t, incidents.SourcesFresh(v.active, now))
		require.Equal(t, old, raw[0])
	})
	t.Run("live peer with broken collector never retires", func(t *testing.T) {
		for _, age := range []time.Duration{0, heartbeatTTL} {
			p := peer
			p.Seen = now.Add(-age)
			raw := []domain.Cursor{local, db, stalePeer}
			v := classify(raw, p)
			require.Empty(t, v.retired)
			require.True(t, v.overdue[p.Source])
			require.Equal(t, domain.Stale, v.active[2].Quality)
			require.Equal(t, domain.Fresh, raw[2].Quality)
			require.False(t, incidents.SourcesFresh(v.active, now))
		}
	})
	t.Run("restarting does not reopen old outages before the first successful poll", func(t *testing.T) {
		boot := store.GatewayPresence{Source: local.Source, Started: now, Seen: now}
		localBeforeRestart := fresh(local.Source, 5*time.Minute)
		v := (sourceSet{local: local.Source, started: now, evidence: evidence}).classify([]domain.Cursor{local, db, old}, nil, now)
		require.False(t, incidents.SourcesFresh(v.active, now), "上个进程留下的最近成功不能替代新进程的首次采集")
		require.Empty(t, v.overdue)
		v = classify([]domain.Cursor{localBeforeRestart, db, old}, boot)
		require.False(t, incidents.SourcesFresh(v.active, now))
		require.Empty(t, v.overdue)
		v = classify([]domain.Cursor{db, old}, boot)
		require.False(t, incidents.SourcesFresh(v.active, now))
		require.Empty(t, v.overdue)
		partial := local
		partial.Quality = domain.Partial
		v = classify([]domain.Cursor{db, partial, old}, boot)
		require.False(t, incidents.SourcesFresh(v.active, now))
		require.Empty(t, v.overdue)
	})
	t.Run("peer that never produced a cursor also retires", func(t *testing.T) {
		p := peer
		p.Seen = now.Add(-5 * time.Minute)
		v := classify([]domain.Cursor{local, db}, p)
		require.True(t, v.retired[p.Source])
		require.True(t, incidents.SourcesFresh(v.active, now))
	})
	t.Run("expiration and rejoin", func(t *testing.T) {
		p := peer
		p.Seen = now.Add(-3 * time.Minute)
		v := classify([]domain.Cursor{local, db, stalePeer}, p)
		require.True(t, v.retired[p.Source])
		require.True(t, incidents.SourcesFresh(v.active, now))
		joined := fresh(p.Source, time.Second)
		joined.Quality = domain.Partial
		v = classify([]domain.Cursor{local, db, joined}, peer)
		require.Empty(t, v.retired)
		require.False(t, incidents.SourcesFresh(v.active, now))
		joined.Quality = domain.Fresh
		require.True(t, incidents.SourcesFresh(classify([]domain.Cursor{local, db, joined}, peer).active, now))
	})
	t.Run("no current gateway or missing database cannot report complete", func(t *testing.T) {
		for _, rows := range [][]domain.Cursor{
			{}, {old, db}, {fresh("gateway.peer", 0), db}, {local}, {local, fresh(db.Source, 3*time.Minute)},
			{fresh(local.Source, 3*time.Minute), db}, {local, db, {Source: old.Source, Quality: domain.Stale}},
			{local, db, {Source: "gateway", Quality: domain.Fresh, LastSuccess: old.LastSuccess}},
		} {
			require.False(t, incidents.SourcesFresh(classify(rows).active, now))
		}
		v := classify([]domain.Cursor{db, old})
		require.Empty(t, v.retired)
		v = classify([]domain.Cursor{local, db}, peer)
		require.True(t, v.overdue[peer.Source])
		require.False(t, incidents.SourcesFresh(v.active, now))
	})
	t.Run("reconcile and notification keep separate intervals", func(t *testing.T) {
		v := classify([]domain.Cursor{db, local, fresh("notification", 24*time.Hour), fresh("postgres.usage.reconcile", time.Hour)})
		require.True(t, incidents.SourcesFresh(v.active, now))
		require.Empty(t, v.overdue)
		v = classify([]domain.Cursor{db, local, fresh("postgres.usage.reconcile", 3*time.Hour)})
		require.False(t, incidents.SourcesFresh(v.active, now))
		require.True(t, v.overdue["postgres.usage.reconcile"])
	})
}
