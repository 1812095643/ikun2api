//go:build unit

package service

import (
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateAPIKeyConcurrencyLimit(t *testing.T) {
	values := []int{-1, 0, 1, math.MaxInt32}
	if strconv.IntSize > 32 {
		overflow := int64(math.MaxInt32) + 1
		values = append(values, int(overflow))
	}
	for _, value := range values {
		t.Run(strconv.Itoa(value), func(t *testing.T) {
			createErr := validateCreateAPIKeyRequest(CreateAPIKeyRequest{ConcurrencyLimit: value})
			updateErr := validateUpdateAPIKeyRequest(UpdateAPIKeyRequest{ConcurrencyLimit: &value})
			if value < 0 || value > math.MaxInt32 {
				require.Error(t, createErr)
				require.Error(t, updateErr)
			} else {
				require.NoError(t, createErr)
				require.NoError(t, updateErr)
			}
		})
	}
}

func TestValidateCreateAPIKeyRequestNumericLimits(t *testing.T) {
	positiveExpiry := 1
	require.NoError(t, validateCreateAPIKeyRequest(CreateAPIKeyRequest{
		Quota: 1e100, RateLimit5h: 1e100, ExpiresInDays: &positiveExpiry,
	}))
	require.NoError(t, validateCreateAPIKeyRequest(CreateAPIKeyRequest{}))

	invalidExpiry := 0
	tests := []CreateAPIKeyRequest{
		{Quota: -1},
		{Quota: math.NaN()},
		{Quota: math.Inf(1)},
		{RateLimit5h: -1},
		{RateLimit1d: math.NaN()},
		{RateLimit7d: math.Inf(-1)},
		{ExpiresInDays: &invalidExpiry},
	}
	for _, req := range tests {
		require.Error(t, validateCreateAPIKeyRequest(req))
	}
}

func TestValidateUpdateAPIKeyRequestNumericLimits(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(1)
	require.NoError(t, validateUpdateAPIKeyRequest(UpdateAPIKeyRequest{Quota: &zero, RateLimit7d: &large}))

	for _, req := range []UpdateAPIKeyRequest{
		{Quota: &negative},
		{RateLimit5h: &nan},
		{RateLimit1d: &inf},
		{RateLimit7d: &negative},
	} {
		require.Error(t, validateUpdateAPIKeyRequest(req))
	}
}
