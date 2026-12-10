//go:build integration

package repository

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestClaudeOAuthCredentialCASPostgres(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	repo := newAccountRepositoryWithSQL(tx.Client(), tx, nil)
	account := &service.Account{Name: "claude-renewal-cas", Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth,
		Status: service.StatusActive, Schedulable: true,
		Credentials: map[string]any{"access_token": "same-access", "refresh_token": "same-refresh", "expires_at": "1", "client_id": "client"},
		Extra:       map[string]any{"keep": "unrelated-setting"}}
	require.NoError(t, repo.Create(ctx, account))
	load := func() *service.Account {
		t.Helper()
		got, err := repo.GetByID(ctx, account.ID)
		require.NoError(t, err)
		return got
	}
	outboxCount := func() int {
		t.Helper()
		var count int
		require.NoError(t, scanSingleRow(ctx, tx, "SELECT COUNT(*) FROM scheduler_outbox WHERE account_id = $1", []any{account.ID}, &count))
		return count
	}
	before := outboxCount()
	expected := load()
	applied, err := repo.MarkClaudeOAuthAccessTokenRejectedIfUnchanged(ctx, expected, "access-digest")
	require.NoError(t, err)
	require.True(t, applied)
	applied, err = repo.MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(ctx, expected, "refresh-digest")
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, "access-digest", load().Extra["claude_force_token_refresh"])
	require.Equal(t, "refresh-digest", load().Extra["claude_unusable_refresh_token"])

	renewed := map[string]any{"access_token": "same-access", "refresh_token": "same-refresh", "client_id": "client", "expires_at": strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)}
	applied, err = repo.UpdateClaudeOAuthCredentialsIfUnchanged(ctx, expected, renewed, false)
	require.NoError(t, err)
	require.True(t, applied)
	current := load()
	require.Equal(t, renewed, current.Credentials)
	require.Equal(t, map[string]any{"keep": "unrelated-setting"}, current.Extra)
	require.True(t, current.IsSchedulable())
	require.Equal(t, before+3, outboxCount(), "each committed state change must publish its scheduler invalidation")

	applied, err = repo.MarkClaudeOAuthAccessTokenRejectedIfUnchanged(ctx, expected, "stale-access-digest")
	require.NoError(t, err)
	require.False(t, applied)
	applied, err = repo.MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(ctx, expected, "stale-refresh-digest")
	require.NoError(t, err)
	require.False(t, applied)
	applied, err = repo.UpdateClaudeOAuthCredentialsIfUnchanged(ctx, expected, map[string]any{"access_token": "stale-rotation"}, true)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, renewed, load().Credentials)
	require.Equal(t, map[string]any{"keep": "unrelated-setting"}, load().Extra)
	require.Equal(t, before+3, outboxCount(), "stale attempts must not publish invalidation or overwrite the accepted credentials")

	_, err = tx.ExecContext(ctx, "UPDATE accounts SET status = $1 WHERE id = $2", service.StatusDisabled, account.ID)
	require.NoError(t, err)
	applied, err = repo.UpdateClaudeOAuthCredentialsIfUnchanged(ctx, current, map[string]any{"access_token": "late-success"}, false)
	require.NoError(t, err)
	require.False(t, applied)
	require.Equal(t, service.StatusDisabled, load().Status)
	require.Equal(t, renewed, load().Credentials)
	require.Equal(t, before+3, outboxCount())
}

