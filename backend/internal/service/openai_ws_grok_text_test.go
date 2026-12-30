//go:build unit

package service

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/xai"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGrokWSLargeTextMatchesFullBody(t *testing.T) {
	account := &Account{Platform: PlatformGrok, Type: AccountTypeOAuth}
	text := strings.Repeat("x", grokWSTextThreshold) + "中文\n\t\\\"<>&\u2028null additional_tools"
	message := map[string]any{"type": "message", "role": "user", "content": text}
	for _, tc := range []struct {
		name  string
		items []any
	}{
		{"message", []any{message}},
		{"continuation", []any{message, "next", "", "  ", "中文"}},
		{"strings", []any{text, "second"}},
		{"whitespace", []any{strings.Repeat(" ", grokWSTextThreshold)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := json.Marshal(map[string]any{
				"type": "response.create", "model": "grok", "input": tc.items, "generate": true,
				"previous_response_id": "resp_a", "stream": false, "instructions": "system",
				"reasoning_effort": "high", "sequence": json.Number("900719925474099312345"),
				"metadata": map[string]any{"other": true},
			})
			require.NoError(t, err)
			original := bytes.Clone(payload)
			full, err := prepareOpenAIWSHTTPBridgeBody(account, payload)
			require.NoError(t, err)
			want, err := patchGrokResponsesBody(full, "grok-4.5")
			require.NoError(t, err)

			envelope, input, err := prepareWSBridgeTurnBody(account, payload, openAIWSHTTPBridgeToolState{})
			require.NoError(t, err)
			require.NotNil(t, input)
			require.Less(t, len(envelope), 1024)
			got, err := input.patchGrokBody(envelope, "grok-4.5")
			require.NoError(t, err)
			require.True(t, bytes.Equal(want, got), "wire bytes differ from the regular Grok adapter")
			require.True(t, bytes.Equal(original, payload))
		})
	}
}

func TestGrokWSLargeTextFallback(t *testing.T) {
	large := strings.Repeat("a", grokWSTextThreshold)
	for _, extra := range []any{
		nil, false, map[string]any{"type": "function_call_output"},
		map[string]any{"type": "additional_tools"}, map[string]any{"type": "compaction"},
		map[string]any{"role": "tool", "type": "message", "content": "value"},
		map[string]any{"role": "user", "type": "message", "content": "ok", "extra": nil},
		map[string]any{"role": "user", "type": "message", "content": []any{map[string]any{"type": "input_image"}}},
	} {
		require.Nil(t, grokWSPlainTextInput(map[string]any{"input": []any{large, extra}}))
	}
	for _, key := range []string{"tools", "tool_choice"} {
		require.Nil(t, grokWSPlainTextInput(map[string]any{"input": []any{large}, key: nil}))
	}
	require.Nil(t, grokWSPlainTextInput(map[string]any{"input": []any{large[:len(large)-1]}}))
	payload := []byte(`{"model":"grok","input":["` + large + `"]}`)
	grok := &Account{Platform: PlatformGrok}
	var inherited openAIWSHTTPBridgeToolState
	inherited.ClientMapping.ToolSearch = true
	for _, tc := range []struct {
		account *Account
		state   openAIWSHTTPBridgeToolState
	}{
		{&Account{Platform: PlatformOpenAI}, openAIWSHTTPBridgeToolState{}},
		{grok, inherited},
		{grok, openAIWSHTTPBridgeToolState{LoweredTools: json.RawMessage("[]")}},
	} {
		body, input, err := prepareWSBridgeTurnBody(tc.account, payload, tc.state)
		require.NoError(t, err)
		require.Nil(t, input)
		want, err := prepareOpenAIWSHTTPBridgeBody(tc.account, payload)
		require.NoError(t, err)
		require.True(t, bytes.Equal(want, body))
	}
	for _, invalid := range [][]byte{payload[:len(payload)-1], append(bytes.Clone(payload), '0')} {
		_, _, err := prepareWSBridgeTurnBody(grok, invalid, openAIWSHTTPBridgeToolState{})
		require.Error(t, err)
	}
}

func TestGrokWSLargeTextCacheAndForwarding(t *testing.T) {
	account := &Account{ID: 73, Platform: PlatformGrok, Type: AccountTypeOAuth, Credentials: map[string]any{
		"base_url": xai.DefaultCLIBaseURL, "subscription_tier": "free",
	}}
	c := newGrokCacheTestContext(730)
	large := strings.Repeat("q", grokWSTextThreshold)
	payload := []byte(`{"type":"response.create","model":"grok-4.5","input":[{"type":"message","role":"user","content":"` + large + `"},"next"]}`)
	full, err := prepareOpenAIWSHTTPBridgeBody(account, payload)
	require.NoError(t, err)
	patched, err := patchGrokResponsesBody(full, "grok-4.5")
	require.NoError(t, err)
	wantID := resolveGrokCacheIdentity(c, patched, "", "grok-4.5")
	require.NotEmpty(t, wantID)
	id, err := resolveGrokWSCacheIdentity(c, account, payload, payload, "grok-4.5")
	require.NoError(t, err)
	require.Equal(t, wantID, id)
	want, err := applyGrokResponsesCacheIdentity(patched, full, wantID, true)
	require.NoError(t, err)
	upstream := &httpUpstreamRecorder{resp: bridgeHistoryTestResponse(http.StatusOK, bridgeHistoryTestCompleted("resp_text"))}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	cache := grokWSCache{seed: payload}
	require.NoError(t, cache.prepare(c, account, payload, payload, "grok-4.5", 1))
	require.True(t, cache.pending)
	_, err = svc.forwardWSHTTPBridgeTurn(t.Context(), c, account, "test-token", payload, len(payload), "grok-4.5", "", "", "", &cache, 1, nil, func([]byte) error { return nil })
	require.NoError(t, err)
	require.False(t, cache.pending)
	require.Equal(t, wantID, cache.identity)
	require.Equal(t, wantID, upstream.lastReq.Header.Get(grokConversationIDHeader))
	require.Len(t, upstream.requests, 1)
	require.True(t, bytes.Equal(want, upstream.lastBody), "outbound bytes must match the complete request including native cache tools")
	require.True(t, gjson.GetBytes(upstream.lastBody, "input.0.content").String() == large)
	require.Equal(t, "next", gjson.GetBytes(upstream.lastBody, "input.1.content").String())

	// 模型切换时仍使用首帧作为种子，不能误用本轮正文或沿用上一模型的标识。
	next := []byte(`{"model":"grok-4.3","input":"other"}`)
	wantNext, err := resolveGrokWSCacheIdentity(c, account, payload, next, "grok-4.3")
	require.NoError(t, err)
	require.NoError(t, cache.prepare(c, account, next, next, "grok-4.3", 2))
	require.False(t, cache.pending)
	require.NotEqual(t, wantID, cache.identity)
	require.Equal(t, wantNext, cache.identity)

	// 即使长度相同，改写过的正文也不能和首帧共享转换结果。
	rewritten := bytes.Replace(payload, []byte("next"), []byte("edit"), 1)
	fallback := grokWSCache{seed: payload}
	require.NoError(t, fallback.prepare(c, account, payload, rewritten, "grok-4.5", 1))
	require.False(t, fallback.pending)
	require.Equal(t, wantID, fallback.identity)
}
