package repository

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func conversationForGzipTest(t *testing.T) []byte {
	t.Helper()
	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	tools := []map[string]any{{"type": "function", "name": "get_reading", "description": "按时间段读取测量值", "parameters": map[string]any{"type": "object", "properties": map[string]any{"device": map[string]string{"type": "string"}, "timestamp": map[string]string{"type": "string"}}}}}
	messages := []message{{"system", "请根据现场记录核对测量数据，并引用相应的记录编号。"}}
	for i := 0; i < 128; i++ {
		messages = append(messages, message{"user", fmt.Sprintf("请核对记录 %04d：设备 %d 的流量 %.2f L/min、入口温度 %.1f °C，采样编号 %08d。", i, i%11, 8+float64(i%75)/10, 18+float64(i%27)/10, i*371)}, message{"assistant", fmt.Sprintf("已核对记录 %04d，设备 %d 的两项读数均已保存。下个采样周期对比入口温度变化。", i, i%11)})
	}
	payload, err := json.Marshal(map[string]any{"model": "local-test", "input": messages, "tools": tools, "stream": true})
	require.NoError(t, err)
	require.Greater(t, len(payload), upstreamGzipMinBodyBytes)
	return payload
}

func autoGzipTestReq(t *testing.T, address string, payload []byte, mode string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, address, bytes.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer local-placeholder")
	req.Header.Set("Cookie", "local=placeholder")
	account := &service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"base_url": address}, Extra: map[string]any{service.OpenAIAPIKeyRequestCompressionExtraKey: mode}}
	return service.WithOpenAIAccountHTTPTransport(req, account)
}

func TestUpstreamAutoGzipWireNegotiation(t *testing.T) {
	payload := conversationForGzipTest(t)
	for _, tc := range []struct {
		name, advertise, replyAdvertise string
		optionsStatus                   int
		rejected                        bool
		want                            []string
	}{
		{"支持", "br, gzip;q=0.7", "", 204, false, []string{"gzip", "gzip"}},
		{"响应编码不代表支持请求压缩", "", "", 204, false, []string{"", ""}},
		{"上游不允许gzip", "*;q=1, gzip;q=0", "", 204, false, []string{"", ""}},
		{"认证失败响应不作声明", "gzip", "", 401, false, []string{"", ""}},
		{"通过业务响应发现", "", "gzip", 405, false, []string{"", "gzip"}},
		{"被拒后不重放且下次使用原文", "gzip", "gzip", 204, true, []string{"gzip", "", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type receipt struct {
				encoding string
				size     int64
				body     []byte
			}
			seen := make(chan receipt, len(tc.want))
			var probes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodOptions {
					probes.Add(1)
					if r.ContentLength != 0 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.Path != "/v1/responses" {
						t.Error("协商请求携带了业务数据或目的地错误")
					}
					if tc.advertise != "" {
						w.Header().Set("Accept-Encoding", tc.advertise)
					}
					w.Header().Set("Access-Control-Allow-Headers", "content-encoding")
					w.Header().Set("Vary", "Accept-Encoding")
					w.Header().Set("Content-Encoding", "gzip")
					w.WriteHeader(tc.optionsStatus)
					return
				}
				encoding := r.Header.Get("Content-Encoding")
				var reader io.Reader = r.Body
				if encoding == "gzip" {
					zr, err := gzip.NewReader(r.Body)
					if err != nil {
						t.Error(err)
						return
					}
					defer zr.Close()
					reader = zr
				}
				b, err := io.ReadAll(reader)
				if err != nil {
					t.Error(err)
					return
				}
				seen <- receipt{encoding, r.ContentLength, b}
				if tc.replyAdvertise != "" {
					w.Header().Set("Accept-Encoding", tc.replyAdvertise)
				}
				if tc.rejected && encoding == "gzip" {
					w.WriteHeader(415)
					return
				}
				w.WriteHeader(200)
			}))
			defer srv.Close()
			svc := NewHTTPUpstream(nil)
			for i, want := range tc.want {
				req := autoGzipTestReq(t, srv.URL+"/v1/responses", payload, "auto")
				resp, err := svc.Do(req, "", 17, 2)
				require.NoError(t, err)
				require.NoError(t, resp.Body.Close())
				if tc.rejected && i == 0 {
					require.Equal(t, 415, resp.StatusCode)
				} else {
					require.Equal(t, 200, resp.StatusCode)
				}
				got := <-seen
				require.Equal(t, want, got.encoding)
				require.Equal(t, payload, got.body)
				if want == "gzip" {
					require.Less(t, got.size, int64(len(payload))*9/10)
					if i == 0 {
						t.Logf("payload_bytes=%d gzip_wire_bytes=%d", len(payload), got.size)
					}
				} else {
					require.Equal(t, int64(len(payload)), got.size)
				}
			}
			require.EqualValues(t, 1, probes.Load())
			require.Empty(t, seen)
		})
	}
}

