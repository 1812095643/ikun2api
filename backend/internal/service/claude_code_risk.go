package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/logger"
	"github.com/google/uuid"
)

const ClaudeCodeRiskExtraKey = "claude_code_risk"
const ClaudeCodeMonitorExtraKey = "claude_code_monitor_enabled"

// ClaudeCodeRisk is observation-only; it never changes account schedulability.
type ClaudeCodeRisk struct {
	Status        string     `json:"status"`
	Flagged       bool       `json:"flagged"`
	MatchedFlags  []string   `json:"matched_flags"`
	CheckedAt     *time.Time `json:"checked_at,omitempty"`
	LastAttemptAt time.Time  `json:"last_attempt_at"`
	NextCheckAt   time.Time  `json:"next_check_at"`
	LastError     string     `json:"last_error,omitempty"`
}

type claudeRiskAccounts interface {
	GetByID(context.Context, int64) (*Account, error)
	ListClaudeCodeRiskAccounts(context.Context) ([]Account, error)
	CompareAndSwapClaudeCodeRisk(context.Context, *Account, *ClaudeCodeRisk) (bool, error)
}
type claudeCodeRiskMonitor struct {
	accounts claudeRiskAccounts
	query    func(context.Context, int64) (*ClaudeCodeFlags, error)
	locks    LeaderLockCache
	now      func() time.Time
	delay    func() (time.Duration, error)
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	started  bool
	stopped  bool
	wg       sync.WaitGroup
}

func newClaudeCodeRiskMonitor(accounts claudeRiskAccounts, query func(context.Context, int64) (*ClaudeCodeFlags, error), locks LeaderLockCache) *claudeCodeRiskMonitor {
	ctx, cancel := context.WithCancel(context.Background())
	return &claudeCodeRiskMonitor{accounts: accounts, query: query, locks: locks, now: time.Now, delay: randomClaudeRiskDelay, ctx: ctx, cancel: cancel}
}

func randomClaudeRiskDelay() (time.Duration, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(7*time.Hour)+1))
	if err != nil {
		return 0, err
	}
	return time.Hour + time.Duration(n.Int64()), nil
}

func decodeClaudeCodeRisk(extra map[string]any) ClaudeCodeRisk {
	state := ClaudeCodeRisk{MatchedFlags: []string{}}
	data, err := json.Marshal(extra[ClaudeCodeRiskExtraKey])
	if err == nil {
		_ = json.Unmarshal(data, &state)
	}
	if state.MatchedFlags == nil {
		state.MatchedFlags = []string{}
	}
	return state
}

func claudeRiskEligible(a *Account) bool {
	return a != nil && a.Platform == PlatformAnthropic && a.Type == AccountTypeOAuth && a.ParentAccountID == nil
}

func claudeRiskAutoEligible(a *Account) bool {
	return claudeRiskEligible(a) && a.Status == StatusActive && a.Schedulable && a.Extra[ClaudeCodeMonitorExtraKey] == true
}

func (m *claudeCodeRiskMonitor) start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started || m.stopped {
		return
	}
	m.started = true
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if err := m.runDue(m.ctx); err != nil && m.ctx.Err() == nil {
				logger.LegacyPrintf("service.claude_code_risk", "scan failed")
			}
			select {
			case <-m.ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (m *claudeCodeRiskMonitor) stop() {
	m.mu.Lock()
	m.stopped = true
	m.cancel()
	m.mu.Unlock()
	m.wg.Wait()
}

func (m *claudeCodeRiskMonitor) runDue(ctx context.Context) error {
	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	accounts, err := m.accounts.ListClaudeCodeRiskAccounts(listCtx)
	cancel()
	if err != nil {
		return err
	}
	for i := range accounts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !claudeRiskAutoEligible(&accounts[i]) || m.now().Before(decodeClaudeCodeRisk(accounts[i].Extra).NextCheckAt) {
			continue
		}
		if _, err := m.check(ctx, accounts[i].ID, false); err != nil && ctx.Err() == nil {
			logger.LegacyPrintf("service.claude_code_risk", "check failed: account_id=%d", accounts[i].ID)
		}
	}
	return nil
}

