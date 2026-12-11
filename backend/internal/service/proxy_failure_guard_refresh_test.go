//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestProxyFailureGuardRefreshDoesNotOverrideProxyCooldown(t *testing.T) {
	repo := &tokenRefreshAccountRepo{}
	cfg := &config.Config{TokenRefresh: config.TokenRefreshConfig{MaxRetries: 3, RetryBackoffSeconds: 0}}
	svc := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
	account := claudeLifecycleAccount(time.Minute)
	svc.SetRefreshAPI(NewOAuthRefreshAPI(&claudeLifecycleRepo{account: account}, nil))
	refresher := &tokenRefresherStub{err: ErrProxyQuarantined}
	err := svc.refreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.ErrorIs(t, err, ErrProxyQuarantined)
	require.Equal(t, 1, refresher.calls, "代理隔离后不能重试续期")
	require.Zero(t, repo.setTempUnschedCalls, "token retry policy must not replace the proxy gate")
	require.Zero(t, repo.setErrorCalls, "network failure must not permanently disable the account")
}
