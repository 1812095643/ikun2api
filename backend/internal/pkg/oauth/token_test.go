package oauth

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestTokenErrorNeverIncludesProviderContent(t *testing.T) {
	for _, body := range []string{
		`{"error":"refresh-secret","error_description":"access-secret"}`,
		`{"error":{"type":"refresh-secret","message":"access-secret"}}`,
		`{"error":{"code":"refresh-secret"}}`,
		`refresh-secret access-secret invalid_scope`,
	} {
		err := ParseTokenError(400, []byte(body))
		if strings.Contains(err.Error(), "secret") || err.IsInvalidScope() {
			t.Fatalf("unsafe token error: %s", err)
		}
	}
	cause := errors.New("https://user:password@proxy.invalid/?refresh_token=secret")
	err := &TokenError{Code: "request_failed", Cause: cause}
	if strings.Contains(err.Error(), "password") || strings.Contains(err.Error(), "secret") || !errors.Is(err, cause) {
		t.Fatal("request error must preserve identity without rendering sensitive cause")
	}
}

func TestTokenValidationSafeArithmetic(t *testing.T) {
	response := &TokenResponse{AccessToken: "access", ExpiresIn: 10}
	if err := response.Validate(math.MaxInt64 - 9); err == nil {
		t.Fatal("access expiry overflow accepted")
	}
	response.ExpiresIn = 1
	refreshExpiry := int64(10)
	response.RefreshTokenExpiresIn = &refreshExpiry
	if err := response.Validate(math.MaxInt64 - 9); err == nil {
		t.Fatal("refresh expiry overflow accepted")
	}
	var absent *TokenResponse
	if err := absent.Validate(0); err == nil {
		t.Fatal("nil grant accepted")
	}
}
