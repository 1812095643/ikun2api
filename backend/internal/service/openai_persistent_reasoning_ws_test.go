package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT63AstraWebSocketTurns(t *testing.T) {
	const first = `{"type":"response.completed","response":{"id":"resp_astra_1","model":"gpt-6.3-astra","usage":{"input_tokens":1,"output_tokens":1}}}`
	const second = `{"type":"response.completed","response":{"id":"resp_astra_2","model":"gpt-6.3-astra","usage":{"input_tokens":1,"output_tokens":1}}}`
	for _, mode := range []string{OpenAIWSIngressModePassthrough, OpenAIWSIngressModeCtxPool} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			account := passthroughLifecycleAccount()
			cfg := passthroughLifecycleConfig()
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
			cfg.Gateway.OpenAIWS.QueueLimitPerConn = 8
			upstream := newStagedPassthroughConn()
			svc := newPassthroughLifecycleService(cfg, upstream)
			capture := &openAIWSCaptureConn{events: [][]byte{[]byte(first), []byte(second)}}
			model := astra63 + "-persistent"
			results := make(chan *OpenAIForwardResult, 2)
			hooks := &OpenAIWSIngressHooks{AfterTurn: func(_ int, result *OpenAIForwardResult, _ error) { results <- result }}
			if mode == OpenAIWSIngressModeCtxPool {
				pool := newOpenAIWSConnPool(cfg)
				pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: capture})
				svc.openaiWSPool = pool
				account.Extra["openai_apikey_responses_websockets_v2_mode"] = mode
				account.Credentials["model_mapping"] = map[string]any{"public": model}
				model = "public"
				hooks.MaxReasoningEffort = "ultra"
			} else {
				account.Credentials["model_mapping"] = map[string]any{model: "gpt-5.5"}
				upstream.Send(first)
			}
			server, _ := startPassthroughHookRecordingServer(t, ctx, svc, account, hooks)
			defer server.Close()
			client := dialPassthroughLifecycleClientWithPayload(t, server, `{"type":"response.create","model":"`+model+`","stream":false}`)
			defer client.CloseNow()
			write := func(frame string) {
				writeCtx, stop := context.WithTimeout(ctx, time.Second)
				defer stop()
				require.NoError(t, client.Write(writeCtx, coderws.MessageText, []byte(frame)))
			}
			for turn := range 2 {
				if turn == 1 {
					if mode == OpenAIWSIngressModePassthrough {
						const update = `{"type":"session.update","session":{"model":"gpt-6.3-astra"},"reasoning":{"effort":"persistent"}}`
						write(update)
						require.JSONEq(t, update, string(requirePassthroughUpstreamWrite(t, upstream, time.Second)))
					}
					write(`{"type":"response.create","reasoning":{"effort":"disabled"}}`)
				}
				if mode == OpenAIWSIngressModePassthrough {
					wire := requirePassthroughUpstreamWrite(t, upstream, time.Second)
					requirePublicPersistent(t, wire)
					if turn == 1 {
						upstream.Send(second)
					}
				}
				event, err := readPassthroughLifecycleFrame(t, client, 3*time.Second)
				require.NoError(t, err)
				require.Equal(t, "response.completed", gjson.GetBytes(event, "type").String(), string(event))
				want := "persistent"
				if mode == OpenAIWSIngressModeCtxPool {
					want = "ultra"
					capture.mu.Lock()
					wire, err := json.Marshal(capture.lastWrite)
					capture.mu.Unlock()
					require.NoError(t, err)
					require.Equal(t, astra63, gjson.GetBytes(wire, "model").String())
					require.Equal(t, want, gjson.GetBytes(wire, "reasoning.effort").String(), string(wire))
					require.False(t, gjson.GetBytes(wire, persistentReasoningPath).Exists())
				}
				select {
				case result := <-results:
					require.NotNil(t, result)
					require.NotNil(t, result.RequestedReasoningEffort)
					require.Equal(t, "persistent", *result.RequestedReasoningEffort)
					require.NotNil(t, result.ReasoningEffort)
					require.Equal(t, want, *result.ReasoningEffort)
				case <-time.After(time.Second):
					t.Fatal("missing turn usage")
				}
			}
		})
	}
}

func TestGPT63AstraWebSocketCompatibilityOnlyValidatesGeneration(t *testing.T) {
	for _, typ := range []string{AccountTypeOAuth, AccountTypeAPIKey} {
		account := &Account{Platform: PlatformOpenAI, Type: typ}
		for _, frame := range []string{"session.update", "response.cancel", "response.create", ""} {
			payload := []byte(`{"type":"` + frame + `","reasoning":{"experimental":{"persistent":{"deadline":"1h"}}}}`)
			wire, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(payload, account, false)
			if frame == "" || frame == "response.create" {
				require.ErrorContains(t, err, "deadline")
			} else {
				require.NoError(t, err)
				require.JSONEq(t, string(payload), string(wire))
			}
		}
	}
}

func TestGPT63AstraWebSocketProtocol(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	payload := []byte(`{"type":"response.create","model":"gpt-6.3-astra","reasoning":{"effort":"persistent"}}`)
	wire, err := prepareOpenAIWSReasoning(payload, account, nil, astra63, astra63)
	require.NoError(t, err)
	require.Equal(t, "disabled", gjson.GetBytes(wire, "reasoning.effort").String())
	_, err = prepareOpenAIWSReasoning(wire, account, nil, "gpt-5.5", astra63)
	require.ErrorContains(t, err, astra63)
	_, err = prepareOpenAIWSReasoning(wire, account, &OpenAIWSIngressHooks{MaxReasoningEffort: "ultra", MaxReasoningEffortOverLimit: "deny"}, astra63, "public")
	require.True(t, IsReasoningEffortPolicyDenied(err))
	meta := newOpenAIWSPassthroughUsageMeta(astra63, payload)
	meta.captureRequestedReasoningEffort([]byte(`{"type":"response.create","model":"gpt-5.5","reasoning":{"effort":"disabled"}}`), "gpt-5.5")
	require.Nil(t, meta.requestedReasoningEffort.Load())
}
