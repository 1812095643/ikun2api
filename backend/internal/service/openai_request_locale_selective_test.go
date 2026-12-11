package service

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeOpenAIRequestLocaleCountryScopesAndModes(t *testing.T) {
	for _, accountType := range []string{AccountTypeOAuth, AccountTypeSetupToken, AccountTypeAPIKey} {
		for _, platform := range []string{PlatformOpenAI, PlatformAnthropic} {
			for _, mode := range []string{"", "preserve", "omit", "override", "override_if_present"} {
				for _, country := range []string{"US", "XX"} {
					for _, incoming := range []string{`{"input":[]}`, `{"input":[],"request_country":"DE"}`, `{"input":[],"request_country":null}`} {
						account := &Account{Platform: platform, Type: accountType, Extra: map[string]any{openAIRequestCountryModeExtraKey: mode, openAIRequestCountryExtraKey: country}}
						for _, transport := range []string{"http", "ws"} {
							out := normalizeOpenAIRequestLocale(context.Background(), account, []byte(incoming), transport)
							value := gjson.GetBytes(out, "request_country")
							if platform == PlatformOpenAI && accountType == AccountTypeAPIKey {
								require.False(t, value.Exists())
							} else if !account.IsOpenAIOAuthLike() || mode == "" || mode == "preserve" || (mode == "override_if_present" && !gjson.Get(incoming, "request_country").Exists()) {
								require.Equal(t, incoming, string(out))
							} else if mode == "omit" {
								require.False(t, value.Exists())
							} else if country == "XX" {
								require.True(t, value.Exists())
								require.Equal(t, gjson.Null, value.Type)
							} else {
								require.Equal(t, country, value.String())
							}
							require.JSONEq(t, string(out), string(normalizeOpenAIRequestLocale(context.Background(), account, out, transport)))
						}
					}
				}
			}
		}
	}
}

func TestOpenAIExplicitLocaleOnlyTouchesRequestedFields(t *testing.T) {
	body := []byte(`{"request_country":"DE","input":[{"role":"user","content":"<environment_context><current_date>2001-04-06</current_date><date_utc>1998-01-01</date_utc><timezone>UTC</timezone></environment_context>"},{"role":"user","content":"Tokyo at 7:30 UTC"},{"role":"assistant","content":"<environment_context><timezone>UTC</timezone></environment_context>"}],"tools":[{"type":"web_search","user_location":{"timezone":"UTC","country":"DE","city":"Berlin"}}],"settings":{"user_location":{"timezone":"UTC","city":"Berlin"}}}`)
	for _, kind := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
		for _, transport := range []string{"http", "ws", "alpha_search"} {
			acc := &Account{Platform: PlatformOpenAI, Type: kind, Extra: map[string]any{openAIRequestCountryModeExtraKey: "preserve", openAIRequestTimezoneModeExtraKey: "omit"}}
			s := &OpenAIGatewayService{}
			out := s.normalizeOpenAIRequestLocale(context.Background(), acc, body, transport)
			env := gjson.GetBytes(out, "input.0.content").String()
			require.NotContains(t, env, "<timezone>")
			require.Contains(t, env, "2001-04-06")
			require.Contains(t, env, "1998-01-01")
			require.Equal(t, "Tokyo at 7:30 UTC", gjson.GetBytes(out, "input.1.content").String())
			require.Contains(t, gjson.GetBytes(out, "input.2.content").String(), "<timezone>UTC</timezone>")
			require.False(t, gjson.GetBytes(out, "tools.0.user_location.timezone").Exists())
			require.Equal(t, "Berlin", gjson.GetBytes(out, "tools.0.user_location.city").String())
			require.Equal(t, "DE", gjson.GetBytes(out, "request_country").String())
			if transport == "alpha_search" {
				require.False(t, gjson.GetBytes(out, "settings.user_location.timezone").Exists())
			}
			acc.Extra[openAIRequestTimezoneModeExtraKey] = "override"
			acc.Extra[openAIRequestTimezoneExtraKey] = "Asia/Tokyo"
			out = s.normalizeOpenAIRequestLocale(context.Background(), acc, body, transport)
			require.Contains(t, gjson.GetBytes(out, "input.0.content").String(), "<timezone>Asia/Tokyo</timezone>")
			require.Equal(t, "Berlin", gjson.GetBytes(out, "tools.0.user_location.city").String())
			acc.Extra[openAIRequestTimezoneModeExtraKey] = "preserve"
			require.Equal(t, body, s.normalizeOpenAIRequestLocale(context.Background(), acc, body, transport))
		}
	}
}
func TestOpenAIRequestCountryDuplicateAndBlank(t *testing.T) {
	body := []byte(`{"request_country":"DE","request_country":null,"meta":{"request_country":5},"n":9876543210987654321}`)
	acc := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: map[string]any{openAIRequestCountryModeExtraKey: "override", openAIRequestCountryExtraKey: "US"}}
	out := normalizeOpenAIRequestCountry(acc, body)
	require.JSONEq(t, `{"request_country":"US","meta":{"request_country":5},"n":9876543210987654321}`, string(out))
	require.Contains(t, string(out), "9876543210987654321")
	acc.Type = AccountTypeAPIKey
	out = normalizeOpenAIRequestCountry(acc, body)
	require.False(t, gjson.GetBytes(out, "request_country").Exists())
	require.Equal(t, int64(5), gjson.GetBytes(out, "meta.request_country").Int())
}

