package repository

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

type codexCompressionLoopbackTransport struct {
	base   http.RoundTripper
	target *url.URL
}

func TestOpenAIAPIKeyCompressionLoopback(t *testing.T) {
	payload := []byte(`{"input":"` + strings.Repeat("request content ", 256) + `"}`)
	for _, tc := range []struct {
		name, mode, contentType, existing, want string
	}{
		{"default", "", "application/json", "", ""},
		{"gzip", "gzip", "application/json; charset=utf-8", "", "gzip"},
		{"zstd", "zstd", "application/json", "", "zstd"},
		{"multipart", "gzip", "multipart/form-data; boundary=abc", "", ""},
		{"already_encoded", "zstd", "application/json", "br", "br"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type received struct {
				encoding string
				body     []byte
				length   int64
			}
			seen := make(chan received, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				seen <- received{r.Header.Get("Content-Encoding"), body, r.ContentLength}
				w.WriteHeader(http.StatusUnsupportedMediaType)
			}))
			defer server.Close()
			account := service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Credentials: map[string]any{"base_url": server.URL}, Extra: map[string]any{service.OpenAIAPIKeyRequestCompressionExtraKey: tc.mode}}
			// 从实际调度快照取回账号，使配置丢失也能在传输用例中被发现。
			cached := buildSchedulerMetadataAccount(account)
			req, err := http.NewRequest(http.MethodPost, server.URL+"/v1/responses", bytes.NewReader(payload))
			require.NoError(t, err)
			req = service.WithOpenAIAccountHTTPTransport(req, &cached)
			req.Header.Set("Content-Type", tc.contentType)
			if tc.existing != "" {
				req.Header.Set("Content-Encoding", tc.existing)
			}
			for range 2 {
				resp, err := doUpstreamRequest(server.Client(), req)
				require.NoError(t, err)
				require.Equal(t, http.StatusUnsupportedMediaType, resp.StatusCode)
				require.NoError(t, resp.Body.Close())
				got := <-seen
				require.Equal(t, tc.want, got.encoding)
				require.Equal(t, int64(len(got.body)), got.length)
				decoded := got.body
				switch tc.want {
				case "gzip":
					reader, err := gzip.NewReader(bytes.NewReader(got.body))
					require.NoError(t, err)
					decoded, err = io.ReadAll(reader)
					require.NoError(t, err)
					require.NoError(t, reader.Close())
				case "zstd":
					decoder, err := zstd.NewReader(nil)
					require.NoError(t, err)
					decoded, err = decoder.DecodeAll(got.body, nil)
					require.NoError(t, err)
					decoder.Close()
				}
				if tc.want == "gzip" || tc.want == "zstd" {
					require.Less(t, len(got.body), len(payload))
					t.Logf("raw_bytes=%d wire_bytes=%d encoding=%s", len(payload), len(got.body), tc.want)
				}
				require.Equal(t, payload, decoded)
				require.Equal(t, tc.existing, req.Header.Get("Content-Encoding"))
				req.Body, err = req.GetBody()
				require.NoError(t, err)
			}
			require.NoError(t, req.Body.Close())
		})
	}
}

func TestOpenAIAPIKeyCompressionStopsCrossOriginRedirect(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	defer other.Close()
	var sameOriginHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		location := "/second"
		if r.URL.Path == "/second" {
			sameOriginHits.Add(1)
			location = other.URL
		}
		http.Redirect(w, r, location, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	account := &service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": server.URL}, Extra: map[string]any{service.OpenAIAPIKeyRequestCompressionExtraKey: "gzip"}}
	req, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{"input":"local"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := doUpstreamRequest(server.Client(), service.WithOpenAIAccountHTTPTransport(req, account))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusTemporaryRedirect, resp.StatusCode)
	require.EqualValues(t, 1, sameOriginHits.Load())
	require.Zero(t, hits.Load())
}

func (tr codexCompressionLoopbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	local := req.Clone(req.Context())
	local.URL.Scheme = tr.target.Scheme
	local.URL.Host = tr.target.Host
	local.Host = tr.target.Host
	return tr.base.RoundTrip(local)
}

func TestCodexResponsesCompressionWireContract(t *testing.T) {
	payload := []byte(`{"model":"codex-test","stream":true,"input":"` + strings.Repeat("request content ", 256) + `"}`)
	for _, tc := range []struct {
		name         string
		target       string
		encoding     string
		wantEncoding string
	}{
		{"codex_responses", "https://chatgpt.com/backend-api/codex/responses", "", "zstd"},
		{"legacy_compact", "https://chatgpt.com/backend-api/codex/responses/compact", "", ""},
		{"public_api", "https://api.openai.com/v1/responses", "", ""},
		{"custom_upstream", "https://relay.example/backend-api/codex/responses", "", ""},
		{"existing_encoding", "https://chatgpt.com/backend-api/codex/responses", "identity", "zstd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type observation struct {
				body     []byte
				encoding string
				length   int64
				err      error
			}
			seen := make(chan observation, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				seen <- observation{body, r.Header.Get("Content-Encoding"), r.ContentLength, err}
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: {\"type\":\"response.completed\"}\n\n")
			}))
			defer srv.Close()
			target, err := url.Parse(srv.URL)
			require.NoError(t, err)
			client := &http.Client{Transport: codexCompressionLoopbackTransport{srv.Client().Transport, target}}
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, tc.target, bytes.NewReader(payload))
			require.NoError(t, err)
			req = service.WithOpenAIAccountHTTPTransport(req, &service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Extra: map[string]any{"codex_request_compression": true}})
			req.Header.Set("Content-Type", "application/json")
			if tc.encoding != "" {
				req.Header.Set("Content-Encoding", tc.encoding)
			}
			for range 2 {
				resp, err := doUpstreamRequest(client, req)
				require.NoError(t, err)
				_, err = io.Copy(io.Discard, resp.Body)
				require.NoError(t, err)
				require.NoError(t, resp.Body.Close())
				got := <-seen
				require.NoError(t, got.err)
				require.Equal(t, tc.wantEncoding, got.encoding)
				require.Equal(t, int64(len(got.body)), got.length)
				decoded := got.body
				if got.encoding == "zstd" {
					decoder, err := zstd.NewReader(nil)
					require.NoError(t, err)
					decoded, err = decoder.DecodeAll(got.body, nil)
					decoder.Close()
					require.NoError(t, err)
					require.Less(t, len(got.body), len(payload))
				}
				require.Equal(t, payload, decoded)
				require.Equal(t, tc.encoding, req.Header.Get("Content-Encoding"), "transport must not mutate the semantic request headers")
				req.Body, err = req.GetBody()
				require.NoError(t, err)
			}
			_ = req.Body.Close()
		})
	}
}