func TestUpstreamAutoGzipOriginScopeAndConcurrency(t *testing.T) {
	payload := conversationForGzipTest(t)
	entered, release := make(chan struct{}), make(chan struct{})
	released := false
	var probes, plain, compressed atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			if probes.Add(1) == 1 {
				close(entered)
				<-release
			}
			if r.URL.Path == "/v1/responses" {
				w.Header().Set("Accept-Encoding", "gzip")
			}
			w.WriteHeader(204)
			return
		}
		if r.Header.Get("Content-Encoding") == "gzip" {
			compressed.Add(1)
		} else {
			plain.Add(1)
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	defer func() {
		if !released {
			close(release)
		}
	}()
	svc := NewHTTPUpstream(nil)
	send := func(req *http.Request, account int64) error {
		resp, err := svc.Do(req, "", account, 4)
		if err == nil {
			err = resp.Body.Close()
		}
		return err
	}
	first := autoGzipTestReq(t, srv.URL+"/v1/responses", payload, "auto")
	done := make(chan error, 1)
	go func() { done <- send(first, 4) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("未收到协商请求")
	}
	require.NoError(t, send(autoGzipTestReq(t, srv.URL+"/v1/responses", payload, "auto"), 4))
	require.EqualValues(t, 1, plain.Load())
	require.EqualValues(t, 1, probes.Load())
	close(release)
	released = true
	require.NoError(t, <-done)
	require.NoError(t, send(autoGzipTestReq(t, srv.URL+"/v1/responses", payload, "auto"), 4))
	require.NoError(t, send(autoGzipTestReq(t, srv.URL+"/v1/chat/completions", payload, "auto"), 4))
	require.NoError(t, send(autoGzipTestReq(t, srv.URL+"/v1/responses", payload, "auto"), 5))
	require.NoError(t, send(autoGzipTestReq(t, srv.URL+"/v1/responses?key=private", payload, "auto"), 4))
	require.EqualValues(t, 3, probes.Load())
	require.EqualValues(t, 3, compressed.Load())
	require.EqualValues(t, 3, plain.Load())
}

func TestUpstreamAutoGzipHostConfigurationAndSkips(t *testing.T) {
	payload := conversationForGzipTest(t)
	var probes, hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			probes.Add(1)
			w.Header().Set("Accept-Encoding", "gzip")
		} else if r.Header.Get("Content-Encoding") == "gzip" {
			hits.Add(1)
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Gateway.UpstreamAutoGzipHosts = []string{u.Hostname()}
	svc := NewHTTPUpstream(cfg)
	for _, tc := range []struct{ mode, path, kind string }{{"", "/host", "eligible"}, {"off", "/off", "eligible"}, {"auto", "/small", "small"}, {"auto", "/signed", "signed"}, {"auto", "/br", "encoded"}, {"auto", "/file", "multipart"}, {"auto", "/stream", "unreplayable"}} {
		b := payload
		if tc.kind == "small" {
			b = []byte("{}")
		}
		r := autoGzipTestReq(t, srv.URL+tc.path, b, tc.mode)
		switch tc.kind {
		case "signed":
			r.Header["content-digest"] = []string{"local"}
		case "encoded":
			r.Header["content-encoding"] = []string{"br"}
		case "multipart":
			r.Header.Set("Content-Type", "multipart/form-data; boundary=test")
		case "unreplayable":
			r.GetBody = nil
		}
		resp, err := svc.Do(r, "", 3, 1)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}
	require.EqualValues(t, 1, probes.Load())
	require.EqualValues(t, 1, hits.Load())
	require.True(t, upstreamGzipHostAllowed("a.example.com", []string{"*.example.com"}))
	require.False(t, upstreamGzipHostAllowed("notexample.com", []string{"*.example.com"}))
}

