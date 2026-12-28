//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

func TestOpenAIMaintenanceInactiveNeverRouted(t *testing.T) {
	a, repo, executor, provider := newOpenAIRecoveryFixture()
	a.Status = StatusInactive
	a.Schedulable = false
	a.Credentials["expires_at"] = "1"
	repo.account = snapshotOAuthRefreshAccount(a)
	api := provider.refreshAPI
	_, err := api.RefreshIfNeeded(withOAuthRefreshRequestPath(context.Background()), a, executor, time.Hour)
	require.ErrorIs(t, err, errOAuthRefreshAccountStateChanged)
	require.Zero(t, executor.calls.Load())
	svc := &TokenRefreshService{accountRepo: repo, refreshAPI: api}
	require.NoError(t, svc.refreshWithRetry(context.Background(), a, executor, executor, time.Hour))
	require.Equal(t, "rotated-refresh", repo.account.GetOpenAIRefreshToken())
	require.Equal(t, StatusInactive, repo.account.Status)
	require.False(t, repo.account.Schedulable)
	require.False(t, repo.account.IsSchedulable())
	// A manual request that waited behind this rotation must reuse it.
	result, err := api.RefreshNow(context.Background(), a, executor)
	require.NoError(t, err)
	require.False(t, result.Refreshed)
	require.EqualValues(t, 1, executor.calls.Load())
	repo.account.Status = StatusError
	repo.account.Credentials["expires_at"] = "1"
	result, err = api.RefreshIfNeeded(context.WithValue(context.Background(), scheduledOAuthRefreshKey{}, true), a, executor, time.Hour)
	require.NoError(t, err)
	require.False(t, result.Refreshed)
	require.EqualValues(t, 1, executor.calls.Load())
}
func TestOpenAIMaintenanceStaleRotationCannotOverwrite(t *testing.T) {
	a, repo, executor, provider := newOpenAIRecoveryFixture()
	executor.refresh = func(ctx context.Context, old *Account) (map[string]any, error) {
		winner := shallowCopyMap(old.Credentials)
		winner["refresh_token"] = "new-login"
		require.NoError(t, repo.UpdateCredentials(ctx, old.ID, winner))
		return map[string]any{"access_token": "stale", "refresh_token": "stale"}, nil
	}
	_, err := provider.refreshAPI.RefreshNow(context.Background(), a, executor)
	require.Error(t, err)
	require.Equal(t, "new-login", repo.account.GetOpenAIRefreshToken())
}
func TestOpenAIMaintenancePermanentRejectionStopsReuse(t *testing.T) {
	a, repo, executor, provider := newOpenAIRecoveryFixture()
	a.Status = StatusInactive
	repo.account = snapshotOAuthRefreshAccount(a)
	executor.refresh = func(context.Context, *Account) (map[string]any, error) {
		return nil, openai.NewRefreshTokenError(400, []byte(`{"error":"invalid_grant"}`))
	}
	for range 2 {
		_, err := provider.refreshAPI.RefreshNow(context.Background(), a, executor)
		var rejection *openai.RefreshTokenError
		require.ErrorAs(t, err, &rejection)
		require.True(t, rejection.Permanent)
	}
	require.EqualValues(t, 1, executor.calls.Load())
	require.Equal(t, StatusInactive, repo.account.Status)
}
func TestOpenAIMaintenanceMissingExpiryAndProxy(t *testing.T) {
	a, _, executor, _ := newOpenAIRecoveryFixture()
	delete(a.Credentials, "expires_at")
	a.Status = StatusInactive
	require.True(t, executor.NeedsRefresh(a, time.Hour))
	a.Credentials["_token_version"] = time.Now().UnixMilli()
	require.False(t, executor.NeedsRefresh(a, time.Hour))
	proxyID := int64(20)
	a.ProxyID = &proxyID
	client := &openaiOAuthClientRefreshStub{}
	svc := NewOpenAIOAuthService(nil, client)
	defer svc.Stop()
	_, err := svc.RefreshAccountToken(context.Background(), a)
	require.Error(t, err)
	require.Zero(t, client.refreshCalls)
}
func TestOpenAIProxyDialFailoverBoundary(t *testing.T) {
	svc := &OpenAIGatewayService{}
	id := int64(20)
	a := &Account{ID: 1, Platform: PlatformOpenAI, ProxyID: &id}
	ctx := context.Background()
	for _, msg := range []string{"socks connect tcp: authentication failed", "SOCKS5 handshake: connection reset by peer"} {
		err := &openAIWSDialError{Err: errors.New(msg)}
		failure := svc.openAIProxyDialFailover(ctx, a, err)
		require.NotNil(t, failure)
		require.True(t, failure.ShouldRetryNextAccount())
		require.False(t, failure.RetryableOnSameAccount)
		err.StatusCode = 401
		require.Nil(t, svc.openAIProxyDialFailover(ctx, a, err))
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.Nil(t, svc.openAIProxyDialFailover(canceled, a, &openAIWSDialError{Err: errors.New("socks authentication failed")}))
	require.Nil(t, svc.openAIProxyDialFailover(ctx, a, &openAIWSDialError{Err: errors.New("authentication failed")}))
}
