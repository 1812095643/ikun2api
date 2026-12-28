//go:build unit

package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type stalledResponsesUpstream struct {
	service.HTTPUpstream
	first io.ReadCloser
	calls []int64
}

func (u *stalledResponsesUpstream) Do(_ *http.Request, _ string, id int64, _ int) (*http.Response, error) {
	u.calls = append(u.calls, id)
	body := u.first
	if id == 2 {
		body = io.NopCloser(strings.NewReader(`data: {"type":"response.completed","response":{"id":"resp_backup","model":"gpt-5.1","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"backup succeeded"}]}],"usage":{"input_tokens":2,"output_tokens":2,"total_tokens":4}}}` + "\n\n"))
	}
	return &http.Response{StatusCode: http.StatusOK, Body: body, Header: http.Header{"Content-Type": {"text/event-stream"}}}, nil
}

func TestOpenAIResponsesStalledAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name           string
		passthrough    bool
		first          string
		switchExpected bool
	}{
		{"no_output", false, "", true},
		{"passthrough_heartbeat", true, ": upstream heartbeat", true},
		{"preamble_only", false, `data: {"type":"response.created","response":{"id":"resp_stalled"}}`, true},
		{"output_started", false, `data: {"type":"response.output_text.delta","delta":"already visible"}`, false},
		{"tool_started", true, `data: {"type":"response.output_item.done","item":{"type":"function_call","name":"lookup","arguments":"{}"}}`, false},
		{"usage_without_output", true, `data: {"type":"response.in_progress","response":{"usage":{"input_tokens":5}}}`, false},
		{"native_usage", false, `data: {"type":"response.in_progress","response":{"usage":{"input_tokens":5}}}`, false},
		{"first_output_usage", false, `data: {"type":"response.in_progress","response":{"usage":{"input_tokens":5}}}`, false},
		{"cancelled", false, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pr, pw := io.Pipe()
			defer pr.Close()
			defer pw.Close()
			if tc.first != "" {
				go func() { _, _ = io.WriteString(pw, tc.first+"\n\n") }()
			}
			guard := time.AfterFunc(8*time.Second, func() { _ = pw.CloseWithError(context.DeadlineExceeded) })
			defer guard.Stop()
			upstream := &stalledResponsesUpstream{first: pr}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream, func(cfg *config.Config, accounts []service.Account) {
				cfg.Gateway.StreamDataIntervalTimeout = 2
				cfg.Gateway.StreamKeepaliveInterval = 1
				if tc.name == "first_output_usage" {
					cfg.Gateway.OpenAIFirstOutputTimeoutSeconds = 1
				}
				for i := range accounts {
					accounts[i].Type = service.AccountTypeAPIKey
					accounts[i].Credentials = map[string]any{"api_key": "local-test"}
					accounts[i].Extra = map[string]any{"openai_passthrough": tc.passthrough}
				}
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.name == "cancelled" {
				disconnect := time.AfterFunc(500*time.Millisecond, cancel)
				defer disconnect.Stop()
			}
			c, rec := newOpenAIResponsesFailoverTestContext(t, ctx)
			body := []byte(`{"model":"gpt-5.1","stream":true,"input":"hello"}`)
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
			c.Request.ContentLength = int64(len(body))
			h.Responses(c)
			out := rec.Body.String()
			if tc.switchExpected {
				require.Equal(t, []int64{1, 2}, upstream.calls, out)
				require.Equal(t, http.StatusOK, rec.Code)
				require.Regexp(t, `^:( keepalive)?\n\n`, out)
				require.NotContains(t, out, "resp_stalled")
				require.NotContains(t, out, "stream_timeout")
				require.NotContains(t, out, "response.failed")
				require.Equal(t, 1, strings.Count(out, `"type":"response.completed"`), out)
				require.Contains(t, out, "backup succeeded")
			} else {
				require.Equal(t, []int64{1}, upstream.calls, out)
				require.NotContains(t, out, "backup succeeded")
				if tc.name == "output_started" {
					require.Contains(t, out, "already visible")
					require.Contains(t, out, "stream_timeout")
				}
			}
		})
	}
}
