//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func claudeCoordinatorAccount() *Account {
	return &Account{ID: 761, Platform: PlatformAnthropic, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"access_token": "old-at", "refresh_token": "old-rt", "scope": "user:inference", "expires_at": "1"}}
}

func TestClaudeRefreshNowCoalescesWithAutomaticRefresh(t *testing.T) {
	for _, firstForced := range []bool{false, true} {
		t.Run(map[bool]string{false: "automatic-first", true: "manual-first"}[firstForced], func(t *testing.T) {
			original := claudeCoordinatorAccount()
			repo := &refreshAPIAccountRepo{account: snapshotOAuthRefreshAccount(original)}
			api := NewOAuthRefreshAPI(repo, nil)
			entered, release := make(chan struct{}), make(chan struct{})
			calls := 0
			executor := &dynamicRefreshExecutor{canRefresh: true, cacheKey: "claude:761", needsRefreshFunc: func() bool { return calls == 0 }, refreshFunc: func(context.Context, *Account) (map[string]any, error) {
				calls++
				close(entered)
				<-release
				return map[string]any{"access_token": "new-at", "refresh_token": "new-rt"}, nil
			}}
			type outcome struct {
				result *OAuthRefreshResult
				err    error
			}
			results := make(chan outcome, 2)
			run := func(force bool) {
				var result *OAuthRefreshResult
				var err error
				if force {
					result, err = api.RefreshNow(context.Background(), original, executor)
				} else {
					result, err = api.RefreshIfNeeded(context.Background(), original, executor, time.Minute)
				}
				results <- outcome{result, err}
			}
			go run(firstForced)
			<-entered
			go run(!firstForced)
			close(release)
			for range 2 {
				got := <-results
				require.NoError(t, got.err)
				require.Equal(t, "new-rt", got.result.Account.GetCredential("refresh_token"))
			}
			require.Equal(t, 1, calls)
			require.Equal(t, 1, repo.successCASCalls)
		})
	}
}

func TestClaudeRefreshCASRejectsConcurrentIdentityAndStateChanges(t *testing.T) {
	mutations := map[string]func(*Account){
		"relogin": func(a *Account) {
			a.Credentials = map[string]any{"access_token": "login-at", "refresh_token": "login-rt"}
		},
		"proxy":    func(a *Account) { id := int64(99); a.ProxyID = &id },
		"type":     func(a *Account) { a.Type = AccountTypeAPIKey },
		"platform": func(a *Account) { a.Platform = PlatformGemini },
		"disable":  func(a *Account) { a.Status = StatusDisabled },
		"pause":    func(a *Account) { a.Schedulable = false },
		"error":    func(a *Account) { a.ErrorMessage = "administrator changed state" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			original := claudeCoordinatorAccount()
			repo := &refreshAPIAccountRepo{account: snapshotOAuthRefreshAccount(original), beforeSuccessCAS: func(r *refreshAPIAccountRepo) { mutate(r.account) }}
			executor := &refreshAPIExecutorStub{credentials: map[string]any{"access_token": "rotation-at"}}
			result, err := NewOAuthRefreshAPI(repo, nil).RefreshNow(context.Background(), original, executor)
			var containment *providerCycleContainmentRefreshError
			require.ErrorAs(t, err, &containment)
			require.Nil(t, result)
			require.Zero(t, repo.updateCalls)
			require.NotEqual(t, "rotation-at", repo.account.GetCredential("access_token"))
		})
	}
}

func TestClaudeRefreshNowStaleSnapshotAndInactive(t *testing.T) {
	for _, tc := range []struct {
		name      string
		mutate    func(*Account)
		wantError bool
	}{
		{"new-login", func(a *Account) { a.Credentials["refresh_token"] = "login-rt" }, false},
		{"new-version-with-same-token", func(a *Account) { a.Credentials["_token_version"] = int64(9) }, false},
		{"disabled", func(a *Account) { a.Status = StatusDisabled }, true},
		{"changed-type", func(a *Account) { a.Type = AccountTypeSetupToken }, true},
		{"changed-proxy", func(a *Account) { id := int64(8); a.ProxyID = &id }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := claudeCoordinatorAccount()
			fresh := snapshotOAuthRefreshAccount(original)
			tc.mutate(fresh)
			repo := &refreshAPIAccountRepo{account: fresh}
			executor := &refreshAPIExecutorStub{}
			result, err := NewOAuthRefreshAPI(repo, nil).RefreshNow(context.Background(), original, executor)
			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Same(t, fresh, result.Account)
			}
			require.Zero(t, executor.refreshCalls)
		})
	}
}

func TestClaudeRefreshPersistenceFailureAndLockFailureAreClosed(t *testing.T) {
	for _, lockFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "CAS-failure", true: "redis-failure"}[lockFailure], func(t *testing.T) {
			account := claudeCoordinatorAccount()
			repo := &refreshAPIAccountRepo{account: account}
			cache := &refreshAPICacheStub{lockResult: true}
			if lockFailure {
				cache.lockErr = errors.New("unavailable")
			} else {
				repo.updateErr = errors.New("commit rejected")
			}
			executor := &refreshAPIExecutorStub{credentials: map[string]any{"access_token": "rotated"}}
			_, err := NewOAuthRefreshAPI(repo, cache).RefreshNow(context.Background(), snapshotOAuthRefreshAccount(account), executor)
			require.Error(t, err)
			require.Equal(t, "old-at", account.GetCredential("access_token"))
			require.Zero(t, repo.updateCalls)
			if lockFailure {
				require.Zero(t, executor.refreshCalls)
			}
		})
	}
}

