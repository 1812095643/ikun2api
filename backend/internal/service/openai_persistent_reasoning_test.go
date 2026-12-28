package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const astra63 = "gpt-6.3-astra"

func requirePublicPersistent(t *testing.T, body []byte) {
	t.Helper()
	require.Equal(t, astra63, gjson.GetBytes(body, "model").String())
	require.Equal(t, "24h", gjson.GetBytes(body, "reasoning.experimental.persistent.deadline").String(), string(body))
	require.False(t, gjson.GetBytes(body, "reasoning.effort").Exists())
	require.False(t, gjson.GetBytes(body, "reasoning_effort").Exists())
	require.Len(t, gjson.GetBytes(body, `tools.#(type=="clock")#`).Array(), 1)
}

func TestGPT63AstraWireFormats(t *testing.T) {
	public := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	for _, raw := range []string{
		`{"model":"gpt-6.3-astra","reasoning":{"effort":"persistent","summary":"auto"},"tools":[{"type":"function","name":"foo"}]}`,
		`{"model":"gpt-6.3-astra","reasoning":{"summary":"auto","experimental":{"persistent":{"deadline":"24h"},"other":42}},"tools":[{"type":"function","name":"foo"},{"type":"clock"}],"background":true}`,
		`{"model":"gpt-6.3-astra","reasoning":{"summary":"auto"},"reasoning_effort":"disabled","tools":[{"type":"function","name":"foo"}]}`,
	} {
		body := []byte(raw)
		out, err := encodePersistentReasoning(body, public, astra63, false)
		require.NoError(t, err)
		requirePublicPersistent(t, out)
		require.Equal(t, "foo", gjson.GetBytes(out, "tools.0.name").String())
		require.Equal(t, "auto", gjson.GetBytes(out, "reasoning.summary").String())
		require.Equal(t, gjson.Get(raw, "background").Raw, gjson.GetBytes(out, "background").Raw)
		second, err := encodePersistentReasoning(out, public, astra63, false)
		require.NoError(t, err)
		require.Equal(t, out, second)
		for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
			codex, err := encodePersistentReasoning(body, &Account{Platform: PlatformOpenAI, Type: typ}, astra63, false)
			require.NoError(t, err)
			require.Equal(t, "disabled", gjson.GetBytes(codex, "reasoning.effort").String())
			require.False(t, gjson.GetBytes(codex, persistentReasoningPath).Exists())
			require.Equal(t, gjson.Get(raw, "reasoning.experimental.other").Raw, gjson.GetBytes(codex, "reasoning.experimental.other").Raw)
			require.Equal(t, gjson.Get(raw, "tools").Raw, gjson.GetBytes(codex, "tools").Raw)
			for _, wire := range [][]byte{out, codex} {
				var req map[string]any
				require.NoError(t, json.Unmarshal(wire, &req))
				require.Equal(t, "persistent", *CanonicalRequestedReasoningEffortFromReqBody(req))
				require.Equal(t, "persistent", *extractOpenAIReasoningEffort(req))
				require.Equal(t, "persistent", *extractOpenAIReasoningEffortFromBody(wire))
			}
		}
	}
	for _, other := range []string{"gpt-6.3", "gpt-6.3-sol", "gpt-6.3-astra-other", "gpt-6.2-astra", "gpt-5.5"} {
		disabled := []byte(`{"reasoning":{"effort":"disabled"}}`)
		out, err := encodePersistentReasoning(disabled, public, other, false)
		require.NoError(t, err)
		require.Equal(t, disabled, out)
		require.Nil(t, CanonicalRequestedReasoningEffort(disabled, other))
		require.Nil(t, CanonicalRequestedReasoningEffort(nil, other+"-persistent"))
		_, err = encodePersistentReasoning([]byte(`{"reasoning_effort":"persistent"}`), public, other, false)
		require.ErrorContains(t, err, astra63)
	}
	otherBody := []byte(`{"reasoning":{"effort":"persistent"}}`)
	unchanged, err := encodePersistentReasoning(otherBody, &Account{Platform: PlatformGrok}, "grok-4", false)
	require.NoError(t, err)
	require.Equal(t, otherBody, unchanged)
	_, err = encodePersistentReasoning(otherBody, public, astra63, true)
	require.ErrorContains(t, err, "/compact")
	_, err = encodePersistentReasoning([]byte(`{"reasoning_effort":"persistent","tools":{}}`), public, astra63, false)
	require.ErrorContains(t, err, "tools")
}

