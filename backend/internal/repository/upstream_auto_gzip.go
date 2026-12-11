package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/MACOS-DO/sub4api/internal/service"
)

const (
	autoGzipMaxRoutes    = 128
	autoGzipRetryAfter   = 15 * time.Minute
	autoGzipConfirmedFor = 6 * time.Hour
	autoGzipProbeTimeout = 800 * time.Millisecond
)

// 独立限制协商和编码的并发。容量用满时直接发送原文，不排队。
var autoGzipProbeSlots = make(chan struct{}, 4)
var gzipWeight = regexp.MustCompile(`(?i)^q=(0(?:\.[0-9]{0,3})?|1(?:\.0{0,3})?)$`)

type gzipRouteKey struct {
	accountID int64
	target    [sha256.Size]byte
}

type gzipObservation struct {
	supported bool
	rejected  bool
	until     time.Time
}

// 缓存属于实际使用的 HTTP 连接池，随代理或传输配置的切换而隔离。
// 只保存目标摘要。以不可变记录比较更新，迟到的响应不能覆盖较新的拒绝。
type upstreamGzipCapabilities struct {
	mu     sync.Mutex
	routes map[gzipRouteKey]*gzipObservation
}

func (c *upstreamGzipCapabilities) lookup(key gzipRouteKey, now time.Time) (*gzipObservation, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if current := c.routes[key]; current != nil && now.Before(current.until) {
		return current, false
	}
	if c.routes == nil {
		c.routes = make(map[gzipRouteKey]*gzipObservation)
	}
	if len(c.routes) >= autoGzipMaxRoutes {
		for k, entry := range c.routes {
			if !now.Before(entry.until) {
				delete(c.routes, k)
			}
		}
		if len(c.routes) >= autoGzipMaxRoutes {
			return nil, false
		}
	}
	entry := &gzipObservation{until: now.Add(autoGzipRetryAfter)}
	c.routes[key] = entry
	return entry, true
}

func (c *upstreamGzipCapabilities) update(key gzipRouteKey, previous *gzipObservation, supported, rejected bool, now time.Time) *gzipObservation {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.routes[key]
	if current == nil || (!rejected && (previous != current || current.rejected)) {
		return current
	}
	ttl := autoGzipRetryAfter
	if supported {
		ttl = autoGzipConfirmedFor
	}
	next := &gzipObservation{supported: supported, rejected: rejected, until: now.Add(ttl)}
	c.routes[key] = next
	return next
}

// 只采用响应中明确的 gzip 编码许可。响应正文的 Content-Encoding 不说明上游接受压缩请求。
func advertisedRequestGzip(header http.Header) (present, supported bool) {
	for name, values := range header {
		if !strings.EqualFold(name, "Accept-Encoding") {
			continue
		}
		present = true
		for _, line := range values {
			for _, coding := range strings.Split(line, ",") {
				name, weight, weighted := strings.Cut(strings.TrimSpace(coding), ";")
				if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
					continue
				}
				if weighted {
					match := gzipWeight.FindStringSubmatch(strings.TrimSpace(weight))
					if match == nil || strings.Trim(match[1], "0.") == "" {
						return true, false
					}
				}
				supported = true
			}
		}
	}
	return present, supported
}

func canAutoGzip(req *http.Request) bool {
	return upstreamGzipEligible(req) && req.Method == http.MethodPost && req.URL.User == nil && len(req.Trailer) == 0 && (req.Host == "" || strings.EqualFold(req.Host, req.URL.Host))
}

