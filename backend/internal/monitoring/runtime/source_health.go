package runtime

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/incidents"
	"github.com/MACOS-DO/sub4api/internal/monitoring/sources"
	"github.com/MACOS-DO/sub4api/internal/monitoring/store"
)

const (
	heartbeatInterval = 20 * time.Second
	heartbeatTTL      = 90 * time.Second
)

// 此处只构造读视图，不修改持久游标、BootID、历史观测或证据。
type sourceHealth struct {
	active  []domain.Cursor
	retired map[string]bool
	overdue map[string]bool
}

type sourceSet struct {
	local    string
	started  time.Time
	evidence []sources.EvidenceSource
}

func (n *Native) sourceSet() sourceSet {
	return sourceSet{local: sources.GatewayName(n.Instance), started: n.startedAt, evidence: n.Evidence}
}

func (n *Native) heartbeat(ctx context.Context) {
	n.loop(ctx, heartbeatInterval, func(ctx context.Context) {
		call, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		err := n.Store.RecordGatewayPresence(call, store.GatewayPresence{Source: sources.GatewayName(n.Instance), Started: n.startedAt, Seen: time.Now().UTC()})
		n.Health.Record("gateway_presence", time.Now(), err)
	})
}

func (set sourceSet) read(ctx context.Context, s *store.Store, now time.Time) (sourceHealth, error) {
	cursors, err := s.Cursors(ctx)
	if err != nil {
		return sourceHealth{}, err
	}
	peers, err := s.GatewayPresences(ctx)
	if err != nil {
		return sourceHealth{}, err
	}
	return set.classify(cursors, peers, now), nil
}

func (set sourceSet) classify(cursors []domain.Cursor, peers []store.GatewayPresence, now time.Time) sourceHealth {
	view := sourceHealth{active: make([]domain.Cursor, 0, len(cursors)), retired: map[string]bool{}, overdue: map[string]bool{}}
	required := map[string]bool{set.local: true}
	for _, src := range set.evidence {
		required[src.Name()] = true
	}
	presence := make(map[string]store.GatewayPresence, len(peers))
	missing := maps.Clone(required)
	for _, p := range peers {
		presence[p.Source] = p
		missing[p.Source] = true
		if now.Sub(p.Seen) <= heartbeatTTL {
			required[p.Source] = true
		}
	}
	// 第一轮评估可能先于心跳落库。同名旧进程的成功游标不代表本进程已完成采集。
	if !set.started.IsZero() {
		presence[set.local] = store.GatewayPresence{Source: set.local, Started: set.started, Seen: now}
	}
	hasLocal := slices.ContainsFunc(cursors, func(c domain.Cursor) bool {
		return c.Source == set.local && c.Quality == domain.Fresh && !incidents.SourceOverdue(c, now) &&
			!c.LastSuccess.Before(presence[set.local].Started)
	})
	// 首次采集前就退出的副本也可能已有 M01，需要按同一规则判定退役。
	for _, c := range cursors {
		delete(missing, c.Source)
	}
	if len(missing) > 0 {
		cursors = slices.Clone(cursors)
		for _, name := range slices.Sorted(maps.Keys(missing)) {
			cursors = append(cursors, domain.Cursor{Source: name, Quality: domain.Stale})
		}
	}
	for _, c := range cursors {
		p := presence[c.Source]
		expired := incidents.SourceOverdue(c, now)
		legacy := !required[c.Source] && strings.HasPrefix(c.Source, "gateway.") && expired &&
			(!c.LastSuccess.IsZero() || (!p.Seen.IsZero() && now.Sub(p.Seen) > incidents.SourceTimeout))
		// 本机尚未接管时仍阻止恢复，但不要在每次重启时重开旧告警。
		if legacy && hasLocal {
			view.retired[c.Source] = true
			continue
		}
		if c.Source != "notification" && (expired || c.LastSuccess.Before(p.Started)) {
			if c.Quality == domain.Fresh {
				c.Quality = domain.Stale
			}
			if !legacy && overdueSinceStart(c, p, now) {
				view.overdue[c.Source] = true
			}
		}
		view.active = append(view.active, c)
	}
	return view
}

func overdueSinceStart(c domain.Cursor, p store.GatewayPresence, now time.Time) bool {
	if !p.Started.IsZero() {
		return now.Sub(p.Started) > incidents.SourceTimeout
	}
	return !c.LastSuccess.IsZero()
}

// 当其他来源不完整时，采集器发出的一次性恢复事件可能已被跳过。
// 只有同一来源在故障之后确实成功采集，才可以重新提供这份恢复证据。
func (v sourceHealth) gatewayRecoveries(active []domain.Incident, site string) []domain.Observation {
	var recovered []domain.Observation
	for _, i := range active {
		if i.Rule != "M01" || !strings.HasPrefix(i.Scope, "gateway.") {
			continue
		}
		for _, c := range v.active {
			if c.Source != i.Scope || c.Quality != domain.Fresh || !c.LastSuccess.After(i.LastFault) {
				continue
			}
			recovered = append(recovered, domain.Observation{
				Schema: domain.SchemaVersion, Site: site, Source: "monitor", TaskID: c.Source,
				EventID: fmt.Sprintf("heartbeat:%s:%d", c.Source, c.LastSuccess.UnixNano()),
				Kind:    "source.recovered", Quality: domain.Fresh, OccurredAt: c.LastSuccess, ObservedAt: c.LastSuccess,
			})
			break
		}
	}
	return recovered
}
