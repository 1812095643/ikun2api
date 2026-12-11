//go:build unit

package service

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/websearch"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestHostedSearchOpenPageScopeAndEvidence(t *testing.T) {
	old := getWebSearchManager()
	defer SetWebSearchManager(old)
	SetWebSearchManager(websearch.NewManager([]websearch.ProviderConfig{{Type: websearch.ProviderTypeDeepSeek, APIKey: "fixture"}}, nil))
	const target = "https://93.184.216.34/article"
	for _, mode := range []string{"fetch", "restricted", "private", "credentials", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			website := target
			declarations := `[{"type":"web_search"}]`
			if mode == "restricted" {
				declarations = `[{"type":"web_search","filters":{"allowed_domains":["example.com"]}}]`
			}
			if mode == "private" {
				website = "http://127.0.0.1/local"
			}
			if mode == "credentials" {
				website = "https://test-only-password@example.com/page"
			}
			if mode == "disabled" {
				SetWebSearchManager(nil)
			}
			body := []byte(fmt.Sprintf(`{"model":"test","tools":%s,"input":"find this"}`, declarations))
			c, out := hostedSearchTestContext(t, string(body), 928)
			var rounds, pages int
			ctx := context.Background()
			opt := hostedSearchOptions(c, nil)
			opt.fetch = func(_ context.Context, _ *Account, address string) (*websearch.FetchResponse, error) {
				pages++
				require.Equal(t, target, address)
				return &websearch.FetchResponse{URL: address, Title: "page", Content: "verified page content"}, nil
			}
			_, err := forwardHostedResponsesWebSearchWithStore(ctx, hostedSearchEvidence{ctx: ctx}, c, &Account{}, body, func(next []byte) (*OpenAIForwardResult, error) {
				rounds++
				if rounds > 1 {
					require.Contains(t, gjson.GetBytes(next, "input").Raw, "verified page content")
					return hostedSearchTestResponse(c, "resp_final", []json.RawMessage{}, 1, 2), nil
				}
				var call map[string]any
				require.NoError(t, json.Unmarshal(hostedSearchTestCall(next, "open"), &call))
				call["arguments"] = string(rawResponsesSearchJSON(map[string]string{"action": "open_page", "url": website}))
				if mode == "disabled" || mode == "restricted" {
					require.NotContains(t, gjson.GetBytes(next, "tools").Raw, "open_page")
				} else {
					require.Contains(t, gjson.GetBytes(next, "tools").Raw, "open_page")
				}
				return hostedSearchTestResponse(c, "resp_open", []json.RawMessage{rawResponsesSearchJSON(call)}, 3, 2), nil
			}, mergeOpenAIWebSearchResult, func(context.Context, *Account, string, *responsesWebSearchPlan) (*websearch.SearchResponse, error) {
				t.Fatal("网页抓取不应执行搜索")
				return nil, nil
			}, opt)
			if mode == "fetch" {
				require.NoError(t, err)
				require.Equal(t, 1, pages)
				require.Equal(t, 2, rounds)
				require.Equal(t, "open_page", gjson.Get(out.Body.String(), "output.0.action.type").Str)
				require.Equal(t, target, gjson.Get(out.Body.String(), "output.0.action.url").Str)
			} else {
				require.Error(t, err)
				require.Zero(t, pages)
				require.Equal(t, 1, rounds)
				require.NotContains(t, out.Body.String(), "test-only-password")
			}
		})
	}
	bound := &Account{ProxyID: new(int64(55))}
	_, err := hostedSearchAccountProxy(bound)
	require.ErrorIs(t, err, ErrProxyQuarantined)
}

func TestHostedSearchFirstByteHeartbeatBeforeModel(t *testing.T) {
	const body = `{"model":"test","input":"query","stream":true}`
	for _, failure := range []bool{false, true} {
		t.Run(fmt.Sprint(failure), func(t *testing.T) {
			release := make(chan struct{})
			prepared := make(chan struct{})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			router := gin.New()
			router.POST("/v1/responses", func(c *gin.Context) {
				c.Set("api_key", &APIKey{ID: 930, UserID: 7})
				ctx := c.Request.Context()
				opt := hostedSearchOptions(c, nil)
				opt.heartbeatInterval = 20 * time.Millisecond
				_, _ = forwardHostedResponsesWebSearchWithStore(ctx, hostedSearchEvidence{ctx: ctx}, c, &Account{}, []byte(body), func([]byte) (*OpenAIForwardResult, error) {
					close(prepared)
					select {
					case <-release:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
					if failure {
						c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "rate_limit_exceeded"}})
						return nil, errors.New("fixture")
					}
					return hostedSearchTestResponse(c, "resp_real", []json.RawMessage{}, 3, 1), nil
				}, mergeOpenAIWebSearchResult, executeResponsesWebSearch, opt)
			})
			server := httptest.NewServer(router)
			defer server.Close()
			client := server.Client()
			client.Timeout = 3 * time.Second
			resp, err := client.Post(server.URL+"/v1/responses", "application/json", strings.NewReader(body))
			require.NoError(t, err)
			defer resp.Body.Close()
			<-prepared
			reader := bufio.NewReader(resp.Body)
			line, err := reader.ReadString('\n')
			require.NoError(t, err)
			require.Equal(t, ": keepalive\n", line)
			close(release)
			data, err := io.ReadAll(reader)
			require.NoError(t, err)
			event := "response.completed"
			if failure {
				event = "response.failed"
				require.NotContains(t, string(data), "response.created")
			}
			require.Equal(t, 1, strings.Count(string(data), "event: "+event+"\n"))
			if !failure {
				require.Contains(t, string(data), "resp_real")
			}
		})
	}
}
