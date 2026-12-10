//go:build unit

package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type claudeAdminRefreshClient struct {
	service.ClaudeOAuthClient
	calls int
}

func (c *claudeAdminRefreshClient) RefreshToken(context.Context, string, string, string, string) (*oauth.TokenResponse, error) {
	c.calls++
	return &oauth.TokenResponse{AccessToken: "new-access", RefreshToken: "new-refresh", ExpiresIn: 3600}, nil
}

type claudeAdminRefreshRepo struct {
	service.AccountRepository
	account *service.Account
	commits int
}

func (r *claudeAdminRefreshRepo) GetByID(context.Context, int64) (*service.Account, error) {
	return r.account, nil
}
func (r *claudeAdminRefreshRepo) UpdateClaudeOAuthCredentialsIfUnchanged(_ context.Context, expected *service.Account, credentials map[string]any, _ bool) (bool, error) {
	if !reflect.DeepEqual(r.account.Credentials, expected.Credentials) {
		return false, nil
	}
	r.commits++
	r.account.Credentials = credentials
	return true, nil
}

func TestClaudeManualRefreshReturnsDurableAccountWithoutAdminOverwrite(t *testing.T) {
	client := &claudeAdminRefreshClient{}
	oauthService := service.NewOAuthService(nil, client)
	t.Cleanup(oauthService.Stop)
	original := &service.Account{ID: 88, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusActive, Credentials: map[string]any{"access_token": "old-access", "refresh_token": "old-refresh", "scope": "user:inference"}}
	durable := *original
	repo := &claudeAdminRefreshRepo{account: &durable}
	adminSvc := &grokRefreshAdminService{stubAdminService: newStubAdminService()}
	handler := &AccountHandler{adminService: adminSvc, oauthService: oauthService, oauthRefreshAPI: service.NewOAuthRefreshAPI(repo, nil)}
	updated, warning, err := handler.refreshSingleAccount(context.Background(), original)
	require.NoError(t, err)
	require.Empty(t, warning)
	require.Same(t, repo.account, updated)
	require.Equal(t, "new-refresh", updated.GetCredential("refresh_token"))
	require.Equal(t, 1, repo.commits)
	require.Equal(t, 1, client.calls)
	require.Nil(t, adminSvc.updatedCredentials, "generic admin write must not replay a stale credential snapshot")
}

func TestClaudeManualRefreshMissingCoordinatorFailsClosed(t *testing.T) {
	client := &claudeAdminRefreshClient{}
	oauthService := service.NewOAuthService(nil, client)
	t.Cleanup(oauthService.Stop)
	handler := &AccountHandler{oauthService: oauthService}
	_, _, err := handler.refreshSingleAccount(context.Background(), &service.Account{Platform: service.PlatformAnthropic, Type: service.AccountTypeSetupToken})
	require.ErrorContains(t, err, "coordinator is not configured")
	require.Zero(t, client.calls)
}

func (r *claudeAdminRefreshRepo) MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(_ context.Context, expected *service.Account, fingerprint string) (bool, error) {
	if !reflect.DeepEqual(r.account.Credentials, expected.Credentials) {
		return false, nil
	}
	if r.account.Extra == nil {
		r.account.Extra = make(map[string]any)
	}
	r.account.Extra["claude_unusable_refresh_token"] = fingerprint
	return true, nil
}

func (r *claudeAdminRefreshRepo) ReplaceClaudeOAuthGrantIfUnchanged(_ context.Context, expected *service.Account, kind string, credentials, _ map[string]any, _ bool) (bool, error) {
	if !reflect.DeepEqual(r.account.Credentials, expected.Credentials) {
		return false, nil
	}
	saved := *r.account
	saved.Type, saved.Credentials = kind, credentials
	r.account = &saved
	r.commits++
	return true, nil
}

func TestClaudeReauthorizationHandlerReplacesGrantOnly(t *testing.T) {
	original := &service.Account{ID: 9, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusDisabled,
		Credentials: map[string]any{"access_token": "old", "refresh_token": "old-refresh", "refresh_token_expires_at": "1", "scope": "user:profile", "model_mapping": map[string]any{"a": "b"}}}
	stub := newStubAdminService()
	stub.getAccountResult = original
	repo := &claudeAdminRefreshRepo{account: original}
	h := &AccountHandler{adminService: stub, oauthRefreshAPI: service.NewOAuthRefreshAPI(repo, nil)}
	router := gin.New()
	router.POST("/accounts/:id/apply-oauth-credentials", h.ApplyOAuthCredentials)
	call := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/accounts/9/apply-oauth-credentials", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		return rec
	}
	rec := call(`{"type":"setup-token","credentials":{"access_token":"bad token"}}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Zero(t, repo.commits)
	rec = call(`{"type":"setup-token","credentials":{"access_token":"new-authorization"}}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 1, repo.commits)
	require.Zero(t, stub.updateAccountCalls)
	require.NotContains(t, rec.Body.String(), "new-authorization")
	require.Equal(t, service.StatusDisabled, repo.account.Status)
	require.Equal(t, service.AccountTypeSetupToken, repo.account.Type)
	require.Equal(t, original.Credentials["model_mapping"], repo.account.Credentials["model_mapping"])
	for _, key := range []string{"refresh_token", "refresh_token_expires_at", "scope"} {
		require.NotContains(t, repo.account.Credentials, key)
	}
}
