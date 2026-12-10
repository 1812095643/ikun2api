package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
)

type claudeOAuthLoopbackTransport struct {
	host string
	base http.RoundTripper
}

func (t claudeOAuthLoopbackTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "http" || r.URL.Host != t.host {
		return nil, errors.New("OAuth fixture refused a non-loopback destination")
	}
	return t.base.RoundTrip(r)
}

func newClaudeOAuthWireService(t *testing.T, handler http.Handler) (*service.OAuthService, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := NewClaudeOAuthClient().(*claudeOAuthService)
	client.tokenURL = server.URL + "/token"
	client.clientFactory = func(proxy string) (*req.Client, error) {
		c, err := createReqClient(proxy)
		if err != nil {
			return nil, err
		}
		httpClient := c.GetClient()
		httpClient.Transport = claudeOAuthLoopbackTransport{host: strings.TrimPrefix(server.URL, "http://"), base: httpClient.Transport}
		return c, nil
	}
	svc := service.NewOAuthService(nil, client)
	t.Cleanup(svc.Stop)
	return svc, server
}

func TestClaudeOAuthLifecycleWire_NarrowScopeAndExpiry(t *testing.T) {
	const original = "org:create_api_key user:profile user:inference user:plugins org:desktop_config user:projects:read"
	const reduced = "user:profile user:inference user:plugins user:projects:read"
	var mu sync.Mutex
	var observed []map[string]any
	svc, _ := newClaudeOAuthWireService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad JSON", http.StatusBadRequest)
			return
		}
		mu.Lock()
		observed = append(observed, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "rotated-access", "token_type": "bearer", "expires_in": 600, "refresh_token": "rotated-refresh", "refresh_token_expires_in": 7200, "scope": reduced})
	}))
	deadline := time.Now().Add(time.Hour).Unix()
	account := &service.Account{ID: 821, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusActive,
		Credentials: map[string]any{"access_token": "old-access", "refresh_token": "old-refresh", "scope": original, "client_id": oauth.ClientID, "refresh_token_expires_at": strconv.FormatInt(deadline, 10)}}
	token, err := svc.RefreshAccountToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "rotated-access", token.AccessToken)
	require.Equal(t, "rotated-refresh", token.RefreshToken)
	require.Equal(t, oauth.ClientID, token.ClientID)
	require.NotNil(t, token.RefreshTokenExpiresAt)
	require.Equal(t, deadline, *token.RefreshTokenExpiresAt, "rotation cannot extend the original refresh deadline")
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, observed, 1)
	require.Equal(t, reduced, observed[0]["scope"])
	for _, body := range observed {
		require.Equal(t, oauth.ClientID, body["client_id"])
		require.Equal(t, "old-refresh", body["refresh_token"])
		require.Equal(t, "refresh_token", body["grant_type"])
		require.NotContains(t, body, "expires_in")
	}
}

func TestClaudeOAuthLifecycleWire_CustomClientDoesNotRetryScope(t *testing.T) {
	var calls atomic.Int32
	var sentClient, sentScope string
	svc, _ := newClaudeOAuthWireService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		sentClient, sentScope = body["client_id"], body["scope"]
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_scope","error_description":"fixture-only-secret"}`)
	}))
	account := &service.Account{Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth,
		Credentials: map[string]any{"refresh_token": "custom-refresh", "client_id": "custom-client", "scope": "user:inference custom:granted"}}
	_, err := svc.RefreshAccountToken(context.Background(), account)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "fixture-only-secret")
	require.Equal(t, int32(1), calls.Load())
	require.Equal(t, "custom-client", sentClient)
	require.Equal(t, "user:inference custom:granted", sentScope)
}

type claudeOAuthWireAccountStore struct {
	service.AccountRepository
	mu      sync.Mutex
	account *service.Account
	writes  int
}

