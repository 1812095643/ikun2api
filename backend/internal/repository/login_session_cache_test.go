//go:build unit

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

type loginSessionTestUserRepo struct {
	service.UserRepository
	users map[int64]*service.User
}

func (r loginSessionTestUserRepo) GetByID(_ context.Context, id int64) (*service.User, error) {
	if user := r.users[id]; user != nil {
		return user, nil
	}
	return nil, service.ErrUserNotFound
}

func TestLoginSessionsAuthenticationLifecycle(t *testing.T) {
	cache := newRefreshTokenCacheForTest(t)
	ctx := context.Background()
	user := &service.User{ID: 1, Email: "owner@example.test", Role: service.RoleUser, Status: service.StatusActive}
	other := &service.User{ID: 2, Email: "other@example.test", Role: service.RoleUser, Status: service.StatusActive}
	repo := loginSessionTestUserRepo{users: map[int64]*service.User{1: user, 2: other}}
	cfg := &config.Config{JWT: config.JWTConfig{
		Secret: "login-session-unit-test", AccessTokenExpireMinutes: 30, RefreshTokenExpireDays: 7,
	}}
	auth := service.NewAuthService(nil, repo, nil, cache, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	login := func(user *service.User, method, ua string) (*service.TokenPair, *service.JWTClaims) {
		t.Helper()
		request := service.WithSessionBinding(ctx, &service.SessionBinding{IP: "192.0.2.1", UserAgent: ua})
		tokens, err := auth.GenerateTokenPair(service.WithLoginMethod(request, method), user, "")
		require.NoError(t, err)
		claims, err := auth.ValidateToken(tokens.AccessToken)
		require.NoError(t, err)
		require.True(t, claims.SessionManaged)
		return tokens, claims
	}
	current, currentClaims := login(user, "password", "Chrome/120 Windows")
	remote, remoteClaims := login(user, "passkey", "Firefox/120 Linux")
	otherTokens, otherClaims := login(other, "password", "Safari/17 Macintosh")

	sessions, err := auth.ListLoginSessions(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	require.NoError(t, auth.CheckLoginSession(ctx, currentClaims, true))
	require.Error(t, auth.RevokeLoginSession(ctx, user.ID, currentClaims.SessionID, otherClaims.SessionID))

	rotated, err := auth.RefreshTokenPair(service.WithSessionBinding(ctx, &service.SessionBinding{IP: "192.0.2.2", UserAgent: "Firefox/121 Linux"}), remote.RefreshToken)
	require.NoError(t, err)
	rotatedClaims, err := auth.ValidateToken(rotated.AccessToken)
	require.NoError(t, err)
	require.Equal(t, remoteClaims.SessionID, rotatedClaims.SessionID)
	sessions, err = auth.ListLoginSessions(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	for _, session := range sessions {
		if session.ID == rotatedClaims.SessionID {
			require.Equal(t, "passkey", session.Method)
			require.Equal(t, "192.0.2.2", session.IP)
			require.Equal(t, "Firefox/121 Linux", session.UserAgent)
		}
	}
	require.NoError(t, auth.RevokeOtherLoginSessions(ctx, user.ID, currentClaims.SessionID))
	require.ErrorIs(t, auth.CheckLoginSession(ctx, remoteClaims, true), service.ErrTokenRevoked)
	require.ErrorIs(t, auth.CheckLoginSession(ctx, rotatedClaims, true), service.ErrTokenRevoked)
	_, err = auth.RefreshTokenPair(ctx, rotated.RefreshToken)
	require.Error(t, err)
	require.NoError(t, auth.CheckLoginSession(ctx, currentClaims, true))
	require.NoError(t, auth.CheckLoginSession(ctx, otherClaims, true))
	_, err = auth.RefreshTokenPair(ctx, otherTokens.RefreshToken)
	require.NoError(t, err)
	sessions, err = auth.ListLoginSessions(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.NoError(t, auth.RevokeRefreshToken(ctx, current.RefreshToken))
	require.ErrorIs(t, auth.CheckLoginSession(ctx, currentClaims, true), service.ErrTokenRevoked)
}

func TestLoginSessionRotationAndRevocationAreAtomic(t *testing.T) {
	cache := newRefreshTokenCacheForTest(t)
	ctx := context.Background()
	now := time.Now()
	ttl := time.Hour
	data := &service.RefreshTokenData{
		UserID: 7, FamilyID: "session", TokenVersion: 19,
		CreatedAt: now, ExpiresAt: now.Add(ttl), SessionManaged: true,
	}
	session := service.LoginSession{
		ID: data.FamilyID, TokenVersion: data.TokenVersion, LastActiveAt: now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(), Method: "password",
	}
	require.NoError(t, cache.StoreSessionRefreshToken(ctx, "old", "", data, session, ttl, false))
	var rotationErr, revokeErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		rotationErr = cache.StoreSessionRefreshToken(ctx, "new", "old", data, session, ttl, true)
	})
	wg.Go(func() {
		revokeErr = cache.RevokeLoginSession(ctx, data.UserID, data.FamilyID, ttl)
	})
	wg.Wait()
	require.NoError(t, revokeErr)
	if rotationErr != nil {
		require.ErrorIs(t, rotationErr, service.ErrTokenRevoked)
	}
	valid, err := cache.CheckLoginSession(ctx, data.UserID, session, true, true)
	require.NoError(t, err)
	require.False(t, valid)
	_, err = cache.GetRefreshToken(ctx, "new")
	require.ErrorIs(t, err, service.ErrRefreshTokenNotFound)
	_, err = cache.GetRefreshToken(ctx, "old")
	require.ErrorIs(t, err, service.ErrRefreshTokenNotFound)
}

func TestLoginSessionsIncludeLegacyRefreshTokenFamilies(t *testing.T) {
	cache := newRefreshTokenCacheForTest(t)
	ctx := context.Background()
	now := time.Now()
	ttl := time.Hour
	data := &service.RefreshTokenData{
		UserID: 8, FamilyID: "legacy-family", TokenVersion: 42,
		CreatedAt: now, ExpiresAt: now.Add(ttl),
	}
	require.NoError(t, cache.StoreRefreshToken(ctx, "legacy-hash", data, ttl))
	require.NoError(t, cache.AddToUserTokenSet(ctx, data.UserID, "legacy-hash", ttl))
	require.NoError(t, cache.AddToFamilyTokenSet(ctx, data.FamilyID, "legacy-hash", ttl))
	sessions, err := cache.ListLoginSessions(ctx, data.UserID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.Equal(t, data.FamilyID, sessions[0].ID)
	require.Empty(t, sessions[0].Method)
	require.Empty(t, sessions[0].IP)
	require.NoError(t, cache.RevokeLoginSession(ctx, data.UserID, data.FamilyID, ttl))
	sessions, err = cache.ListLoginSessions(ctx, data.UserID)
	require.NoError(t, err)
	require.Empty(t, sessions)
}