func TestClaudeRefreshLeaseKeepsNewOwner(t *testing.T) {
	ctx := context.Background()
	cache := NewGeminiTokenCache(integrationRedis).(service.ClaudeRefreshLeaseCache)
	key := "test:claude:lease:" + strconv.FormatInt(time.Now().UnixNano(), 10)
	releaseOld, ok, err := cache.AcquireClaudeRefreshLease(ctx, key, 100*time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok)
	var releaseNew func(context.Context) error
	require.Eventually(t, func() bool {
		releaseNew, ok, err = cache.AcquireClaudeRefreshLease(ctx, key, time.Minute)
		return err == nil && ok
	}, 3*time.Second, 20*time.Millisecond)
	defer releaseNew(ctx)
	require.NoError(t, releaseOld(ctx))
	_, ok, err = cache.AcquireClaudeRefreshLease(ctx, key, time.Minute)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestClaudeRefreshAcrossInstancesPostgresRedis(t *testing.T) {
	for _, relogin := range []bool{false, true} {
		t.Run(map[bool]string{false: "同时刷新", true: "刷新中重新登录"}[relogin], func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			repo := newAccountRepositoryWithSQL(integrationEntClient, integrationDB, nil)
			account := mustCreateAccount(t, integrationEntClient, &service.Account{
				Name: "claude-refresh-integration", Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth,
				Credentials: map[string]any{"access_token": "old-at", "refresh_token": "old-rt", "expires_at": "1", "scope": "user:inference"},
			})
			t.Cleanup(func() { _, _ = integrationDB.Exec("DELETE FROM accounts WHERE id=$1", account.ID) })
			observed, err := repo.GetByID(ctx, account.ID)
			require.NoError(t, err)
			entered, unblock := make(chan struct{}), make(chan struct{})
			var once sync.Once
			var calls atomic.Int32
			issuer, _ := newClaudeOAuthWireService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					close(entered)
				}
				select {
				case <-unblock:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"access_token":"issued-at","refresh_token":"issued-rt","expires_in":3600}`)
			}))
			release := func() { once.Do(func() { close(unblock) }) }
			defer release()
			cache := NewGeminiTokenCache(integrationRedis)
			first := service.NewOAuthRefreshAPI(repo, cache)
			second := service.NewOAuthRefreshAPI(repo, NewGeminiTokenCache(integrationRedis))
			executor := service.NewClaudeTokenRefresher(issuer)
			done := make(chan error, 1)
			go func() { _, err := first.RefreshIfNeeded(ctx, observed, executor, time.Minute); done <- err }()
			select {
			case <-entered:
			case err := <-done:
				t.Fatalf("首次刷新未到达本地授权端点: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			competing, err := second.RefreshNow(ctx, observed, executor)
			require.NoError(t, err)
			require.True(t, competing.LockHeld)
			if relogin {
				_, err := second.ApplyClaudeAuthorization(ctx, observed, observed.Type, map[string]any{"access_token": "login-at", "refresh_token": "login-rt", "expires_at": "2000000000"}, nil)
				require.NoError(t, err)
			}
			release()
			err = <-done
			if relogin {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			durable, err := repo.GetByID(ctx, observed.ID)
			require.NoError(t, err)
			if relogin {
				require.Equal(t, "login-rt", durable.GetCredential("refresh_token"))
				require.NotContains(t, durable.Extra, "claude_unusable_refresh_token")
			} else {
				require.Equal(t, "issued-rt", durable.GetCredential("refresh_token"))
			}
			follower, err := second.RefreshNow(ctx, observed, executor)
			require.NoError(t, err)
			require.False(t, follower.Refreshed)
			require.Equal(t, durable.GetCredential("access_token"), follower.Account.GetCredential("access_token"))
			require.EqualValues(t, 1, calls.Load())
		})
	}
}

func TestClaudeReauthorizationPreservesRestrictionsPostgres(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	repo := newAccountRepositoryWithSQL(tx.Client(), tx, nil)
	initial := mustCreateAccount(t, tx.Client(), &service.Account{Name: "claude-new-grant", Platform: service.PlatformAnthropic,
		Type: service.AccountTypeOAuth, Status: service.StatusActive,
		Credentials: map[string]any{"access_token": "same-at", "refresh_token": "old-rt", "client_id": "old-client",
			"scope": "user:profile", "refresh_token_expires_at": "1", "_token_version": 1, "model_mapping": map[string]any{"a": "b"}},
		Extra: map[string]any{"org_uuid": "old-org", "account_uuid": "old-account", "claude_force_token_refresh": "old-marker",
			"model_rate_limits": map[string]any{"a": "future"}, "base_rpm": 77}})
	_, err := tx.ExecContext(ctx, "UPDATE accounts SET status='disabled', schedulable=false, temp_unschedulable_until=now()+interval '1 hour',temp_unschedulable_reason='operator pause' WHERE id=$1", initial.ID)
	require.NoError(t, err)
	before, err := repo.GetByID(ctx, initial.ID)
	require.NoError(t, err)
	api := service.NewOAuthRefreshAPI(repo, nil)
	saved, err := api.ApplyClaudeAuthorization(ctx, before, service.AccountTypeSetupToken, map[string]any{"access_token": "same-at"}, map[string]any{"account_uuid": "new-account", "base_rpm": 1})
	require.NoError(t, err)
	require.Equal(t, service.StatusDisabled, saved.Status)
	require.False(t, saved.Schedulable)
	require.Equal(t, "operator pause", saved.TempUnschedulableReason)
	require.Equal(t, service.AccountTypeSetupToken, saved.Type)
	require.Greater(t, saved.GetCredentialAsInt64("_token_version"), before.GetCredentialAsInt64("_token_version"))
	for _, key := range []string{"refresh_token", "client_id", "scope", "refresh_token_expires_at"} {
		require.NotContains(t, saved.Credentials, key)
	}
	require.Equal(t, before.Credentials["model_mapping"], saved.Credentials["model_mapping"])
	require.Equal(t, before.Extra["base_rpm"], saved.Extra["base_rpm"])
	require.Equal(t, before.Extra["model_rate_limits"], saved.Extra["model_rate_limits"])
	require.NotContains(t, saved.Extra, "org_uuid")
	require.NotContains(t, saved.Extra, "claude_force_token_refresh")
	require.Equal(t, "new-account", saved.Extra["account_uuid"])
}

func TestClaudeRefreshScopedTransactionPostgres(t *testing.T) {
	for _, commit := range []bool{true, false} {
		t.Run(map[bool]string{true: "事务提交", false: "事务回滚"}[commit], func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			repo := newAccountRepositoryWithSQL(integrationEntClient, integrationDB, nil)
			acc := mustCreateAccount(t, integrationEntClient, &service.Account{Name: "claude-tx", Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth,
				Credentials: map[string]any{"access_token": "old-at", "refresh_token": "old-rt", "expires_at": "1"}})
			key := service.ClaudeTokenCacheKey(acc)
			cache := NewGeminiTokenCache(integrationRedis)
			t.Cleanup(func() {
				_, _ = integrationDB.Exec("DELETE FROM accounts WHERE id=$1", acc.ID)
				_ = integrationRedis.Del(context.Background(), oauthTokenKeyPrefix+key, oauthRefreshLockKeyPrefix+key).Err()
			})
			var calls atomic.Int32
			issuer, _ := newClaudeOAuthWireService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"access_token":"issued-at","refresh_token":"issued-rt","expires_in":3600}`)
			}))
			executor := service.NewClaudeTokenRefresher(issuer)
			tx, err := integrationEntClient.Tx(ctx)
			require.NoError(t, err)
			defer tx.Rollback()
			txctx := dbent.NewTxContext(ctx, tx)
			_, err = tx.Client().ExecContext(txctx, "SELECT id FROM accounts WHERE id=$1 FOR UPDATE", acc.ID)
			require.NoError(t, err)
			observed, err := repo.GetByID(txctx, acc.ID)
			require.NoError(t, err)
			require.NoError(t, cache.SetAccessToken(ctx, key, "old-at", time.Minute))
			api := service.NewOAuthRefreshAPI(repo, cache)
			result, err := api.RefreshNow(txctx, observed, executor)
			require.NoError(t, err)
			require.True(t, result.Refreshed)
			outside, err := repo.GetByID(ctx, acc.ID)
			require.NoError(t, err)
			require.Equal(t, "old-at", outside.GetCredential("access_token"))
			cached, err := cache.GetAccessToken(ctx, key)
			require.NoError(t, err)
			require.Equal(t, "old-at", cached)
			other := service.NewOAuthRefreshAPI(repo, cache)
			peer, err := other.RefreshNow(ctx, outside, executor)
			require.NoError(t, err)
			require.True(t, peer.LockHeld)
			if commit {
				require.NoError(t, tx.Commit())
			} else {
				require.NoError(t, tx.Rollback())
			}
			outside, err = repo.GetByID(ctx, acc.ID)
			require.NoError(t, err)
			if commit {
				require.Equal(t, "issued-rt", outside.GetCredential("refresh_token"))
				require.Zero(t, integrationRedis.Exists(ctx, oauthTokenKeyPrefix+key).Val())
			} else {
				require.Equal(t, "old-rt", outside.GetCredential("refresh_token"))
				require.NotEmpty(t, outside.Extra["claude_unusable_refresh_token"])
				_, err = other.RefreshNow(ctx, outside, executor)
				require.Error(t, err)
			}
			require.Zero(t, integrationRedis.Exists(ctx, oauthRefreshLockKeyPrefix+key).Val())
			require.EqualValues(t, 1, calls.Load())
		})
	}
}
