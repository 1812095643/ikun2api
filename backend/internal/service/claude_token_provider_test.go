//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type claudeTokenCacheStub struct {
	mu           sync.Mutex
	tokens       map[string]string
	ttl          time.Duration
	lockAcquired bool
	getErr       error
	setErr       error
	lockErr      error
	deleteErr    error
}

func newClaudeTokenCacheStub() *claudeTokenCacheStub {
	return &claudeTokenCacheStub{tokens: map[string]string{}, lockAcquired: true}
}
func (s *claudeTokenCacheStub) GetAccessToken(_ context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokens[key], s.getErr
}
func (s *claudeTokenCacheStub) SetAccessToken(_ context.Context, key, token string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[key] = token
	s.ttl = ttl
	return s.setErr
}
func (s *claudeTokenCacheStub) DeleteAccessToken(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.tokens, key)
	return nil
}
func (s *claudeTokenCacheStub) AcquireRefreshLock(context.Context, string, time.Duration) (bool, error) {
	return s.lockAcquired, s.lockErr
}
func (s *claudeTokenCacheStub) ReleaseRefreshLock(context.Context, string) error { return nil }

type claudeLifecycleRepo struct {
	AccountRepository
	account            *Account
	getErr             error
	saveErr            error
	saves              int
	extraWrites        int
	beforeAccessMarker func()
}

func (r *claudeLifecycleRepo) GetByID(context.Context, int64) (*Account, error) {
	return r.account, r.getErr
}
func (r *claudeLifecycleRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.extraWrites++
	copyAccount := *r.account
	copyAccount.Extra = MergeCredentials(r.account.Extra, updates)
	r.account = &copyAccount
	return nil
}
func (r *claudeLifecycleRepo) UpdateClaudeOAuthCredentialsIfUnchanged(_ context.Context, expected *Account, credentials map[string]any, _ bool) (bool, error) {
	if r.saveErr != nil {
		return false, r.saveErr
	}
	if !reflect.DeepEqual(expected.Credentials, r.account.Credentials) {
		return false, nil
	}
	copyAccount := *r.account
	copyAccount.Credentials = credentials
	r.account = &copyAccount
	r.saves++
	return true, nil
}

func (r *claudeLifecycleRepo) MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(ctx context.Context, expected *Account, fingerprint string) (bool, error) {
	if !reflect.DeepEqual(expected.Credentials, r.account.Credentials) || expected.Type != r.account.Type || expected.ID != r.account.ID {
		return false, nil
	}
	return true, r.UpdateExtra(ctx, expected.ID, map[string]any{claudeUnusableRefreshTokenKey: fingerprint})
}

func (r *claudeLifecycleRepo) MarkClaudeOAuthAccessTokenRejectedIfUnchanged(ctx context.Context, expected *Account, fingerprint string) (bool, error) {
	if r.beforeAccessMarker != nil {
		r.beforeAccessMarker()
	}
	if !reflect.DeepEqual(expected.Credentials, r.account.Credentials) || expected.Type != r.account.Type || expected.ID != r.account.ID {
		return false, nil
	}
	return true, r.UpdateExtra(ctx, expected.ID, map[string]any{claudeForceTokenRefreshKey: fingerprint})
}

type claudeLifecycleExecutor struct {
	ClaudeTokenRefresher
	calls         int
	err           error
	beforeRefresh func()
}

func (e *claudeLifecycleExecutor) Refresh(_ context.Context, account *Account) (map[string]any, error) {
	e.calls++
	if e.beforeRefresh != nil {
		e.beforeRefresh()
	}
	if e.err != nil {
		return nil, e.err
	}
	return MergeCredentials(account.Credentials, map[string]any{"access_token": "renewed", "refresh_token": "rotated", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339)}), nil
}
func claudeLifecycleAccount(expiry time.Duration) *Account {
	return &Account{ID: 901, Platform: PlatformAnthropic, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"access_token": "old-access", "refresh_token": "old-refresh", "expires_at": time.Now().Add(expiry).Format(time.RFC3339)}}
}
func claudeLifecycleProvider(account *Account, cache *claudeTokenCacheStub, executor *claudeLifecycleExecutor) (*ClaudeTokenProvider, *claudeLifecycleRepo) {
	repo := &claudeLifecycleRepo{account: account}
	provider := NewClaudeTokenProvider(repo, cache)
	provider.SetRefreshAPI(NewOAuthRefreshAPI(repo, cache), executor)
	return provider, repo
}

