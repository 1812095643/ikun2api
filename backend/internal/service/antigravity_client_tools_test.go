package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// 同一段历史从四个公开入口发送。上游只回显实际收到的名称，因此可同时验证去程和回程。
func TestAntigravityClientToolsAcrossProtocols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const model = "gemini-3.1-pro-high"
	const original = "lookup-order"
	const largeID = "9007199254740993"
	const note = "Keep the original units."
	inputs := map[string]string{
		"gemini":    `{"system_instruction":{"parts":[{"text":"SYSTEM_NOTE"}]},"tools":[{"function_declarations":[{"name":"lookup-order"},{"name":"lookup_order"}]}],"tool_config":{"function_calling_config":{"mode":"ANY","allowed_function_names":["lookup-order"]}},"contents":[{"role":"model","parts":[{"thoughtSignature":"signed","functionCall":{"name":"archived","id":"call_old","args":{"number":9007199254740993}}}]},{"role":"user","parts":[{"functionResponse":{"name":"archived","id":"call_old","response":{"result":"ok"}}}]}]}`,
		"messages":  `{"model":"MODEL","stream":STREAM,"max_tokens":64,"system":[{"type":"text","text":"SYSTEM_NOTE"}],"tools":[{"name":"lookup-order","input_schema":{"type":"object"}},{"name":"lookup_order","input_schema":{"type":"object"}}],"tool_choice":{"type":"tool","name":"lookup-order"},"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"call_old","name":"archived","input":{"number":9007199254740993}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_old","content":"ok"}]}]}`,
		"responses": `{"model":"MODEL","stream":STREAM,"instructions":"SYSTEM_NOTE","tools":[{"type":"function","name":"lookup-order","parameters":{"type":"object"}},{"type":"function","name":"lookup_order","parameters":{"type":"object"}}],"tool_choice":{"type":"function","name":"lookup-order"},"input":[{"type":"function_call","name":"archived","call_id":"call_old","arguments":"{\"number\":9007199254740993}"},{"type":"function_call_output","call_id":"call_old","output":"ok"}]}`,
		"chat":      `{"model":"MODEL","stream":STREAM,"tools":[{"type":"function","function":{"name":"lookup-order","parameters":{"type":"object"}}},{"type":"function","function":{"name":"lookup_order","parameters":{"type":"object"}}}],"tool_choice":{"type":"function","function":{"name":"lookup-order"}},"messages":[{"role":"system","content":"SYSTEM_NOTE"},{"role":"assistant","tool_calls":[{"id":"call_old","type":"function","function":{"name":"archived","arguments":"{\"number\":9007199254740993}"}}]},{"role":"tool","tool_call_id":"call_old","content":"ok"}]}`,
	}
	for protocol, template := range inputs {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", protocol, stream), func(t *testing.T) {
				requests := make(chan []byte, 1)
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					body, err := readUpstreamRequestBody(r)
					if err != nil {
						http.Error(w, "body", 400)
						return
					}
					requests <- body
					name := gjson.GetBytes(body, "request.tools.0.functionDeclarations.0.name").Str
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, "data: "+`{"response":{"usageMetadata":{"promptTokenCount":9,"cachedContentTokenCount":2,"thoughtsTokenCount":1}}}`+"\n\n")
					fmt.Fprintf(w, "data: "+`{"response":{"candidates":[{"content":{"role":"model","parts":[{"thoughtSignature":"reply_signature","functionCall":{"id":"call_new","name":%q,"args":{"number":9007199254740993}}}]},"finishReason":"STOP"}],"usageMetadata":{"candidatesTokenCount":2}}}`+"\n\n", name)
				}))
				defer upstream.Close()
				target, err := url.Parse(upstream.URL)
				require.NoError(t, err)
				svc := newAntigravityCompatService(config.GatewayConfig{}, &responsesWireUpstream{client: upstream.Client(), target: target})
				account := newAntigravityCompatAccount(AccountTypeOAuth)
				account.Extra = map[string]any{antigravityGeminiToolsKey: true}
				body := []byte(strings.NewReplacer("MODEL", model, "STREAM", strconv.FormatBool(stream), "SYSTEM_NOTE", note).Replace(template))
				c, writer := newAntigravityCompatContext(http.MethodPost, "/"+protocol, body)
				var result *ForwardResult
				switch protocol {
				case "gemini":
					action := "generateContent"
					if stream {
						action = "streamGenerateContent"
					}
					result, err = svc.ForwardGemini(context.Background(), c, account, model, action, stream, body, false)
				case "messages":
					result, err = svc.Forward(context.Background(), c, account, body, false)
				case "responses":
					result, err = svc.ForwardAsResponses(context.Background(), c, account, body, nil)
				case "chat":
					result, err = svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil)
				}
				require.NoError(t, err)
				require.NotNil(t, result)
				require.Equal(t, http.StatusOK, writer.Code)
				wire := gjson.GetBytes(<-requests, "request")
				alias := wire.Get("tools.0.functionDeclarations.0.name").Str
				require.Regexp(t, `^mcp__client__[A-Za-z0-9_]{1,18}_[0-9a-f]{32}$`, alias)
				require.NotEqual(t, alias, wire.Get("tools.0.functionDeclarations.1.name").Str)
				require.Equal(t, alias, wire.Get("toolConfig.functionCallingConfig.allowedFunctionNames.0").Str)
				require.Equal(t, "ANY", wire.Get("toolConfig.functionCallingConfig.mode").Str)
				require.Contains(t, wire.Get("systemInstruction.parts").Raw, note)
				require.NotContains(t, wire.Get("contents").Raw, note)
				var call, output gjson.Result
				for _, turn := range wire.Get("contents").Array() {
					for _, part := range turn.Get("parts").Array() {
						if v := part.Get("functionCall"); v.Exists() {
							call = v
						}
						if v := part.Get("functionResponse"); v.Exists() {
							output = v
						}
					}
				}
				require.Equal(t, "call_old", call.Get("id").Str)
				require.Equal(t, call.Get("id").Str, output.Get("id").Str)
				require.Equal(t, antigravityWireToolName("archived"), call.Get("name").Str)
				require.Equal(t, call.Get("name").Str, output.Get("name").Str)
				require.Equal(t, largeID, call.Get("args.number").Raw)
				require.Contains(t, writer.Body.String(), original)
				require.Contains(t, writer.Body.String(), "call_new")
				require.Contains(t, writer.Body.String(), largeID)
				require.NotContains(t, writer.Body.String(), alias)
				require.Equal(t, 7, result.Usage.InputTokens)
				require.Equal(t, 3, result.Usage.OutputTokens)
				require.Equal(t, 2, result.Usage.CacheReadInputTokens)
				if protocol == "gemini" && !stream {
					usage := gjson.Get(writer.Body.String(), "usageMetadata")
					require.EqualValues(t, 9, usage.Get("promptTokenCount").Int())
					require.EqualValues(t, 2, usage.Get("cachedContentTokenCount").Int())
					require.EqualValues(t, 2, usage.Get("candidatesTokenCount").Int())
				}
				require.Nil(t, antigravityToolsForResponse(c))
			})
		}
	}
}

