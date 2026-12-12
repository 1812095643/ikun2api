package handler

import (
	"context"
	"net/url"
	"strings"
	"time"

	"entgo.io/ent/dialect"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/ent/authidentity"
	"github.com/MACOS-DO/sub4api/ent/pendingauthsession"
	dbuser "github.com/MACOS-DO/sub4api/ent/user"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AuthHandler) emailOAuthBindSecret(state string) string {
	if secret := h.oauthBindCookieSecret(); secret != "" {
		return secret + ":" + state
	}
	return ""
}

func isEmailOAuthCurrentUserBinding(session *dbent.PendingAuthSession) bool {
	return session != nil && session.Intent == oauthIntentBindCurrentUser &&
		(session.ProviderType == "github" || session.ProviderType == "google")
}

func (h *AuthHandler) createEmailOAuthBinding(c *gin.Context, provider string, userID int64, redirectTo string, profile *emailOAuthProfile) error {
	browserKey, err := generateOAuthPendingBrowserSession()
	if err != nil {
		return err
	}
	payload := emailOAuthPendingPayload(provider, userID, redirectTo, browserKey, profile)
	payload.Intent = oauthIntentBindCurrentUser
	payload.CompletionResponse = map[string]any{"redirect": redirectTo}
	setOAuthPendingBrowserCookie(c, browserKey, isRequestHTTPS(c))
	return h.createOAuthPendingSession(c, payload)
}

func emailOAuthPendingPayload(provider string, userID int64, redirectTo, browserKey string, profile *emailOAuthProfile) oauthPendingSessionPayload {
	email := strings.ToLower(strings.TrimSpace(profile.Email))
	claims := cloneOAuthMetadata(profile.Metadata)
	claims["email"] = email
	claims["email_verified"] = profile.EmailVerified
	claims["username"] = profile.Username
	claims["display_name"] = profile.DisplayName
	claims["avatar_url"] = profile.AvatarURL
	return oauthPendingSessionPayload{
		Identity: service.PendingAuthIdentityKey{
			ProviderType: provider, ProviderKey: provider, ProviderSubject: profile.Subject,
		},
		TargetUserID:           &userID,
		ResolvedEmail:          email,
		RedirectTo:             redirectTo,
		BrowserSessionKey:      browserKey,
		UpstreamIdentityClaims: claims,
	}
}

func (h *AuthHandler) startEmailOAuthSecondFactor(c *gin.Context, provider, frontendCallback, redirectTo string, user *dbent.User, profile *emailOAuthProfile) error {
	if h.totpService == nil {
		return service.ErrServiceUnavailable
	}
	browserKey, err := generateOAuthPendingBrowserSession()
	if err != nil {
		return err
	}
	payload := emailOAuthPendingPayload(provider, user.ID, redirectTo, browserKey, profile)
	payload.Intent = oauthIntentLogin
	// 保留非终态标记，通用 OAuth 兑换接口不能在 TOTP 完成前签发登录令牌。
	payload.CompletionResponse = map[string]any{"step": "totp_required", "redirect": redirectTo}
	session, err := h.newOAuthPendingSession(c, payload)
	if err != nil {
		return err
	}
	tempToken, err := h.totpService.CreatePendingOAuthBindLoginSession(c.Request.Context(), user.ID, user.Email, session.SessionToken, browserKey)
	if err != nil {
		return err
	}
	setOAuthPendingBrowserCookie(c, browserKey, isRequestHTTPS(c))
	redirectWithFragment(c, frontendCallback, url.Values{
		"requires_2fa": {"true"}, "temp_token": {tempToken},
		"user_email_masked": {service.MaskEmail(user.Email)}, "redirect": {redirectTo},
	})
	return nil
}

func (h *AuthHandler) CompleteEmailOAuthBinding(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请先登录发起绑定的账号")
		return
	}
	_, session, clearCookies, err := readPendingOAuthBrowserSession(c, h)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !isEmailOAuthCurrentUserBinding(session) || session.TargetUserID == nil || *session.TargetUserID != subject.UserID {
		response.ErrorFrom(c, infraerrors.Forbidden("OAUTH_BIND_TARGET_MISMATCH", "请使用发起绑定的账号重新授权"))
		return
	}
	if err := h.finishEmailOAuthBinding(c.Request.Context(), session, subject.UserID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	clearCookies()
	response.Success(c, gin.H{"provider": session.ProviderType, "redirect": session.RedirectTo})
}

func (h *AuthHandler) finishEmailOAuthBinding(ctx context.Context, session *dbent.PendingAuthSession, userID int64) error {
	client := h.entClient()
	tx, err := client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	// 同一用户同时发起两个授权时，串行检查该服务商是否已绑定。
	currentUser := tx.Client().User.Query().Where(dbuser.IDEQ(userID), dbuser.StatusEQ(service.StatusActive))
	if client.Driver().Dialect() == dialect.Postgres {
		currentUser.ForUpdate()
	}
	if _, err := currentUser.OnlyID(txCtx); err != nil {
		if dbent.IsNotFound(err) {
			return service.ErrUserNotActive
		}
		return err
	}
	conflict, err := tx.Client().AuthIdentity.Query().Where(
		authidentity.UserIDEQ(userID),
		authidentity.ProviderTypeEQ(session.ProviderType),
		authidentity.Or(authidentity.ProviderKeyNEQ(session.ProviderKey), authidentity.ProviderSubjectNEQ(session.ProviderSubject)),
	).Exist(txCtx)
	if err != nil {
		return err
	}
	if conflict {
		return infraerrors.Conflict("OAUTH_PROVIDER_ALREADY_BOUND", "此账号已绑定该登录方式")
	}
	now := time.Now().UTC()
	updated, err := tx.Client().PendingAuthSession.Update().Where(
		pendingauthsession.IDEQ(session.ID),
		pendingauthsession.ConsumedAtIsNil(),
		pendingauthsession.ExpiresAtGT(now),
	).SetConsumedAt(now).Save(txCtx)
	if err != nil {
		return err
	}
	if updated != 1 {
		return service.ErrPendingAuthSessionConsumed
	}
	if err := applyPendingOAuthBindingTx(txCtx, tx, h.authService, h.userService, session, nil, &userID, true, true); err != nil {
		if dbent.IsConstraintError(err) {
			return infraerrors.Conflict("AUTH_IDENTITY_OWNERSHIP_CONFLICT", "该第三方账号已绑定到其他用户")
		}
		return err
	}
	return tx.Commit()
}
