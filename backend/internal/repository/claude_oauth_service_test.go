package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type ClaudeOAuthServiceSuite struct {
	suite.Suite
	client *claudeOAuthService
}

// requestCapture holds captured request data for assertions in the main goroutine.
type requestCapture struct {
	path        string
	method      string
	cookies     []*http.Cookie
	body        []byte
	bodyJSON    map[string]any
	contentType string
}

func newTestReqClient(rt http.RoundTripper) *req.Client {
	c := req.C()
	c.GetClient().Transport = rt
	return c
}

func (s *ClaudeOAuthServiceSuite) TestGetOrganizationUUID() {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantErr    bool
		errContain string
		wantUUID   string
		validate   func(captured requestCapture)
	}{
		{
			name: "success",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`[{"uuid":"org-1"}]`))
			},
			wantUUID: "org-1",
			validate: func(captured requestCapture) {
				require.Equal(s.T(), "/api/organizations", captured.path, "unexpected path")
				require.Len(s.T(), captured.cookies, 1, "expected 1 cookie")
				require.Equal(s.T(), "sessionKey", captured.cookies[0].Name)
				require.Equal(s.T(), "sess", captured.cookies[0].Value)
			},
		},
		{
			name: "non_200_returns_error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("unauthorized"))
			},
			wantErr:    true,
			errContain: "401",
		},
		{
			name: "invalid_json_returns_error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("not-json"))
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var captured requestCapture

			rt := newInProcessTransport(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured.path = r.URL.Path
				captured.cookies = r.Cookies()
				tt.handler(w, r)
			}), nil)

			client, ok := NewClaudeOAuthClient().(*claudeOAuthService)
			require.True(s.T(), ok, "type assertion failed")
			s.client = client
			s.client.baseURL = "http://in-process"
			s.client.clientFactory = func(string) (*req.Client, error) { return newTestReqClient(rt), nil }

			got, err := s.client.GetOrganizationUUID(context.Background(), "sess", "")

			if tt.wantErr {
				require.Error(s.T(), err)
				if tt.errContain != "" {
					require.ErrorContains(s.T(), err, tt.errContain)
				}
				return
			}

			require.NoError(s.T(), err)
			require.Equal(s.T(), tt.wantUUID, got)
			if tt.validate != nil {
				tt.validate(captured)
			}
		})
	}
}

func (s *ClaudeOAuthServiceSuite) TestGetAuthorizationCode() {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		wantErr  bool
		wantCode string
		validate func(captured requestCapture)
	}{
		{
			name: "parses_redirect_uri",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{
					"redirect_uri": oauth.RedirectURI + "?code=AUTH&state=STATE",
				})
			},
			wantCode: "AUTH#STATE",
			validate: func(captured requestCapture) {
				require.True(s.T(), strings.HasPrefix(captured.path, "/v1/oauth/") && strings.HasSuffix(captured.path, "/authorize"), "unexpected path: %s", captured.path)
				require.Equal(s.T(), http.MethodPost, captured.method, "expected POST")
				require.Len(s.T(), captured.cookies, 1, "expected 1 cookie")
				require.Equal(s.T(), "sess", captured.cookies[0].Value)
				require.Equal(s.T(), "org-1", captured.bodyJSON["organization_uuid"])
				require.Equal(s.T(), oauth.ClientID, captured.bodyJSON["client_id"])
				require.Equal(s.T(), oauth.RedirectURI, captured.bodyJSON["redirect_uri"])
				require.Equal(s.T(), "st", captured.bodyJSON["state"])
			},
		},
		{
			name: "missing_code_returns_error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{
					"redirect_uri": oauth.RedirectURI + "?state=STATE", // no code
				})
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var captured requestCapture

			rt := newInProcessTransport(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured.path = r.URL.Path
				captured.method = r.Method
				captured.cookies = r.Cookies()
				captured.body, _ = io.ReadAll(r.Body)
				_ = json.Unmarshal(captured.body, &captured.bodyJSON)
				tt.handler(w, r)
			}), nil)

			client, ok := NewClaudeOAuthClient().(*claudeOAuthService)
			require.True(s.T(), ok, "type assertion failed")
			s.client = client
			s.client.baseURL = "http://in-process"
			s.client.clientFactory = func(string) (*req.Client, error) { return newTestReqClient(rt), nil }

			code, err := s.client.GetAuthorizationCode(context.Background(), "sess", "org-1", oauth.ScopeInference, "cc", "st", "")

			if tt.wantErr {
				require.Error(s.T(), err)
				return
			}

			require.NoError(s.T(), err)
			require.Equal(s.T(), tt.wantCode, code)
			if tt.validate != nil {
				tt.validate(captured)
			}
		})
	}
}