// A durable reservation precedes outbound I/O. Crashes and failed result writes
// retain the randomized due time; a CAS rejects results from superseded attempts.
func (m *claudeCodeRiskMonitor) check(ctx context.Context, id int64, manual bool) (*ClaudeCodeFlags, error) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return nil, context.Canceled
	}
	m.wg.Add(1)
	m.mu.Unlock()
	defer m.wg.Done()
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	stopCancel := context.AfterFunc(m.ctx, cancel)
	defer stopCancel()
	if m.locks == nil {
		return nil, errors.New("cloud flags monitor lock unavailable")
	}
	owner := uuid.NewString()
	key := fmt.Sprintf("claude:code:risk:account:%d", id)
	lockCtx, lockCancel := context.WithTimeout(ctx, 2*time.Second)
	acquired, err := m.locks.TryAcquireLeaderLock(lockCtx, key, owner, time.Minute)
	lockCancel()
	if err != nil {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_FLAGS_LOCK_UNAVAILABLE", "cloud flags check unavailable")
	}
	if !acquired {
		return nil, infraerrors.New(409, "CLAUDE_FLAGS_CHECK_BUSY", "cloud flags check already in progress")
	}
	defer func() {
		releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer releaseCancel()
		_ = m.locks.ReleaseLeaderLock(releaseCtx, key, owner)
	}()
	a, err := m.accounts.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !claudeRiskEligible(a) {
		return nil, infraerrors.BadRequest("CLAUDE_FLAGS_OAUTH_REQUIRED", "Claude OAuth account required")
	}
	if !manual && !claudeRiskAutoEligible(a) {
		return nil, nil
	}
	state := decodeClaudeCodeRisk(a.Extra)
	now := m.now().UTC()
	if !manual && now.Before(state.NextCheckAt) {
		return nil, nil
	}
	delay, err := m.delay()
	if err != nil {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_FLAGS_SCHEDULE_FAILED", "cloud flags schedule unavailable")
	}
	state.Status = "failed"
	state.LastError = "check interrupted before result was saved"
	state.LastAttemptAt = now
	state.NextCheckAt = now.Add(delay)
	ok, err := m.accounts.CompareAndSwapClaudeCodeRisk(ctx, a, &state)
	if err != nil {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_FLAGS_SAVE_FAILED", "cloud flags monitoring state could not be saved")
	}
	if !ok {
		return nil, infraerrors.New(409, "CLAUDE_FLAGS_STATE_CHANGED", "cloud flags monitoring state changed")
	}
	// Keep the exact claimed value as the comparison token, not a mutable pointer.
	claimed := state
	expected := *a
	expected.Extra = map[string]any{ClaudeCodeRiskExtraKey: claimed, ClaudeCodeMonitorExtraKey: a.Extra[ClaudeCodeMonitorExtraKey]}
	flags, queryErr := m.query(ctx, id)
	if queryErr == nil && flags == nil {
		queryErr = invalidClaudeFlags()
	}
	if queryErr == nil {
		state.Status = "ok"
		state.LastError = ""
		checked := flags.FetchedAt.UTC()
		state.CheckedAt = &checked
		state.MatchedFlags = []string{}
		var active bool
		if json.Unmarshal(flags.Features["tengu_wiggly_dove"], &active) == nil && active {
			state.MatchedFlags = append(state.MatchedFlags, "tengu_wiggly_dove")
		}
		state.Flagged = len(state.MatchedFlags) != 0
	} else {
		// Never persist tokens, proxy errors, or upstream response bodies.
		state.LastError = "cloud flags query failed"
	}
	// Save cancellation/failure under a short independent deadline as well.
	saveCtx, saveCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer saveCancel()
	ok, err = m.accounts.CompareAndSwapClaudeCodeRisk(saveCtx, &expected, &state)
	if err != nil {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_FLAGS_SAVE_FAILED", "cloud flags monitoring state could not be saved")
	}
	if !ok {
		return nil, infraerrors.New(409, "CLAUDE_FLAGS_STATE_CHANGED", "cloud flags monitoring state changed")
	}
	return flags, queryErr
}

// ProvideClaudeCodeFlagsService wires the same monitored query path for the
// admin viewer and the server-owned periodic runner.
func ProvideClaudeCodeFlagsService(accounts AccountRepository, proxies ProxyRepository, identity IdentityStore, locks LeaderLockCache) *ClaudeCodeFlagsService {
	s := NewClaudeCodeFlagsService(accounts, proxies, identity)
	s.risk = newClaudeCodeRiskMonitor(accounts.(claudeRiskAccounts), s.queryRemote, locks)
	s.risk.start()
	return s
}

func (s *ClaudeCodeFlagsService) Stop() {
	if s != nil && s.risk != nil {
		s.risk.stop()
	}
}