func TestAntigravityClientToolsNoneDisablesProviderSearch(t *testing.T) {
	const model = "gemini-3.1-pro-high"
	received := make(chan []byte, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := readUpstreamRequestBody(r)
		received <- body
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: "+`{"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}]}}`+"\n\n")
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	require.NoError(t, err)
	svc := newAntigravityCompatService(config.GatewayConfig{}, &responsesWireUpstream{client: upstream.Client(), target: target})
	account := newAntigravityCompatAccount(AccountTypeOAuth)
	account.Extra = map[string]any{antigravityGeminiToolsKey: true}
	body := []byte(`{"model":"gemini-3.1-pro-high","messages":[{"role":"user","content":"hello"}],"max_tokens":64,"tools":[{"type":"web_search_20250305","name":"web_search"}],"tool_choice":{"type":"none"}}`)
	c, _ := newAntigravityCompatContext(http.MethodPost, "/messages", body)
	_, err = svc.Forward(context.Background(), c, account, body, false)
	require.NoError(t, err)
	wire := <-received
	require.Equal(t, model, gjson.GetBytes(wire, "model").Str)
	require.NotEqual(t, "web_search", gjson.GetBytes(wire, "requestType").Str)
	require.False(t, gjson.GetBytes(wire, "request.tools").Exists())
	require.Equal(t, "NONE", gjson.GetBytes(wire, "request.toolConfig.functionCallingConfig.mode").Str)
	_, err = injectIdentityPatchToGeminiRequest([]byte("null"))
	require.Error(t, err)
}

func TestAntigravityClientToolsRestrictions(t *testing.T) {
	const raw = `{"tools":[{"functionDeclarations":[{"name":"first"},{"name":"second"}]}],"contents":[{"parts":[{"functionCall":{"name":"old"}}]}]}`
	b := &antigravityClientTools{}
	_, err := b.bind([]byte(raw), json.RawMessage(`{"type":"tool","name":"first"}`))
	require.NoError(t, err)
	callFrame := func(name, rest string) []byte {
		return []byte(fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":%q%s}}]}}]}`, antigravityWireToolName(name), rest))
	}
	for _, name := range []string{"second", "old", "unknown"} {
		_, err = b.restore(callFrame(name, ""), false)
		require.ErrorIs(t, err, errAntigravityClientTool)
	}
	_, err = b.restore(callFrame("first", `,"willContinue":true,"partialArgs":[{"jsonPath":"$.order"}]`), false)
	require.ErrorIs(t, err, errAntigravityClientTool)
	_, err = b.restore(callFrame("first", `,"willContinue":true`), true)
	require.ErrorIs(t, err, errAntigravityClientTool)
	_, err = b.bind([]byte(`{"tools":[{"functionDeclarations":[{"name":"first"}]}],"toolConfig":{"functionCallingConfig":{"streamFunctionCallArguments":true}}}`), nil)
	require.NoError(t, err)
	fragment, err := b.restore(callFrame("first", `,"willContinue":true,"partialArgs":[{"jsonPath":"$.order"}]`), true)
	require.NoError(t, err)
	require.Equal(t, "first", gjson.GetBytes(fragment, "candidates.0.content.parts.0.functionCall.name").Str)
	require.True(t, gjson.GetBytes(fragment, "candidates.0.content.parts.0.functionCall.willContinue").Bool())
	for _, choice := range []string{
		`{"type":"allowed_tools","mode":"required","tools":[{"type":"function","name":"second"}]}`,
		`{"type":"allowed_tools","allowed_tools":{"mode":"auto","tools":[{"type":"function","function":{"name":"second"}}]}}`,
	} {
		bound, err := b.bind([]byte(raw), json.RawMessage(choice))
		require.NoError(t, err)
		require.Equal(t, antigravityWireToolName("second"), gjson.GetBytes(bound, "toolConfig.functionCallingConfig.allowedFunctionNames.0").Str)
		_, err = b.restore(callFrame("first", ""), false)
		require.ErrorIs(t, err, errAntigravityClientTool)
	}
	for _, invalid := range []string{
		`{"tools":[{"functionDeclarations":[{"name":"same"},{"name":"same"}]}]}`,
		`{"tools":[{"functionDeclarations":[],"function_declarations":[]}]}`,
		`{"toolConfig":{"functionCallingConfig":{"allowedFunctionNames":["missing"]}}}`,
	} {
		_, err = (&antigravityClientTools{}).bind([]byte(invalid), nil)
		require.Error(t, err)
	}
	var longNames = []string{"lookup-order", "lookup_order", "mcp__client__lookup_order", strings.Repeat("a", 100) + "1", strings.Repeat("a", 100) + "2", "订单"}
	seen := map[string]bool{}
	for _, name := range longNames {
		wire := antigravityWireToolName(name)
		require.True(t, regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`).MatchString(wire))
		require.False(t, seen[wire])
		seen[wire] = true
	}
}

func TestAntigravityNativeCachedAndInvalidSystem(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		body, _ := readUpstreamRequestBody(r)
		req := gjson.GetBytes(body, "request")
		if req.Get("cachedContent").Str != "cachedContents/owned" || req.Get("systemInstruction").Exists() || req.Get("tools").Exists() {
			t.Errorf("unexpected cache projection: %s", req.Raw)
		}
		fmt.Fprint(w, "data: "+`{"response":{"candidates":[{"content":{"parts":[{"functionCall":{"name":"cached_tool","args":{}}}]},"finishReason":"STOP"}]}}`+"\n\n")
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	svc := newAntigravityCompatService(config.GatewayConfig{}, &responsesWireUpstream{client: upstream.Client(), target: target})
	account := newAntigravityCompatAccount(AccountTypeOAuth)
	account.Extra = map[string]any{antigravityGeminiToolsKey: true}
	for _, tc := range []struct {
		payload string
		ok      bool
	}{
		{`{"cached_content":"cachedContents/owned","contents":[{"parts":[{"text":"hello"}]}]}`, true},
		{`{"cachedContent":"cachedContents/owned","tools":[{}]}`, false},
		{`{"system_instruction":{"parts":[{"text":"one"}]},"systemInstruction":{"parts":[{"text":"two"}]}}`, false},
		{`{"systemInstruction":{"parts":[{"inlineData":{"mimeType":"text/plain","data":"eA=="}}]}}`, false},
	} {
		c, w := newAntigravityCompatContext(http.MethodPost, "/gemini", []byte(tc.payload))
		_, err := svc.ForwardGemini(context.Background(), c, account, "gemini-3.1-pro-high", "generateContent", false, []byte(tc.payload), false)
		if tc.ok {
			require.NoError(t, err)
			require.Contains(t, w.Body.String(), "cached_tool")
		} else {
			require.Error(t, err)
			require.Equal(t, http.StatusBadRequest, w.Code)
		}
	}
	require.EqualValues(t, 1, hits.Load())
}

func TestAntigravityRefusedToolTerminatesStreamOnce(t *testing.T) {
	const prompt = `{"model":"gemini-3.1-pro-high","stream":true,"input":"test","tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]}`
	const textFrame = `data: {"response":{"candidates":[{"content":{"parts":[{"text":"starting"}]}}]}}`
	sse := textFrame + "\n\n" + `data: {"response":{"candidates":[{"content":{"parts":[{"functionCall":{"name":"unoffered","args":{"secret":"private argument"}}}]}}]}}` + "\n\n"
	upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(sse))}}}
	svc := newAntigravityCompatService(config.GatewayConfig{}, upstream)
	account := newAntigravityCompatAccount(AccountTypeOAuth)
	account.Extra = map[string]any{antigravityGeminiToolsKey: true}
	c, w := newAntigravityCompatContext(http.MethodPost, "/v1/responses", []byte(prompt))
	_, err := svc.ForwardAsResponses(context.Background(), c, account, []byte(prompt), nil)
	require.ErrorIs(t, err, errAntigravityClientTool)
	require.Contains(t, w.Body.String(), "starting")
	require.Equal(t, 1, strings.Count(w.Body.String(), "event: error\n"))
	require.NotContains(t, w.Body.String(), "private argument")
	require.NotContains(t, w.Body.String(), "response.completed")
	require.Len(t, upstream.requestBodies, 1)
}

func TestAntigravityToolStreamEOFIsNotCompletion(t *testing.T) {
	const prompt = `{"model":"gemini-3.1-pro-high","stream":true,"input":"use tool","tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]}`
	frame := fmt.Sprintf(`data: {"response":{"candidates":[{"content":{"parts":[{"functionCall":{"name":%q,"args":{}}}]}}]}}`, antigravityWireToolName("lookup"))
	upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(frame + "\n\n"))}}}
	svc := newAntigravityCompatService(config.GatewayConfig{}, upstream)
	account := newAntigravityCompatAccount(AccountTypeOAuth)
	account.Extra = map[string]any{antigravityGeminiToolsKey: true}
	c, w := newAntigravityCompatContext(http.MethodPost, "/v1/responses", []byte(prompt))
	_, err := svc.ForwardAsResponses(context.Background(), c, account, []byte(prompt), nil)
	require.ErrorContains(t, err, "before the Gemini tool call finished")
	require.Equal(t, 1, strings.Count(w.Body.String(), "event: error\n"))
	require.NotContains(t, w.Body.String(), "response.completed")
}