func TestGPT63AstraPolicy(t *testing.T) {
	for _, raw := range []string{
		`{"model":"gpt-6.3-astra","reasoning":{"effort":"disabled"}}`,
		`{"model":"gpt-6.3-astra","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}}`,
		`{"model":"openai/gpt-6.3-astra-persistent"}`,
		`{"model":"gpt-6.3-astra","reasoning_effort":"persistent"}`,
	} {
		body := []byte(raw)
		require.Equal(t, "persistent", *CanonicalRequestedReasoningEffort(body))
		_, _, err := ApplyOpenAIReasoningEffortPolicy(body, "ultra", nil, "deny")
		require.True(t, IsReasoningEffortPolicyDenied(err), raw)
		_, _, err = ApplyOpenAIReasoningEffortPolicy(body, "", []ReasoningEffortMapping{{From: "persistent", To: "deny", MatchType: "exact", Model: astra63}}, "")
		require.True(t, IsReasoningEffortPolicyDenied(err), raw)
		out, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "ultra", nil, "downgrade")
		require.NoError(t, err)
		require.True(t, changed)
		require.False(t, gjson.GetBytes(out, persistentReasoningPath).Exists())
		require.Equal(t, "ultra", *extractOpenAIReasoningEffortFromBody(out, astra63))
		out, changed, err = ApplyOpenAIReasoningEffortPolicy(body, "persistent", nil, "deny")
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, body, out)
	}
	out, _, err := ApplyOpenAIReasoningEffortPolicy([]byte(`{"reasoning":{"experimental":{"persistent":{"deadline":"24h"},"other":1},"summary":"auto"}}`), "high", nil, "")
	require.NoError(t, err)
	require.JSONEq(t, `{"reasoning":{"experimental":{"other":1},"summary":"auto","effort":"high"}}`, string(out))
	for _, platform := range []string{PlatformOpenAI, PlatformComposite} {
		_, err := NormalizeReasoningEffortMappings(platform, []ReasoningEffortMapping{{From: "persistent", To: "ultra"}, {From: "high", To: "persistent"}})
		require.NoError(t, err)
	}
	_, err = NormalizeReasoningEffortMappings(PlatformAnthropic, []ReasoningEffortMapping{{From: "high", To: "persistent"}})
	require.Error(t, err)
}

func TestGPT63AstraInvalidRequests(t *testing.T) {
	for _, raw := range []string{
		`{"reasoning":{"experimental":{"persistent":{}}}}`,
		`{"reasoning":{"experimental":{"persistent":null}}}`,
		`{"reasoning":{"experimental":{"persistent":{"deadline":"1h"}}}}`,
		`{"reasoning":{"experimental":{"persistent":{"deadline":"24h"}},"effort":"none"}}`,
		`{"reasoning":{"experimental":{"persistent":{"deadline":"24h"}}},"reasoning_effort":"high"}`,
		`{"reasoning":{"effort":"persistent"},"reasoning_effort":"medium"}`,
	} {
		body := []byte(raw)
		_, _, err := ApplyOpenAIReasoningEffortPolicy(body, "low", nil, "downgrade")
		require.Error(t, err, raw)
		require.False(t, IsReasoningEffortPolicyDenied(err))
		for _, passthrough := range []bool{false, true} {
			account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{"openai_passthrough": passthrough}}
			upstream := &httpUpstreamRecorder{}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			_, err = svc.Forward(context.Background(), c, account, body)
			require.Error(t, err)
			require.Equal(t, 400, rec.Code)
			require.Nil(t, upstream.lastReq)
		}
	}
}

