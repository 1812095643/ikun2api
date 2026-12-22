package service

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/golang-jwt/jwt/v5"
)

// LoginSession 是面板登录会话。会话 ID 与刷新令牌家族 ID 相同，轮转时保持不变。
type LoginSession struct {
	ID           string `json:"id"`
	IP           string `json:"ip"`
	UserAgent    string `json:"user_agent"`
	Method       string `json:"method"`
	TokenVersion int64  `json:"-"`
	LastActiveAt int64  `json:"last_active_at"`
	ExpiresAt    int64  `json:"expires_at"`
}

type loginSessionCache interface {
	StoreSessionRefreshToken(ctx context.Context, hash, previousHash string, data *RefreshTokenData, session LoginSession, ttl time.Duration, requireSession bool) error
	CheckLoginSession(ctx context.Context, userID int64, session LoginSession, managed, touch bool) (bool, error)
	ListLoginSessions(ctx context.Context, userID int64) ([]LoginSession, error)
	RevokeLoginSession(ctx context.Context, userID int64, id string, ttl time.Duration) error
}

type loginMethodKey struct{}

// WithLoginMethod 记录本次认证的方式，不使用账户的注册来源猜测。
func WithLoginMethod(ctx context.Context, method string) context.Context {
	return context.WithValue(ctx, loginMethodKey{}, method)
}

func loginSessionFromContext(ctx context.Context, id string, version int64, expiresAt time.Time) LoginSession {
	method, _ := ctx.Value(loginMethodKey{}).(string)
	session := LoginSession{
		ID: id, Method: method, TokenVersion: version,
		LastActiveAt: time.Now().Unix(), ExpiresAt: expiresAt.Unix(),
	}
	if binding := SessionBindingFromContext(ctx); binding != nil {
		session.IP = binding.IP
		session.UserAgent = binding.UserAgent
	}
	return session
}

func (s *AuthService) CheckLoginSession(ctx context.Context, claims *JWTClaims, touch bool) error {
	if claims == nil || claims.SessionID == "" {
		return nil
	}
	var expiresAt time.Time
	if claims.ExpiresAt != nil {
		expiresAt = claims.ExpiresAt.Time
	}
	session := loginSessionFromContext(ctx, claims.SessionID, claims.TokenVersion, expiresAt)
	return s.checkLoginSession(ctx, claims.UserID, session, claims.SessionManaged, touch)
}

// ValidateManagedAdminSession 在后台任务每次调用工具前重新核验管理员身份、令牌版本、
// JWT 到期时间和可撤销登录会话。无法访问会话存储时必须失败关闭。
func (s *AuthService) ValidateManagedAdminSession(ctx context.Context, userID int64, sessionID string, tokenVersion int64, tokenExpiresAt time.Time) error {
	if s == nil || s.userRepo == nil || userID <= 0 || strings.TrimSpace(sessionID) == "" || tokenVersion < 0 || !tokenExpiresAt.After(time.Now()) {
		return ErrTokenRevoked
	}
	if _, ok := s.refreshTokenCache.(loginSessionCache); !ok {
		return ErrServiceUnavailable
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return ErrTokenRevoked
		}
		return ErrServiceUnavailable.WithCause(err)
	}
	if user == nil || !user.IsActive() {
		return ErrUserNotActive
	}
	if !user.IsAdmin() {
		return infraerrors.Forbidden("FORBIDDEN", "管理员权限已失效")
	}
	// 这里直接读取仓储，和经 UserService 归一化的网页身份必须使用同一版本。
	if tokenVersion != resolvedTokenVersion(user) {
		return ErrTokenRevoked
	}
	claims := &JWTClaims{
		UserID: userID, TokenVersion: tokenVersion, SessionID: sessionID, SessionManaged: true,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(tokenExpiresAt)},
	}
	return s.CheckLoginSession(ctx, claims, false)
}

func (s *AuthService) checkLoginSession(ctx context.Context, userID int64, session LoginSession, managed, touch bool) error {
	cache, ok := s.refreshTokenCache.(loginSessionCache)
	if !ok {
		return nil
	}
	valid, err := cache.CheckLoginSession(ctx, userID, session, managed, touch)
	if err != nil {
		return ErrServiceUnavailable.WithCause(err)
	}
	if !valid {
		return ErrTokenRevoked
	}
	return nil
}

func (s *AuthService) ListLoginSessions(ctx context.Context, userID int64) ([]LoginSession, error) {
	cache, ok := s.refreshTokenCache.(loginSessionCache)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	sessions, err := cache.ListLoginSessions(ctx, userID)
	if err != nil {
		return nil, ErrServiceUnavailable.WithCause(err)
	}
	return slices.DeleteFunc(sessions, func(session LoginSession) bool {
		return session.TokenVersion != resolvedTokenVersion(user) ||
			(s.cfg.JWT.InvalidateBefore > 0 && session.LastActiveAt < s.cfg.JWT.InvalidateBefore)
	}), nil
}

func (s *AuthService) RevokeLoginSession(ctx context.Context, userID int64, currentID, targetID string) error {
	if _, ok := s.refreshTokenCache.(loginSessionCache); !ok {
		return ErrServiceUnavailable
	}
	if !validLoginSessionID(targetID) {
		return infraerrors.BadRequest("INVALID_LOGIN_SESSION", "Invalid login session")
	}
	// 当前会话来自已校验的 JWT。撤销其他设备前只在当前用户名下查找。
	if targetID != currentID {
		sessions, err := s.ListLoginSessions(ctx, userID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(sessions, func(session LoginSession) bool { return session.ID == targetID }) {
			return infraerrors.NotFound("LOGIN_SESSION_NOT_FOUND", "Login session not found")
		}
	}
	return s.revokeLoginSession(ctx, userID, targetID)
}

func (s *AuthService) RevokeOtherLoginSessions(ctx context.Context, userID int64, currentID string) error {
	if !validLoginSessionID(currentID) {
		return infraerrors.BadRequest("CURRENT_LOGIN_SESSION_UNKNOWN", "Sign in again to manage other sessions")
	}
	sessions, err := s.ListLoginSessions(ctx, userID)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.ID != currentID {
			err = errors.Join(err, s.revokeLoginSession(ctx, userID, session.ID))
		}
	}
	if err != nil {
		return ErrServiceUnavailable.WithCause(err)
	}
	return nil
}

func (s *AuthService) loginSessionTTL() time.Duration {
	accessTTL := time.Duration(s.GetAccessTokenExpiresIn()) * time.Second
	refreshTTL := time.Duration(s.cfg.JWT.RefreshTokenExpireDays) * 24 * time.Hour
	if accessTTL > refreshTTL {
		return accessTTL
	}
	return refreshTTL
}

func (s *AuthService) revokeLoginSession(ctx context.Context, userID int64, id string) error {
	cache, ok := s.refreshTokenCache.(loginSessionCache)
	if !ok || id == "" {
		return nil
	}
	// 保留撤销标记直到旧版 access/refresh token 自然失效，避免并发刷新复活会话。
	if err := cache.RevokeLoginSession(ctx, userID, id, s.loginSessionTTL()); err != nil {
		return ErrServiceUnavailable.WithCause(err)
	}
	return nil
}

func validLoginSessionID(id string) bool {
	if (len(id) != 16 && len(id) != 32) || id != strings.ToLower(id) {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