func TestUpstreamAutoGzipCapabilityExpiry(t *testing.T) {
	var cache upstreamGzipCapabilities
	now := time.Now()
	key := gzipRouteKey{accountID: 4}
	old, probe := cache.lookup(key, now)
	require.True(t, probe)
	accepted := cache.update(key, old, true, false, now)
	require.True(t, accepted.supported)
	refused := cache.update(key, accepted, false, true, now)
	require.False(t, refused.supported)
	require.Same(t, refused, cache.update(key, accepted, true, false, now))
	_, probe = cache.lookup(key, now.Add(autoGzipRetryAfter-time.Second))
	require.False(t, probe)
	fresh, probe := cache.lookup(key, now.Add(autoGzipRetryAfter))
	require.True(t, probe)
	require.False(t, fresh.supported)
}

func TestUpstreamAutoGzipProbeHasSeparateHTTPTrace(t *testing.T) {
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Encoding", "gzip")
		w.WriteHeader(204)
	}))
	defer srv.Close()
	r := autoGzipTestReq(t, srv.URL, conversationForGzipTest(t), "auto")
	r = r.WithContext(httptrace.WithClientTrace(r.Context(), &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { writes.Add(1) }}))
	svc := NewHTTPUpstream(nil)
	resp, err := svc.Do(r, "", 9, 1)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.EqualValues(t, 1, writes.Load())
}

func TestUpstreamAutoGzipSkipsPoorSavings(t *testing.T) {
	// 高熵正文用于验证节省不足时不会替换原请求。
	data := make([]byte, 48<<10)
	_, err := rand.Read(data)
	require.NoError(t, err)
	r, err := http.NewRequest(http.MethodPost, "https://local.example/v1/responses", bytes.NewReader(data))
	require.NoError(t, err)
	r.Header.Set("Content-Type", "application/json")
	require.Same(t, r, gzipEligibleUpstreamBody(r))
}

func TestUpstreamAutoGzipDoesNotReplayRedirectedPost(t *testing.T) {
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.Header().Set("Accept-Encoding", "gzip")
			w.WriteHeader(204)
			return
		}
		writes.Add(1)
		if r.URL.Path == "/first" {
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	resp, err := NewHTTPUpstream(nil).Do(autoGzipTestReq(t, srv.URL+"/first", conversationForGzipTest(t), "auto"), "", 11, 1)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 307, resp.StatusCode)
	require.EqualValues(t, 1, writes.Load())
}

func TestUpstreamRequestCompressionComparedOnSameConversation(t *testing.T) {
	const path = "/v1/responses"
	payload := conversationForGzipTest(t)
	type result struct {
		encoding string
		wire     int64
	}
	received := make(chan result, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.Header().Set("Accept-Encoding", "gzip")
			w.WriteHeader(204)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		received <- result{r.Header.Get("Content-Encoding"), r.ContentLength}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	transport := NewHTTPUpstream(nil)
	for _, mode := range []string{"off", "auto", "zstd"} {
		resp, err := transport.Do(autoGzipTestReq(t, srv.URL+path, payload, mode), "", 17, 1)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		got := <-received
		want := map[string]string{"off": "", "auto": "gzip", "zstd": "zstd"}[mode]
		require.Equal(t, want, got.encoding)
		t.Logf("mode=%s input=%d upload=%d", mode, len(payload), got.wire)
	}
}