func TestGPT63AstraHTTP(t *testing.T) {
	const input = `,"stream":true,"input":"hello"}`
	const messages = `,"messages":[{"role":"user","content":"hello"}]}`
	for _, tc := range []struct {
		name, path, body, auth, mapped, ceiling string
		passthrough                             bool
	}{
		{"native", "/v1/responses", `{"model":"gpt-6.3-astra","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}` + input, AccountTypeAPIKey, "", "", false},
		{"alias", "/v1/responses", `{"model":"gpt-6.3-astra-persistent"` + input, AccountTypeAPIKey, "", "", true},
		{"mapped alias", "/v1/responses", `{"model":"public"` + input, AccountTypeAPIKey, astra63 + "-persistent", "", false},
		{"mapped disabled cap", "/v1/responses", `{"model":"public","reasoning":{"effort":"disabled"}` + input, AccountTypeAPIKey, astra63, "ultra", false},
		{"codex", "/v1/responses", `{"model":"gpt-6.3-astra","reasoning":{"effort":"persistent"}` + input, AccountTypeOAuth, "", "", false},
		{"setup", "/v1/responses", `{"model":"gpt-6.3-astra","reasoning":{"effort":"disabled"}` + input, AccountTypeSetupToken, "", "", true},
		{"chat", "/v1/chat/completions", `{"model":"public","reasoning_effort":"persistent"` + messages, AccountTypeAPIKey, astra63, "", false},
		{"responses on chat", "/v1/chat/completions", `{"model":"public","reasoning":{"effort":"persistent"}` + input, AccountTypeAPIKey, astra63, "", false},
		{"messages", "/v1/messages", `{"model":"public","max_tokens":50,"output_config":{"effort":"persistent"}` + messages, AccountTypeAPIKey, astra63, "", false},
		{"mapped messages cap", "/v1/messages", `{"model":"public","max_tokens":50` + messages, AccountTypeAPIKey, astra63 + "-persistent", "high", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := `data: {"type":"response.completed","response":{"id":"resp_1","model":"gpt-6.3-astra","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1000,"output_tokens":10}}}` + "\n\n"
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(response))}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: tc.auth, Concurrency: 1, Credentials: map[string]any{"api_key": "fixture-key", "access_token": "fixture-token"}, Extra: map[string]any{"openai_passthrough": tc.passthrough}}
			if tc.mapped != "" {
				account.Credentials["model_mapping"] = map[string]any{"public": tc.mapped}
			}
			ctx := WithOpenAIReasoningEffortPolicyForModel(context.Background(), tc.ceiling, nil, "downgrade", "public")
			body := []byte(tc.body)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(body)).WithContext(ctx)
			var result *OpenAIForwardResult
			var err error
			switch tc.path {
			case "/v1/messages":
				result, err = svc.ForwardAsAnthropic(ctx, c, account, body, "", "")
			case "/v1/chat/completions":
				result, err = svc.ForwardAsChatCompletions(ctx, c, account, body, "", "")
			default:
				result, err = svc.Forward(ctx, c, account, body)
			}
			require.NoError(t, err, rec.Body.String())
			require.NotNil(t, upstream.lastReq)
			require.True(t, strings.HasSuffix(upstream.lastReq.URL.Path, "/responses"))
			wire := upstream.lastBody
			require.Equal(t, astra63, gjson.GetBytes(wire, "model").String())
			require.NotNil(t, result.RequestedReasoningEffort)
			require.Equal(t, "persistent", *result.RequestedReasoningEffort)
			require.NotNil(t, result.ReasoningEffort)
			if tc.ceiling != "" {
				require.Equal(t, tc.ceiling, *result.ReasoningEffort)
				require.Equal(t, tc.ceiling, gjson.GetBytes(wire, "reasoning.effort").String())
				require.False(t, gjson.GetBytes(wire, persistentReasoningPath).Exists())
				return
			}
			require.Equal(t, "persistent", *result.ReasoningEffort)
			if tc.auth == AccountTypeAPIKey {
				requirePublicPersistent(t, wire)
			} else {
				require.Equal(t, "disabled", gjson.GetBytes(wire, "reasoning.effort").String())
				require.False(t, gjson.GetBytes(wire, persistentReasoningPath).Exists())
				require.False(t, gjson.GetBytes(wire, `tools.#(type=="clock")`).Exists())
			}
		})
	}
}

func TestGPT63AstraChatOnly(t *testing.T) {
	for _, path := range []string{"/v1/responses", "/v1/messages", "/v1/chat/completions"} {
		body := []byte(`{"model":"gpt-6.3-astra","reasoning_effort":"persistent","messages":[{"role":"user","content":"hello"}]}`)
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		upstream := &httpUpstreamRecorder{}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, path, nil)
		ctx := context.Background()
		var err error
		switch path {
		case "/v1/responses":
			_, err = svc.forwardResponsesViaRawChatCompletions(ctx, c, account, []byte(`{"model":"gpt-6.3-astra","input":"hello","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}}`), time.Now())
		case "/v1/messages":
			_, err = svc.forwardAnthropicViaRawChatCompletions(ctx, c, account, []byte(`{"model":"gpt-6.3-astra","max_tokens":20,"output_config":{"effort":"persistent"},"messages":[{"role":"user","content":"hello"}]}`), "")
		default:
			_, err = svc.forwardAsRawChatCompletions(ctx, c, account, body, "")
		}
		require.ErrorContains(t, err, "requires Responses")
		require.Equal(t, 400, rec.Code)
		require.Nil(t, upstream.lastReq)
	}
}
