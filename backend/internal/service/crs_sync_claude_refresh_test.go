//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
	"github.com/stretchr/testify/require"
)

type crsClaudeRefreshRepo struct {
	*crsLongContextAccountRepo
	commits          int
	credentialWrites int
}

func (r *crsClaudeRefreshRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	for _, account := range r.accounts {
		if account.ID == id {
			return account, nil
		}
	}
	return nil, errors.New("account not yet persisted")
}
func (r *crsClaudeRefreshRepo) UpdateCredentials(context.Context, int64, map[string]any) error {
	r.credentialWrites++
	return errors.New("unexpected second credential write")
}
func (r *crsClaudeRefreshRepo) UpdateClaudeOAuthCredentialsIfUnchanged(ctx context.Context, expected *Account, credentials map[string]any, _ bool) (bool, error) {
	current, err := r.GetByID(ctx, expected.ID)
	if err != nil {
		return false, err
	}
	if !reflect.DeepEqual(current.Credentials, expected.Credentials) {
		return false, nil
	}
	r.commits++
	current.Credentials = credentials
	return true, nil
}

func TestCRSClaudeCreatesBeforeCoordinatedRefreshWithoutSecondWrite(t *testing.T) {
	for _, configured := range []bool{true, false} {
		t.Run(map[bool]string{true: "configured", false: "missing-coordinator"}[configured], func(t *testing.T) {
			repo := &crsClaudeRefreshRepo{crsLongContextAccountRepo: newCRSLongContextAccountRepo()}
			calls := 0
			client := &mockClaudeOAuthClient{refreshTokenFunc: func(ctx context.Context, refreshToken, proxyURL, scope, clientID string) (*oauth.TokenResponse, error) {
				calls++
				require.Positive(t, repo.nextID, "import must be persisted before upstream refresh")
				return &oauth.TokenResponse{AccessToken: "rotated-at", RefreshToken: "rotated-rt", ExpiresIn: 3600}, nil
			}}
			oauthService := NewOAuthService(nil, client)
			t.Cleanup(oauthService.Stop)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/web/auth/login" {
					_, _ = w.Write([]byte(`{"success":true,"token":"local-admin"}`))
					return
				}
				require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"claudeAccounts": []any{map[string]any{"id": "claude-import-1", "kind": "claude", "name": "Imported", "isActive": true, "schedulable": true, "credentials": map[string]any{"access_token": "import-at", "refresh_token": "import-rt", "scope": "user:inference", "client_id": "custom-client"}}}}}))
			}))
			t.Cleanup(server.Close)
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			var coordinator *OAuthRefreshAPI
			if configured {
				coordinator = NewOAuthRefreshAPI(repo, nil)
			}
			svc := NewCRSSyncService(repo, nil, oauthService, nil, nil, cfg, coordinator)
			result, err := svc.SyncFromCRS(context.Background(), SyncFromCRSInput{BaseURL: server.URL, Username: "local-admin", Password: "local-password"})
			require.NoError(t, err)
			require.Equal(t, 1, result.Created)
			require.Len(t, result.Items, 1)
			require.Zero(t, repo.credentialWrites)
			if configured {
				require.Empty(t, result.Items[0].Error)
				require.Equal(t, 1, calls)
				require.Equal(t, 1, repo.commits)
				require.Equal(t, "rotated-rt", repo.accounts["claude-import-1"].GetCredential("refresh_token"))
			} else {
				require.Contains(t, result.Items[0].Error, "coordinator is not configured")
				require.Zero(t, calls)
				require.Equal(t, "import-rt", repo.accounts["claude-import-1"].GetCredential("refresh_token"))
			}
		})
	}
}

func (r *crsClaudeRefreshRepo) MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(ctx context.Context, expected *Account, fingerprint string) (bool, error) {
	current, err := r.GetByID(ctx, expected.ID)
	if err != nil {
		return false, err
	}
	if !reflect.DeepEqual(current.Credentials, expected.Credentials) {
		return false, nil
	}
	if current.Extra == nil {
		current.Extra = make(map[string]any)
	}
	current.Extra[claudeUnusableRefreshTokenKey] = fingerprint
	return true, nil
}
