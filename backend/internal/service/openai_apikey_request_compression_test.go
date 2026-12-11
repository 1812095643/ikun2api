package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIAPIKeyCompressionScope(t *testing.T) {
	const relay = "https://relay.example/v1"
	for _, tc := range []struct {
		name, platform, accountType, base, destination string
		value                                          any
		wantValid                                      bool
		wantEncoding                                   string
	}{
		{"custom", PlatformOpenAI, AccountTypeAPIKey, relay, relay, "gzip", true, "gzip"},
		{"automatic", PlatformOpenAI, AccountTypeAPIKey, relay, relay, "auto", true, "auto"},
		{"disabled", PlatformOpenAI, AccountTypeAPIKey, relay, relay, "off", true, "off"},
		{"other_host", PlatformOpenAI, AccountTypeAPIKey, relay, "https://other.example/v1", "zstd", true, ""},
		{"other_port", PlatformOpenAI, AccountTypeAPIKey, relay, "https://relay.example:8080/v1", "zstd", true, ""},
		{"scheme_change", PlatformOpenAI, AccountTypeAPIKey, relay, "http://relay.example/v1", "gzip", true, ""},
		{"unset", PlatformOpenAI, AccountTypeAPIKey, relay, relay, nil, true, ""},
		{"clear", PlatformOpenAI, AccountTypeAPIKey, "", "https://api.openai.com", "", true, ""},
		{"default_base", PlatformOpenAI, AccountTypeAPIKey, "", "https://api.openai.com", "gzip", false, ""},
		{"public_api", PlatformOpenAI, AccountTypeAPIKey, "https://API.OPENAI.COM./v1", "https://API.OPENAI.COM./v1", "zstd", false, ""},
		{"unsupported_mode", PlatformOpenAI, AccountTypeAPIKey, relay, relay, "br", false, ""},
		{"malformed_mode", PlatformOpenAI, AccountTypeAPIKey, relay, relay, map[string]any{"encoding": "gzip"}, false, ""},
		{"subscription", PlatformOpenAI, AccountTypeOAuth, relay, relay, "zstd", false, ""},
		{"other_platform", PlatformGemini, AccountTypeAPIKey, relay, relay, "gzip", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acct := &Account{Platform: tc.platform, Type: tc.accountType, Credentials: map[string]any{"base_url": tc.base}, Extra: map[string]any{OpenAIAPIKeyRequestCompressionExtraKey: tc.value}}
			err := validateOpenAIAPIKeyCompression(acct.Platform, acct.Type, acct.GetCredential("base_url"), acct.Extra)
			if tc.wantValid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			req := WithOpenAIAccountHTTPTransport(httptest.NewRequest(http.MethodPost, tc.destination, nil), acct)
			mode, apiKey := OpenAIAPIKeyRequestCompression(req.Context())
			require.Equal(t, tc.wantEncoding, mode)
			require.Equal(t, acct.IsOpenAIApiKey(), apiKey)
		})
	}
}