func TestClaudeTokenProvider_Lifecycle(t *testing.T) {
	for _, tt := range []struct {
		name                                                                         string
		expiry                                                                       time.Duration
		missingExpiry, expiredRT, missingRT, refreshFailure, lockHeld, noCoordinator bool
		wantErr                                                                      bool
		wantCalls                                                                    int
		wantToken                                                                    string
	}{
		{name: "expired stored and cached access refreshes", expiry: -time.Hour, wantCalls: 1, wantToken: "renewed"},
		{name: "missing expiry refreshes known RT", missingExpiry: true, wantCalls: 1, wantToken: "renewed"},
		{name: "expired access refresh failure fails closed", expiry: -time.Hour, refreshFailure: true, wantErr: true, wantCalls: 1},
		{name: "valid old access survives refresh failure", expiry: time.Minute, refreshFailure: true, wantCalls: 1, wantToken: "old-access"},
		{name: "expired access lock held fails closed", expiry: -time.Hour, lockHeld: true, wantErr: true},
		{name: "valid access lock held bounded fallback", expiry: time.Minute, lockHeld: true, wantToken: "old-access"},
		{name: "expired access no coordinator fails closed", expiry: -time.Hour, noCoordinator: true, wantErr: true},
		{name: "valid access no coordinator bounded fallback", expiry: time.Minute, noCoordinator: true, wantToken: "old-access"},
		{name: "expired RT keeps valid AT", expiry: time.Minute, expiredRT: true, wantToken: "old-access"},
		{name: "expired RT expired AT requires login", expiry: -time.Minute, expiredRT: true, wantErr: true},
		{name: "absent RT keeps valid AT", expiry: time.Minute, missingRT: true, wantToken: "old-access"},
		{name: "absent RT expired AT requires login", expiry: -time.Minute, missingRT: true, wantErr: true},
		{name: "unknown AT expiry absent RT remains legacy usable", missingExpiry: true, missingRT: true, wantToken: "old-access"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := claudeLifecycleAccount(tt.expiry)
			if tt.missingExpiry {
				delete(account.Credentials, "expires_at")
			}
			if tt.missingRT {
				delete(account.Credentials, "refresh_token")
			}
			if tt.expiredRT {
				account.Credentials["refresh_token_expires_at"] = time.Now().Add(-time.Minute).Format(time.RFC3339)
			}
			cache := newClaudeTokenCacheStub()
			cache.tokens[ClaudeTokenCacheKey(account)] = "old-access"
			cache.lockAcquired = !tt.lockHeld
			executor := &claudeLifecycleExecutor{}
			if tt.refreshFailure {
				executor.err = errors.New("offline refresh unavailable")
			}
			provider, _ := claudeLifecycleProvider(account, cache, executor)
			if tt.noCoordinator {
				provider.SetRefreshAPI(nil, nil)
			}
			token, err := provider.GetAccessToken(context.Background(), account)
			if tt.wantErr {
				require.Error(t, err)
				require.Empty(t, token)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.wantToken, token)
			}
			require.Equal(t, tt.wantCalls, executor.calls)
			if tt.wantToken == "old-access" && !tt.missingExpiry && cache.ttl > 0 {
				require.LessOrEqual(t, cache.ttl, time.Until(*account.GetCredentialAsTime("expires_at"))+time.Second)
			}
		})
	}
}

