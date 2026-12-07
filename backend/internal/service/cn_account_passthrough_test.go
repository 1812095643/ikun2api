//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCNAccountPassthroughKeepsNativeProtocolAndCustomURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const relay = "https://relay.example.com/team/v1"
	const model = "deepseek-v4-pro"
	for _, tc := range []struct {
		path, body string
		forward    func(*OpenAIGatewayService, *gin.Context, *Account, []byte) error
	}{
		{"/v1/responses", `{"model":"deepseek-v4-pro","input":"next","store":true,"previous_response_id":"resp_relay","stream":false}`,
			func(s *OpenAIGatewayService, c *gin.Context, account *Account, body []byte) error {
				_, err := s.Forward(context.Background(), c, account, body)
				return err
			}},
		{"/v1/messages", `{"model":"deepseek-v4-pro","max_tokens":32,"messages":[{"role":"user","content":"next"}],"stream":true}`,
			func(s *OpenAIGatewayService, c *gin.Context, account *Account, body []byte) error {
				_, err := s.ForwardAsAnthropic(context.Background(), c, account, body, "", "")
				return err
			}},
		{"/v1/chat/completions", `{"model":"deepseek-v4-pro","messages":[{"role":"user","content":"next"}],"stream":false}`,
			func(s *OpenAIGatewayService, c *gin.Context, account *Account, body []byte) error {
				_, err := s.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
				return err
			}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			upstream := &httpUpstreamRecorder{err: errors.New("stop after capture")}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			account := adaptiveProtocolTestAccount(PlatformDeepseek, map[string]any{
				APIProtocolResponses: relay, APIProtocolAnthropic: relay, APIProtocolChatCompletions: relay,
			})
			account.Credentials["model_mapping"] = map[string]any{model: "deepseek-flash"}
			account.Extra = map[string]any{"cn_passthrough": true}
			body := []byte(tc.body)
			c := adaptiveProtocolTestContext(tc.path, body)
			c.Request.Header.Set("Authorization", "Bearer client-key")
			c.Request.Header.Set("X-Api-Key", "client-key")
			require.Error(t, tc.forward(svc, c, account, body))
			require.NotNil(t, upstream.lastReq)
			require.Equal(t, "/team"+tc.path, upstream.lastReq.URL.Path)
			require.Equal(t, "relay.example.com", upstream.lastReq.URL.Host)
			require.Equal(t, model, gjson.GetBytes(upstream.lastBody, "model").String())
			require.NotContains(t, upstream.lastReq.Header.Get("Authorization"), "client-key")
			require.NotContains(t, upstream.lastReq.Header.Get("X-Api-Key"), "client-key")
			if tc.path == "/v1/responses" {
				require.True(t, gjson.GetBytes(upstream.lastBody, "store").Bool())
				require.Equal(t, "resp_relay", gjson.GetBytes(upstream.lastBody, "previous_response_id").String())
			}
		})
	}
}

func TestCNAccountPassthroughDoesNotDisableModelRestrictions(t *testing.T) {
	account := &Account{
		Platform: PlatformDeepseek,
		Type:     AccountTypeAPIKey,
		Extra: map[string]any{
			"cn_passthrough":              true,
			AccountModelAllowlistExtraKey: GroupModelAllowlist{Enabled: true, Models: []string{"relay-model"}},
		},
	}
	require.True(t, account.IsModelSupported("relay-model"))
	require.False(t, account.IsModelSupported("deepseek-v4-pro"))
	account.Credentials = map[string]any{"model_mapping": map[string]any{"deepseek-v4-pro": "deepseek-v4-pro"}}
	require.False(t, account.IsModelSupported("relay-model"))
}

func TestCNAccountCustomMessagesURLUsedForModelSync(t *testing.T) {
	account := &Account{Platform: PlatformKimi, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"api_protocol": APIProtocolAnthropic,
		"base_url":     "https://relay.example.com/v1",
	}}
	require.Equal(t, "https://relay.example.com/v1", account.GetOpenAIFormatBaseURL())
	require.Empty(t, cnBalanceURL(account))
	account.Credentials["base_url"] = DefaultKimiPayGAnthropicBaseURL
	require.Equal(t, DefaultKimiPayGBaseURL, account.GetOpenAIFormatBaseURL())
	require.NotEmpty(t, cnBalanceURL(account))
}
