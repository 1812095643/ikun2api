//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStreamIdleBeforeOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, route := range []string{"raw", "raw_wire", "passthrough", "chat", "messages", "buffered", "native", "native_chat", "claude", "claude_passthrough"} {
		t.Run(route, func(t *testing.T) {
			t.Parallel()
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			ctx := c.Request.Context()
			resp, reader, writer := newHangingUpstreamResponse()
			defer reader.Close()
			defer writer.Close()
			stop := time.AfterFunc(5*time.Second, func() { _ = writer.CloseWithError(context.DeadlineExceeded) })
			defer stop.Stop()
			go func() {
				ticker := time.NewTicker(100 * time.Millisecond)
				defer ticker.Stop()
				for {
					if _, err := io.WriteString(writer, ": heartbeat\n\nevent: ping\ndata: {\"type\":\"ping\"}\n\n"); err != nil {
						return
					}
					<-ticker.C
				}
			}()
			svc := newNativeAnthropicHangTestService(1)
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
			start := time.Now()
			var err error
			switch route {
			case "raw", "raw_wire":
				_, err = svc.streamRawChatCompletions(c, resp, account, "model", "model", "model", nil, nil, start, 0, route == "raw_wire")
			case "passthrough":
				_, err = svc.handleStreamingResponsePassthrough(ctx, resp, c, account, start, "model", "model")
			case "chat":
				_, err = svc.handleChatStreamingResponse(resp, c, account, "model", "model", "model", start, 0)
			case "messages":
				_, err = svc.handleAnthropicStreamingResponse(resp, c, account, "model", "model", "model", start)
			case "buffered":
				_, _, _, _, _, _, _, err = svc.readOpenAICompatBufferedTerminalWithImages(resp, c, account, "test", "request")
			case "native":
				_, err = svc.handleNativeAnthropicStreamingResponse(ctx, resp, c, account, "model", "model", "model", nil, start)
			case "native_chat":
				_, err = svc.handleCCStreamingFromNativeAnthropic(resp, c, account, "model", "model", "model", nil, start)
			case "claude", "claude_passthrough":
				account.Platform = PlatformAnthropic
				gateway := newMinimalGatewayService()
				gateway.cfg.Gateway.StreamDataIntervalTimeout = 1
				if route == "claude" {
					_, err = gateway.handleStreamingResponse(ctx, resp, c, account, start, "model", "model", false)
				} else {
					_, err = gateway.handleStreamingResponseAnthropicAPIKeyPassthrough(ctx, resp, c, account, start, "model")
				}
			}
			var failover *UpstreamFailoverError
			require.ErrorAs(t, err, &failover)
			require.Equal(t, http.StatusGatewayTimeout, failover.StatusCode)
			require.Equal(t, -1, OpenAICompactKeepaliveAdjustedWrittenSize(c))
			require.Less(t, time.Since(start), 4*time.Second)
		})
	}
}

func TestStreamIdleSynchronousReaders(t *testing.T) {
	for _, route := range []string{"raw", "passthrough"} {
		for _, scenario := range []string{"disabled", "started", "cancelled"} {
			t.Run(route+"/"+scenario, func(t *testing.T) {
				t.Parallel()
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				c.Request = httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx)
				resp, reader, writer := newHangingUpstreamResponse()
				defer reader.Close()
				defer writer.Close()
				stop := time.AfterFunc(4*time.Second, func() { _ = writer.CloseWithError(context.DeadlineExceeded) })
				defer stop.Stop()
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
				delta := `data: {"choices":[{"index":0,"delta":{"content":"started"}}]}`
				terminal := "data: [DONE]"
				if route == "passthrough" {
					delta = `data: {"type":"response.output_text.delta","delta":"started"}`
					terminal = `data: {"type":"response.completed","response":{"id":"resp_ok","usage":{"input_tokens":3,"output_tokens":1}}}`
				}
				switch scenario {
				case "disabled":
					account.Extra = map[string]any{"stream_timeout_enabled": false}
					delayed := time.AfterFunc(1300*time.Millisecond, func() {
						_, _ = io.WriteString(writer, delta+"\n\n"+terminal+"\n\n")
						_ = writer.Close()
					})
					defer delayed.Stop()
				case "started":
					go func() { _, _ = io.WriteString(writer, delta+"\n\n") }()
				case "cancelled":
					cancel()
				}
				svc := newNativeAnthropicHangTestService(1)
				var err error
				if route == "raw" {
					_, err = svc.streamRawChatCompletions(c, resp, account, "model", "model", "model", nil, nil, time.Now(), 0, false)
				} else {
					_, err = svc.handleStreamingResponsePassthrough(ctx, resp, c, account, time.Now(), "model", "model")
				}
				if scenario == "disabled" {
					require.NoError(t, err)
					require.Contains(t, rec.Body.String(), terminal)
				} else {
					require.Error(t, err)
					var failover *UpstreamFailoverError
					require.False(t, errors.As(err, &failover))
					if scenario == "started" {
						require.Contains(t, rec.Body.String(), "started")
					}
				}
			})
		}
	}
}
