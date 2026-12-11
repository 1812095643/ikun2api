package service

import (
	"context"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 样本取自公开 Neon 标准定价，用于区分标准、批处理及优先级报价。
const googleNeonMarkdown = "# Gemini Developer API pricing\n" + `
## Gemini 4 Neon  {% id="gemini-4-neon" %}
  *[` + "`gemini-4-neon`" + `](/docs/models/gemini-4-neon)*
{% tabs %}
  {% tab title="Batch" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier, per 1M tokens in USD
  ---
  * Input price
  * Not available
  * $1.50
  {% /table %}
  {% /tab %}
  {% tab title="Standard" %}
  {% table %}
  * Feature
  * Free Tier
  * Paid Tier, per 1M tokens in USD
  ---
  * Input price
  * Not available
  * $3.00
  ---
  * Output price (including thinking tokens)
  * Not available
  * $15.00
  ---
  * Context caching price
  * Not available
  * $0.15
  Implicit caching only (explicit caching is not supported).
  ---
  * Grounding with Google Search{% sup %}*{% /sup %}
  * Not available
  * then $14 per 1,000 requests
  {% /table %}
  {% /tab %}
{% /tabs %}
`

func googleCarbonMarkdown() string {
	return strings.NewReplacer("Neon", "Carbon", "neon", "carbon",
		"$3.00", "$2.00 through November 30, 2026.\n  $4.00 starting December 1, 2026.",
		"$15.00", "$10.00 through November 30, 2026.\n  $20.00 starting December 1, 2026.",
		"$0.15", "$0.10 through November 30, 2026.\n  $0.20 starting December 1, 2026.").Replace(googleNeonMarkdown)
}

func TestGoogleStandardReferenceMarkdown(t *testing.T) {
	rates, err := parseGoogleStandardDocument(googleNeonMarkdown + googleCarbonMarkdown())
	if err != nil {
		t.Fatal(err)
	}
	switchDay := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		offset               time.Duration
		carbon               bool
		input, output, cache float64
	}{
		{-14*time.Hour - time.Second, true, 2e-6, 10e-6, 0.10e-6},
		{-14 * time.Hour, false, 0, 0, 0},
		{12*time.Hour - time.Second, false, 0, 0, 0},
		{12 * time.Hour, true, 4e-6, 20e-6, 0.20e-6},
	} {
		prices := googlePricesAt(rates, switchDay.Add(tc.offset))
		neon, ok := prices["gemini-4-neon"]
		if !ok || neon.Source != "google" || neon.MatchedModel != "gemini-4-neon" || neon.InputPrice == nil || neon.OutputPrice == nil ||
			neon.CacheReadPrice == nil || *neon.InputPrice != 3e-6 || *neon.OutputPrice != 15e-6 || math.Abs(*neon.CacheReadPrice-0.15e-6) > 1e-20 ||
			neon.CacheWritePrice != nil || neon.CacheWrite1hPrice != nil || neon.ImageInputPrice != nil || neon.ImageOutputPrice != nil {
			t.Fatalf("Neon: %+v", neon)
		}
		carbon, ok := prices["gemini-4-carbon"]
		if ok != tc.carbon || ok && (carbon.InputPrice == nil || carbon.OutputPrice == nil || carbon.CacheReadPrice == nil ||
			*carbon.InputPrice != tc.input || *carbon.OutputPrice != tc.output || math.Abs(*carbon.CacheReadPrice-tc.cache) > 1e-20) {
			t.Fatalf("Carbon at %v: %+v (present=%v)", tc.offset, carbon, ok)
		}
	}
}