func TestOpenAIAPIKeyCountryNotRestoredFromCachedRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, passthrough := range []bool{false, true} {
		body := []byte(`{"model":"gpt-5.4","stream":false,"request_country":"DE","input":[{"role":"user","content":"hello"}]}`)
		client, _ := gin.CreateTestContext(httptest.NewRecorder())
		client.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		var cached map[string]any
		require.NoError(t, json.Unmarshal(body, &cached))
		client.Set("openai_parsed_request_body", cached)
		upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"resp_country","model":"gpt-5.4","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`))}}
		svc := &OpenAIGatewayService{httpUpstream: upstream}
		account := &Account{ID: 101, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test"}, Extra: map[string]any{"openai_passthrough": passthrough}}
		_, err := svc.Forward(context.Background(), client, account, body)
		require.NoError(t, err)
		require.Equal(t, "gpt-5.4", gjson.GetBytes(upstream.lastBody, "model").String())
		require.False(t, gjson.GetBytes(upstream.lastBody, "request_country").Exists())
		require.Equal(t, "DE", cached["request_country"])
		require.Equal(t, "DE", gjson.GetBytes(body, "request_country").String())
	}
}

func TestOpenAIAPIKeyCountryOmitsEveryTopLevelOccurrence(t *testing.T) {
	body := []byte(`{"request_countr\u0079":null,"input":{"request_country":"keep"},"request_country":"DE","large":9007199254740993}`)
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	out := normalizeOpenAIRequestLocale(context.Background(), account, body, "http")
	require.Equal(t, `{"input":{"request_country":"keep"},"large":9007199254740993}`, string(out))
}

func TestOpenAIExplicitLocaleFinalRequests(t *testing.T) {
	acc := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "local"}, Extra: map[string]any{openAIRequestTimezoneModeExtraKey: "preserve", openAIRequestCountryModeExtraKey: "override_if_present", openAIRequestCountryExtraKey: "FR"}}
	svc := &OpenAIGatewayService{}
	for _, path := range []string{"/v1/responses", "/v1/responses/compact"} {
		for _, passthrough := range []bool{true, false} {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, path, nil)
			var req *http.Request
			var err error
			source := []byte(`{"model":"gpt-5.4","input":[],"request_country":null}`)
			if passthrough {
				req, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), ctx, acc, source, "local")
			} else {
				req, err = svc.buildUpstreamRequest(context.Background(), ctx, acc, source, "local", false, "", true)
			}
			require.NoError(t, err)
			actual, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.NoError(t, req.Body.Close())
			require.Equal(t, "FR", gjson.GetBytes(actual, "request_country").String())
			replay, err := req.GetBody()
			require.NoError(t, err)
			repeated, err := io.ReadAll(replay)
			require.NoError(t, err)
			require.NoError(t, replay.Close())
			require.Equal(t, actual, repeated)
		}
	}
}
