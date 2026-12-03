package service

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/MACOS-DO/sub4api/internal/util/urlvalidator"
)

func (s *ClaudeWebService) prepareImages(ctx context.Context, account *Account, sources []string) ([][]byte, error) {
	images := make([][]byte, 0, len(sources))
	for _, source := range sources {
		var data []byte
		var err error
		if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
			data, err = s.downloadImage(ctx, account, source)
		} else {
			data, err = claudeweb.DecodeImage(source)
		}
		if err != nil {
			return nil, err
		}
		images = append(images, data)
	}
	return images, nil
}

func (s *ClaudeWebService) downloadImage(ctx context.Context, account *Account, source string) ([]byte, error) {
	raw, err := s.downloadAttachment(ctx, account, source, "image/*")
	if err != nil {
		return nil, err
	}
	return claudeweb.ValidateImage(raw)
}

func (s *ClaudeWebService) uploadDocument(ctx context.Context, account *Account, client *claudeweb.ClaudeAI, source claudeweb.PDFSource) (string, error) {
	if source.URL == "" {
		return client.UploadPDF(source.Data)
	}
	raw, err := s.downloadAttachment(ctx, account, source.URL, "application/pdf")
	if err != nil {
		return "", err
	}
	return client.UploadPDFBytes(raw)
}

func (s *ClaudeWebService) downloadAttachment(ctx context.Context, account *Account, source, accept string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(WithHTTPUpstreamPublicHostsOnly(ctx), 30*time.Second)
	defer cancel()
	proxy, err := resolveClaudeOAuthProxyURL(ctx, s.proxies, account.ProxyID)
	if err != nil {
		return nil, err
	}
	for redirects := 0; redirects < 4; redirects++ {
		target, err := url.Parse(source)
		if err != nil || target.User != nil || urlvalidator.IsBlockedHost(target.Hostname()) {
			return nil, &claudeweb.RequestError{Message: "Attachment URL must point to a public HTTP or HTTPS address."}
		}
		if _, err := urlvalidator.ValidateHTTPURL(source, true, urlvalidator.ValidationOptions{}); err != nil {
			return nil, &claudeweb.RequestError{Message: "Attachment URL must point to a public HTTP or HTTPS address."}
		}
		req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), http.MethodGet, source, nil)
		if err != nil {
			return nil, err
		}
		// 附件下载使用账号代理，不携带账号 Cookie 或调用方的身份请求头。
		req.Header.Set("Accept", accept)
		resp, err := s.upstream.Do(req, proxy, account.ID, account.Concurrency)
		if err != nil {
			return nil, &claudeweb.RequestError{Message: "Unable to download the supplied attachment."}
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			location, err := resp.Location()
			_ = resp.Body.Close()
			if err != nil {
				return nil, &claudeweb.RequestError{Message: "Attachment URL returned an invalid redirect."}
			}
			source = location.String()
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, claudeweb.MaxImageBytes+1))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode != http.StatusOK {
			return nil, &claudeweb.RequestError{Message: "Unable to download the supplied attachment."}
		}
		if len(data) > claudeweb.MaxImageBytes {
			return nil, &claudeweb.RequestError{Message: "Attachment exceeds the 20 MB limit."}
		}
		return data, nil
	}
	return nil, &claudeweb.RequestError{Message: "Attachment URL returned too many redirects."}
}
