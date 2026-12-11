package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type claudeRiskTestRepo struct {
	mu          sync.Mutex
	accounts    map[int64]*Account
	writes      int
	failWrite   int
	rejectWrite int
}

func cloneRiskTestAccount(a *Account) *Account {
	copy := *a
	data, _ := json.Marshal(a.Extra)
	copy.Extra = nil
	_ = json.Unmarshal(data, &copy.Extra)
	return &copy
}

func (r *claudeRiskTestRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return cloneRiskTestAccount(r.accounts[id]), nil
}
func (r *claudeRiskTestRepo) ListClaudeCodeRiskAccounts(ctx context.Context) ([]Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var result []Account
	for _, a := range r.accounts {
		result = append(result, *cloneRiskTestAccount(a))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}
func (r *claudeRiskTestRepo) CompareAndSwapClaudeCodeRisk(_ context.Context, expected *Account, state *ClaudeCodeRisk) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.writes++
	if r.writes == r.failWrite {
		return false, errors.New("database unavailable")
	}
	if r.writes == r.rejectWrite {
		return false, nil
	}
	current := r.accounts[expected.ID]
	old, _ := json.Marshal(current.Extra[ClaudeCodeRiskExtraKey])
	want, _ := json.Marshal(expected.Extra[ClaudeCodeRiskExtraKey])
	var left, right any
	_ = json.Unmarshal(old, &left)
	_ = json.Unmarshal(want, &right)
	if !reflect.DeepEqual(left, right) {
		return false, nil
	}
	payload, _ := json.Marshal(state)
	var saved map[string]any
	_ = json.Unmarshal(payload, &saved)
	current.Extra[ClaudeCodeRiskExtraKey] = saved
	return true, nil
}

func riskTestAccount(id int64) *Account {
	return &Account{ID: id, Platform: PlatformAnthropic, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Extra: map[string]any{"unrelated": "keep", ClaudeCodeMonitorExtraKey: true}}
}

func TestClaudeCodeRiskIndependentRandomCadenceAndRestart(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: riskTestAccount(1), 2: riskTestAccount(2)}}
	calls := map[int64]int{}
	query := func(_ context.Context, id int64) (*ClaudeCodeFlags, error) {
		calls[id]++
		return &ClaudeCodeFlags{FetchedAt: now, Features: map[string]json.RawMessage{}}, nil
	}
	locks := &fakeLeaderLockCache{}
	m := newClaudeCodeRiskMonitor(repo, query, locks)
	t.Cleanup(m.stop)
	m.now = func() time.Time { return now }
	draws := []time.Duration{time.Hour, 8 * time.Hour, 3 * time.Hour}
	m.delay = func() (time.Duration, error) { value := draws[0]; draws = draws[1:]; return value, nil }
	require.NoError(t, m.runDue(context.Background()))
	first := decodeClaudeCodeRisk(repo.accounts[1].Extra)
	second := decodeClaudeCodeRisk(repo.accounts[2].Extra)
	require.Equal(t, now.Add(time.Hour), first.NextCheckAt)
	require.Equal(t, now.Add(8*time.Hour), second.NextCheckAt)
	require.NoError(t, m.runDue(context.Background()))
	require.Equal(t, map[int64]int{1: 1, 2: 1}, calls)

	// Manual A bypasses its due gate, consumes one draw, and does not touch B.
	now = now.Add(10 * time.Minute)
	_, err := m.check(context.Background(), 1, true)
	require.NoError(t, err)
	require.Equal(t, now.Add(3*time.Hour), decodeClaudeCodeRisk(repo.accounts[1].Extra).NextCheckAt)
	require.Equal(t, second, decodeClaudeCodeRisk(repo.accounts[2].Extra))
	require.Empty(t, draws)

	// A new monitor must use persisted due times without drawing new delays.
	restarted := newClaudeCodeRiskMonitor(repo, query, locks)
	t.Cleanup(restarted.stop)
	restarted.now = func() time.Time { return now }
	restarted.delay = func() (time.Duration, error) { t.Fatal("restart resampled a future schedule"); return 0, nil }
	require.NoError(t, restarted.runDue(context.Background()))
	require.Equal(t, map[int64]int{1: 2, 2: 1}, calls)
	// At the exact persisted due boundary only A is queried and rescheduled.
	now = decodeClaudeCodeRisk(repo.accounts[1].Extra).NextCheckAt
	restarted.delay = func() (time.Duration, error) { return 2 * time.Hour, nil }
	require.NoError(t, restarted.runDue(context.Background()))
	require.Equal(t, map[int64]int{1: 3, 2: 1}, calls)
}