func (s *ClaudeOAuthServiceSuite) TestExchangeCodeForToken() {
	tests := []struct {
		name         string
		handler      http.HandlerFunc
		code         string
		isSetupToken bool
		wantErr      bool
		wantResp     *oauth.TokenResponse
		validate     func(captured requestCapture)
	}{
		{
			name: "sends_state_when_embedded",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(oauth.TokenResponse{
					AccessToken:  "at",
					TokenType:    "bearer",
					ExpiresIn:    3600,
					RefreshToken: "rt",
					Scope:        "s",
				})
			},
			code:         "AUTH#STATE2",
			isSetupToken: false,
			wantResp: &oauth.TokenResponse{
				AccessToken:  "at",
				RefreshToken: "rt",
			},
			validate: func(captured requestCapture) {
				require.Equal(s.T(), http.MethodPost, captured.method, "expected POST")
				require.True(s.T(), strings.HasPrefix(captured.contentType, "application/json"), "unexpected content-type")
				require.Equal(s.T(), "AUTH", captured.bodyJSON["code"])
				require.Equal(s.T(), "STATE2", captured.bodyJSON["state"])
				require.Equal(s.T(), oauth.ClientID, captured.bodyJSON["client_id"])
				require.Equal(s.T(), oauth.RedirectURI, captured.bodyJSON["redirect_uri"])
				require.Equal(s.T(), "ver", captured.bodyJSON["code_verifier"])
				// Regular OAuth should not include expires_in
				require.Nil(s.T(), captured.bodyJSON["expires_in"], "regular OAuth should not include expires_in")
			},
		},
		{
			name: "setup_token_omits_expires_in",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(oauth.TokenResponse{
					AccessToken: "at",
					TokenType:   "bearer",
					ExpiresIn:   31536000,
				})
			},
			code:         "AUTH",
			isSetupToken: true,
			wantResp: &oauth.TokenResponse{
				AccessToken: "at",
			},
			validate: func(captured requestCapture) {
				require.Nil(s.T(), captured.bodyJSON["expires_in"], "setup token should not include expires_in")
			},
		},
		{
			name: "non_200_returns_error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte("bad request"))
			},
			code:         "AUTH",
			isSetupToken: false,
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var captured requestCapture

			rt := newInProcessTransport(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured.method = r.Method
				captured.contentType = r.Header.Get("Content-Type")
				captured.body, _ = io.ReadAll(r.Body)
				_ = json.Unmarshal(captured.body, &captured.bodyJSON)
				tt.handler(w, r)
			}), nil)

			client, ok := NewClaudeOAuthClient().(*claudeOAuthService)
			require.True(s.T(), ok, "type assertion failed")
			s.client = client
			s.client.tokenURL = "http://in-process/token"
			s.client.clientFactory = func(string) (*req.Client, error) { return newTestReqClient(rt), nil }

			resp, err := s.client.ExchangeCodeForToken(context.Background(), tt.code, "ver", "", "", tt.isSetupToken)

			if tt.wantErr {
				require.Error(s.T(), err)
				return
			}

			require.NoError(s.T(), err)
			require.Equal(s.T(), tt.wantResp.AccessToken, resp.AccessToken)
			require.Equal(s.T(), tt.wantResp.RefreshToken, resp.RefreshToken)
			if tt.validate != nil {
				tt.validate(captured)
			}
		})
	}
}