func cloneClaudeOAuthWireAccount(a *service.Account) *service.Account {
	if a == nil {
		return nil
	}
	copy := *a
	copy.Credentials = make(map[string]any, len(a.Credentials))
	for k, v := range a.Credentials {
		copy.Credentials[k] = v
	}
	copy.Extra = make(map[string]any, len(a.Extra))
	for k, v := range a.Extra {
		copy.Extra[k] = v
	}
	return &copy
}

func (s *claudeOAuthWireAccountStore) GetByID(_ context.Context, id int64) (*service.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.account == nil || s.account.ID != id {
		return nil, errors.New("account not found")
	}
	return cloneClaudeOAuthWireAccount(s.account), nil
}

func (s *claudeOAuthWireAccountStore) UpdateClaudeOAuthCredentialsIfUnchanged(_ context.Context, expected *service.Account, credentials map[string]any, recoverAuthError bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.account
	if current == nil || current.ID != expected.ID || current.Platform != expected.Platform || current.Type != expected.Type || current.Status != expected.Status || current.ErrorMessage != expected.ErrorMessage || !reflect.DeepEqual(current.ProxyID, expected.ProxyID) || !reflect.DeepEqual(current.Credentials, expected.Credentials) {
		return false, nil
	}
	updated := cloneClaudeOAuthWireAccount(current)
	updated.Credentials = make(map[string]any, len(credentials))
	for k, v := range credentials {
		updated.Credentials[k] = v
	}
	delete(updated.Extra, "claude_force_token_refresh")
	delete(updated.Extra, "claude_unusable_refresh_token")
	if recoverAuthError {
		updated.Status = service.StatusActive
		updated.ErrorMessage = ""
	}
	s.account = updated
	s.writes++
	return true, nil
}

func TestClaudeOAuthLifecycleWire_ConcurrentRefreshAndRelogin(t *testing.T) {
	for _, relogin := range []bool{false, true} {
		t.Run(fmt.Sprintf("relogin=%t", relogin), func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			svc, _ := newClaudeOAuthWireService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					close(started)
				}
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"access_token":"rotated-access","token_type":"bearer","expires_in":3600,"refresh_token":"rotated-refresh","scope":"user:inference"}`)
			}))
			initial := &service.Account{ID: 901, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusActive,
				Credentials: map[string]any{"access_token": "old-access", "refresh_token": "old-refresh", "expires_at": strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10), "scope": "user:inference", "client_id": oauth.ClientID}}
			store := &claudeOAuthWireAccountStore{account: cloneClaudeOAuthWireAccount(initial)}
			coordinator := service.NewOAuthRefreshAPI(store, nil)
			executor := service.NewClaudeTokenRefresher(svc)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			errs := make(chan error, 2)
			go func() { _, err := coordinator.RefreshIfNeeded(ctx, initial, executor, time.Minute); errs <- err }()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("refresh did not reach loopback issuer")
			}
			if relogin {
				store.mu.Lock()
				store.account.Credentials["access_token"] = "reauthorized-access"
				store.account.Credentials["refresh_token"] = "reauthorized-refresh"
				store.mu.Unlock()
			} else {
				go func() { _, err := coordinator.RefreshNow(ctx, initial, executor); errs <- err }()
			}
			close(release)
			firstErr := <-errs
			if relogin {
				require.Error(t, firstErr)
			} else {
				require.NoError(t, firstErr)
				require.NoError(t, <-errs)
			}
			require.Equal(t, int32(1), calls.Load(), "manual and scheduled refresh must not spend the same rotation token twice")
			latest, err := store.GetByID(ctx, initial.ID)
			require.NoError(t, err)
			if relogin {
				require.Equal(t, "reauthorized-access", latest.GetCredential("access_token"))
				require.Equal(t, "reauthorized-refresh", latest.GetCredential("refresh_token"))
				require.Zero(t, store.writes)
			} else {
				require.Equal(t, "rotated-access", latest.GetCredential("access_token"))
				require.Equal(t, "rotated-refresh", latest.GetCredential("refresh_token"))
				require.Equal(t, 1, store.writes)
			}
		})
	}
}

func (s *claudeOAuthWireAccountStore) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.account == nil || s.account.ID != id {
		return errors.New("account not found")
	}
	if s.account.Extra == nil {
		s.account.Extra = make(map[string]any)
	}
	for k, v := range updates {
		s.account.Extra[k] = v
	}
	return nil
}

func TestClaudeOAuthLifecycleWire_MalformedSuccessDoesNotOverwriteOrRepeat(t *testing.T) {
	var calls atomic.Int32
	svc, _ := newClaudeOAuthWireService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"refresh_token":"possibly-rotated-refresh","expires_in":3600}`)
	}))
	initial := &service.Account{ID: 902, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusActive,
		Credentials: map[string]any{"access_token": "still-valid-access", "refresh_token": "old-refresh", "expires_at": strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10), "scope": "user:inference", "client_id": oauth.ClientID}}
	store := &claudeOAuthWireAccountStore{account: cloneClaudeOAuthWireAccount(initial)}
	coordinator := service.NewOAuthRefreshAPI(store, nil)
	executor := service.NewClaudeTokenRefresher(svc)
	_, err := coordinator.RefreshNow(context.Background(), initial, executor)
	require.Error(t, err)
	latest, err := store.GetByID(context.Background(), initial.ID)
	require.NoError(t, err)
	require.Equal(t, initial.Credentials, latest.Credentials)
	require.Zero(t, store.writes)
	second, secondErr := coordinator.RefreshNow(context.Background(), latest, executor)
	require.True(t, secondErr != nil || second != nil && !second.Refreshed, "an ambiguous grant cannot be reported as a new successful rotation")
	require.Equal(t, int32(1), calls.Load(), "a malformed successful grant may have consumed the old refresh token")
}

