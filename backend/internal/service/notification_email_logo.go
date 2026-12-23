package service

import (
	"context"
	"encoding/base64"
	"html"
	"net/http"
	"net/url"
	"strings"
)

// 预览用图片原址，发信时将后台上传的图片作为内嵌资源，避免依赖收件人访问站点。
// 未使用站点图的自定义邮件不查配置；获取不到安全图片时只显示站名，不影响投递。
func resolveEmailLogo(ctx context.Context, repo SettingRepository, body string, preview bool) (string, *emailAttachment) {
	const ref = `src="cid:` + emailLogoID + `"`
	if !strings.Contains(body, ref) {
		return body, nil
	}
	var settings map[string]string
	if repo != nil {
		settings, _ = repo.GetMultiple(ctx, []string{SettingKeySiteLogo, SettingKeyFrontendURL, SettingKeyAPIBaseURL})
	}
	src := strings.TrimSpace(settings[SettingKeySiteLogo])
	if src == "" {
		src = "/logo.svg"
	}
	if strings.HasPrefix(src, "data:") {
		if image := decodeEmailLogo(src); image != nil {
			if !preview {
				return body, image
			}
		} else {
			src = ""
		}
	} else {
		src = emailLogoURL(src, settings, preview)
	}
	if src == "" {
		body = strings.ReplaceAll(body, notificationEmailLogo, "")
	}
	return strings.Replace(body, ref, `src="`+html.EscapeString(src)+`"`, 1), nil
}

func emailLogoURL(src string, settings map[string]string, preview bool) string {
	if strings.ContainsAny(src, "\\\r\n\t") || strings.HasPrefix(src, "//") {
		return ""
	}
	parsed, err := url.Parse(src)
	if err != nil {
		return ""
	}
	if parsed.Hostname() != "" && parsed.User == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") {
		return src
	}
	if !strings.HasPrefix(src, "/") {
		return ""
	}
	if preview {
		return src
	}
	for _, key := range []string{SettingKeyFrontendURL, SettingKeyAPIBaseURL} {
		base, err := url.Parse(strings.TrimSpace(settings[key]))
		if err == nil && base.Hostname() != "" && base.User == nil && (base.Scheme == "https" || base.Scheme == "http") {
			return base.ResolveReference(parsed).String()
		}
	}
	return ""
}

func decodeEmailLogo(src string) *emailAttachment {
	// 与站点 Logo 上传上限保持一致，且不将任意 data URL 作为邮件附件转发。
	const maxSize = 300 * 1024
	prefix, payload, ok := strings.Cut(src, ",")
	if !ok || len(payload) > base64.StdEncoding.EncodedLen(maxSize) {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) == 0 || len(data) > maxSize {
		return nil
	}
	kind := http.DetectContentType(data)
	switch kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		if prefix == "data:"+kind+";base64" {
			return &emailAttachment{filename: "logo." + strings.TrimPrefix(kind, "image/"), contentType: kind, content: data}
		}
	}
	return nil
}
