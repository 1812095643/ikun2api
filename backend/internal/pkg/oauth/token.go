package oauth

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
)

// EffectiveClientID 只规范化客户端编号，不改动令牌原文。
func EffectiveClientID(clientID string) string {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return ClientID
	}
	return clientID
}

// TokenError 仅暴露已知的 OAuth 错误类别，避免上游错误正文携带凭据。
type TokenError struct {
	StatusCode      int
	Code            string
	Cause           error
	RotationUnknown bool // 续期已发出，但响应不能确认令牌是否已经轮换。
}

func (e *TokenError) Error() string {
	return fmt.Sprintf("OAuth token grant failed: status %d, code %s", e.StatusCode, safeTokenErrorCode(e.Code))
}

func (e *TokenError) Unwrap() error { return e.Cause }

func (e *TokenError) IsInvalidScope() bool {
	return e.StatusCode == 400 && e.Code == "invalid_scope"
}

func safeTokenErrorCode(code string) string {
	switch code {
	case "invalid_scope", "invalid_grant", "invalid_client", "unauthorized_client", "access_denied", "unsupported_grant_type", "invalid_request", "server_error", "temporarily_unavailable", "invalid_token_response", "refresh_token_expired", "request_failed":
		return code
	default:
		return "unknown_error"
	}
}

// ParseTokenError 只识别结构化的 OAuth 错误类别，描述或非 JSON 正文不决定是否重试。
func ParseTokenError(status int, body []byte) *TokenError {
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	code := ""
	if json.Unmarshal(body, &envelope) == nil {
		if json.Unmarshal(envelope.Error, &code) != nil {
			var nested struct {
				Type string `json:"type"`
				Code string `json:"code"`
			}
			if json.Unmarshal(envelope.Error, &nested) == nil {
				code = nested.Type
				if code == "" {
					code = nested.Code
				}
			}
		}
	}
	return &TokenError{StatusCode: status, Code: safeTokenErrorCode(code)}
}

// ValidAccessToken 保留令牌原值，拒绝空白和控制字符。
func ValidAccessToken(token string) bool {
	return token != "" && !strings.ContainsFunc(token, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) })
}

// Validate 在凭据入库前检查访问令牌和期限，避免续期时间计算溢出。
func (r *TokenResponse) Validate(now int64) error {
	validDuration := func(seconds int64) bool {
		return seconds >= 0 && seconds <= math.MaxInt64/int64(time.Second) && now <= math.MaxInt64-seconds
	}
	if r == nil || !ValidAccessToken(r.AccessToken) ||
		(r.RefreshToken != "" && strings.TrimSpace(r.RefreshToken) == "") || r.ExpiresIn <= 0 || !validDuration(r.ExpiresIn) ||
		(r.TokenType != "" && !strings.EqualFold(r.TokenType, "Bearer")) ||
		(r.RefreshTokenExpiresIn != nil && !validDuration(*r.RefreshTokenExpiresIn)) {
		return &TokenError{Code: "invalid_token_response"}
	}
	return nil
}
