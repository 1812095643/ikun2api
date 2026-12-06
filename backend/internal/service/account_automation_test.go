//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAccountAutomationGuardPreservesManualScheduling(t *testing.T) {
	rate := 2.0
	now := time.Now()
	a := &Account{Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: false, RateMultiplier: &rate, Groups: []*Group{{Status: StatusActive, RateMultiplier: 1.5}}}
	cfg := AccountAutomationConfig{RateGuard: "both", MaxRate: 3, AutoResume: true}
	st := evaluateAccountRateGuard(a, cfg, AccountAutomationState{}, now, false)
	require.True(t, st.RatePaused)
	require.Equal(t, "selling_price", st.Reason)
	rate = 1.5
	st = evaluateAccountRateGuard(a, cfg, st, now, false)
	require.False(t, st.RatePaused)
	require.False(t, a.IsSchedulable())
	a.Schedulable = true
	a.Extra = map[string]any{AccountAutomationStateKey: AccountAutomationState{RatePaused: true}}
	require.False(t, a.IsSchedulable())
	cfg.AutoResume = false
	require.Equal(t, "manual_resume", evaluateAccountRateGuard(a, cfg, a.Extra[AccountAutomationStateKey].(AccountAutomationState), now, false).Reason)
	require.False(t, evaluateAccountRateGuard(a, cfg, AccountAutomationState{RatePaused: true}, now, true).RatePaused)
}

func TestAccountAutomationModelSyncKeepsExplicitMappings(t *testing.T) {
	got := syncedModelMapping(map[string]string{"old": "old", "alias": "upstream", "official-*": "official-*"}, []string{"new", "alias", "*"})
	require.Equal(t, map[string]any{"new": "new", "alias": "upstream", "official-*": "official-*"}, got)
}
