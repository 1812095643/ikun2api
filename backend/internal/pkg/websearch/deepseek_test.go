package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type deepSeekFixtureTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (rt deepSeekFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copyReq := req.Clone(req.Context())
	copyURL := *req.URL
	copyURL.Scheme, copyURL.Host = rt.target.Scheme, rt.target.Host
	copyReq.URL = &copyURL
	return rt.base.RoundTrip(copyReq)
}

func deepSeekFixtureClient(t *testing.T, handler http.HandlerFunc) *http.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	return &http.Client{Transport: deepSeekFixtureTransport{target: target, base: server.Client().Transport}}
}

func TestDeepSeekSearchHTTPContract(t *testing.T) {
	query := strings.Repeat("搜", 128)
	client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v1/tools/search", r.URL.Path)
		require.Empty(t, r.URL.RawQuery)
		require.Equal(t, "Bearer fixture-key", r.Header.Get("Authorization"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, query, body["query"])
		require.Equal(t, float64(50), body["count"])
		require.Equal(t, "原始问题", body["ori_question"])
		require.Equal(t, "203.0.113.2", body["localization"])
		require.Equal(t, false, body["need_content"])
		fmt.Fprint(w, `{"results":[{"url":"https://example.com/page","title":"页面","snippet":"short","summary":"Useful full model summary","content":"must not expose unless requested","date":null}]}`)
	})
	response, err := NewDeepSeekProvider("fixture-key", client).Search(context.Background(), SearchRequest{Query: query, MaxResults: 50, OriginalQuestion: "原始问题", Localization: "203.0.113.2"})
	require.NoError(t, err)
	require.Len(t, response.Results, 1)
	require.Equal(t, "Useful full model summary", response.Results[0].Snippet)
	require.Empty(t, response.Results[0].Content)
	require.Empty(t, response.Results[0].PageAge)
}

func TestDeepSeekSearchExplicitContentAndDefaultCount(t *testing.T) {
	client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, float64(10), body["count"])
		require.Equal(t, true, body["need_content"])
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"url": "https://example.com", "snippet": "fallback", "content": strings.Repeat("中", deepSeekMaxContentRunes+1), "date": "2026-11-03T00:00:00Z"}}})
	})
	response, err := NewDeepSeekProvider("fixture", client).Search(context.Background(), SearchRequest{Query: "query", NeedContent: true})
	require.NoError(t, err)
	require.Equal(t, "fallback", response.Results[0].Snippet)
	require.Equal(t, deepSeekMaxContentRunes, utf8.RuneCountInString(response.Results[0].Content))
	require.True(t, response.Results[0].ContentTruncated)
	require.Equal(t, "2026-11-03T00:00:00Z", response.Results[0].PageAge)
}

func TestDeepSeekInputValidationBeforeHTTP(t *testing.T) {
	calls := 0
	client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) })
	provider := NewDeepSeekProvider("fixture", client)
	for _, req := range []SearchRequest{{Query: " "}, {Query: strings.Repeat("搜", 129)}, {Query: "ok", MaxResults: 51}, {Query: "ok", MaxResults: -1}, {Query: "ok", OriginalQuestion: " "}, {Query: "ok", Localization: "not-ip"}, {Query: string([]byte{0xff})}} {
		_, err := provider.Search(context.Background(), req)
		require.Error(t, err)
	}
	for _, target := range []string{"", "file:///etc/passwd", "https:///missing", "https://user:pass@example.com", "https://example.com/\n", "https://example.com/" + strings.Repeat("a", 8192), "http://127.0.0.1/page", "https://example.com/?X-Amz-Signature=fixture", "https://example.com/#access_token=fixture", "http://224.0.0.1"} {
		_, err := provider.Fetch(context.Background(), FetchRequest{URL: target})
		require.Error(t, err)
	}
	require.Zero(t, calls)
	prefix := "https://example.com/"
	require.NoError(t, ValidateFetchURL(prefix+strings.Repeat("页", 8192-len(prefix))))
	require.Error(t, ValidateFetchURL(prefix+strings.Repeat("页", 8193-len(prefix))))
}

func TestDeepSeekFetchHTTPContract(t *testing.T) {
	client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/tools/fetch", r.URL.Path)
		require.Equal(t, "Bearer fixture", r.Header.Get("Authorization"))
		var payload map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, map[string]string{"url": "https://93.184.216.34/article"}, payload)
		fmt.Fprint(w, `{"title":"Article","content":"# Article\n\nActual Markdown evidence."}`)
	})
	page, err := NewDeepSeekProvider("fixture", client).Fetch(context.Background(), FetchRequest{URL: "https://93.184.216.34/article"})
	require.NoError(t, err)
	require.Equal(t, "# Article\n\nActual Markdown evidence.", page.Content)
	require.Equal(t, "https://93.184.216.34/article", page.URL)
}

