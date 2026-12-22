//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

type managedLoginSessionCacheStub struct {
	RefreshTokenCache
	valid       bool
	err         error
	userID      int64
	session     LoginSession
	managed     bool
	checkCalled bool
}

func (s *managedLoginSessionCacheStub) StoreSessionRefreshToken(context.Context, string, string, *RefreshTokenData, LoginSession, time.Duration, bool) error {
	return nil
}

func (s *managedLoginSessionCacheStub) CheckLoginSession(_ context.Context, userID int64, session LoginSession, managed, _ bool) (bool, error) {
	s.checkCalled = true
	s.userID = userID
	s.session = session
	s.managed = managed
	return s.valid, s.err
}

func (s *managedLoginSessionCacheStub) ListLoginSessions(context.Context, int64) ([]LoginSession, error) {
	return nil, nil
}

func (s *managedLoginSessionCacheStub) RevokeLoginSession(context.Context, int64, string, time.Duration) error {
	return nil
}

func TestValidateManagedAdminSessionRechecksAdminAndRevocableSession(t *testing.T) {
	user := &User{ID: 9, Role: RoleAdmin, Status: StatusActive, TokenVersion: 4, TokenVersionResolved: true}
	cache := &managedLoginSessionCacheStub{valid: true}
	service := &AuthService{userRepo: &mockUserRepo{getByIDUser: user}, refreshTokenCache: cache}
	expiresAt := time.Now().Add(5 * time.Minute).UTC()
	if err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", 4, expiresAt); err != nil {
		t.Fatal(err)
	}
	if !cache.checkCalled || !cache.managed || cache.userID != 9 || cache.session.ID != "session-9" || cache.session.TokenVersion != 4 || cache.session.ExpiresAt != expiresAt.Unix() {
		t.Fatalf("登录会话没有按绑定身份重新校验: %+v", cache)
	}
}

func TestValidateManagedAdminSessionResolvesRawRepositoryVersion(t *testing.T) {
	user := &User{ID: 9, Role: RoleAdmin, Status: StatusActive, Email: "operator@example.test", TokenVersion: 4}
	cache := &managedLoginSessionCacheStub{valid: true}
	service := &AuthService{userRepo: &mockUserRepo{getByIDUser: user}, refreshTokenCache: cache}
	version := resolvedTokenVersion(user)
	expires := time.Now().Add(time.Minute)
	if err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", version, expires); err != nil {
		t.Fatal(err)
	}
	user.Email = "changed@example.test"
	if err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", version, expires); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("账号身份变化后旧版本必须被拒绝: %v", err)
	}
}

func TestValidateManagedAdminSessionFailsClosedForRevokedOrUnavailableSession(t *testing.T) {
	user := &User{ID: 9, Role: RoleAdmin, Status: StatusActive, TokenVersion: 4, TokenVersionResolved: true}
	for _, test := range []struct {
		name  string
		cache *managedLoginSessionCacheStub
		want  error
	}{
		{name: "revoked", cache: &managedLoginSessionCacheStub{valid: false}, want: ErrTokenRevoked},
		{name: "cache unavailable", cache: &managedLoginSessionCacheStub{err: errors.New("redis unavailable")}, want: ErrServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &AuthService{userRepo: &mockUserRepo{getByIDUser: user}, refreshTokenCache: test.cache}
			err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", 4, time.Now().Add(time.Minute))
			if !errors.Is(err, test.want) {
				t.Fatalf("期望 %v，实际 %v", test.want, err)
			}
		})
	}
	service := &AuthService{userRepo: &mockUserRepo{getByIDUser: user}}
	if err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", 4, time.Now().Add(time.Minute)); !errors.Is(err, ErrServiceUnavailable) {
		t.Fatalf("缺少会话存储时必须关闭授权，实际 %v", err)
	}
}

func TestValidateManagedAdminSessionRejectsExpiredOrDemotedAdmin(t *testing.T) {
	cache := &managedLoginSessionCacheStub{valid: true}
	activeAdmin := &User{ID: 9, Role: RoleAdmin, Status: StatusActive, TokenVersion: 4, TokenVersionResolved: true}
	service := &AuthService{userRepo: &mockUserRepo{getByIDUser: activeAdmin}, refreshTokenCache: cache}
	if err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", 4, time.Now().Add(-time.Second)); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("过期管理员令牌未被拒绝: %v", err)
	}
	demoted := &User{ID: 9, Role: RoleUser, Status: StatusActive, TokenVersion: 4, TokenVersionResolved: true}
	service.userRepo = &mockUserRepo{getByIDUser: demoted}
	if err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", 4, time.Now().Add(time.Minute)); err == nil {
		t.Fatal("已降权用户仍通过管理员会话校验")
	}
	service.userRepo = &mockUserRepo{getByIDUser: activeAdmin}
	if err := service.ValidateManagedAdminSession(context.Background(), 9, "session-9", 3, time.Now().Add(time.Minute)); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("旧令牌版本未被拒绝: %v", err)
	}
}