func (s *ClaudeOAuthServiceSuite) TestRefreshToken() {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		wantErr  bool
		wantResp *oauth.TokenResponse
		validate func(captured requestCapture)
	}{
		{
			name: "sends_json_format",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(oauth.TokenResponse{
					AccessToken:  "new_access_token",
					TokenType:    "bearer",
					ExpiresIn:    28800,
					RefreshToken: "new_refresh_token",
					Scope:        "user:profile user:inference",
				})
			},
			wantResp: &oauth.TokenResponse{
				AccessToken:  "new_access_token",
				RefreshToken: "new_refresh_token",
			},
			validate: func(captured requestCapture) {
				require.Equal(s.T(), http.MethodPost, captured.method, "expected POST")
				// 验证使用 JSON 格式（不是 form 格式）
				require.True(s.T(), strings.HasPrefix(captured.contentType, "application/json"),
					"expected JSON content-type, got: %s", captured.contentType)
				// 验证 JSON body 内容
				require.Equal(s.T(), "refresh_token", captured.bodyJSON["grant_type"])
				require.Equal(s.T(), "rt", captured.bodyJSON["refresh_token"])
				require.Equal(s.T(), oauth.ClientID, captured.bodyJSON["client_id"])
			},
		},
		{
			name: "returns_new_refresh_token",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(oauth.TokenResponse{
					AccessToken:  "at",
					TokenType:    "bearer",
					ExpiresIn:    28800,
					RefreshToken: "rotated_rt", // Anthropic rotates refresh tokens
				})
			},
			wantResp: &oauth.TokenResponse{
				AccessToken:  "at",
				RefreshToken: "rotated_rt",
			},
		},
		{
			name: "non_200_returns_error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var captured requestCapture

			rt := newInProcessTransport(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured.method = r.Method
				captured.contentType = r.Header.Get("Content-Type")
				captured.body, _ = io.ReadAll(r.Body)
				_ = json.Unmarshal(captured.body, &captured.bodyJSON)
				tt.handler(w, r)
			}), nil)

			client, ok := NewClaudeOAuthClient().(*claudeOAuthService)
			require.True(s.T(), ok, "type assertion failed")
			s.client = client
			s.client.tokenURL = "http://in-process/token"
			s.client.clientFactory = func(string) (*req.Client, error) { return newTestReqClient(rt), nil }

			resp, err := s.client.RefreshToken(context.Background(), "rt", "", "user:inference", "")

			if tt.wantErr {
				require.Error(s.T(), err)
				return
			}

			require.NoError(s.T(), err)
			require.Equal(s.T(), tt.wantResp.AccessToken, resp.AccessToken)
			require.Equal(s.T(), tt.wantResp.RefreshToken, resp.RefreshToken)
			if tt.validate != nil {
				tt.validate(captured)
			}
		})
	}
}

func TestClaudeOAuthServiceSuite(t *testing.T) {
	suite.Run(t, new(ClaudeOAuthServiceSuite))
}

