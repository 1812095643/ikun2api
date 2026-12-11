package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/util/urlvalidator"
)

const deepSeekEndpoint = "https://api.deepseek.com/v1/tools/"
const deepSeekMaxContentRunes = 32768

// DeepSeekProvider 向配置的官方工具接口提交查询，网页由供应商读取。
type DeepSeekProvider struct {
	apiKey     string
	httpClient *http.Client
}

func NewDeepSeekProvider(apiKey string, client *http.Client) *DeepSeekProvider {
	if client == nil {
		client = &http.Client{Timeout: searchRequestTimeout}
	}
	// 复用账号代理且禁用重定向，使供应商密钥只发给固定端点。
	copyClient := *client
	copyClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	return &DeepSeekProvider{apiKey: apiKey, httpClient: &copyClient}
}

func (d *DeepSeekProvider) Name() string { return ProviderTypeDeepSeek }

// 对外仅给出错误类别，内部保留取消和超时原因。
type deepSeekTransportError struct{ cause error }

func (e *deepSeekTransportError) Error() string { return "deepseek: transport failed" }
func (e *deepSeekTransportError) Unwrap() error { return e.cause }

func (d *DeepSeekProvider) post(ctx context.Context, action string, payload, result any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return errors.New("deepseek: invalid request payload")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deepSeekEndpoint+action, bytes.NewReader(body))
	if err != nil {
		return errors.New("deepseek: could not construct request")
	}
	req.Header.Set("Authorization", "Bearer "+d.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return &deepSeekTransportError{cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &ProviderHTTPError{Provider: ProviderTypeDeepSeek, StatusCode: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return &deepSeekTransportError{cause: err}
	}
	if len(data) > maxResponseSize {
		return &deepSeekTransportError{cause: errors.New("deepseek: response exceeds size limit")}
	}
	if err := json.Unmarshal(data, result); err != nil {
		return &deepSeekTransportError{cause: errors.New("deepseek: invalid JSON response")}
	}
	return nil
}

func validateDeepSeekText(value, field string) error {
	if !utf8.ValidString(value) || strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 128 {
		return &InvalidRequestError{Message: fmt.Sprintf("deepseek: %s must contain 1..128 Unicode characters and not be blank", field)}
	}
	return nil
}

// ValidateFetchURL 在把地址交给供应商之前，校验协议、主机和凭据信息。
func ValidateFetchURL(raw string) error {
	if !utf8.ValidString(raw) || utf8.RuneCountInString(raw) > 8192 || strings.TrimSpace(raw) != raw {
		return ErrInvalidFetchURL
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return ErrInvalidFetchURL
	}
	if _, err := urlvalidator.ValidateHTTPURL(raw, true, urlvalidator.ValidationOptions{}); err != nil {
		return ErrInvalidFetchURL
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip := net.ParseIP(host); ip != nil && !ip.IsGlobalUnicast() {
		return ErrInvalidFetchURL
	}
	if urlvalidator.IsBlockedHost(host) || strings.Contains(host, "%") ||
		(!strings.Contains(host, ".") && net.ParseIP(host) == nil) ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".local") {
		return ErrInvalidFetchURL
	}
	// 不把附带访问凭据或预签名的链接发送给第三方。
	for _, part := range []string{u.RawQuery, u.Fragment} {
		if !strings.Contains(part, "=") {
			continue
		}
		params, err := url.ParseQuery(part)
		if err != nil {
			return ErrInvalidFetchURL
		}
		for key := range params {
			switch strings.ToLower(strings.ReplaceAll(key, "-", "_")) {
			case "access_token", "api_key", "apikey", "token", "authorization", "password", "signature", "x_amz_signature", "x_goog_signature", "sig":
				return ErrInvalidFetchURL
			}
		}
	}
	return nil
}

func boundedDeepSeekText(value string, limit int) string {
	count := 0
	for index := range value {
		if count == limit {
			return value[:index]
		}
		count++
	}
	return value
}

func (d *DeepSeekProvider) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	if err := validateDeepSeekText(req.Query, "query"); err != nil {
		return nil, err
	}
	if req.OriginalQuestion != "" {
		if err := validateDeepSeekText(req.OriginalQuestion, "ori_question"); err != nil {
			return nil, err
		}
	}
	if req.Localization != "" && net.ParseIP(req.Localization) == nil {
		return nil, &InvalidRequestError{Message: "deepseek: localization must be an IP address"}
	}
	count := req.MaxResults
	if count == 0 {
		count = 10
	}
	if count < 1 || count > 50 {
		return nil, &InvalidRequestError{Message: "deepseek: count must be between 1 and 50"}
	}
	payload := struct {
		Query            string `json:"query"`
		Count            int    `json:"count"`
		OriginalQuestion string `json:"ori_question,omitempty"`
		Localization     string `json:"localization,omitempty"`
		NeedContent      bool   `json:"need_content"`
	}{req.Query, count, req.OriginalQuestion, req.Localization, req.NeedContent}
	var raw struct {
		Results *[]struct {
			URL     string  `json:"url"`
			Title   string  `json:"title"`
			Snippet string  `json:"snippet"`
			Summary string  `json:"summary"`
			Content string  `json:"content"`
			Date    *string `json:"date"`
		} `json:"results"`
	}
	if err := d.post(ctx, "search", payload, &raw); err != nil {
		return nil, err
	}
	if raw.Results == nil {
		return nil, &deepSeekTransportError{cause: errors.New("deepseek: response is missing results array")}
	}
	results := make([]SearchResult, 0, min(count, len(*raw.Results)))
	for _, item := range *raw.Results {
		if len(results) == count {
			break
		}
		if ValidateFetchURL(item.URL) != nil {
			continue
		}
		snippet := item.Summary
		if strings.TrimSpace(snippet) == "" {
			snippet = item.Snippet
		}
		result := SearchResult{URL: item.URL, Title: boundedDeepSeekText(item.Title, 1024), Snippet: boundedDeepSeekText(snippet, 4096)}
		if item.Date != nil {
			result.PageAge = boundedDeepSeekText(*item.Date, 128)
		}
		if req.NeedContent {
			result.Content = boundedDeepSeekText(item.Content, deepSeekMaxContentRunes)
			result.ContentTruncated = len(result.Content) < len(item.Content)
		}
		results = append(results, result)
	}
	return &SearchResponse{Results: results, Query: req.Query}, nil
}

func (d *DeepSeekProvider) Fetch(ctx context.Context, req FetchRequest) (*FetchResponse, error) {
	if err := ValidateFetchURL(req.URL); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, _ := url.Parse(req.URL)
	if err := urlvalidator.ValidateResolvedIP(target.Hostname()); err != nil {
		return nil, ErrInvalidFetchURL
	}
	var raw struct {
		Title   string  `json:"title"`
		Content *string `json:"content"`
	}
	if err := d.post(ctx, "fetch", map[string]string{"url": req.URL}, &raw); err != nil {
		return nil, err
	}
	if raw.Content == nil || strings.TrimSpace(*raw.Content) == "" {
		return nil, &deepSeekTransportError{cause: errors.New("deepseek: response is missing page content")}
	}
	content := boundedDeepSeekText(*raw.Content, deepSeekMaxContentRunes)
	return &FetchResponse{URL: req.URL, Title: boundedDeepSeekText(raw.Title, 1024), Content: content, ContentTruncated: len(content) < len(*raw.Content)}, nil
}
