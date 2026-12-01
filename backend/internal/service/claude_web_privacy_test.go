//go:build unit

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
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClaudeWebPrivacyPreservesUnicodeBusinessDataAndCallback(t *testing.T) {
	for _, escaped := range []bool{false, true} {
		t.Run(map[bool]string{false: "UTF8正文", true: "UTF16代理对转义"}[escaped], func(t *testing.T) {
			text := requestBodyUnicodeFixture
			body := claudePrivacySample(t)
			var envelope map[string]any
			require.NoError(t, json.Unmarshal(body, &envelope))
			envelope["system"] = "Git remote URL: PRIVATE_CLIENT\nKeep " + text
			envelope["messages"] = []any{
				map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": claudePrivacyCapturedGit}, map[string]any{"type": "text", "text": text}}},
				map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": "tool_one", "name": "read_file", "input": map[string]any{"path": text, "cc_gateway": "business-value"}}}},
				map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "tool_one", "content": text}}},
			}
			body, err := json.Marshal(envelope)
			require.NoError(t, err)
			if escaped {
				body = escapeCodexNonASCII(body)
			}
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
			require.NoError(t, err)
			group := int64(16)
			parsed.GroupID, parsed.SessionContext = &group, &SessionContext{APIKeyID: 7}
			accepted := 0
			parsed.OnUpstreamAccepted = func() { accepted++ }
			clean, err := prepareClaudeWebRequest(parsed)
			require.NoError(t, err)
			raw := clean.Body.Bytes()
			require.Equal(t, body, parsed.Body.Bytes(), "不能改写其他账号重试时使用的原请求")
			require.True(t, utf8.Valid(raw))
			require.True(t, json.Valid(raw))
			require.NotContains(t, string(raw), "PRIVATE")
			require.NotContains(t, string(raw), "future_client_telemetry")
			require.Equal(t, "Keep "+text, gjson.GetBytes(raw, "system").String())
			require.Equal(t, text, gjson.GetBytes(raw, "messages.0.content.0.text").String())
			require.Equal(t, text, gjson.GetBytes(raw, "messages.1.content.0.input.path").String())
			require.Equal(t, "business-value", gjson.GetBytes(raw, "messages.1.content.0.input.cc_gateway").String())
			require.Equal(t, text, gjson.GetBytes(raw, "messages.2.content.0.content").String())
			require.Equal(t, parsed.GroupID, clean.GroupID)
			require.Equal(t, parsed.SessionContext, clean.SessionContext)
			clean.OnUpstreamAccepted()
			require.Equal(t, 1, accepted)
			again, err := prepareClaudeWebRequest(clean)
			require.NoError(t, err)
			require.Equal(t, raw, again.Body.Bytes())
		})
	}
}

func TestClaudeWebCompatibleProtocolsSharePrivacyBoundary(t *testing.T) {
	for _, protocol := range []string{"chat_completions", "responses"} {
		var body []byte
		if protocol == "chat_completions" {
			body, _ = json.Marshal(map[string]any{"model": "claude-opus-5-5", "max_tokens": 128, "messages": []any{
				map[string]any{"role": "system", "content": "Git remote URL: PRIVATE_CLIENT\nKeep " + requestBodyUnicodeFixture},
				map[string]any{"role": "user", "content": requestBodyUnicodeFixture},
			}})
		} else {
			body, _ = json.Marshal(map[string]any{"model": "claude-opus-5-5", "max_output_tokens": 128,
				"instructions": "Git remote URL: PRIVATE_CLIENT\nKeep " + requestBodyUnicodeFixture,
				"input":        []any{map[string]any{"role": "user", "content": requestBodyUnicodeFixture}}})
		}
		converted, _, err := (&GatewayService{}).compatMessagesBody(escapeCodexNonASCII(body), protocol)
		require.NoError(t, err)
		parsed, err := ParseGatewayRequest(NewRequestBodyRef(converted), PlatformAnthropic)
		require.NoError(t, err)
		clean, err := prepareClaudeWebRequest(parsed)
		require.NoError(t, err)
		prepared, err := claudeweb.PrepareMessages(clean.Body.Bytes())
		require.NoError(t, err)
		prompt, err := prepared.Prompt(prepared.History)
		require.NoError(t, err)
		require.NotContains(t, prompt.Text, "PRIVATE_CLIENT", protocol)
		require.Contains(t, prompt.Text, requestBodyUnicodeFixture, protocol)
	}
}