func TestClaudeCodeRiskOnlyBooleanTrueMatches(t *testing.T) {
	for _, value := range []string{"true", "false", "null", "1", `"true"`, `{}`, ""} {
		t.Run(value, func(t *testing.T) {
			repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: riskTestAccount(1)}}
			repo.accounts[1].Extra[ClaudeCodeRiskExtraKey] = ClaudeCodeRisk{Status: "ok", Flagged: true, MatchedFlags: []string{"tengu_wiggly_dove"}}
			m := newClaudeCodeRiskMonitor(repo, func(context.Context, int64) (*ClaudeCodeFlags, error) {
				return &ClaudeCodeFlags{FetchedAt: time.Now(), Features: map[string]json.RawMessage{"tengu_wiggly_dove": json.RawMessage(value), "unlisted_risk": json.RawMessage("true")}}, nil
			}, &fakeLeaderLockCache{})
			t.Cleanup(m.stop)
			m.delay = func() (time.Duration, error) { return time.Hour, nil }
			_, err := m.check(context.Background(), 1, true)
			require.NoError(t, err)
			state := decodeClaudeCodeRisk(repo.accounts[1].Extra)
			require.Equal(t, value == "true", state.Flagged)
			require.Equal(t, "ok", state.Status)
			if state.Flagged {
				require.Equal(t, []string{"tengu_wiggly_dove"}, state.MatchedFlags)
			} else {
				require.Empty(t, state.MatchedFlags)
			}
		})
	}
}

func TestClaudeCodeRiskFailedQueryPreservesSuccessfulObservation(t *testing.T) {
	now := time.Now().UTC()
	a := riskTestAccount(1)
	checked := now.Add(-time.Hour)
	a.Extra[ClaudeCodeRiskExtraKey] = ClaudeCodeRisk{Status: "ok", Flagged: true, MatchedFlags: []string{"tengu_wiggly_dove"}, CheckedAt: &checked}
	repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: a}}
	calls := 0
	m := newClaudeCodeRiskMonitor(repo, func(context.Context, int64) (*ClaudeCodeFlags, error) {
		calls++
		return nil, errors.New("secret upstream body")
	}, &fakeLeaderLockCache{})
	t.Cleanup(m.stop)
	m.now = func() time.Time { return now }
	m.delay = func() (time.Duration, error) { return 5 * time.Hour, nil }
	_, err := m.check(context.Background(), 1, false)
	require.Error(t, err)
	state := decodeClaudeCodeRisk(a.Extra)
	require.Equal(t, "failed", state.Status)
	require.True(t, state.Flagged)
	require.Equal(t, []string{"tengu_wiggly_dove"}, state.MatchedFlags)
	require.True(t, state.CheckedAt.Equal(checked))
	require.Equal(t, now.Add(5*time.Hour), state.NextCheckAt)
	require.NotContains(t, state.LastError, "secret")
	require.NoError(t, m.runDue(context.Background()))
	require.Equal(t, 1, calls)
	require.Equal(t, "keep", a.Extra["unrelated"])
}

func TestClaudeCodeRiskErrorSafePersistence(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		fail, reject, wantCalls int
	}{
		{"reservation failure", 1, 0, 0}, {"reservation lost", 0, 1, 0},
		{"result failure", 2, 0, 1}, {"stale result", 0, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: riskTestAccount(1)}, failWrite: tc.fail, rejectWrite: tc.reject}
			calls := 0
			m := newClaudeCodeRiskMonitor(repo, func(context.Context, int64) (*ClaudeCodeFlags, error) {
				calls++
				return &ClaudeCodeFlags{FetchedAt: time.Now(), Features: map[string]json.RawMessage{"tengu_wiggly_dove": json.RawMessage("true")}}, nil
			}, &fakeLeaderLockCache{})
			t.Cleanup(m.stop)
			m.delay = func() (time.Duration, error) { return 4 * time.Hour, nil }
			_, err := m.check(context.Background(), 1, true)
			require.Error(t, err)
			require.Equal(t, tc.wantCalls, calls)
			state := decodeClaudeCodeRisk(repo.accounts[1].Extra)
			require.False(t, state.Flagged, "failed/stale publish cannot fabricate successful observation")
			if calls > 0 {
				require.Equal(t, "failed", state.Status)
				require.WithinDuration(t, state.LastAttemptAt.Add(4*time.Hour), state.NextCheckAt, 0)
				require.NoError(t, m.runDue(context.Background()))
				require.Equal(t, 1, calls, "persisted reservation prevents retry spam")
			}
		})
	}
}

