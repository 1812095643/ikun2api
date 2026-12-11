package service

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const OpenAIAPIKeyRequestCompressionExtraKey = "openai_apikey_request_compression"

type openAIRequestCompressionKey struct{}
type codexRequestCompressionKey struct{}

// CodexHTTPCompressionEnabled 只采用当前订阅账号配置，避免传输层重新开启已经关闭的开关。
func CodexHTTPCompressionEnabled(ctx context.Context) bool {
	enabled, _ := ctx.Value(codexRequestCompressionKey{}).(bool)
	return enabled
}

func customOpenAICompressionBase(raw string) *url.URL {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return nil
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "openai.com" || strings.HasSuffix(host, ".openai.com") ||
		host == "chatgpt.com" || strings.HasSuffix(host, ".chatgpt.com") {
		return nil
	}
	return u
}

func validateOpenAIAPIKeyCompression(platform, accountType, baseURL string, extra map[string]any) error {
	raw := extra[OpenAIAPIKeyRequestCompressionExtraKey]
	if raw == nil || raw == "" {
		return nil
	}
	if raw != "auto" && raw != "off" && raw != "gzip" && raw != "zstd" {
		return infraerrors.BadRequest("INVALID_OPENAI_APIKEY_REQUEST_COMPRESSION", "请求压缩请选择关闭、自动检测、gzip 或 zstd")
	}
	if platform != PlatformOpenAI || accountType != AccountTypeAPIKey || customOpenAICompressionBase(baseURL) == nil {
		return infraerrors.BadRequest("INVALID_OPENAI_APIKEY_COMPRESSION_TARGET", "请求压缩需要使用自定义上游地址的 OpenAI API Key 账号")
	}
	return nil
}

// WithOpenAIAccountHTTPTransport 只对管理员指定的 API Key 上游启用压缩。
// 按最终目标复核，避免账号配置被用在内部路由或厂商默认地址上。
func WithOpenAIAccountHTTPTransport(req *http.Request, account *Account) *http.Request {
	ctx := WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI)
	if account.IsOpenAIOAuthLike() {
		ctx = context.WithValue(ctx, codexRequestCompressionKey{}, account.IsCodexRequestCompressionEnabled())
	}
	if account == nil || !account.IsOpenAIApiKey() {
		return req.WithContext(ctx)
	}
	encoding := ""
	if mode := account.getExtraString(OpenAIAPIKeyRequestCompressionExtraKey); mode == "off" || mode == "auto" || mode == "gzip" || mode == "zstd" {
		base := customOpenAICompressionBase(account.GetCredential("base_url"))
		if base != nil && req.URL != nil && req.URL.Scheme == base.Scheme && strings.EqualFold(req.URL.Host, base.Host) {
			encoding = mode
		}
	}
	return req.WithContext(context.WithValue(ctx, openAIRequestCompressionKey{}, encoding))
}

// OpenAIAPIKeyRequestCompression 区分显式关闭压缩的 API Key 与沿用原传输策略的其他请求。
func OpenAIAPIKeyRequestCompression(ctx context.Context) (string, bool) {
	encoding, ok := ctx.Value(openAIRequestCompressionKey{}).(string)
	return encoding, ok
}
