package service

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAIOAuthSessionCreation(t *testing.T) {
	for _, tc := range []struct {
		platform, kind string
		extra          map[string]any
		concurrency    int
		max, idle, cap int
	}{
		{PlatformOpenAI, AccountTypeOAuth, nil, 0, 5, 10, 5},
		{PlatformOpenAI, AccountTypeOAuth, map[string]any{"max_sessions": 2, "session_idle_timeout_minutes": 17}, 9, 2, 17, 9},
		{PlatformOpenAI, AccountTypeOAuth, map[string]any{"max_sessions": 0}, 2, 0, 10, 2},
		{PlatformOpenAI, AccountTypeAPIKey, nil, 2, 0, 5, 2},
		{PlatformAnthropic, AccountTypeOAuth, nil, 3, 0, 5, 3},
	} {
		account, err := buildAccountForCreate(&CreateAccountInput{Platform: tc.platform, Type: tc.kind, Concurrency: tc.concurrency}, tc.extra)
		require.NoError(t, err)
		require.Equal(t, tc.max, account.GetMaxSessions())
		require.Equal(t, tc.idle, account.GetSessionIdleTimeoutMinutes())
		require.Equal(t, tc.cap, account.Concurrency)
	}
}

func TestOpenAIOAuthSessionPartialEdit(t *testing.T) {
	account := ticketTestAccount(41)
	account.Extra = map[string]any{"max_sessions": 3, "session_idle_timeout_minutes": 18}
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{41: account}}
	svc := &adminServiceImpl{accountRepo: repo}
	updated, err := svc.UpdateAccount(context.Background(), 41, &UpdateAccountInput{Extra: map[string]any{"custom": true}})
	require.NoError(t, err)
	require.Equal(t, 3, updated.GetMaxSessions())
	require.Equal(t, 18, updated.GetSessionIdleTimeoutMinutes())
	updated, err = svc.UpdateAccount(context.Background(), 41, &UpdateAccountInput{Extra: map[string]any{"max_sessions": 0}})
	require.NoError(t, err)
	require.Zero(t, updated.GetMaxSessions())
	require.NotContains(t, updated.Extra, "session_idle_timeout_minutes")
}

type openAISessionQuota struct {
	SessionLimitCache
	full       map[int64]bool
	registered []int64
	failure    error
}

func (q *openAISessionQuota) CanRegisterSession(_ context.Context, id int64, hash string, max int, idle time.Duration) (bool, error) {
	if hash == "" || max != 5 || idle != 10*time.Minute {
		return false, errors.New("incorrect session identity or limits")
	}
	return !q.full[id] || hash == "existing", q.failure
}

func (q *openAISessionQuota) ReserveOpenAISession(ctx context.Context, id int64, hash string, max int, idle time.Duration) (func(context.Context, bool) (bool, error), error) {
	q.registered = append(q.registered, id)
	if ok, err := q.CanRegisterSession(ctx, id, hash, max, idle); err != nil || !ok {
		return nil, err
	}
	return func(_ context.Context, served bool) (bool, error) { return served, nil }, nil
}

func TestOpenAIOAuthSessionOutcome(t *testing.T) {
	ctx := WithOpenAIQuotaKey(context.Background(), 7)
	require.Equal(t, openAIQuotaHash(ctx, ""), openAIQuotaHash(ctx, "openai-pool-retry-unique"))
	require.NotEqual(t, openAIQuotaHash(ctx, ""), openAIQuotaHash(WithOpenAIQuotaKey(ctx, 8), ""))
	for _, tc := range []struct {
		result *OpenAIForwardResult
		err    error
		served bool
	}{
		{nil, context.Canceled, false},
		{nil, &UpstreamFailoverError{StatusCode: 502}, false},
		{&OpenAIForwardResult{ClientDisconnect: true}, nil, false},
		{&OpenAIForwardResult{UpstreamTerminalEvent: "response.failed"}, nil, false},
		{&OpenAIForwardResult{Usage: OpenAIUsage{OutputTokens: 1}}, context.Canceled, true},
		{&OpenAIForwardResult{ImageCount: 1}, errors.New("partial"), true},
		{&OpenAIForwardResult{}, nil, true},
	} {
		var outcomes []bool
		selection := &AccountSelectionResult{finishSession: func(served bool) { outcomes = append(outcomes, served) }}
		selection.FinishOpenAISession(tc.result, tc.err)
		selection.FinishOpenAISession(nil, nil)
		require.Equal(t, []bool{tc.served}, outcomes)
	}
}

func TestOpenAIOAuthSessionScheduling(t *testing.T) {
	for _, mode := range []string{"legacy", "batch", "advanced", "weighted"} {
		t.Run(mode, func(t *testing.T) {
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			groupID := int64(25)
			accounts := []Account{}
			for _, id := range []int64{1, 2} {
				a := Account{ID: id, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, GroupIDs: []int64{groupID}}
				a.applyOpenAIOAuthCapacityDefaults()
				accounts = append(accounts, a)
			}
			cfg := newSchedulerTestOpenAIWSV2Config()
			cfg.Gateway.Scheduling.LoadBatchEnabled = mode != "legacy"
			cfg.Gateway.Scheduling.StickySessionMaxWaiting = 2
			quota := &openAISessionQuota{full: map[int64]bool{1: true}}
			cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:new": 1, "openai:existing": 1}}
			var released []int64
			slots := schedulerTestConcurrencyCache{releasedIDs: &released, acquireResults: map[int64]bool{}}
			svc := &OpenAIGatewayService{
				accountRepo: schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: accounts}},
				cfg:         cfg, cache: cache, sessionLimitCache: quota,
				concurrencyService: NewConcurrencyService(slots),
				rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(mode == "advanced" || mode == "weighted"), strconv.FormatBool(mode == "weighted")),
			}
			excluded := map[int64]struct{}{99: {}}
			selectSession := func(hash string) (*AccountSelectionResult, error) {
				result, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", hash, "gpt-6.3-astra", excluded, OpenAIUpstreamTransportAny, false)
				return result, err
			}
			result, err := selectSession("new")
			require.NoError(t, err)
			require.Equal(t, int64(2), result.Account.ID)
			require.Equal(t, int64(1), cache.sessionBindings["openai:new"], "do not move the binding before a response")
			result.FinishOpenAISession(&OpenAIForwardResult{}, nil)
			require.Equal(t, int64(2), cache.sessionBindings["openai:new"])
			require.Equal(t, map[int64]struct{}{99: {}}, excluded)
			if mode != "weighted" {
				require.Contains(t, released, int64(1))
			}
			result.ReleaseFunc()
			quota.full[2] = true
			result, err = selectSession("existing")
			require.NoError(t, err)
			require.True(t, result.Acquired)
			result.ReleaseFunc()
			result, err = selectSession("blocked")
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.Nil(t, result)
			require.NotContains(t, cache.sessionBindings, "openai:blocked")
			quota.failure = errors.New("cache offline")
			_, err = selectSession("existing")
			require.ErrorIs(t, err, quota.failure)
			quota.failure = nil
			slots.acquireResults[1], slots.acquireResults[2] = false, false
			quota.registered = nil
			quota.full[2] = false
			result, err = selectSession("waiting")
			require.NoError(t, err)
			require.NotNil(t, result.WaitPlan)
			require.Equal(t, int64(2), result.Account.ID)
			require.Empty(t, quota.registered, "waiting must not admit a session")
			quota.full[2] = true
			ok, err := svc.AdmitOpenAISession(context.Background(), &groupID, result, "waiting")
			require.NoError(t, err)
			require.False(t, ok, "a racing request filled the last session slot")
		})
	}
}