func TestClaudeCodeRiskManualAndScheduledChecksDoNotOverlap(t *testing.T) {
	repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: riskTestAccount(1)}}
	entered := make(chan struct{})
	release := make(chan struct{})
	m := newClaudeCodeRiskMonitor(repo, func(context.Context, int64) (*ClaudeCodeFlags, error) {
		close(entered)
		<-release
		return &ClaudeCodeFlags{FetchedAt: time.Now(), Features: map[string]json.RawMessage{}}, nil
	}, &fakeLeaderLockCache{})
	t.Cleanup(m.stop)
	m.delay = func() (time.Duration, error) { return time.Hour, nil }
	done := make(chan error, 1)
	go func() { _, err := m.check(context.Background(), 1, false); done <- err }()
	<-entered
	_, err := m.check(context.Background(), 1, true)
	require.Error(t, err)
	close(release)
	require.NoError(t, <-done)
	require.Equal(t, 2, repo.writes)
}

func TestClaudeCodeRiskLockFailureNeverQueries(t *testing.T) {
	repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: riskTestAccount(1)}}
	m := newClaudeCodeRiskMonitor(repo, func(context.Context, int64) (*ClaudeCodeFlags, error) {
		t.Fatal("queried without account lease")
		return nil, nil
	}, &fakeLeaderLockCache{acquireErr: errors.New("redis unavailable")})
	t.Cleanup(m.stop)
	_, err := m.check(context.Background(), 1, true)
	require.Error(t, err)
	require.Zero(t, repo.writes)
}

func TestClaudeCodeRiskRandomDelayBounds(t *testing.T) {
	for range 16 {
		delay, err := randomClaudeRiskDelay()
		require.NoError(t, err)
		require.GreaterOrEqual(t, delay, time.Hour)
		require.LessOrEqual(t, delay, 8*time.Hour)
	}
}

func TestClaudeCodeRiskAutomaticChecksSkipDisabledAccounts(t *testing.T) {
	repo := &claudeRiskTestRepo{accounts: map[int64]*Account{}}
	for id := int64(1); id <= 7; id++ {
		repo.accounts[id] = riskTestAccount(id)
	}
	repo.accounts[1].Status = StatusDisabled
	repo.accounts[2].Status = StatusError
	repo.accounts[3].Platform = PlatformOpenAI
	repo.accounts[4].Type = AccountTypeAPIKey
	parent := int64(1)
	repo.accounts[5].ParentAccountID = &parent
	repo.accounts[6].Schedulable = false
	var queried []int64
	m := newClaudeCodeRiskMonitor(repo, func(_ context.Context, id int64) (*ClaudeCodeFlags, error) {
		queried = append(queried, id)
		return &ClaudeCodeFlags{FetchedAt: time.Now(), Features: map[string]json.RawMessage{}}, nil
	}, &fakeLeaderLockCache{})
	t.Cleanup(m.stop)
	require.NoError(t, m.runDue(context.Background()))
	require.Equal(t, []int64{7}, queried)
	_, err := m.check(context.Background(), 6, true)
	require.NoError(t, err)
	require.Equal(t, []int64{7, 6}, queried, "manual query is explicit opt-in for a paused account")
}

func TestClaudeCodeRiskStopCancelsAndPersistsAttempt(t *testing.T) {
	repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: riskTestAccount(1)}}
	entered := make(chan struct{})
	m := newClaudeCodeRiskMonitor(repo, func(ctx context.Context, _ int64) (*ClaudeCodeFlags, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}, &fakeLeaderLockCache{})
	m.delay = func() (time.Duration, error) { return 6 * time.Hour, nil }
	m.start()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("startup did not query unseen account")
	}
	done := make(chan struct{})
	go func() { m.stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not cancel check")
	}
	state := decodeClaudeCodeRisk(repo.accounts[1].Extra)
	require.Equal(t, "failed", state.Status)
	require.Equal(t, state.LastAttemptAt.Add(6*time.Hour), state.NextCheckAt)
	_, err := m.check(context.Background(), 1, true)
	require.ErrorIs(t, err, context.Canceled)
}

func TestClaudeCodeMonitorDisabledSkipsNetwork(t *testing.T) {
	a := riskTestAccount(1)
	delete(a.Extra, ClaudeCodeMonitorExtraKey)
	repo := &claudeRiskTestRepo{accounts: map[int64]*Account{1: a}}
	m := newClaudeCodeRiskMonitor(repo, func(context.Context, int64) (*ClaudeCodeFlags, error) {
		t.Fatal("unexpected outbound check")
		return nil, nil
	}, &fakeLeaderLockCache{})
	defer m.stop()
	require.NoError(t, m.runDue(context.Background()))
	require.Zero(t, repo.writes)
}