func TestClaudeTokenProvider_ConcurrentRefreshObservedAfterFailure(t *testing.T) {
	account := claudeLifecycleAccount(-time.Minute)
	executor := &claudeLifecycleExecutor{err: errors.New("refresh lost race")}
	provider, repo := claudeLifecycleProvider(account, newClaudeTokenCacheStub(), executor)
	executor.beforeRefresh = func() {
		newer := claudeLifecycleAccount(time.Hour)
		newer.Credentials["access_token"] = "new-login"
		newer.Credentials["refresh_token"] = "new-login-refresh"
		repo.account = newer
	}
	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "new-login", token)
}

func TestClaudeTokenProvider_DoesNotTrustUnrelatedCacheBearer(t *testing.T) {
	account := claudeLifecycleAccount(time.Hour)
	cache := newClaudeTokenCacheStub()
	cache.tokens[ClaudeTokenCacheKey(account)] = "unowned-expired-cached-token"
	provider, _ := claudeLifecycleProvider(account, cache, &claudeLifecycleExecutor{})
	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "old-access", token)
}

func TestClaudeTokenProvider_PersistenceFailureDoesNotPublishRotatedBearer(t *testing.T) {
	account := claudeLifecycleAccount(-time.Minute)
	provider, repo := claudeLifecycleProvider(account, newClaudeTokenCacheStub(), &claudeLifecycleExecutor{})
	repo.saveErr = errors.New("database offline")
	token, err := provider.GetAccessToken(context.Background(), account)
	require.Error(t, err)
	require.Empty(t, token)
	require.Equal(t, "old-access", repo.account.GetCredential("access_token"))
}

func TestClaudeTokenProvider_ValidatesAccountAndCredentials(t *testing.T) {
	for _, account := range []*Account{nil, {Platform: PlatformOpenAI, Type: AccountTypeOAuth}, {Platform: PlatformAnthropic, Type: AccountTypeAPIKey}, {Platform: PlatformAnthropic, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "  "}}} {
		token, err := NewClaudeTokenProvider(nil, nil).GetAccessToken(context.Background(), account)
		require.Error(t, err)
		require.Empty(t, token)
	}
}

func TestClaudeTokenProvider_CacheFailuresAreNonFatal(t *testing.T) {
	account := claudeLifecycleAccount(time.Hour)
	cache := newClaudeTokenCacheStub()
	cache.getErr = errors.New("offline")
	cache.setErr = errors.New("offline")
	token, err := NewClaudeTokenProvider(nil, cache).GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "old-access", token)
}

func TestClaudeTokenProvider_SetupTokenLifecycleAndGatewayRouting(t *testing.T) {
	for _, withRT := range []bool{true, false} {
		account := claudeLifecycleAccount(-time.Hour)
		account.Type = AccountTypeSetupToken
		if !withRT {
			delete(account.Credentials, "refresh_token")
		}
		executor := &claudeLifecycleExecutor{}
		provider, repo := claudeLifecycleProvider(account, newClaudeTokenCacheStub(), executor)
		gateway := &GatewayService{claudeTokenProvider: provider, accountRepo: repo}
		token, kind, err := gateway.GetAccessToken(context.Background(), account)
		if withRT {
			require.NoError(t, err)
			require.Equal(t, "renewed", token)
			require.Equal(t, "oauth", kind)
			require.Equal(t, 1, executor.calls)
		} else {
			require.Error(t, err)
			require.Empty(t, token)
			require.Zero(t, executor.calls)
			require.Empty(t, repo.account.GetCredential("refresh_token"))
		}
	}
}

func TestClaudeTokenProvider_TerminalRefreshPreservesValidAccessWithoutRepeating(t *testing.T) {
	for _, code := range []string{"invalid_grant", "refresh_token_expired", "invalid_token_response"} {
		t.Run(code, func(t *testing.T) {
			account := claudeLifecycleAccount(time.Minute)
			executor := &claudeLifecycleExecutor{err: &oauth.TokenError{StatusCode: 400, Code: code}}
			provider, repo := claudeLifecycleProvider(account, newClaudeTokenCacheStub(), executor)
			for range 2 {
				token, err := provider.GetAccessToken(context.Background(), account)
				require.NoError(t, err)
				require.Equal(t, "old-access", token)
			}
			require.Equal(t, 1, executor.calls)
			require.Equal(t, StatusActive, repo.account.Status)
			require.False(t, executor.NeedsRefresh(repo.account, time.Hour))
			repo.account.Credentials["expires_at"] = time.Now().Add(-time.Second).Format(time.RFC3339)
			token, err := provider.GetAccessToken(context.Background(), repo.account)
			require.Error(t, err)
			require.Empty(t, token)
			require.Equal(t, 1, executor.calls)
		})
	}
}

