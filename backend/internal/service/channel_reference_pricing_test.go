package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChannelReferencePricesCatalog(t *testing.T) {
	s := newPricingServiceWithOverride(t, `{"gemini/gemini-4-hydrogen":{"input_cost_per_token":2e-6}}`)
	s.cfg.Pricing.FallbackFile = filepath.Join(t.TempDir(), "fallback.json")
	require.NoError(t, os.WriteFile(s.cfg.Pricing.FallbackFile, []byte(`{"anthropic/claude-exact":{"output_cost_per_token":0}}`), 0600))
	data, _, err := s.buildPricingData([]byte(`{
		"gemini/gemini-4-hydrogen":{"input_cost_per_token":1e-6,"output_cost_per_token":8e-6},
		"google/gemini-4-hydrogen-low":{"output_cost_per_token":9e-6},
		"gemini-4-hydrogen-low":{"output_cost_per_token":4e-6},
		"gemini-4-hydrogen-sonar":{"input_cost_per_image_token":3e-6,"output_cost_per_image_token":7e-6},
		"per-image":{"output_cost_per_image":1}
	}`))
	require.NoError(t, err)
	s.pricingData = data
	models := []string{"gemini-4-hydrogen-xhigh", "gemini-4-hydrogen-low", "google/gemini-4-hydrogen-low", "gemini-4-hydrogen-sonar", "gemini-4-hydrogen-sonar-low", "gemini-4-hydrogen-tiered", "other/gemini-4-hydrogen", "claude-exact", "claude-exact-more", "per-image", "claude-exact"}
	result := s.resolveChannelReferences(context.Background(), models, nil) // 没有需要向 Google 补查的模型。
	require.Len(t, result.Prices, 5)
	require.Equal(t, []string{"gemini-4-hydrogen-sonar-low", "gemini-4-hydrogen-tiered", "other/gemini-4-hydrogen", "claude-exact-more", "per-image"}, result.Missing)
	alias := result.Prices["gemini-4-hydrogen-xhigh"]
	require.Equal(t, "catalog", alias.Source)
	require.Equal(t, "gemini/gemini-4-hydrogen", alias.MatchedModel)
	require.Equal(t, 2e-6, *alias.InputPrice)
	require.Equal(t, 8e-6, *alias.OutputPrice)
	require.Nil(t, alias.CacheReadPrice)
	require.Equal(t, 4e-6, *result.Prices["gemini-4-hydrogen-low"].OutputPrice)
	require.Equal(t, 9e-6, *result.Prices["google/gemini-4-hydrogen-low"].OutputPrice)
	image := result.Prices["gemini-4-hydrogen-sonar"]
	require.Nil(t, image.InputPrice)
	require.Equal(t, 3e-6, *image.ImageInputPrice)
	require.Equal(t, 7e-6, *image.ImageOutputPrice)
	zero := result.Prices["claude-exact"]
	require.Equal(t, "anthropic/claude-exact", zero.MatchedModel)
	require.Equal(t, float64(0), *zero.OutputPrice)
	require.Nil(t, zero.InputPrice)
}

func TestChannelReferencePricesFlatDimensionsOnly(t *testing.T) {
	s := NewPricingService(nil, nil)
	var err error
	s.pricingData, err = s.parsePricingData([]byte(`{
		"partial":{"input_cost_per_token":2,"input_cost_per_token_above_200k_tokens":4,
			"output_cost_per_token":3,"output_cost_per_token_above_200k_tokens":3,
			"output_cost_per_token_above_200k_tokens_priority":6,
			"cache_creation_input_token_cost":4,"cache_creation_input_token_cost_above_1hr":7,
			"cache_read_input_token_cost":1,"cache_read_input_token_cost_above_272k_tokens":2},
		"ambiguous":{"input_cost_per_token":1,"long_context_input_cost_multiplier":2,"output_cost_per_token":3,"output_cost_per_reasoning_token":5},
		"invalid":{"input_cost_per_token":-1}
	}`))
	require.NoError(t, err)
	result := s.resolveChannelReferences(context.Background(), []string{"partial", "ambiguous", "invalid"}, nil)
	require.Equal(t, []string{"ambiguous", "invalid"}, result.Missing)
	p := result.Prices["partial"]
	require.Nil(t, p.InputPrice)
	require.Nil(t, p.CacheReadPrice)
	require.Equal(t, float64(3), *p.OutputPrice)
	require.Equal(t, float64(4), *p.CacheWritePrice)
	require.Equal(t, float64(7), *p.CacheWrite1hPrice)
}

func TestChannelReferencePricesOfficialFallback(t *testing.T) {
	s := NewPricingService(nil, nil)
	models := []string{"gemini-4-neon-high", "models/gemini-4-neon-medium", "gemini-4-neon", "gemini-4-argon-low", "gemini-4-carbon-xhigh", "unverified", "unverified", "gemini-4-neon-tiered", "gemini-4-neon-sonar"}
	price := 3e-6
	var calls int
	result := s.resolveChannelReferences(context.Background(), models, func(context.Context) (map[string]ChannelReferencePrice, error) {
		calls++
		return map[string]ChannelReferencePrice{"gemini-4-neon": {Source: "google", MatchedModel: "gemini-4-neon", InputPrice: &price}}, nil
	})
	require.Equal(t, 1, calls)
	require.Len(t, result.Prices, 3)
	for _, id := range models[:3] {
		p := result.Prices[id]
		require.Equal(t, "google", p.Source)
		require.Equal(t, "gemini-4-neon", p.MatchedModel)
		require.Equal(t, price, *p.InputPrice)
	}
	require.Equal(t, []string{"gemini-4-argon-low", "gemini-4-carbon-xhigh", "unverified", "gemini-4-neon-tiered", "gemini-4-neon-sonar"}, result.Missing)
	result = s.resolveChannelReferences(context.Background(), models[:3], func(context.Context) (map[string]ChannelReferencePrice, error) {
		return nil, errors.New("unavailable")
	})
	require.Empty(t, result.Prices)
	require.Equal(t, models[:3], result.Missing)
}

func TestChannelReferencePricesHydrogenAndUnsupportedEfforts(t *testing.T) {
	s := NewPricingService(nil, nil)
	const hydrogen = "gemini-4-hydrogen"
	result := s.resolveChannelReferences(context.Background(), []string{hydrogen + "-high", "gemini-4-carbon-xhigh", "gemini-4-argon-xhigh"}, func(context.Context) (map[string]ChannelReferencePrice, error) {
		prices := make(map[string]ChannelReferencePrice)
		for _, id := range []string{hydrogen, "gemini-4-carbon", "gemini-4-argon"} {
			price := 1.5e-6
			prices[id] = ChannelReferencePrice{Source: "google", MatchedModel: id, InputPrice: &price}
		}
		return prices, nil
	})
	require.Len(t, result.Prices, 1)
	require.Equal(t, hydrogen, result.Prices[hydrogen+"-high"].MatchedModel)
	require.Equal(t, []string{"gemini-4-carbon-xhigh", "gemini-4-argon-xhigh"}, result.Missing)
}
