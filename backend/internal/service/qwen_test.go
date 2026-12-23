//go:build unit

package service

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestQwenCreateAccount(t *testing.T) {
	input := &CreateAccountInput{Platform: PlatformQwen, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test"}}
	a, err := buildAccountForCreate(input, nil)
	require.NoError(t, err)
	require.Equal(t, APIProtocolResponses, a.GetAPIProtocol())
	require.Equal(t, DefaultQwenBaseURL, a.GetOpenAIBaseURL())
	require.Equal(t, DefaultQwenTestModel, a.QwenTestModels()[0].ID)
	for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken, AccountTypeUpstream} {
		input.Type = typ
		_, err = buildAccountForCreate(input, nil)
		require.Error(t, err)
	}
	input.Type = AccountTypeAPIKey
	for _, cred := range []map[string]any{{"api_key": " "}, {"api_key": "sk-test", "api_protocol": "other"}} {
		input.Credentials = cred
		_, err = buildAccountForCreate(input, nil)
		require.Error(t, err)
	}
}

func TestQwenCreateRateSync(t *testing.T) {
	on, off := true, false
	input := &CreateAccountInput{
		Platform: PlatformQwen, Type: AccountTypeAPIKey, RateSyncEnabled: &on,
		Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://relay.example/v1"},
	}
	account, err := buildAccountForCreate(input, map[string]any{CNAPIKeyPassthroughExtraKey: true})
	require.NoError(t, err)
	require.True(t, account.IsCNAPIKeyPassthroughEnabled())
	require.True(t, upstreamBillingRateSyncEnabled(account))
	require.Equal(t, true, account.Extra[UpstreamBillingProbeEnabledExtraKey])
	require.NotContains(t, account.Extra, UpstreamBillingGroupSyncEnabledExtraKey)

	input.ProbeEnabled = &off
	_, err = buildAccountForCreate(input, nil)
	require.ErrorIs(t, err, ErrUpstreamBillingRateSyncRequiresProbe)
	input.ProbeEnabled = &on
	input.RateMultiplier = new(0.5)
	_, err = buildAccountForCreate(input, nil)
	require.ErrorIs(t, err, ErrUpstreamBillingRateSyncConflict)
}

func TestQwenTestEndpointIsRequestScoped(t *testing.T) {
	for _, tc := range []struct {
		endpoint, target string
		response         func() *http.Response
	}{
		{"", "https://dashscope-intl.aliyuncs.com/compatible-mode/v1/responses", adaptiveCNResponsesTestResponse},
		{APIProtocolResponses, "https://dashscope-intl.aliyuncs.com/compatible-mode/v1/responses", adaptiveCNResponsesTestResponse},
		{APIProtocolChatCompletions, "https://dashscope-intl.aliyuncs.com/compatible-mode/v1/chat/completions", adaptiveCNChatTestResponse},
		{APIProtocolAnthropic, "https://dashscope-intl.aliyuncs.com/apps/anthropic/v1/messages", adaptiveCNAnthropicTestResponse},
	} {
		t.Run(tc.endpoint, func(t *testing.T) {
			a := &Account{ID: 10, Platform: PlatformQwen, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://dashscope-intl.aliyuncs.com/compatible-mode/v1", "api_key": "sk-test", "model_mapping": map[string]any{"team": "qwen3.6-plus"}}}
			svc, up := adaptiveCNAccountTestService(a, tc.response())
			c, rec := newTestContext()
			err := svc.TestAccountConnection(c, a.ID, "", "hello-qwen", "", AccountTestOptions{Endpoint: tc.endpoint})
			require.NoError(t, err)
			require.Len(t, up.requests, 1)
			require.Equal(t, tc.target, up.lastReq.URL.String())
			require.Equal(t, "qwen3.6-plus", gjson.GetBytes(up.lastBody, "model").String())
			require.Contains(t, string(up.lastBody), "hello-qwen")
			require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"test_complete"`))
			require.NotContains(t, a.Credentials, "api_protocol")
			require.Equal(t, "https://dashscope-intl.aliyuncs.com/compatible-mode/v1", a.GetCredential("base_url"))
		})
	}
}

func TestQwenAdaptiveSingleEndpointAndInvalidProbe(t *testing.T) {
	a := adaptiveCNAccountTestAccount(11, PlatformQwen)
	svc, up := adaptiveCNAccountTestService(a, adaptiveCNResponsesTestResponse())
	c, _ := newTestContext()
	require.NoError(t, svc.TestAccountConnection(c, a.ID, "", "", "", AccountTestOptions{Endpoint: APIProtocolResponses}))
	require.Equal(t, "http://responses.example/v1/responses", up.lastReq.URL.String())
	require.Equal(t, APIProtocolAdaptive, a.GetAPIProtocol())
	for _, endpoint := range []string{"compact", "images", "adaptive"} {
		c, _ = newTestContext()
		require.Error(t, svc.TestAccountConnection(c, a.ID, "", "", "", AccountTestOptions{Endpoint: endpoint}))
	}
	require.Len(t, up.requests, 1)
}
