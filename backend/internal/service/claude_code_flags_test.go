package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDecodeClaudeCodeFlagsValuePrecedence(t *testing.T) {
	values, err := decodeClaudeCodeFlags([]byte(`{"features":{"off":{"value":false,"defaultValue":true},"zero":{"defaultValue":0},"empty":{"value":""},"null":{"value":null,"defaultValue":true},"nested":{"value":{"items":[false,0,null]}},"invalid":true,"valueless":{"rules":[]}}}`))
	require.NoError(t, err)
	require.Equal(t, map[string]json.RawMessage{"off": json.RawMessage(`false`), "zero": json.RawMessage(`0`), "empty": json.RawMessage(`""`), "null": json.RawMessage(`null`), "nested": json.RawMessage(`{"items":[false,0,null]}`)}, values)
}

func TestDecodeClaudeCodeFlagsRejectsInvalidPayload(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `{"features":null}`, `{"features":[]}`, `{"features":{"x":true}}`, `{"features":{"x":{}}}`, `{"error":"secret","features":{}}`, `{"features":{}} trailing`} {
		t.Run(body, func(t *testing.T) {
			_, err := decodeClaudeCodeFlags([]byte(body))
			require.Error(t, err)
			require.NotContains(t, err.Error(), "secret")
		})
	}
	values, err := decodeClaudeCodeFlags([]byte(`{"features":{}}`))
	require.NoError(t, err)
	require.Empty(t, values)
}

func TestClaudeCodeFlagsRejectsUnsupportedAccountsBeforeCredentials(t *testing.T) {
	parent := int64(3)
	for _, account := range []*Account{nil, {Platform: PlatformAnthropic, Type: AccountTypeAPIKey}, {Platform: PlatformOpenAI, Type: AccountTypeOAuth}, {Platform: PlatformAnthropic, Type: AccountTypeOAuth, ParentAccountID: &parent}} {
		s := &ClaudeCodeFlagsService{accounts: resetAccountStub{account}, do: func(*http.Request, string) (*http.Response, error) {
			t.Fatal("unexpected network request")
			return nil, nil
		}}
		_, err := s.Query(context.Background(), 1)
		require.Error(t, err)
	}
}

type readOnlyFlagsDevice string

func (id readOnlyFlagsDevice) GetDeviceID(context.Context, int64) (string, error) {
	return string(id), nil
}

func TestClaudeCodeFlagsReadsBoundIdentityAndRejectsUnusableInputs(t *testing.T) {
	device := strings.Repeat("a", 64)
	account := &Account{ID: 7, Platform: PlatformAnthropic, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "local-only", "expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "account_uuid": "own-account"}}
	calls := 0
	svc := &ClaudeCodeFlagsService{accounts: resetAccountStub{account}, identity: readOnlyFlagsDevice(device), do: func(r *http.Request, proxy string) (*http.Response, error) {
		calls++
		require.Equal(t, "", proxy)
		require.Equal(t, claudeCodeFlagsURL, r.URL.String())
		require.Equal(t, "Bearer local-only", r.Header.Get("Authorization"))
		var body struct{ Attributes map[string]any }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, device, body.Attributes["deviceID"])
		require.Equal(t, "own-account", body.Attributes["accountUUID"])
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"features":{"sample":{"value":false}}}`))}, nil
	}}
	got, err := svc.Query(context.Background(), 7)
	require.NoError(t, err)
	require.JSONEq(t, "false", string(got.Features["sample"]))
	svc.identity = readOnlyFlagsDevice("")
	_, err = svc.Query(context.Background(), 7)
	require.Error(t, err)
	svc.identity = readOnlyFlagsDevice(device)
	account.Credentials["expires_at"] = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	_, err = svc.Query(context.Background(), 7)
	require.Error(t, err)
	origin := int64(5)
	account.ProxyFallbackOriginID = &origin
	_, err = svc.Query(context.Background(), 7)
	require.ErrorIs(t, err, ErrProxyQuarantined)
	require.Equal(t, 1, calls)
}