func (s *httpUpstreamService) withAutomaticRequestGzip(client *http.Client, entry *upstreamClientEntry, req *http.Request, accountID int64) *http.Client {
	mode, _ := service.OpenAIAPIKeyRequestCompression(req.Context())
	if mode != "" && mode != "auto" {
		return client
	}
	if mode != "auto" && (s.cfg == nil || !upstreamGzipHostAllowed(req.URL.Hostname(), s.cfg.Gateway.UpstreamAutoGzipHosts)) {
		return s.httpClientWithGzip(client)
	}
	if !canAutoGzip(req) || (service.CodexHTTPCompressionEnabled(req.Context()) && isCodexResponsesZstdDestination(req)) {
		return client
	}
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	clone := *client
	clone.Transport = &autoGzipTransport{base: base, cache: &entry.gzipCapabilities, key: gzipRouteKey{accountID: accountID, target: sha256.Sum256([]byte(req.URL.String()))}}
	// 沿用业务路径的重定向策略，已压缩的 POST 不跨资源重放。
	priorCheck := clone.CheckRedirect
	clone.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		// 对已压缩的 POST 保留当前 307/308，避免把业务请求重新投递到未经确认的资源。
		if next.Response != nil && next.Response.Request != nil && next.Response.Request.Header.Get("Content-Encoding") == "gzip" && (next.Response.StatusCode == 307 || next.Response.StatusCode == 308) {
			return http.ErrUseLastResponse
		}
		if priorCheck != nil {
			return priorCheck(next, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &clone
}

type autoGzipTransport struct {
	base  http.RoundTripper
	cache *upstreamGzipCapabilities
	key   gzipRouteKey
}

func (t *autoGzipTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !canAutoGzip(req) || t.key.target != sha256.Sum256([]byte(req.URL.String())) {
		return t.base.RoundTrip(req)
	}
	observed, first := t.cache.lookup(t.key, time.Now())
	if observed == nil {
		return t.base.RoundTrip(req)
	}
	if first && req.URL.RawQuery == "" && !req.URL.ForceQuery {
		if present, supported := t.probe(req); present {
			observed = t.cache.update(t.key, observed, supported, false, time.Now())
		}
	}
	wire := req
	if observed != nil && observed.supported {
		wire = gzipEligibleUpstreamBody(req)
	}
	resp, err := t.base.RoundTrip(wire)
	if err == nil && resp != nil && observed != nil {
		if wire != req && resp.Request == nil {
			resp.Request = wire
		}
		if resp.StatusCode == http.StatusUnsupportedMediaType && wire != req {
			t.cache.update(t.key, observed, false, true, time.Now())
		} else if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if present, supported := advertisedRequestGzip(resp.Header); present {
				t.cache.update(t.key, observed, supported, false, time.Now())
			}
		}
	}
	return resp, err
}

// OPTIONS 使用原连接池及目的地址，不带业务正文、账号凭据、Cookie 或查询串。
func (t *autoGzipTransport) probe(req *http.Request) (bool, bool) {
	select {
	case autoGzipProbeSlots <- struct{}{}:
		defer func() { <-autoGzipProbeSlots }()
	default:
		return false, false
	}
	// 单独的 HTTP trace 避免 OPTIONS 触发业务请求的上传完成和首字节计时。
	if req.Context().Err() != nil {
		return false, false
	}
	parent := context.Background()
	if service.HTTPUpstreamPublicHostsOnly(req.Context()) {
		parent = service.WithHTTPUpstreamPublicHostsOnly(parent)
	}
	ctx, cancel := context.WithTimeout(parent, autoGzipProbeTimeout)
	stop := context.AfterFunc(req.Context(), cancel)
	defer stop()
	defer cancel()
	probe, err := http.NewRequestWithContext(ctx, http.MethodOptions, req.URL.String(), nil)
	if err != nil {
		return false, false
	}
	// 代理若回显请求的响应编码偏好，不会被当成接受 gzip 上传的证据。
	probe.Header.Set("Accept-Encoding", "identity")
	resp, err := t.base.RoundTrip(probe)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil || resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, false
	}
	if allow := resp.Header.Values("Allow"); len(allow) > 0 {
		permitsPost := false
		for _, line := range allow {
			for _, method := range strings.Split(line, ",") {
				if strings.TrimSpace(method) == http.MethodPost {
					permitsPost = true
				}
			}
		}
		if !permitsPost {
			return false, false
		}
	}
	return advertisedRequestGzip(resp.Header)
}
