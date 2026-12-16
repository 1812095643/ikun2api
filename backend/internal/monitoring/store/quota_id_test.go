package store

import (
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/stretchr/testify/require"
)

func TestQuotaSnapshotEvidenceIDTracksBalance(t *testing.T) {
	observedAt := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	observation := domain.Observation{
		Schema: 1, Site: "test", Source: "postgres.balances", EventID: "1:time-window",
		Kind: "quota.snapshot", OccurredAt: observedAt, Quality: domain.Fresh,
		UserID: 617, Metrics: map[string]float64{"remaining": 0, "frozen": 0},
	}
	original := newQuotaSnapshot(observation)
	retry := newQuotaSnapshot(observation)
	require.Equal(t, original.Body.EventID, retry.Body.EventID)

	observation.Metrics = map[string]float64{"remaining": 5, "frozen": 0}
	changed := newQuotaSnapshot(observation)
	require.NotEqual(t, original.Body.EventID, changed.Body.EventID)
	require.Regexp(t, `^quota:[0-9a-f]{64}$`, changed.Body.EventID)
}
