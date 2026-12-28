//go:build unit

package handler

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyConcurrencyLimitJSONValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  string
		valid bool
		want  int
	}{
		{name: "omitted", body: `{}`, valid: true},
		{name: "unlimited", body: `{"concurrency_limit":0}`, valid: true},
		{name: "positive", body: `{"concurrency_limit":7}`, valid: true, want: 7},
		{name: "maximum", body: `{"concurrency_limit":2147483647}`, valid: true, want: math.MaxInt32},
		{name: "negative", body: `{"concurrency_limit":-1}`},
		{name: "above maximum", body: `{"concurrency_limit":2147483648}`},
		{name: "integer overflow", body: `{"concurrency_limit":9223372036854775808}`},
		{name: "fractional", body: `{"concurrency_limit":1.5}`},
		{name: "string", body: `{"concurrency_limit":"7"}`},
		{name: "boolean", body: `{"concurrency_limit":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var create CreateAPIKeyRequest
			err := json.Unmarshal([]byte(tc.body), &create)
			if err == nil {
				err = validateAPIKeyCreateRequest(create)
			}
			var update UpdateAPIKeyRequest
			updateErr := json.Unmarshal([]byte(tc.body), &update)
			if updateErr == nil {
				updateErr = validateAPIKeyUpdateRequest(update)
			}
			if !tc.valid {
				require.Error(t, err)
				require.Error(t, updateErr)
				return
			}
			require.NoError(t, err)
			require.NoError(t, updateErr)
			require.Equal(t, tc.want, create.ConcurrencyLimit)
			if tc.name == "omitted" {
				require.Nil(t, update.ConcurrencyLimit)
			} else {
				require.NotNil(t, update.ConcurrencyLimit)
				require.Equal(t, tc.want, *update.ConcurrencyLimit)
			}
		})
	}
}

func TestValidateAPIKeyCreateRequest(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(1)
	positiveDays, zeroDays, negativeDays := 1, 0, -1
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{}))
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{Quota: &zero, RateLimit5h: &large, ExpiresInDays: &positiveDays}))

	for _, req := range []CreateAPIKeyRequest{
		{Quota: &negative},
		{Quota: &nan},
		{RateLimit5h: &inf},
		{RateLimit1d: &negative},
		{RateLimit7d: &negative},
		{ExpiresInDays: &zeroDays},
		{ExpiresInDays: &negativeDays},
	} {
		require.Error(t, validateAPIKeyCreateRequest(req))
	}
}

func TestValidateAPIKeyUpdateRequest(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(-1)
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{Quota: &zero, RateLimit7d: &large}))

	for _, req := range []UpdateAPIKeyRequest{
		{Quota: &negative},
		{RateLimit5h: &nan},
		{RateLimit1d: &inf},
		{RateLimit7d: &negative},
	} {
		require.Error(t, validateAPIKeyUpdateRequest(req))
	}
}
