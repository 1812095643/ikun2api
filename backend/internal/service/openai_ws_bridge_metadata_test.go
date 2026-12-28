//go:build unit

package service

import (
	"net/http"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIWSHTTPBridgeLiteMetadata(t *testing.T) {
	key := responsesLiteWSMetadataKey
	escaped := `\u0077` + key[1:]
	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{"client_metadata":{"` + key + `":" True "}}`, true},
		{`{"client_metad\u0061ta":{"` + escaped + `":true}}`, true},
		{`{"client_metadata":{"` + key + `":false}}`, false},
		{`{"client_metadata":{"` + key + `":true}} trailing`, false},
		{`{"input":"` + key + `"}`, false},
		{`{"input":"` + strings.Repeat("a", 1<<20) + `"}`, false},
	} {
		require.Equal(t, tc.want, isOpenAIResponsesLiteWebSocketPayload([]byte(tc.body)))
	}
}

func TestOpenAIWSHTTPBridgeEscapedToolKey(t *testing.T) {
	account := &Account{ID: 9, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": "https://example.invalid/v1"}}
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		bridgeHistoryTestResponse(http.StatusOK, bridgeHistoryTestCompleted("resp_plain")),
		bridgeHistoryTestResponse(http.StatusOK, bridgeHistoryTestCompleted("resp_tool")),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	c := newGrokCacheTestContext(0)
	for i, body := range []string{
		`{"type":"response.create","model":"gpt-5","input":"plain"}`,
		`{"type":"response.create","model":"gpt-5","input":"use a tool","t\u006fols":[{"type":"custom","name":"exec"}]}`,
	} {
		_, err := svc.proxyOpenAIWSHTTPBridgeTurn(t.Context(), c, account, "test-token", []byte(body), len(body), "gpt-5", "", "", "", "", i+1, nil, func([]byte) error { return nil })
		require.NoError(t, err)
		state, ok := openAIWSHTTPBridgeToolStateFromContext(c)
		require.True(t, ok)
		if i == 0 {
			require.False(t, hasResponsesClientToolMapping(state.ClientMapping))
			require.Empty(t, state.LoweredTools)
			require.Equal(t, "plain", gjson.GetBytes(upstream.lastBody, "input").String())
		} else {
			require.True(t, state.ClientMapping.CustomTools["exec"])
			require.Equal(t, "function", gjson.GetBytes(upstream.lastBody, "tools.0.type").String())
		}
	}
}