func TestClaudeRefreshLeaseBoundsLateExecutorAndDoesNotUnlockSuccessor(t *testing.T) {
	account := claudeCoordinatorAccount()
	repo := &refreshAPIAccountRepo{account: account}
	cache := &refreshAPICacheStub{lockResult: true}
	executor := &dynamicRefreshExecutor{canRefresh: true, cacheKey: "claude:761", needsRefreshFunc: func() bool { return true }, refreshFunc: func(ctx context.Context, _ *Account) (map[string]any, error) {
		<-ctx.Done()
		return map[string]any{"access_token": "too-late"}, nil
	}}
	_, err := NewOAuthRefreshAPI(repo, cache, 20*time.Millisecond).RefreshNow(context.Background(), account, executor)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	var containment *providerCycleContainmentRefreshError
	require.ErrorAs(t, err, &containment)
	require.False(t, claudeRefreshTokenUsable(account), "ambiguous old refresh token must not be retried")
	_, retryErr := NewOAuthRefreshAPI(repo, nil).RefreshNow(context.Background(), account, NewClaudeTokenRefresher(nil))
	require.Error(t, retryErr)
	require.Zero(t, repo.successCASCalls)
	require.Equal(t, 1, cache.releaseCalls, "release only the acquired lease")
}

func TestClaudeRefreshMissingCASAndCanceledRequestNeverCallExecutor(t *testing.T) {
	account := claudeCoordinatorAccount()
	executor := &refreshAPIExecutorStub{}
	_, err := NewOAuthRefreshAPI(&mockAccountRepoForGemini{}, nil).RefreshNow(context.Background(), account, executor)
	var configError *providerConfigurationRefreshError
	require.ErrorAs(t, err, &configError)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = NewOAuthRefreshAPI(&refreshAPIAccountRepo{account: account}, nil).RefreshNow(ctx, account, executor)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, executor.refreshCalls)
}

func TestClaudeRefreshManualAuthRecoveryPreservesSchedulingAndCredentials(t *testing.T) {
	account := claudeCoordinatorAccount()
	account.Status, account.ErrorMessage, account.Schedulable = StatusError, "Authentication failed (401): expired", false
	account.Credentials["client_id"] = "custom-client"
	account.Credentials["refresh_token_expires_at"] = "1900000000"
	repo := &refreshAPIAccountRepo{account: account}
	cache := &refreshAPICacheStub{lockResult: true}
	executor := &refreshAPIExecutorStub{credentials: map[string]any{"access_token": "new-at"}}
	result, err := NewOAuthRefreshAPI(repo, cache).RefreshNow(context.Background(), snapshotOAuthRefreshAccount(account), executor)
	require.NoError(t, err)
	require.Equal(t, StatusActive, result.Account.Status)
	require.Empty(t, result.Account.ErrorMessage)
	require.False(t, result.Account.Schedulable)
	require.Equal(t, "old-rt", result.Account.GetCredential("refresh_token"))
	require.Equal(t, "custom-client", result.Account.GetCredential("client_id"))
	require.Equal(t, "1900000000", result.Account.GetCredential("refresh_token_expires_at"))
}

func TestBuildClaudeCredentialsOptionalFieldsDoNotEraseSavedGrant(t *testing.T) {
	expiry := int64(1800000000)
	got := BuildClaudeAccountCredentials(&TokenInfo{AccessToken: "at", ClientID: "client", RefreshTokenExpiresAt: &expiry})
	require.Equal(t, "client", got["client_id"])
	require.Equal(t, "1800000000", got["refresh_token_expires_at"])
	for _, key := range []string{"token_type", "scope", "refresh_token"} {
		require.NotContains(t, got, key)
	}
}

func TestClaudeRefreshPersistenceOutageDoesNotRetrySpentCredential(t *testing.T) {
	account := claudeCoordinatorAccount()
	repo := &refreshAPIAccountRepo{account: account, updateErr: errors.New("commit unavailable"), markerErr: errors.New("marker unavailable")}
	api := NewOAuthRefreshAPI(repo, nil)
	executor := &refreshAPIExecutorStub{credentials: map[string]any{"access_token": "new-at", "refresh_token": "new-rt"}}
	_, err := api.RefreshNow(context.Background(), snapshotOAuthRefreshAccount(account), executor)
	var containment *providerCycleContainmentRefreshError
	require.ErrorAs(t, err, &containment)
	_, err = api.RefreshNow(context.Background(), snapshotOAuthRefreshAccount(account), executor)
	require.ErrorAs(t, err, &containment)
	require.Equal(t, 1, executor.refreshCalls)
	// A new authorization identity is not poisoned by the failed old attempt.
	account.Credentials["refresh_token"] = "reauthorized-rt"
	repo.updateErr, repo.markerErr = nil, nil
	_, err = api.RefreshNow(context.Background(), snapshotOAuthRefreshAccount(account), executor)
	require.NoError(t, err)
	require.Equal(t, 2, executor.refreshCalls)
}
