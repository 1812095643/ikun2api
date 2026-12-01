package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGeminiPromotionExpiryKeepsOtherRatesAndMetadata(t *testing.T) {
	for _, after := range []bool{false, true} {
		now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		if !after {
			now = now.Add(-time.Nanosecond)
		}
		data := map[string]json.RawMessage{}
		for _, model := range []string{"gemini-4-argon", "models/gemini-4-carbon-high", "gemini-3.8-flash", "gemini-4-argon-cyber-permissive"} {
			data[model] = json.RawMessage(`{"input_cost_per_token":0.000002,"output_cost_per_token":0.000010,"cache_read_input_token_cost":0.0000001,"input_cost_per_token_priority":0.0000036,"max_input_tokens":1048576}`)
		}
		refreshExpiredGeminiPromotions(data, now)
		for model, raw := range data {
			var value map[string]float64
			require.NoError(t, json.Unmarshal(raw, &value))
			rate := 2e-6
			if after && (model == "gemini-4-argon" || model == "models/gemini-4-carbon-high") {
				rate = 4e-6
			}
			require.InDelta(t, rate, value["input_cost_per_token"], 1e-15, model)
			require.InDelta(t, rate*5, value["output_cost_per_token"], 1e-15, model)
			require.InDelta(t, rate*0.05, value["cache_read_input_token_cost"], 1e-15, model)
			require.InDelta(t, rate*1.8, value["input_cost_per_token_priority"], 1e-15, model)
			require.Equal(t, float64(1048576), value["max_input_tokens"])
		}
	}
}

func TestGeminiPromotionExpiryHonorsExplicitOverrides(t *testing.T) {
	svc := newPricingServiceWithOverride(t, `{"gemini-4-carbon":{"input_cost_per_token":0.000002,"output_cost_per_token":0}}`)
	data, err := svc.parsePricingData([]byte(`{"gemini-4-carbon":{"input_cost_per_token":0.000002,"output_cost_per_token":0.00001,"cache_read_input_token_cost":0.0000001}}`))
	require.NoError(t, err)
	require.InDelta(t, 2e-6, data["gemini-4-carbon"].InputCostPerToken, 1e-15)
	require.Zero(t, data["gemini-4-carbon"].OutputCostPerToken)
	require.InDelta(t, 0.2e-6, data["gemini-4-carbon"].CacheReadInputTokenCost, 1e-15)
}
