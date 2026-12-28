package routes

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeid"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func privacyRouter(t *testing.T, path string, fn gin.HandlerFunc) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	cfg := &config.Config{}
	cfg.JWT.Secret = strings.Repeat("p", 32)
	cfg.Gateway.MaxLineSize = 4096
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 5, Group: &service.Group{Platform: service.PlatformAnthropic}})
		c.Next()
	})
	r.POST(path, claudeIDPrivacy(cfg), fn)
	return r
}
func TestClaudeIDPrivacyJSONAndMultiTurn(t *testing.T) {
	var requests []string
	r := privacyRouter(t, "/v1/messages", func(c *gin.Context) {
		b, _ := io.ReadAll(c.Request.Body)
		requests = append(requests, string(b))
		c.Header("Request-Id", "req_secret")
		c.Header("X-Request-Id", "req_secret")
		c.Header("Content-Length", "888")
		c.Data(200, "application/json", []byte(`{"type":"message","id":"msg_secret","request_id":"req_secret","content":[{"type":"tool_use","id":"toolu_secret","name":"lookup","input":{}}]}`))
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"claude","messages":[]}`)))
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "secret")
	require.Empty(t, w.Header().Get("Content-Length"))
	require.Equal(t, w.Header().Get("Request-Id"), w.Header().Get("X-Request-Id"))
	require.Equal(t, w.Header().Get("Request-Id"), gjson.Get(w.Body.String(), "request_id").Str)
	id := gjson.Get(w.Body.String(), "content.0.id").Str
	body := fmt.Sprintf(`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":%q,"name":"lookup","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":%q,"content":"ok"}]}]}`, id, id)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body)))
	require.Equal(t, "toolu_secret", gjson.Get(requests[1], "messages.0.content.0.id").Str)
	require.Equal(t, "toolu_secret", gjson.Get(requests[1], "messages.1.content.0.tool_use_id").Str)
}
func TestClaudeIDPrivacySSESplitAndMalformed(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("ending-%q", ending), func(t *testing.T) {
			r := privacyRouter(t, "/v1/messages", func(c *gin.Context) {
				c.Header("Content-Type", "text/event-stream")
				c.Header("request-id", "req_secret")
				c.Writer.Flush()
				frames := "event: message_start\nid: msg_secret\ndata: {\"type\":\"message_start\",\ndata: \"message\":{\"id\":\"msg_secret\",\"type\":\"message\"}}\n\nevent: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_secret\",\"input\":{}}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
				frames = strings.ReplaceAll(frames, "\n", ending)
				for _, b := range []byte(frames) {
					n, err := c.Writer.Write([]byte{b})
					require.NoError(t, err)
					require.Equal(t, 1, n)
				}
				c.Writer.Flush()
			})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{}`)))
			require.NotContains(t, w.Body.String(), "secret")
			require.NotContains(t, w.Header().Get("request-id"), "secret")
			require.Contains(t, w.Body.String(), `"type":"message_stop"`)
		})
	}
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("malformed-%v", stream), func(t *testing.T) {
			r := privacyRouter(t, "/v1/messages", func(c *gin.Context) {
				if stream {
					c.Header("Content-Type", "text/event-stream")
					_, _ = c.Writer.WriteString("data: {\"id\":\"msg_secret")
				} else {
					_, _ = c.Writer.WriteString("{\"id\":\"msg_secret")
				}
			})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{}`)))
			require.NotContains(t, w.Body.String(), "secret")
			require.Contains(t, w.Body.String(), "Invalid upstream response")
			if !stream {
				require.Equal(t, http.StatusBadGateway, w.Code)
			}
		})
	}
}
func TestClaudeIDPrivacyLimitAndTerminal(t *testing.T) {
	r := privacyRouter(t, "/v1/messages", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		_, err := c.Writer.WriteString("data: {\"type\":\"message_stop\"}\n\n")
		require.NoError(t, err)
		_, err = c.Writer.WriteString("data: {\"id\":\"msg_secret")
		require.NoError(t, err)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{}`)))
	require.Equal(t, "data: {\"type\":\"message_stop\"}\n\n", w.Body.String())
	r = privacyRouter(t, "/v1/messages", func(c *gin.Context) {
		_, err := c.Writer.WriteString(strings.Repeat("msg_secret", 500))
		require.Error(t, err)
	})
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{}`)))
	require.Equal(t, 502, w.Code)
	require.NotContains(t, w.Body.String(), "secret")
}

func TestClaudeIDPrivacyForeignScopeAndUnaffectedEndpoint(t *testing.T) {
	p := claudeid.New(strings.Repeat("p", 32)).ForOwner(6)
	masked, err := p.Rewrite([]byte(`{"type":"tool_use","id":"toolu_original"}`), false)
	require.NoError(t, err)
	r := privacyRouter(t, "/v1/messages/count_tokens", func(c *gin.Context) { t.Fatal("must reject a foreign tool alias") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/messages/count_tokens", strings.NewReader(`{"messages":[{"role":"assistant","content":[`+string(masked)+`]}]}`)))
	require.Equal(t, 400, w.Code)
	r = privacyRouter(t, "/v1/models", func(c *gin.Context) { c.Data(200, "application/json", []byte(`{"id":"msg_untouched"}`)) })
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/models", nil))
	require.JSONEq(t, `{"id":"msg_untouched"}`, w.Body.String())
}