func TestDeepSeekRejectsErrorsMalformedAndOversizedBodies(t *testing.T) {
	for _, status := range []int{400, 401, 402, 403, 404, 408, 413, 429, 500, 504} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, `{"error":{"message":"fixture-secret proxy-password"}}`)
			})
			_, err := NewDeepSeekProvider("fixture-secret", client).Fetch(context.Background(), FetchRequest{URL: "https://93.184.216.34"})
			var statusErr *ProviderHTTPError
			require.ErrorAs(t, err, &statusErr)
			require.Equal(t, status, statusErr.StatusCode)
			require.NotContains(t, err.Error(), "fixture-secret")
			require.NotContains(t, err.Error(), "proxy-password")
		})
	}
	for _, body := range []string{`{`, `{}`, `null`, `{"content":""}`, `{"content":"valid"} trailing`, `{"content":"` + strings.Repeat("a", maxResponseSize) + `"}`} {
		client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
		_, err := NewDeepSeekProvider("fixture", client).Fetch(context.Background(), FetchRequest{URL: "https://93.184.216.34"})
		require.Error(t, err)
	}
	for _, body := range []string{`{}`, `null`, `{"results":null}`, `{"results":{}}`, `{"results":[]} trailing`} {
		client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
		_, err := NewDeepSeekProvider("fixture", client).Search(context.Background(), SearchRequest{Query: "query"})
		require.Error(t, err)
	}
}

func TestDeepSeekNeverFollowsRedirectsAndHonorsCancellation(t *testing.T) {
	calls := 0
	client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Location", "https://api.deepseek.com/leak")
		w.WriteHeader(307)
	})
	provider := NewDeepSeekProvider("fixture", client)
	_, err := provider.Fetch(context.Background(), FetchRequest{URL: "https://93.184.216.34"})
	require.ErrorContains(t, err, "307")
	require.Equal(t, 1, calls)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = provider.Fetch(ctx, FetchRequest{URL: "https://93.184.216.34"})
	require.True(t, errors.Is(err, context.Canceled))
	require.Equal(t, 1, calls)
}

func TestManagerDeepSeekFetchCapabilityQuotaAndProxy(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	calls := 0
	client := deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprint(w, `{"title":"page","content":"real evidence"}`)
	})
	manager := NewManager([]ProviderConfig{{Type: ProviderTypeBrave, APIKey: "brave"}, {Type: ProviderTypeTavily, APIKey: "tavily"}, {Type: ProviderTypeDeepSeek, APIKey: "deepseek", QuotaLimit: 1, ProxyURL: "provider-proxy"}}, redisClient)
	manager.clientCache["account-proxy"] = client
	require.True(t, manager.HasFetchProvider())
	page, name, err := manager.FetchWithBestProvider(context.Background(), FetchRequest{URL: "https://93.184.216.34", ProxyURL: "account-proxy"})
	require.NoError(t, err)
	require.Equal(t, ProviderTypeDeepSeek, name)
	require.Equal(t, "real evidence", page.Content)
	_, _, err = manager.FetchWithBestProvider(context.Background(), FetchRequest{URL: "https://93.184.216.34", ProxyURL: "account-proxy"})
	require.Error(t, err)
	require.Equal(t, 1, calls)
	used, err := manager.GetUsage(context.Background(), ProviderTypeDeepSeek)
	require.NoError(t, err)
	require.Equal(t, int64(1), used)
	searchOnly := NewManager([]ProviderConfig{{Type: ProviderTypeBrave, APIKey: "brave"}}, nil)
	require.False(t, searchOnly.HasFetchProvider())
	_, _, err = searchOnly.FetchWithBestProvider(context.Background(), FetchRequest{URL: "https://93.184.216.34"})
	require.ErrorContains(t, err, "capability")
}

func TestManagerDeepSeekFetchFailureRollsBackQuota(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	manager := NewManager([]ProviderConfig{{Type: ProviderTypeDeepSeek, APIKey: "fixture", QuotaLimit: 1}}, redisClient)
	manager.clientCache[""] = deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(402) })
	_, _, err := manager.FetchWithBestProvider(context.Background(), FetchRequest{URL: "https://93.184.216.34"})
	require.ErrorContains(t, err, "402")
	used, err := manager.GetUsage(context.Background(), ProviderTypeDeepSeek)
	require.NoError(t, err)
	require.Zero(t, used)
}

func TestManagerDeepSeekUnknownOutcomeRetainsQuota(t *testing.T) {
	server := miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = cache.Close() })
	manager := NewManager([]ProviderConfig{{Type: ProviderTypeDeepSeek, APIKey: "fixture", QuotaLimit: 1}}, cache)
	calls := 0
	manager.clientCache[""] = deepSeekFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprint(w, `{"truncated":`)
	})
	for range 2 {
		_, _, err := manager.FetchWithBestProvider(context.Background(), FetchRequest{URL: "https://93.184.216.34/article"})
		require.Error(t, err)
	}
	used, err := manager.GetUsage(context.Background(), ProviderTypeDeepSeek)
	require.NoError(t, err)
	require.EqualValues(t, 1, used)
	require.Equal(t, 1, calls)
}
