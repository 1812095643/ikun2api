package incidents

import (
	"context"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
)

const quietCardEdit = 24 * time.Hour

func QuietCloses(rule string) bool { return domain.QuietCloseAfter(rule) > 0 }

const SourceTimeout = 2 * time.Minute

func SourceOverdue(c domain.Cursor, now time.Time) bool {
	limit := SourceTimeout
	if strings.HasPrefix(c.Source, "postgres.") && strings.HasSuffix(c.Source, ".reconcile") {
		limit = 2 * time.Hour
	}
	return c.LastSuccess.IsZero() || now.Sub(c.LastSuccess) > limit
}

func SourcesFresh(cursors []domain.Cursor, now time.Time) bool {
	sources := 0
	for _, c := range cursors {
		if c.Source == "notification" {
			continue
		}
		sources++
		if SourceOverdue(c, now) || c.Quality != domain.Fresh {
			return false
		}
	}
	return sources > 0
}

func quietClosable(i domain.Incident, now time.Time) bool {
	after := domain.QuietCloseAfter(i.Rule)
	if i.Status == "resolved" || i.Status == "superseded" || i.Status == "closed" || after == 0 {
		return false
	}
	last := i.LastFault
	if last.IsZero() {
		last = i.LastSeen
	}
	return !last.IsZero() && now.Sub(last) >= after
}

// CloseInactive 仅在评估窗口完整时执行。来源退役不等于收到健康样本，
// 保留其事故历史，但不补发恢复通知，也不修改其他业务规则的关闭条件。
func (m *Manager) CloseInactive(ctx context.Context, cfg domain.Config, now time.Time, retired map[string]bool) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows, err := m.Store.ActiveIncidents(ctx)
	if err != nil {
		return 0, err
	}
	closed := 0
	for _, i := range rows {
		retiring := i.Rule == "M01" && strings.HasPrefix(i.Scope, "gateway.") && retired[i.Scope]
		if !retiring && !quietClosable(i, now) {
			continue
		}
		wasCarded := carded(i)
		i.Status = "closed"
		i.ResolvedAt = now
		i.ClosedBy = "quiet"
		if retiring {
			i.ClosedBy = "retired"
		}
		i.RecoveringSince = time.Time{}
		i.Revision++
		var ds []domain.Delivery
		if wasCarded && !retiring {
			// Marks the recovery as announced so Tick does not post "已恢复" for it.
			edit := now.Sub(i.LastNotified) <= quietCardEdit && !now.Before(i.LastNotified)
			i.LastNotified = now
			if edit && !i.DigestOnly && !now.Before(i.SilencedUntil) && cfg.Rule(i.Rule).Enabled {
				ds = route(i, "closed", cfg, now, false)
			}
		}
		if err = m.Store.SaveIncident(ctx, i, ds); err != nil {
			return closed, err
		}
		closed++
	}
	return closed, nil
}
