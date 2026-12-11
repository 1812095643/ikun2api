package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	googleStandardURL     = "https://aistudio.google.com/docs/pricing.md"
	googleStandardMaxBody = 1 << 20
	googleStandardTTL     = 30 * time.Minute
)

var officialGooglePrices = googleReferenceSource{
	client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}},
	now: time.Now,
}

// 查询公开 Gemini 标准费率，无需账号凭据。
func googleStandardReferences(ctx context.Context) (map[string]ChannelReferencePrice, error) {
	return officialGooglePrices.references(ctx)
}

type googleReferenceSource struct {
	client *http.Client
	now    func() time.Time
	cache  atomic.Pointer[googlePriceDocument]
	flight singleflight.Group
}

type googlePriceDocument struct {
	models       map[string]googleModelRates
	freshUntil   time.Time
	etag         string
	lastModified string
	cacheControl string
	expires      string
}

func (s *googleReferenceSource) references(ctx context.Context) (map[string]ChannelReferencePrice, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if doc := s.cache.Load(); doc != nil && s.now().Before(doc.freshUntil) {
		return googlePricesAt(doc.models, s.now()), nil
	}
	result := s.flight.DoChan("document", func() (any, error) {
		old := s.cache.Load()
		if old != nil && s.now().Before(old.freshUntil) {
			return old, nil
		}
		// 公共报价查询自带超时，单个管理员离开页面不应取消其他人的同一查询。
		doc, err := s.fetch(old)
		if err != nil {
			return nil, err // 校验失败时不展示过期价。
		}
		return doc, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return nil, r.Err
		}
		return googlePricesAt(r.Val.(*googlePriceDocument).models, s.now()), nil
	}
}

func (s *googleReferenceSource) fetch(old *googlePriceDocument) (*googlePriceDocument, error) {
	req, err := http.NewRequest(http.MethodGet, googleStandardURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/markdown")
	if old != nil {
		if old.etag != "" {
			req.Header.Set("If-None-Match", old.etag)
		}
		if old.lastModified != "" {
			req.Header.Set("If-Modified-Since", old.lastModified)
		}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching Google Standard pricing: %w", err)
	}
	defer resp.Body.Close()

	var doc googlePriceDocument
	switch resp.StatusCode {
	case http.StatusOK:
		kind, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if err != nil || kind != "text/markdown" {
			return nil, errors.New("unexpected Google pricing content type")
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, googleStandardMaxBody+1))
		if err != nil {
			return nil, fmt.Errorf("reading Google pricing: %w", err)
		}
		if len(body) > googleStandardMaxBody {
			return nil, errors.New("Google pricing document exceeds limit")
		}
		doc.models, err = parseGoogleStandardDocument(string(body))
		if err != nil {
			return nil, err
		}
	case http.StatusNotModified:
		if old == nil || (old.etag == "" && old.lastModified == "") {
			return nil, errors.New("unexpected unconditional Google pricing 304")
		}
		doc = *old // 缓存报价计划，每次读取重新判断生效日期。
	default:
		return nil, fmt.Errorf("Google pricing returned HTTP %d", resp.StatusCode)
	}
	if v := resp.Header.Get("ETag"); v != "" {
		doc.etag = v
	}
	if v := resp.Header.Get("Last-Modified"); v != "" {
		doc.lastModified = v
	}
	if v := strings.Join(resp.Header.Values("Cache-Control"), ","); v != "" {
		doc.cacheControl = v
	}
	if v := resp.Header.Get("Expires"); v != "" {
		doc.expires = v
	}
	now := s.now()
	ttl, store := googlePriceFreshness(doc.cacheControl, doc.expires, resp.Header, now)
	if store {
		doc.freshUntil = now.Add(ttl)
		s.cache.Store(&doc)
	} else {
		s.cache.Store(nil)
	}
	return &doc, nil
}

func googlePriceFreshness(control, expires string, h http.Header, now time.Time) (time.Duration, bool) {
	ttl := googleStandardTTL
	if expires != "" {
		when, err := http.ParseTime(expires)
		if err != nil {
			ttl = 0
		} else {
			ttl = min(ttl, when.Sub(now))
		}
	}
	age, err := strconv.ParseUint(h.Get("Age"), 10, 32)
	if err != nil && h.Get("Age") != "" {
		ttl = 0
	}
	if date, err := http.ParseTime(h.Get("Date")); err == nil && now.After(date) {
		if responseAge := uint64(now.Sub(date) / time.Second); responseAge > age {
			age = responseAge
		}
	}
	for d := range strings.SplitSeq(strings.ToLower(control), ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(d), "=")
		switch key {
		case "no-store":
			return 0, false
		case "no-cache":
			ttl = 0
		case "max-age":
			seconds, err := strconv.ParseUint(value, 10, 32)
			if err != nil || seconds <= age {
				ttl = 0
			} else {
				ttl = min(ttl, time.Duration(seconds-age)*time.Second)
			}
		}
	}
	if ttl < 0 {
		return 0, true
	}
	return ttl, true
}