func TestClaudeTokenProvider_MissingAccessTokenRefreshesDespiteFutureExpiry(t *testing.T) {
	account := claudeLifecycleAccount(time.Hour)
	delete(account.Credentials, "access_token")
	executor := &claudeLifecycleExecutor{}
	provider, _ := claudeLifecycleProvider(account, newClaudeTokenCacheStub(), executor)
	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "renewed", token)
	require.Equal(t, 1, executor.calls)
}

func TestClaudeTokenProvider_RejectsChangedOrInactiveDurableAccount(t *testing.T) {
	for _, status := range []string{StatusDisabled, StatusError} {
		snapshot := claudeLifecycleAccount(time.Hour)
		latest := claudeLifecycleAccount(time.Hour)
		latest.Status = status
		provider, repo := claudeLifecycleProvider(snapshot, newClaudeTokenCacheStub(), &claudeLifecycleExecutor{})
		repo.account = latest
		token, err := provider.GetAccessToken(context.Background(), snapshot)
		require.Error(t, err)
		require.Empty(t, token)
		token, err = NewClaudeTokenProvider(nil, nil).GetAccessToken(context.Background(), latest)
		require.Error(t, err)
		require.Empty(t, token)
	}
	snapshot := claudeLifecycleAccount(time.Hour)
	latest := claudeLifecycleAccount(time.Hour)
	latest.ID++
	provider, repo := claudeLifecycleProvider(snapshot, newClaudeTokenCacheStub(), &claudeLifecycleExecutor{})
	repo.account = latest
	token, err := provider.GetAccessToken(context.Background(), snapshot)
	require.Error(t, err)
	require.Empty(t, token)
}

func TestClaudeGateway_LocalCredentialFailureUsesBoundedAccountFailover(t *testing.T) {
	account := claudeLifecycleAccount(-time.Hour)
	delete(account.Credentials, "refresh_token")
	provider, repo := claudeLifecycleProvider(account, newClaudeTokenCacheStub(), &claudeLifecycleExecutor{})
	gateway := &GatewayService{accountRepo: repo, claudeTokenProvider: provider}
	token, _, err := gateway.GetAccessToken(context.Background(), account)
	require.Empty(t, token)
	var failover *UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.Equal(t, GatewayFailureStageAccountAuth, failover.Stage)
	require.Equal(t, GatewayFailureScopeAccount, failover.Scope)
	require.Equal(t, NextAccountRetry, failover.NextAccountAction)
	require.Zero(t, failover.StatusCode, "no upstream request occurred")
	require.False(t, failover.RetryableOnSameAccount)
	require.False(t, failover.SafeToFailoverAfterWrite)
}

func TestClaudeAccountConnectionExpiredSetupTokenStaysLocal(t *testing.T) {
	account := claudeLifecycleAccount(-time.Hour)
	account.Type = AccountTypeSetupToken
	delete(account.Credentials, "refresh_token")
	upstream := &anthropicHTTPUpstreamRecorder{}
	svc := &AccountTestService{httpUpstream: upstream}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/accounts/901/test", nil)
	require.Error(t, svc.testClaudeAccountConnection(c, account, ""))
	require.Nil(t, upstream.lastReq)
}

func (c *claudeTokenCacheStub) AcquireClaudeRefreshLease(ctx context.Context, key string, ttl time.Duration) (func(context.Context) error, bool, error) {
	ok, err := c.AcquireRefreshLock(ctx, key, ttl)
	return func(releaseCtx context.Context) error { return c.ReleaseRefreshLock(releaseCtx, key) }, ok, err
}