func TestClaudeWebUnicodeWireAndResponsesKeepEmoji(t *testing.T) {
	for _, escaped := range []bool{false, true} {
		input, _ := json.Marshal(map[string]any{"model": "claude-opus-5-5", "max_tokens": 128,
			"system":   "Git remote URL: PRIVATE_CLIENT\nKeep " + requestBodyUnicodeFixture,
			"messages": []any{map[string]any{"role": "user", "content": requestBodyUnicodeFixture}}})
		if escaped {
			input = escapeCodexNonASCII(input)
		}
		parsed, err := ParseGatewayRequest(NewRequestBodyRef(input), PlatformAnthropic)
		require.NoError(t, err)
		clean, err := prepareClaudeWebRequest(parsed)
		require.NoError(t, err)
		prepared, err := claudeweb.PrepareMessages(clean.Body.Bytes())
		require.NoError(t, err)
		prompt, err := prepared.Prompt(prepared.History)
		require.NoError(t, err)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			wire, readErr := io.ReadAll(req.Body)
			require.NoError(t, readErr)
			require.True(t, utf8.Valid(wire))
			require.True(t, json.Valid(wire))
			require.False(t, bytes.HasPrefix(wire, []byte{0xff, 0xfe}))
			require.False(t, bytes.HasPrefix(wire, []byte{0xfe, 0xff}))
			require.NotContains(t, string(wire), "PRIVATE_CLIENT")
			require.Contains(t, gjson.GetBytes(wire, "prompt").String(), requestBodyUnicodeFixture)
			w.Header().Set("Content-Type", "text/event-stream")
			data, _ := json.Marshal(map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": requestBodyUnicodeFixture}})
			_, _ = w.Write([]byte("data: " + string(data) + "\n\ndata: {\"type\":\"message_stop\"}\n\n"))
		}))
		client := claudeweb.NewClient(context.Background(), "fixture-key", "org", func(req *http.Request) (*http.Response, error) {
			target, _ := http.NewRequestWithContext(req.Context(), req.Method, server.URL, req.Body)
			target.Header = req.Header.Clone()
			return server.Client().Do(target)
		})
		var output strings.Builder
		status, _, err := client.SendMessage("", "fixture-chat", "claude-opus-5-5", prompt, nil, nil, func(text string) { output.WriteString(text) })
		server.Close()
		require.NoError(t, err)
		require.Equal(t, 200, status)
		require.Equal(t, requestBodyUnicodeFixture, output.String())
		for _, streaming := range []bool{false, true} {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
			response := map[string]any{"id": "unicode-fixture", "model": "claude-opus-5-5", "content": []any{map[string]any{"type": "text", "text": output.String()}}, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1}, "stop_reason": "end_turn"}
			require.NoError(t, deliverClaudeWeb(c, streaming, response, nil))
			if !streaming {
				require.Equal(t, requestBodyUnicodeFixture, gjson.Get(recorder.Body.String(), "content.0.text").String())
			} else {
				var decoded strings.Builder
				for _, line := range strings.Split(recorder.Body.String(), "\n") {
					if data, ok := strings.CutPrefix(line, "data: "); ok {
						decoded.WriteString(gjson.Get(data, "delta.text").String())
					}
				}
				require.Equal(t, requestBodyUnicodeFixture, decoded.String())
			}
		}
	}
}
