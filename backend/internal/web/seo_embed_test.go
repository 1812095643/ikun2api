//go:build embed

package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Exercises the real build output: seo.json must ship with the frontend.
func TestFrontendServerServesSEOPagesAndFiles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	provider := &mockSettingsProvider{settings: map[string]any{"site_name": "心链词元", "api_base_url": "https://sub.example.com", "home_content": "<h1>连接模型</h1><p>为开发者提供模型 API 接入</p>"}}
	server, err := NewFrontendServer(provider)
	if err != nil {
		t.Fatal(err)
	}
	if server.seo == nil || len(server.seo.Docs) == 0 {
		t.Fatal("seo.json missing from the embedded build")
	}
	r := gin.New()
	r.Use(server.Middleware())
	get := func(path string) (int, http.Header, string) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "token.example.com"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Header(), w.Body.String()
	}
	_, h1, home := get("/")
	for _, want := range []string{`<link rel="canonical" href="https://token.example.com/">`, `<div id="app"><div class="seo-static"><h1>连接模型</h1>`, "window.__APP_CONFIG__"} {
		if !strings.Contains(home, want) {
			t.Fatalf("home missing %s", want)
		}
	}
	_, h2, art := get("/tutorial/claude")
	if !strings.Contains(art, "<title>Claude Code / Anthropic - 心链词元新手教程</title>") || !strings.Contains(art, "https://sub.example.com") || strings.Contains(art, "__IKUN_API_BASE__") {
		t.Fatal("article page not rendered")
	}
	if h1.Get("ETag") == "" || h1.Get("ETag") == h2.Get("ETag") {
		t.Fatal("each page needs its own ETag", h1.Get("ETag"), h2.Get("ETag"))
	}
	_, _, dash := get("/dashboard")
	if !strings.Contains(dash, `content="noindex, nofollow"`) || strings.Contains(dash, "seo-static") {
		t.Fatal("console routes must be noindex")
	}
	code, hdr, robots := get("/robots.txt")
	if code != 200 || !strings.HasPrefix(hdr.Get("Content-Type"), "text/plain") || !strings.Contains(robots, "Sitemap: https://token.example.com/sitemap.xml") {
		t.Fatal(code, robots)
	}
	_, hdr, sm := get("/sitemap.xml")
	if !strings.Contains(hdr.Get("Content-Type"), "xml") || !strings.Contains(sm, "https://token.example.com/tutorial/claude") {
		t.Fatal(sm)
	}
	_, _, llms := get("/llms.txt")
	if !strings.HasPrefix(llms, "# 心链词元") || !strings.Contains(llms, "https://token.example.com/tutorial/claude") {
		t.Fatal(llms)
	}
	_, _, full := get("/llms-full.txt")
	if len(full) < 10000 || strings.Contains(full, "<svg") {
		t.Fatal("llms-full too small or contains markup", len(full))
	}
}

func TestPublicGuideAndSearchLanding(t *testing.T) {
	config := map[string]any{"site_name": "山与海 & 星辰", "home_mode": "prism", "home_content": "<p>未启用的内容</p>", "checkin": map[string]any{"minimum": "0.02", "maximum": "0.12", "updated_at": "2026-12-29 10:00"}}
	server, err := NewFrontendServer(&mockSettingsProvider{settings: config})
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(server.Middleware())
	get := func(path, host, ref string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		req.Header.Set("Referer", ref)
		req.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	const host = "example.org"
	for _, tc := range []struct {
		path, ref string
		status    int
		location  string
	}{
		{"/home?utm_source=a&ref=b", "", 301, "/?utm_source=a&ref=b"},
		{"/dashboard", "https://www.bing.com/search?q=abc", 302, "/"},
		{"/dashboard?utm_source=chat", "https://chatgpt.com/", 302, "/?utm_source=chat"},
		{"/dashboard", "", 200, ""}, {"/dashboard", "https://example.org/", 200, ""}, {"/dashboard", "https://www.bing.com.example.org/", 200, ""},
		{"/dashboard?redirect=/keys", "https://www.google.com/", 200, ""}, {"/admin/dashboard", "https://www.bing.com/", 200, ""},
	} {
		w := get(tc.path, host, tc.ref)
		if w.Code != tc.status || w.Header().Get("Location") != tc.location || (w.Code == 200 && !strings.Contains(w.Body.String(), "noindex, nofollow")) {
			t.Errorf("unexpected navigation %v: %d %q", tc, w.Code, w.Header().Get("Location"))
		}
	}
	home := get("/", host, "").Body.String()
	if strings.Contains(home, "FAQPage") || strings.Contains(home, "alternateName") || !strings.Contains(home, `href="/pricing-guide"`) || strings.Contains(home, "<p>未启用的内容</p>") || !strings.Contains(home, "山与海 &amp; 星辰｜") {
		t.Error("home metadata")
	}
	help := get("/tutorial/help", host, "").Body.String()
	if !strings.Contains(help, "FAQPage") || strings.Count(help, `<section id="faq-`) != len(server.seo.FAQs) || !strings.Contains(help, `href="/tutorial/`) || strings.Contains(help, "__IKUN_") {
		t.Error("help contents")
	}
	sitemap := get("/sitemap.xml", host, "").Body.String()
	if strings.Count(sitemap, "/pricing-guide</loc>") != 1 || strings.Contains(sitemap, "/tutorial/pricing-guide") || strings.Contains(sitemap, "/dashboard") {
		t.Error("sitemap paths")
	}
	for _, doc := range server.seo.Docs {
		w := get(doc.path(), host, "")
		if strings.Count(w.Body.String(), `rel="canonical"`) != 1 || !strings.Contains(w.Body.String(), `href="https://example.org`+doc.path()+`"`) || strings.Contains(w.Body.String(), "__IKUN_") {
			t.Errorf("page %s", doc.path())
		}
	}
	guide := get("/pricing-guide", host, "")
	other := get("/pricing-guide", "custom.test", "")
	if guide.Header().Get("ETag") == other.Header().Get("ETag") || !strings.Contains(other.Body.String(), "https://custom.test/pricing-guide") {
		t.Error("host isolation")
	}
	for _, path := range []string{"/pricing-guide", "/llms.txt", "/llms-full.txt"} {
		body := get(path, host, "").Body.String()
		if !strings.Contains(body, "0.02～0.12") || !strings.Contains(body, "$0.018") || strings.Contains(body, "__IKUN_") {
			t.Errorf("pricing missing %s", path)
		}
	}
	delete(config, "checkin")
	server.InvalidateCache()
	for _, path := range []string{"/pricing-guide", "/llms.txt", "/llms-full.txt"} {
		w := get(path, host, "")
		if strings.Contains(w.Body.String(), "0.02～0.12") || (path == "/pricing-guide" && (strings.Contains(w.Body.String(), "每日签到") || w.Header().Get("ETag") == guide.Header().Get("ETag"))) {
			t.Errorf("stale %s", path)
		}
	}
}