func TestClaudeTokenGrantValidationHTTP(t *testing.T) {
	for _, grant := range []string{"authorization_code", "refresh_token"} {
		for _, tc := range []struct {
			name, body string
			valid      bool
		}{
			{"valid", `{"access_token":"access","expires_in":3600,"token_type":"bEaReR","refresh_token_expires_in":0}`, true},
			{"absent_optional_fields", `{"access_token":"access","expires_in":1}`, true},
			{"empty_access", `{"access_token":" ","expires_in":3600}`, false},
			{"leading_access_space", `{"access_token":" secret","expires_in":3600}`, false},
			{"trailing_access_space", `{"access_token":"secret ","expires_in":3600}`, false},
			{"embedded_access_space", `{"access_token":"sec ret","expires_in":3600}`, false},
			{"access_crlf", `{"access_token":"secret\r\nheader","expires_in":3600}`, false},
			{"access_control", `{"access_token":"secret\u0000","expires_in":3600}`, false},
			{"access_unicode_space", `{"access_token":"secret\u2003","expires_in":3600}`, false},
			{"refresh_whitespace", `{"access_token":"secret","expires_in":3600,"refresh_token":" \t "}`, false},
			{"opaque_refresh", `{"access_token":"access","expires_in":3600,"refresh_token":"opaque+/=:value"}`, true},
			{"missing_expiry", `{"access_token":"secret"}`, false},
			{"zero_expiry", `{"access_token":"secret","expires_in":0}`, false},
			{"negative_expiry", `{"access_token":"secret","expires_in":-1}`, false},
			{"overflow_expiry", `{"access_token":"secret","expires_in":9223372036854775807}`, false},
			{"negative_refresh_expiry", `{"access_token":"secret","expires_in":1,"refresh_token_expires_in":-1}`, false},
			{"overflow_refresh_expiry", `{"access_token":"secret","expires_in":1,"refresh_token_expires_in":9223372036854775807}`, false},
			{"wrong_type", `{"access_token":"secret","expires_in":1,"token_type":"Basic"}`, false},
			{"malformed", `{"access_token":"secret","expires_in":"secret"}`, false},
			{"null", `null`, false},
		} {
			t.Run(grant+"/"+tc.name, func(t *testing.T) {
				requests := make(chan map[string]any, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]any
					_ = json.NewDecoder(r.Body).Decode(&body)
					requests <- body
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, tc.body)
				}))
				defer server.Close()
				client := &claudeOAuthService{tokenURL: server.URL, clientFactory: createReqClient}
				var response *oauth.TokenResponse
				var err error
				if grant == "authorization_code" {
					response, err = client.ExchangeCodeForToken(context.Background(), "code", "verifier", "state", "", false)
				} else {
					response, err = client.RefreshToken(context.Background(), "refresh-secret", "", "", "imported-client")
				}
				if tc.valid {
					require.NoError(t, err)
					require.NotNil(t, response)
				} else {
					var tokenErr *oauth.TokenError
					require.ErrorAs(t, err, &tokenErr)
					require.Equal(t, "invalid_token_response", tokenErr.Code)
					require.NotContains(t, err.Error(), "secret")
					require.Nil(t, response)
				}
				body := <-requests
				require.Equal(t, grant, body["grant_type"])
				if grant == "refresh_token" {
					require.Equal(t, "imported-client", body["client_id"])
					require.NotContains(t, body, "scope")
				} else {
					require.Equal(t, oauth.ClientID, body["client_id"])
				}
			})
		}
	}
}

func TestClaudeGrantDoesNotRedirectSecrets(t *testing.T) {
	var forwarded atomic.Int32
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer next.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, next.URL, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	client := &claudeOAuthService{tokenURL: origin.URL, clientFactory: createReqClient}
	_, err := client.ExchangeCodeForToken(context.Background(), "local-code", "local-verifier", "local-state", "", false)
	require.Error(t, err)
	_, err = client.RefreshToken(context.Background(), "local-refresh", "", "user:inference", "")
	require.Error(t, err)
	require.Zero(t, forwarded.Load())
}

