//go:build embed

package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	htmlpkg "html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

const (
	// NonceHTMLPlaceholder is the placeholder for nonce in HTML script tags
	NonceHTMLPlaceholder = "__CSP_NONCE_VALUE__"
)

//go:embed all:dist
var frontendFS embed.FS

// PublicSettingsProvider is an interface to fetch public settings
type PublicSettingsProvider interface {
	GetPublicSettingsForInjection(ctx context.Context) (any, error)
}

// FrontendServer serves the embedded frontend with settings injection
type FrontendServer struct {
	distFS      fs.FS
	fileServer  http.Handler
	baseHTML    []byte
	cache       *HTMLCache
	settings    PublicSettingsProvider
	overrideDir string   // local file override directory
	seo         *seoData // nil when the build carries no seo.json
}

// NewFrontendServer creates a new frontend server with settings injection
func NewFrontendServer(settingsProvider PublicSettingsProvider) (*FrontendServer, error) {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		return nil, err
	}

	// Read base HTML once
	file, err := distFS.Open("index.html")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	baseHTML, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	cache := NewHTMLCache()
	cache.SetBaseHTML(baseHTML)

	return &FrontendServer{
		distFS:      distFS,
		fileServer:  http.FileServer(http.FS(distFS)),
		baseHTML:    baseHTML,
		cache:       cache,
		settings:    settingsProvider,
		overrideDir: filepath.Join("data", "public"),
		seo:         parseSEOData(readDistFile(distFS, "seo.json")),
	}, nil
}

// InvalidateCache invalidates the HTML cache (call when settings change)
func (s *FrontendServer) InvalidateCache() {
	if s != nil && s.cache != nil {
		s.cache.Invalidate()
	}
}

// Middleware returns the Gin middleware handler
func (s *FrontendServer) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// Skip API routes
		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}
		if redirectPublicPage(c) {
			return
		}
		if s.serveStandaloneStudio(c) {
			return
		}
		if s.serveSEOFile(c, path) {
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		// For index.html, always serve with injected settings
		if cleanPath == "index.html" {
			s.serveIndexHTML(c)
			return
		}

		// Try local override first
		if s.tryServeOverride(c, cleanPath) {
			return
		}

		// Missing embedded files: return 404 + no-store for /assets/* so version
		// transitions never serve or cache index.html as a JS/CSS bundle.
		if !s.fileExists(cleanPath) {
			if isEmbeddedAssetPath(cleanPath) {
				serveMissingAsset(c)
				return
			}
			s.serveIndexHTML(c)
			return
		}

		// Serve static files normally (hashed assets get long-lived cache headers)
		applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
		s.fileServer.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}

// 只处理网页导航。来源不明、带业务参数或站内回跳时保留仪表盘的鉴权流程。
func redirectPublicPage(c *gin.Context) bool {
	req := c.Request
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}
	if req.URL.Path != "/home" && req.URL.Path != "/home/" && req.URL.Path != "/dashboard" {
		return false
	}
	if dest := req.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "document" {
		return false
	}
	accept := req.Header.Get("Accept")
	if accept != "" && !strings.Contains(accept, "text/html") && !strings.Contains(accept, "*/*") {
		return false
	}
	target := "/"
	status := http.StatusMovedPermanently
	if req.URL.Path == "/dashboard" {
		c.Header("X-Robots-Tag", "noindex, nofollow")
		c.Writer.Header().Add("Vary", "Referer")
		if req.Header.Get("Authorization") != "" || req.Header.Get("Sec-Fetch-Site") == "same-origin" {
			return false
		}
		ref, err := url.Parse(req.Referer())
		if err != nil || (ref.Scheme != "https" && ref.Scheme != "http") || strings.EqualFold(ref.Hostname(), req.URL.Hostname()) || strings.EqualFold(ref.Host, req.Host) {
			return false
		}
		switch strings.ToLower(ref.Hostname()) {
		case "bing.com", "www.bing.com", "cn.bing.com", "google.com", "www.google.com", "www.google.com.hk", "www.baidu.com", "m.baidu.com", "duckduckgo.com", "chatgpt.com", "chat.openai.com", "gemini.google.com", "claude.ai", "chat.deepseek.com", "www.doubao.com", "www.perplexity.ai", "perplexity.ai", "copilot.microsoft.com":
		default:
			return false
		}
		params, err := url.ParseQuery(req.URL.RawQuery)
		if err != nil {
			return false
		}
		for key := range params {
			if !strings.HasPrefix(key, "utm_") && key != "msclkid" && key != "gclid" {
				return false
			}
		}
		status = http.StatusFound
	}
	if req.URL.RawQuery != "" {
		target += "?" + req.URL.RawQuery
	}
	applyHTMLNoCacheHeaders(c.Writer.Header())
	c.Redirect(status, target)
	c.Abort()
	return true
}

