package service

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAntigravityNativeHeaderWaitOnWire(t *testing.T) {
	for _, tc := range []struct {
		name   string
		hold   bool
		status int
	}{
		{"success_after_heartbeat", true, http.StatusOK},
		{"error_after_heartbeat", true, http.StatusBadRequest},
		{"fast_error", false, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			release := make(chan struct{})
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.hold {
					select {
					case <-release:
					case <-r.Context().Done():
						return
					}
				}
				if tc.status != http.StatusOK {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.status)
					fmt.Fprint(w, `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"invalid input"}}`)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: "+`{"response":{"candidates":[{"content":{"parts":[{"text":"online"}]},"finishReason":"STOP"}]}}`+"\n\n")
			}))
			defer up.Close()
			u, _ := url.Parse(up.URL)
			svc := newAntigravityCompatService(config.GatewayConfig{StreamKeepaliveInterval: 1}, &responsesWireUpstream{client: up.Client(), target: u})
			account := newAntigravityCompatAccount(AccountTypeOAuth)
			result := make(chan error, 1)
			router := gin.New()
			router.POST("/", func(c *gin.Context) {
				body, _ := io.ReadAll(c.Request.Body)
				_, err := svc.ForwardGemini(c.Request.Context(), c, account, "gemini-3.1-pro-high", "streamGenerateContent", true, body, false)
				result <- err
			})
			gateway := httptest.NewServer(router)
			defer gateway.Close()
			client := &http.Client{Timeout: 7 * time.Second}
			resp, err := client.Post(gateway.URL, "application/json", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`))
			require.NoError(t, err)
			defer resp.Body.Close()
			reader := bufio.NewReader(resp.Body)
			if tc.hold {
				line, err := reader.ReadString('\n')
				require.NoError(t, err)
				require.True(t, strings.HasPrefix(line, ":"))
				require.Equal(t, http.StatusOK, resp.StatusCode)
				require.Contains(t, resp.Header.Get("Content-Type"), "text/event-stream")
			}
			close(release)
			payload, err := io.ReadAll(reader)
			require.NoError(t, err)
			serverErr := <-result
			if tc.status == http.StatusOK {
				require.NoError(t, serverErr)
				require.Contains(t, string(payload), "online")
			} else {
				require.Error(t, serverErr)
				if tc.hold {
					require.Equal(t, 1, strings.Count(strings.ReplaceAll(string(payload), "event: ", "event:"), "event:error"))
				} else {
					require.Equal(t, http.StatusBadRequest, resp.StatusCode)
					require.Contains(t, resp.Header.Get("Content-Type"), "application/json")
				}
			}
		})
	}
}
