//go:build unit

package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/util/responseheaders"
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

func TestCNAccountDeepSeekPinnedResponsesPreservesNativeChatWire(t *testing.T) {
	const model = "deepseek-v4.1-flash-1017"
	const fingerprint = "d4a25216e92df1f35f09d8a8ca10f18d"
	const usage = `"usage":{"prompt_tokens":18,"completion_tokens":2,"total_tokens":20,"prompt_cache_hit_tokens":13,"prompt_cache_miss_tokens":5}`
	const streamData = `{"choices":[{"index":0,"delta":{"content":"ok","tool_calls":[{"index":0,"id":"","type":"","function":{"arguments":"{}"}}]},"logprobs":null,"finish_reason":"stop"}],"system_fingerprint":"` + fingerprint + `","model":"` + model + `"}`
	for _, tc := range []struct {
		name, baseURL, targetPath, requestFields, response, contentType string
	}{
		{
			name:    "非流式保留供应商字段",
			baseURL: "https://relay.example.com", targetPath: "/v1/chat/completions",
			requestFields: `"logprobs":true,"top_logprobs":3`,
			response:      `{"model":"` + model + `","system_fingerprint":"` + fingerprint + `","choices":[{"index":0,"message":{"content":"ok"},"logprobs":{"content":[{"token":"ok","logprob":-0.08}]},"finish_reason":"stop"}],` + usage + `}`,
			contentType:   "application/json",
		},
		{
			name:    "流式逐字节保留含 CRLF 的帧",
			baseURL: "https://relay.example.com/team/v1/responses", targetPath: "/team/v1/chat/completions",
			requestFields: `"stream":true,"stream_options":{"include_usage":true}`,
			response:      ": upstream\r\n\r\nid: 1\r\ndata: " + streamData + "\r\n\r\n" + `data: {"choices":[],"model":"` + model + `",` + usage + `}` + "\r\n\r\ndata: [DONE]\r\n\r\n",
			contentType:   "text/event-stream",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := routingTestAccount(PlatformDeepseek, AccountTypeAPIKey,
				map[string]any{"api_protocol": APIProtocolResponses, "base_url": tc.baseURL}, map[string]any{"cn_passthrough": true})
			body := []byte(`{ "model":"` + model + `","messages":[{"role":"assistant","content":"before"},{"role":"user","content":"next"}],"max_tokens":24,` + tc.requestFields + ` }`)
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {tc.contentType}, "X-Request-Id": {"upstream-request"}},
				Body:       io.NopCloser(strings.NewReader(tc.response)),
			}}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream,
				responseHeaderFilter: responseheaders.CompileHeaderFilter(config.ResponseHeaderConfig{})}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			c.Request.Header.Set("Authorization", "Bearer client-key")
			result, err := svc.ForwardAsChatCompletions(t.Context(), c, account, body, "", "")
			require.NoError(t, err)
			require.Equal(t, tc.targetPath, upstream.lastReq.URL.Path)
			require.Equal(t, "relay.example.com", upstream.lastReq.URL.Host)
			require.Equal(t, "Bearer sk-test", upstream.lastReq.Header.Get("Authorization"))
			require.Equal(t, body, upstream.lastBody)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, tc.response, rec.Body.String())
			require.Equal(t, "upstream-request", rec.Header().Get("X-Request-Id"))
			require.Equal(t, "/v1/chat/completions", result.UpstreamEndpoint)
			require.Equal(t, 18, result.Usage.InputTokens)
			require.Equal(t, 13, result.Usage.CacheReadInputTokens)
			require.Equal(t, 2, result.Usage.OutputTokens)
		})
	}
}

func TestCNAccountDeepSeekNativeChatRejectsInvalidParametersWithoutRetry(t *testing.T) {
	for _, tc := range []struct {
		field string
		value int
	}{
		{"n", 2}, {"max_tokens", 0}, {"temperature", 99}, {"top_p", 5},
	} {
		t.Run(tc.field, func(t *testing.T) {
			account := routingTestAccount(PlatformDeepseek, AccountTypeAPIKey,
				map[string]any{"api_protocol": APIProtocolResponses, "base_url": "https://relay.example.com/v1"}, map[string]any{"cn_passthrough": true})
			body := []byte(fmt.Sprintf(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],%q:%d}`, tc.field, tc.value))
			rejection := fmt.Sprintf(`{"error":{"type":"invalid_request_error","code":"invalid_parameter","param":%q,"message":%q}}`,
				tc.field, "Invalid "+tc.field+" (request_id: 6ce7c13f-c483-4ad1-91e3-8bf6b9e67861)")
			upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(rejection)),
			}}}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			result, err := svc.ForwardAsChatCompletions(t.Context(), c, account, body, "", "")
			require.Error(t, err)
			require.Nil(t, result)
			require.Equal(t, 1, upstream.callCount)
			require.Equal(t, body, upstream.requestBodies[0])
			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.JSONEq(t, rejection, rec.Body.String())
		})
	}
}

func TestCNAccountDeepSeekNativeChatFallsBackOnlyWhenEndpointMissing(t *testing.T) {
	for _, tc := range []struct {
		name         string
		passthrough  bool
		status       int
		upstreamBody string
		bridgeStatus int
		wantPaths    []string
	}{
		{"仅支持 Responses", true, http.StatusNotFound, "404 page not found\n", http.StatusBadRequest, []string{"/v1/chat/completions", "/responses"}},
		{"两端点都返回 404 时不重复回退", true, http.StatusNotFound, `{"detail":"Not Found"}`, http.StatusNotFound, []string{"/v1/chat/completions", "/responses"}},
		{"原生模型错误", true, http.StatusNotFound, `{"error":{"message":"Not Found","type":"model_not_found"}}`, http.StatusBadRequest, []string{"/v1/chat/completions"}},
		{"透传关闭", false, http.StatusBadRequest, `{"error":{"message":"controlled rejection"}}`, http.StatusBadRequest, []string{"/responses"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := routingTestAccount(PlatformDeepseek, AccountTypeAPIKey,
				map[string]any{"api_protocol": APIProtocolResponses, "base_url": "https://relay.example.com"}, map[string]any{"cn_passthrough": tc.passthrough})
			body := []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"max_tokens":64}`)
			paths := make([]string, 0, 2)
			upstream := &queuedHTTPUpstreamStub{
				responses: []*http.Response{
					{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.upstreamBody))},
					{StatusCode: tc.bridgeStatus, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"type":"invalid_request_error","message":"controlled rejection"}}`))},
				},
				onCall: func(req *http.Request, _ *queuedHTTPUpstreamStub) { paths = append(paths, req.URL.Path) },
			}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			c := adaptiveProtocolTestContext("/v1/chat/completions", body)
			_, err := svc.ForwardAsChatCompletions(t.Context(), c, account, body, "", "")
			require.Error(t, err)
			require.Equal(t, tc.wantPaths, paths)
			if paths[len(paths)-1] == "/responses" {
				require.True(t, gjson.GetBytes(upstream.requestBodies[len(paths)-1], "input").IsArray())
			}
		})
	}
}