func (s *claudeOAuthWireAccountStore) MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(_ context.Context, expected *service.Account, fingerprint string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.account
	if current == nil || current.ID != expected.ID || current.Platform != expected.Platform || current.Type != expected.Type || !reflect.DeepEqual(current.ProxyID, expected.ProxyID) || !reflect.DeepEqual(current.Credentials, expected.Credentials) {
		return false, nil
	}
	if current.Extra == nil {
		current.Extra = make(map[string]any)
	}
	current.Extra["claude_unusable_refresh_token"] = fingerprint
	return true, nil
}

func TestClaudeOAuthLifecycleWire_ReusedAccessTokenRecoversScheduling(t *testing.T) {
	const bearer = "reused-access"
	initial := &service.Account{ID: 903, Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true,
		Credentials: map[string]any{"access_token": bearer, "refresh_token": "retained-refresh", "expires_at": "1", "scope": "user:inference", "client_id": oauth.ClientID},
		Extra:       map[string]any{"keep": "unrelated-setting"}}
	store := &claudeOAuthWireAccountStore{account: cloneClaudeOAuthWireAccount(initial)}
	svc, _ := newClaudeOAuthWireService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = store.UpdateExtra(r.Context(), initial.ID, map[string]any{
			"claude_force_token_refresh":    fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{"903", service.AccountTypeOAuth, oauth.ClientID, bearer, "retained-refresh", "0"}, "\x00")))),
			"claude_unusable_refresh_token": "older-attempt-marker",
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"access_token":"reused-access","token_type":"bearer","expires_in":3600,"refresh_token":"retained-refresh","scope":"user:inference"}`)
	}))
	result, err := service.NewOAuthRefreshAPI(store, nil).RefreshNow(context.Background(), initial, service.NewClaudeTokenRefresher(svc))
	require.NoError(t, err)
	require.Equal(t, bearer, result.Account.GetCredential("access_token"))
	require.True(t, result.Account.IsSchedulable(), "a confirmed renewal must clear the old 401 even if the bearer string is reused")
	require.Equal(t, map[string]any{"keep": "unrelated-setting"}, result.Account.Extra)
}