func TestClaudeRefreshScopeRejectionDoesNotWidenHTTP(t *testing.T) {
	const original = "org:create_api_key user:inference user:profile org:desktop_config"
	for _, tc := range []struct {
		name, clientID, accountType, granted, errorBody string
		status                                          int
	}{
		{"string_error", "", service.AccountTypeOAuth, original, `{"error":"invalid_scope","error_description":"refresh-secret"}`, 400},
		{"nested_type", "", service.AccountTypeOAuth, original, `{"error":{"type":"invalid_scope","message":"refresh-secret"}}`, 400},
		{"nested_code", "", service.AccountTypeOAuth, original, `{"error":{"code":"invalid_scope"}}`, 400},
		{"conflicting_type_and_code", "", service.AccountTypeOAuth, original, `{"error":{"type":"invalid_grant","code":"invalid_scope"}}`, 400},
		{"generic_type_and_code", "", service.AccountTypeOAuth, original, `{"error":{"type":"invalid_request_error","code":"invalid_scope"}}`, 400},
		{"wrong_status", "", service.AccountTypeOAuth, original, `{"error":"invalid_scope"}`, 401},
		{"invalid_grant", "", service.AccountTypeOAuth, original, `{"error":"invalid_grant"}`, 400},
		{"unstructured", "", service.AccountTypeOAuth, original, `invalid_scope refresh-secret`, 400},
		{"description_only", "", service.AccountTypeOAuth, original, `{"error":"invalid_grant","error_description":"invalid_scope"}`, 400},
		{"custom_client", "custom", service.AccountTypeOAuth, original, `{"error":"invalid_scope"}`, 400},
		{"setup", "", service.AccountTypeSetupToken, original, `{"error":"invalid_scope"}`, 400},
		{"unchanged", "", service.AccountTypeOAuth, "user:inference", `{"error":"invalid_scope"}`, 400},
		{"no_inference", "", service.AccountTypeOAuth, "org:create_api_key user:profile", `{"error":"invalid_scope"}`, 400},
		{"missing_scope", "", service.AccountTypeOAuth, "", `{"error":"invalid_scope"}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := make(chan map[string]any, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				requests <- body
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.errorBody)
			}))
			defer server.Close()
			client := &claudeOAuthService{tokenURL: server.URL, clientFactory: createReqClient}
			svc := service.NewOAuthService(nil, client)
			defer svc.Stop()
			expiry := time.Now().Unix() + 600
			account := &service.Account{Type: tc.accountType, Credentials: map[string]any{
				"refresh_token": "refresh-secret", "scope": tc.granted, "client_id": tc.clientID, "refresh_token_expires_at": expiry,
			}}
			_, err := svc.RefreshAccountToken(context.Background(), account)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "refresh-secret")
			require.Len(t, requests, 1)
			body := <-requests
			wantClient := tc.clientID
			if wantClient == "" {
				wantClient = oauth.ClientID
			}
			require.Equal(t, wantClient, body["client_id"])
			if tc.granted == "" {
				require.NotContains(t, body, "scope")
			}
			if tc.clientID == "custom" {
				require.Equal(t, tc.granted, body["scope"])
			}
			if tc.accountType == service.AccountTypeSetupToken {
				require.Equal(t, oauth.ScopeInference, body["scope"])
			}
			if tc.granted == original && tc.clientID == "" && tc.accountType != service.AccountTypeSetupToken {
				require.Equal(t, "user:profile user:inference", body["scope"])
			}
		})
	}
}

func TestClaudeRefreshEffectiveClientIDHTTP(t *testing.T) {
	for _, throughService := range []bool{false, true} {
		for _, tc := range []struct{ input, want string }{
			{"", oauth.ClientID},
			{" \t\n", oauth.ClientID},
			{" " + oauth.ClientID + "\t", oauth.ClientID},
			{" custom-client \t", "custom-client"},
		} {
			t.Run(tc.input+"/service="+fmt.Sprint(throughService), func(t *testing.T) {
				requests := make(chan map[string]any, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]any
					_ = json.NewDecoder(r.Body).Decode(&body)
					requests <- body
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{"access_token":"access","expires_in":3600}`)
				}))
				defer server.Close()
				client := &claudeOAuthService{tokenURL: server.URL, clientFactory: createReqClient}
				if throughService {
					svc := service.NewOAuthService(nil, client)
					defer svc.Stop()
					info, err := svc.RefreshToken(context.Background(), " opaque-refresh ", "", "", tc.input)
					require.NoError(t, err)
					require.Equal(t, tc.want, info.ClientID)
				} else {
					_, err := client.RefreshToken(context.Background(), " opaque-refresh ", "", "", tc.input)
					require.NoError(t, err)
				}
				body := <-requests
				require.Equal(t, tc.want, body["client_id"])
				require.Equal(t, " opaque-refresh ", body["refresh_token"])
			})
		}
	}
}
