//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/pkg/websearch"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// 供应商、模型和 HTTP 转发层均可能带有内部诊断；直接核对客户端实际可见的正文。
func TestHostedSearchErrorsHideInternalDiagnostics(t *testing.T) {
	const diagnostic = "test-only-private-diagnostic https://provider.invalid/internal"
	for _, stream := range []bool{false, true} {
		for _, origin := range []string{"provider", "http", "plain_http", "model_json", "model_sse", "transport"} {
			t.Run(fmt.Sprintf("%s/stream=%t", origin, stream), func(t *testing.T) {
				body := fmt.Sprintf(`{"model":"test-model","input":"query","stream":%t}`, stream)
				c, rec := hostedSearchTestContext(t, body, 911)
				modelRounds, searches := 0, 0
				rejection := gin.H{"code": "unsupported_value", "type": "invalid_request_error", "param": "model", "message": diagnostic, "trace": diagnostic}
				forward := func(next []byte) (*OpenAIForwardResult, error) {
					modelRounds++
					switch origin {
					case "provider":
						return hostedSearchTestResponse(c, "resp_public", []json.RawMessage{hostedSearchTestCall(next, "search")}, 7, 2), nil
					case "http":
						c.Header("Set-Cookie", diagnostic)
						c.Header("Retry-After", "17")
						c.JSON(http.StatusBadRequest, gin.H{"error": rejection})
						return nil, errors.New(diagnostic)
					case "model_json":
						c.JSON(http.StatusOK, gin.H{"object": "response", "id": "resp_bad", "status": "failed", "output": []any{}, "error": rejection, "diagnostics": diagnostic})
					case "plain_http":
						c.Data(http.StatusServiceUnavailable, "text/html", []byte(diagnostic))
						return nil, errors.New(diagnostic)
					case "model_sse":
						writeHostedSearchSSE(c, []map[string]any{{"type": "error", "error": rejection}})
					case "transport":
						return nil, errors.New(diagnostic)
					}
					return &OpenAIForwardResult{}, nil
				}
				search := func(context.Context, *Account, string, *responsesWebSearchPlan) (*websearch.SearchResponse, error) {
					searches++
					return nil, fmt.Errorf("%s: %w", diagnostic, context.DeadlineExceeded)
				}
				result, err := forwardHostedResponsesWebSearch(context.Background(), c, &Account{}, []byte(body), forward, mergeOpenAIWebSearchResult, search)
				require.Error(t, err)
				require.Equal(t, 1, modelRounds)
				require.NotContains(t, rec.Body.String(), "test-only-private-diagnostic")
				require.NotContains(t, rec.Body.String(), "provider.invalid")
				require.Empty(t, rec.Header().Get("Set-Cookie"))
				require.True(t, IsResponseCommitted(c))
				if origin == "provider" {
					require.Equal(t, 1, searches)
					require.True(t, IsHostedResponsesWebSearchProviderError(err))
					require.NotNil(t, result)
					require.Equal(t, 7, result.Usage.InputTokens)
					require.Contains(t, rec.Body.String(), "Web search request timed out")
				} else {
					require.Zero(t, searches)
					if origin != "transport" && origin != "plain_http" {
						require.Contains(t, rec.Body.String(), "unsupported_value")
						require.Contains(t, rec.Body.String(), `"param":"model"`)
					}
				}
				if origin == "http" {
					require.Equal(t, http.StatusBadRequest, rec.Code)
					require.Equal(t, "17", rec.Header().Get("Retry-After"))
					require.True(t, gjson.Valid(rec.Body.String()))
				} else if origin == "transport" {
					require.Equal(t, http.StatusBadGateway, rec.Code)
					require.Equal(t, "server_error", gjson.Get(rec.Body.String(), "error.code").Str)
				} else if origin == "plain_http" {
					require.Equal(t, http.StatusServiceUnavailable, rec.Code)
					require.Equal(t, "server_error", gjson.Get(rec.Body.String(), "error.code").Str)
				} else if stream {
					require.Equal(t, 1, strings.Count(rec.Body.String(), "event: response.failed\n"))
				}
			})
		}
	}
}