func TestGoogleStandardReferenceUnsupportedTables(t *testing.T) {
	for _, doc := range []string{
		strings.Replace(googleNeonMarkdown, `title="Standard"`, `title="Priority"`, 1),
		strings.ReplaceAll(googleNeonMarkdown, "per 1M tokens in USD", "per 1K tokens in USD"),
		strings.Replace(googleNeonMarkdown, "$3.00", "$3.00 for prompts <= 200k tokens", 1),
		strings.Replace(googleNeonMarkdown, "$3.00", "$3.00 through November 30, 2026.", 1),
		strings.Replace(googleCarbonMarkdown(), "starting December 1", "starting December 2", 1),
		strings.Replace(googleCarbonMarkdown(), "November 30,", "November 31,", 1),
		strings.Replace(googleNeonMarkdown, "Output price (including thinking tokens)", "Input price", 1),
		strings.Replace(googleNeonMarkdown, "* $3.00", "* $3.00\n  ---\n  * Input price (long context)\n  * Not available\n  * $5.00", 1),
		googleNeonMarkdown + googleNeonMarkdown,
		strings.Replace(googleNeonMarkdown, `](/docs/models/gemini-4-neon)`, `](/docs/models/gemini-4-carbon)`, 1),
	} {
		if _, err := parseGoogleStandardDocument(doc); err == nil {
			t.Fatalf("accepted ambiguous document: %s", doc)
		}
	}
	doc := strings.Replace(googleNeonMarkdown, "Implicit caching only (explicit caching is not supported).", "per hour of storage", 1)
	rates, err := parseGoogleStandardDocument(doc)
	if err != nil || rates["gemini-4-neon"].cacheRead != nil {
		t.Fatalf("ambiguous caching must be omitted: %v, %v", rates, err)
	}
}

type googlePricingRoundTrip func(*http.Request) (*http.Response, error)

func (rt googlePricingRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return rt(r) }

func TestGoogleStandardReferenceRevalidation(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 59, 0, 0, time.UTC)
	var calls atomic.Int32
	client := &http.Client{Transport: googlePricingRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != googleStandardURL || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("unexpected public GET: %v", r)
		}
		h := http.Header{"Content-Type": {"text/markdown; charset=utf-8"}, "Etag": {`"v1"`}}
		code, body := http.StatusOK, googleCarbonMarkdown()
		switch calls.Add(1) {
		case 1:
			if r.Header.Get("If-None-Match") != "" {
				t.Error("unexpected cold validator")
			}
		case 2:
			if r.Header.Get("If-None-Match") != `"v1"` {
				t.Error("missing ETag revalidation")
			}
			code, body = http.StatusNotModified, ""
		default:
			code, body = http.StatusServiceUnavailable, ""
		}
		return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	s := googleReferenceSource{client: client, now: func() time.Time { return now }}
	prices, err := s.references(context.Background())
	if err != nil || *prices["gemini-4-carbon"].InputPrice != 2e-6 {
		t.Fatalf("cold prices: %v, %v", prices, err)
	}
	*prices["gemini-4-carbon"].InputPrice = 999
	prices, err = s.references(context.Background())
	if err != nil || *prices["gemini-4-carbon"].InputPrice != 2e-6 || calls.Load() != 1 {
		t.Fatalf("fresh cache mutated by caller: %v, %v", prices, err)
	}
	now = now.Add(2 * time.Minute)
	prices, err = s.references(context.Background())
	if err != nil || len(prices) != 0 || calls.Load() != 1 {
		t.Fatalf("fresh document must not return expired schedule: %v, %v", prices, err)
	}
	now = now.Add(27 * time.Hour)
	prices, err = s.references(context.Background())
	if err != nil || *prices["gemini-4-carbon"].InputPrice != 4e-6 || calls.Load() != 2 {
		t.Fatalf("304 did not reselect schedule: %v, %v", prices, err)
	}
	now = now.Add(googleStandardTTL)
	if prices, err = s.references(context.Background()); err == nil || prices != nil {
		t.Fatalf("stale fallback: %v, %v", prices, err)
	}
}