func (s *FrontendServer) fileExists(path string) bool {
	file, err := s.distFS.Open(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

// tryServeOverride checks if a local override file exists and serves it.
// Files in overrideDir take precedence over embedded files.
func (s *FrontendServer) tryServeOverride(c *gin.Context, cleanPath string) bool {
	if s.overrideDir == "" {
		return false
	}
	filePath := filepath.Join(s.overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	c.File(filePath)
	c.Abort()
	return true
}

func (s *FrontendServer) serveIndexHTML(c *gin.Context) {
	privateSharePage := setPoolSharePageHeaders(c)
	// Get nonce from context (generated by SecurityHeaders middleware)
	nonce := middleware.GetNonceFromContext(c)

	// Check cache first
	cached := s.cache.Get()
	if cached != nil {
		// A matching ETag is only enough for 304 when the response has no
		// per-request nonce. Otherwise the browser would reuse HTML carrying a
		// stale nonce that no longer matches the CSP header of this request.
		if nonce == "" && !privateSharePage {
			if match := c.GetHeader("If-None-Match"); match == seoETag(cached.ETag, c.Request.Host+c.Request.URL.Path) {
				applyHTMLNoCacheHeaders(c.Writer.Header())
				c.Status(http.StatusNotModified)
				c.Abort()
				return
			}
		}

		page, etag := s.seoVariant(c, cached)
		// Replace nonce placeholder with actual nonce before serving
		content := replaceNoncePlaceholder(page, nonce)

		if !privateSharePage {
			c.Header("ETag", etag)
		}
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
		c.Abort()
		return
	}

	version := s.cache.version()
	// Cache miss - fetch settings and render
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	settings, err := s.settings.GetPublicSettingsForInjection(ctx)
	if err != nil {
		// Fallback: serve without injection
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", renderNoIndex(s.baseHTML))
		c.Abort()
		return
	}

	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		// Fallback: serve without injection
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.Data(http.StatusOK, "text/html; charset=utf-8", renderNoIndex(s.baseHTML))
		c.Abort()
		return
	}

	rendered := s.injectSettings(settingsJSON)
	s.cache.setIfCurrent(rendered, settingsJSON, version)
	cached = s.cache.Get()
	if cached == nil {
		cached = &CachedHTML{Content: rendered, Settings: settingsJSON}
	}
	page, etag := s.seoVariant(c, cached)

	// Replace nonce placeholder with actual nonce before serving
	content := replaceNoncePlaceholder(page, nonce)

	if etag != "" && !privateSharePage {
		c.Header("ETag", etag)
	}
	applyHTMLNoCacheHeaders(c.Writer.Header())
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func (s *FrontendServer) injectSettings(settingsJSON []byte) []byte {
	// Create the script tag to inject with nonce placeholder
	// The placeholder will be replaced with actual nonce at request time
	script := []byte(`<script nonce="` + NonceHTMLPlaceholder + `">window.__APP_CONFIG__=` + string(settingsJSON) + `;</script>`)

	// Inject before </head>
	headClose := []byte("</head>")
	result := bytes.Replace(s.baseHTML, headClose, append(script, headClose...), 1)

	// Apply custom branding before the browser paints the static defaults.
	result = injectSiteTitle(result, settingsJSON)
	result = injectSiteFavicon(result, settingsJSON)

	return result
}

// injectSiteFavicon replaces the static favicon with a configured, browser-safe image URL.
func injectSiteFavicon(html, settingsJSON []byte) []byte {
	var cfg struct {
		SiteLogo string `json:"site_logo"`
	}
	if err := json.Unmarshal(settingsJSON, &cfg); err != nil {
		return html
	}

	logoURL := safeImageURL(cfg.SiteLogo)
	if logoURL == "" {
		return html
	}

	linkStart := bytes.Index(html, []byte(`<link rel="icon"`))
	if linkStart == -1 {
		return html
	}
	linkEndOffset := bytes.IndexByte(html[linkStart:], '>')
	if linkEndOffset == -1 {
		return html
	}
	linkEnd := linkStart + linkEndOffset + 1
	replacement := []byte(`<link rel="icon" href="` + htmlpkg.EscapeString(logoURL) + `" />`)

	var buf bytes.Buffer
	buf.Write(html[:linkStart])
	buf.Write(replacement)
	buf.Write(html[linkEnd:])
	return buf.Bytes()
}

func safeImageURL(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return trimmed
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
		return trimmed
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	return trimmed
}

// injectSiteTitle replaces the static <title> in HTML with the configured site name.
// This ensures the browser tab shows the correct title before JS executes.
func injectSiteTitle(html, settingsJSON []byte) []byte {
	var cfg struct {
		SiteName string `json:"site_name"`
	}
	if err := json.Unmarshal(settingsJSON, &cfg); err != nil || cfg.SiteName == "" {
		return html
	}

	// Find and replace the existing <title>...</title>
	titleStart := bytes.Index(html, []byte("<title>"))
	titleEnd := bytes.Index(html, []byte("</title>"))
	if titleStart == -1 || titleEnd == -1 || titleEnd <= titleStart {
		return html
	}

	newTitle := []byte("<title>" + htmlpkg.EscapeString(cfg.SiteName) + " - AI API Gateway</title>")
	var buf bytes.Buffer
	buf.Write(html[:titleStart])
	buf.Write(newTitle)
	buf.Write(html[titleEnd+len("</title>"):])
	return buf.Bytes()
}

// replaceNoncePlaceholder replaces the nonce placeholder with actual nonce value
func replaceNoncePlaceholder(html []byte, nonce string) []byte {
	return bytes.ReplaceAll(html, []byte(NonceHTMLPlaceholder), []byte(nonce))
}

// ServeEmbeddedFrontend returns a middleware for serving embedded frontend
// This is the legacy function for backward compatibility when no settings provider is available
func ServeEmbeddedFrontend() gin.HandlerFunc {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		panic("failed to get dist subdirectory: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(distFS))
	overrideDir := filepath.Join("data", "public")

	return func(c *gin.Context) {
		path := c.Request.URL.Path

		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if cleanPath != "index.html" {
			if tryServeOverrideFile(c, overrideDir, cleanPath) {
				return
			}
		}

		if file, err := distFS.Open(cleanPath); err == nil {
			_ = file.Close()
			applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
			fileServer.ServeHTTP(c.Writer, c.Request)
			c.Abort()
			return
		}

		if cleanPath != "index.html" && isEmbeddedAssetPath(cleanPath) {
			serveMissingAsset(c)
			return
		}
		serveIndexHTML(c, distFS)
	}
}

func serveMissingAsset(c *gin.Context) {
	c.Header("Cache-Control", missingAssetCacheControl)
	c.String(http.StatusNotFound, "asset not found")
	c.Abort()
}

// tryServeOverrideFile is a standalone version of tryServeOverride for legacy usage.
func tryServeOverrideFile(c *gin.Context, overrideDir, cleanPath string) bool {
	if overrideDir == "" {
		return false
	}
	filePath := filepath.Join(overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	c.File(filePath)
	c.Abort()
	return true
}

func shouldBypassEmbeddedFrontend(path string) bool {
	trimmed := strings.TrimSpace(path)
	return strings.HasPrefix(trimmed, "/api/") ||
		strings.HasPrefix(trimmed, "/internal/ops-monitor/") ||
		trimmed == "/.well-known/oauth-protected-resource" ||
		trimmed == "/.well-known/oauth-protected-resource/api/v1/mcp" ||
		trimmed == "/.well-known/oauth-authorization-server" ||
		strings.HasPrefix(trimmed, "/v1/") ||
		strings.HasPrefix(trimmed, "/v1beta/") ||
		strings.HasPrefix(trimmed, "/backend-api/") ||
		strings.HasPrefix(trimmed, "/antigravity/") ||
		strings.HasPrefix(trimmed, "/setup/") ||
		trimmed == "/health" ||
		trimmed == "/models" ||
		trimmed == "/responses" ||
		strings.HasPrefix(trimmed, "/responses/") ||
		trimmed == "/alpha/search" ||
		strings.HasPrefix(trimmed, "/images/") ||
		strings.HasPrefix(trimmed, "/videos/")
}

func serveIndexHTML(c *gin.Context, fsys fs.FS) {
	setPoolSharePageHeaders(c)
	file, err := fsys.Open("index.html")
	if err != nil {
		c.String(http.StatusNotFound, "Frontend not found")
		c.Abort()
		return
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to read index.html")
		c.Abort()
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

// The embedded frontend terminates requests before route middleware runs.
// Set share-page headers on its actual HTML return paths, including fallback.
func setPoolSharePageHeaders(c *gin.Context) bool {
	if path := c.Request.URL.EscapedPath(); path != "/share/pool" && path != "/share/pool/" {
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Robots-Tag", "noindex, noarchive")
	c.Writer.Header().Del("ETag")
	return true
}

func HasEmbeddedFrontend() bool {
	_, err := frontendFS.ReadFile("dist/index.html")
	return err == nil
}

func readDistFile(fsys fs.FS, name string) []byte {
	f, err := fsys.Open(name)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(f, 8<<20))
	return raw
}

// seoETag varies the settings ETag by path, since each public page now has its own head and body.
func seoETag(etag, path string) string {
	if etag == "" {
		return ""
	}
	sum := sha256Hex(path)
	return strings.TrimSuffix(etag, `"`) + "-" + sum[:8] + `"`
}

// seoVariant adds per-page metadata and crawlable text to public pages and
// noindex to app-only routes.
func (s *FrontendServer) seoVariant(c *gin.Context, cached *CachedHTML) ([]byte, string) {
	etag := seoETag(cached.ETag, c.Request.Host+c.Request.URL.Path)
	if s.seo == nil {
		return cached.Content, etag
	}
	origin := seoOrigin(c.Request.Host)
	settings := parseSEOSettings(cached.Settings)
	if page, ok := s.seo.page(c.Request.URL.Path, settings, origin); ok && origin != "" {
		return renderSEO(cached.Content, page, settings.SiteName), etag
	}
	return renderNoIndex(cached.Content), etag
}

// serveSEOFile answers robots.txt, sitemap.xml and llms.txt for the requesting host.
func (s *FrontendServer) serveSEOFile(c *gin.Context, path string) bool {
	if s.seo == nil || (path != "/robots.txt" && path != "/sitemap.xml" && path != "/llms.txt" && path != "/llms-full.txt") {
		return false
	}
	origin := seoOrigin(c.Request.Host)
	if origin == "" {
		return false
	}
	var raw []byte
	if cached := s.cache.Get(); cached != nil {
		raw = cached.Settings
	} else {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if settings, err := s.settings.GetPublicSettingsForInjection(ctx); err == nil {
			raw, _ = json.Marshal(settings)
		}
	}
	settings := parseSEOSettings(raw)
	c.Header("Cache-Control", "public, no-cache")
	switch path {
	case "/robots.txt":
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(s.seo.robots(origin)))
	case "/sitemap.xml":
		c.Data(http.StatusOK, "application/xml; charset=utf-8", []byte(s.seo.sitemap(settings, origin)))
	default:
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(s.seo.llms(settings, origin, path == "/llms-full.txt")))
	}
	c.Abort()
	return true
}
