package service

import (
	"encoding/json"
	"time"
)

// 纠正旧远程目录残留的到期优惠；管理员的显式 override 在此之后应用。
// 来源：https://ai.google.dev/gemini-api/docs/pricing（2026-12-01 起生效）。
func refreshExpiredGeminiPromotions(data map[string]json.RawMessage, now time.Time) {
	if now.UTC().Before(time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)) {
		return
	}
	oldRates := map[string]float64{
		"input_cost_per_token": 2e-6, "output_cost_per_token": 10e-6,
		"cache_read_input_token_cost": 0.1e-6, "input_cost_per_token_priority": 3.6e-6,
		"output_cost_per_token_priority": 18e-6, "cache_read_input_token_cost_priority": 0.18e-6,
	}
	for name, raw := range data {
		base := normalizeGeminiThinkingTierAlias(lastSegment(name))
		if base != "gemini-4-argon" && base != "gemini-4-carbon" {
			continue
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields == nil {
			continue
		}
		changed := false
		for key, old := range oldRates {
			var value float64
			if json.Unmarshal(fields[key], &value) == nil && value == old {
				fields[key], _ = json.Marshal(value * 2)
				changed = true
			}
		}
		if changed {
			data[name], _ = json.Marshal(fields)
		}
	}
}