func TestHostedSearchBufferedOutputPreventsReplay(t *testing.T) {
	for _, tc := range []struct {
		name  string
		wire  string
		retry bool
	}{
		{"heartbeat", ": waiting\n\n", true},
		{"error", `{"error":{"type":"invalid_request_error"}}`, true},
		{"output", "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ready\"}\n\n", false},
		{"usage", `{"object":"response","output":[],"usage":{"input_tokens":3},"error":{"code":"server_error"}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const body = `{"model":"test-model","input":"query"}`
			c, rec := hostedSearchTestContext(t, body, 912)
			cause := &UpstreamFailoverError{StatusCode: http.StatusServiceUnavailable}
			_, err := forwardHostedResponsesWebSearch(context.Background(), c, &Account{}, []byte(body), func([]byte) (*OpenAIForwardResult, error) {
				_, _ = c.Writer.WriteString(tc.wire)
				return nil, cause
			}, mergeOpenAIWebSearchResult, executeResponsesWebSearch)
			var failover *UpstreamFailoverError
			require.Equal(t, tc.retry, errors.As(err, &failover))
			if tc.retry {
				require.Empty(t, rec.Body.String())
			} else {
				require.Equal(t, "failed", gjson.Get(rec.Body.String(), "status").Str)
			}
		})
	}
}

func TestHostedSearchInvalidHistoryDeliveredExactlyOnce(t *testing.T) {
	const body = `{"model":"test-model","input":[{"type":"web_search_call","id":"ws_sub4api_missing"}]}`
	const terminal = "event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\"}}\n\n"
	for _, platform := range []string{PlatformOpenAI, PlatformAnthropic} {
		for _, state := range []string{"fresh", "heartbeat", "finished"} {
			t.Run(platform+"/"+state, func(t *testing.T) {
				router := gin.New()
				router.POST("/v1/responses", func(c *gin.Context) {
					c.Set("api_key", &APIKey{ID: 488, UserID: 7})
					if state != "fresh" {
						c.Header("Content-Type", "text/event-stream")
						if state == "finished" {
							_, _ = c.Writer.WriteString(terminal)
							MarkResponseCommitted(c)
						} else {
							_, _ = c.Writer.WriteString(": keepalive\n\n")
						}
						c.Writer.Flush()
					}
					account := &Account{Platform: platform, Type: AccountTypeAPIKey}
					var err error
					if platform == PlatformOpenAI {
						_, err = (&OpenAIGatewayService{}).Forward(c.Request.Context(), c, account, []byte(body))
					} else {
						_, err = (&GatewayService{}).ForwardResponsesWithWebSearch(c.Request.Context(), c, account, []byte(body), func([]byte) (*ForwardResult, error) {
							return nil, errors.New("不应调用模型")
						})
					}
					if !IsHostedResponsesWebSearchRequestError(err) || !IsResponseCommitted(c) {
						t.Error("本地历史拒绝应已向客户端说明")
					}
				})
				server := httptest.NewServer(router)
				defer server.Close()
				resp, err := server.Client().Post(server.URL+"/v1/responses", "application/json", strings.NewReader(body))
				require.NoError(t, err)
				defer resp.Body.Close()
				wire, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				if state == "fresh" {
					require.Equal(t, http.StatusBadRequest, resp.StatusCode)
					require.True(t, json.Valid(wire))
					require.Equal(t, "invalid_request_error", gjson.GetBytes(wire, "error.type").Str)
				} else if state == "finished" {
					require.Equal(t, terminal, string(wire))
				} else {
					require.Equal(t, http.StatusOK, resp.StatusCode)
					require.Equal(t, 1, strings.Count(string(wire), "event: response.failed\n"))
					require.Contains(t, string(wire), "invalid_request_error")
				}
			})
		}
	}
}