func TestGoogleStandardReferenceHTTPRejection(t *testing.T) {
	for _, tc := range []struct {
		status    int
		kind, doc string
	}{
		{304, "", ""}, {302, "text/markdown", googleNeonMarkdown},
		{200, "text/html", googleNeonMarkdown}, {200, "text/markdown", "unknown schema"},
		{200, "text/markdown", googleNeonMarkdown + strings.Repeat(" ", googleStandardMaxBody)},
	} {
		s := googleReferenceSource{now: time.Now, client: &http.Client{CheckRedirect: officialGooglePrices.client.CheckRedirect,
			Transport: googlePricingRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != googleStandardURL {
					t.Errorf("followed redirect to %v", r.URL)
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": {tc.kind}, "Location": {"https://example.invalid/"}},
					Body: io.NopCloser(strings.NewReader(tc.doc))}, nil
			})}}
		if _, err := s.references(context.Background()); err == nil {
			t.Fatalf("accepted HTTP %d %s (%d bytes)", tc.status, tc.kind, len(tc.doc))
		}
	}
}

func TestGoogleStandardReferenceCacheControls(t *testing.T) {
	now := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		control, age, expires string
		store                 bool
		ttl                   time.Duration
	}{
		{"no-cache, no-store, max-age=0, must-revalidate", "", "", false, 0},
		{"no-cache, max-age=3600", "", "", true, 0},
		{"max-age=60", "43", "", true, 17 * time.Second},
		{"max-age=invalid", "", "", true, 0},
		{"max-age=3600", "", "", true, googleStandardTTL},
		{"", "", now.Add(time.Minute).Format(http.TimeFormat), true, time.Minute},
	} {
		ttl, store := googlePriceFreshness(tc.control, tc.expires, http.Header{"Age": {tc.age}}, now)
		if ttl != tc.ttl || store != tc.store {
			t.Errorf("%+v: got %v, %t", tc, ttl, store)
		}
	}
}

func TestGoogleStandardReferenceSharedRefresh(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s := googleReferenceSource{now: time.Now, client: &http.Client{Transport: googlePricingRoundTrip(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/markdown"}},
			Body: io.NopCloser(strings.NewReader(googleNeonMarkdown))}, nil
	})}}
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() { _, err := s.references(ctx); first <- err }()
	<-started
	cancel()
	err := <-first
	if err != context.Canceled {
		close(release)
		t.Fatalf("departing admin: %v", err)
	}
	const readers = 8
	done := make(chan error, readers)
	for range readers {
		go func() { _, err := s.references(context.Background()); done <- err }()
	}
	close(release)
	for range readers {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("%d upstream requests for shared refresh", calls.Load())
	}
}

func TestGoogleStandardReferenceOfficialPage(t *testing.T) {
	if snapshot := os.Getenv("SUB4API_TEST_GOOGLE_PRICING_FILE"); snapshot != "" {
		body, err := os.ReadFile(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		models, err := parseGoogleStandardDocument(string(body))
		if err != nil {
			t.Fatal(err)
		}
		prices := googlePricesAt(models, time.Now())
		for _, id := range []string{"gemini-4-neon", "gemini-4-argon", "gemini-4-carbon", "gemini-4-hydrogen"} {
			if p, ok := prices[id]; !ok || p.InputPrice == nil || p.OutputPrice == nil {
				t.Fatalf("公开定价文档缺少标准费率 %s: %+v", id, p)
			}
		}
		return
	}
	if os.Getenv("SUB4API_TEST_GOOGLE_PRICING") != "1" {
		t.Skip("opt in to a read-only public pricing page GET")
	}
	prices, err := googleStandardReferences(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p, ok := prices["gemini-4-neon"]
	if !ok || p.InputPrice == nil || p.OutputPrice == nil || p.CacheReadPrice == nil {
		t.Fatalf("no confirmed Neon Standard pricing: %+v", p)
	}
	t.Logf("%s %s USD/token input=%g output=%g implicit-read=%g", p.Source, p.MatchedModel, *p.InputPrice, *p.OutputPrice, *p.CacheReadPrice)
}
