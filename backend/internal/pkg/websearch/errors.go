package websearch

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidQuery              = errors.New("websearch: empty search query")
	ErrInvalidFetchURL           = errors.New("websearch: fetch URL must be HTTP(S), have a host, contain no credentials, and be at most 8192 Unicode characters")
	ErrNoProvider                = errors.New("websearch: no available provider for requested capability (quota exhausted or proxy unavailable)")
	ErrProviderNotConfigured     = errors.New("websearch: no available provider configured for requested capability; save a provider API key first")
	ErrProviderExpired           = errors.New("websearch: no available provider for requested capability (configured providers expired)")
	ErrInvalidProxyConfiguration = errors.New("websearch: invalid provider proxy configuration")
)

// InvalidRequestError 只保留参数规则提示。
type InvalidRequestError struct{ Message string }

func (e *InvalidRequestError) Error() string { return e.Message }

// ProviderHTTPError 向管理员返回供应商名称与响应状态。
type ProviderHTTPError struct {
	Provider   string
	StatusCode int
}

func (e *ProviderHTTPError) Error() string {
	return fmt.Sprintf("%s: API returned HTTP %d", e.Provider, e.StatusCode)
}
func (e *ProviderHTTPError) HTTPStatus() int { return e.StatusCode }

// providerOperationError 供调用方识别错误类型，对外隐藏底层传输信息。
type providerOperationError struct{ cause error }

func (e *providerOperationError) Error() string {
	var status interface{ HTTPStatus() int }
	if errors.As(e.cause, &status) {
		return fmt.Sprintf("websearch: no available provider (all exhausted or failed): upstream HTTP %d", status.HTTPStatus())
	}
	return "websearch: no available provider (all exhausted or failed)"
}
func (e *providerOperationError) Unwrap() error { return e.cause }

func (m *Manager) unavailableProviderError(fetch bool) error {
	configured := false
	for _, cfg := range m.configs {
		if cfg.APIKey == "" || (fetch && cfg.Type != ProviderTypeDeepSeek) {
			continue
		}
		configured = true
		if m.isProviderAvailable(cfg) {
			return ErrNoProvider
		}
	}
	if configured {
		return ErrProviderExpired
	}
	return ErrProviderNotConfigured
}
